package mmv1lint

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const emptyObjectRuleName = "empty-object"

// emptyObjectExcludedFields lists specific fields exempted from empty-object
// checks, keyed as "<file>:<fieldPath>" (for example,
// "mmv1/products/foo/Bar.yaml:properties[cfg]"). Inline ignore comments are
// intentionally unsupported; do not add entries without strong justification
// (such as an approved major-release breaking change).
var emptyObjectExcludedFields = map[string]bool{}

// mmv1VersionOrder mirrors product.ORDER in mmv1/api/product/version.go so
// version-scoped duplicate-name siblings (such as exact_version: ga paired with
// min_version: beta) are matched only when their active versions overlap.
var mmv1VersionOrder = [...]string{"ga", "beta", "nightly", "alpha", "private", "internal"}

const allVersionsMask uint = (1 << len(mmv1VersionOrder)) - 1

var emptyObjectRule = Rule{
	Name: emptyObjectRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
	},
	Check: checkEmptyObject,
}

type versionSpec struct {
	mask uint
	// raw is set only for unrecognized version names or mutually exclusive
	// constraints (mask == 0), so identical non-standard specs still match each
	// other cleanly.
	raw string
}

func (a versionSpec) overlaps(b versionSpec) bool {
	return a.mask&b.mask != 0 || a == b
}

func narrowVersion(parent versionSpec, exact, min string) versionSpec {
	out := parent
	if exact != "" {
		if idx := slices.Index(mmv1VersionOrder[:], exact); idx >= 0 {
			out.mask &= 1 << idx
		} else {
			out.raw += ";exact=" + exact
		}
	}
	if min != "" {
		if idx := slices.Index(mmv1VersionOrder[:], min); idx >= 0 {
			out.mask &= allVersionsMask &^ ((1 << idx) - 1)
		} else {
			out.raw += ";min=" + min
		}
	}
	if out.mask == 0 && parent.mask != 0 {
		out.raw += fmt.Sprintf(";empty(%d,%s,%s)", parent.mask, exact, min)
	}
	return out
}

type yamlFlag struct {
	present bool
	value   bool
	raw     string
	line    int
}

type resourceField struct {
	path             string
	name             string
	fieldType        string
	typeLine         int
	version          versionSpec
	output           bool // effective: self or any ancestor has output: true
	allowEmptyObject yamlFlag
	sendEmptyValue   yamlFlag
	hasEmptyProps    bool // raw properties node is an empty YAML sequence
	emptyPropsLine   int
}

func (f resourceField) isEmptyNestedObject() bool {
	return f.fieldType == "NestedObject" && f.hasEmptyProps
}

type explicitFlagEntry struct {
	path    string
	name    string
	flag    string
	raw     string
	line    int
	version versionSpec
}

type explicitFlagKey struct {
	path string
	flag string
	raw  string
}

func checkEmptyObject(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isResourceYAMLPath(f.Path) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterFields, err := parseResourceFields(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if !hasRelevantObjectField(afterFields) {
			continue
		}

		var beforeFields []resourceField
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeFields, err = parseResourceFields(f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		fileFindings := checkEmptyObjectFile(f, beforeFields, afterFields)
		slices.SortStableFunc(fileFindings, func(a, b Finding) int {
			return cmp.Compare(a.LineNum, b.LineNum)
		})
		findings = append(findings, fileFindings...)
	}
	return findings, nil
}

func isResourceYAMLPath(p string) bool {
	if !isProductYAMLPath(p) {
		return false
	}
	base := path.Base(p)
	return base != "product.yaml" && base != "product.yml"
}

func hasRelevantObjectField(fields []resourceField) bool {
	for _, f := range fields {
		if f.fieldType == "NestedObject" || f.fieldType == "EmptyObject" {
			return true
		}
	}
	return false
}

func isEmptyObjectExcluded(filePath, fieldPath string) bool {
	return emptyObjectExcludedFields[filePath+":"+fieldPath]
}

func checkEmptyObjectFile(f ChangedFile, beforeFields, afterFields []resourceField) []Finding {
	beforeByPath := make(map[string][]resourceField, len(beforeFields))
	var beforeEmpty []resourceField
	var beforeExplicit []explicitFlagEntry
	for _, bf := range beforeFields {
		beforeByPath[bf.path] = append(beforeByPath[bf.path], bf)
		if bf.isEmptyNestedObject() {
			beforeEmpty = append(beforeEmpty, bf)
		}
		if bf.fieldType == "EmptyObject" {
			beforeExplicit = appendExplicitFlags(beforeExplicit, bf)
		}
	}

	var findings []Finding
	var afterEmpty []resourceField
	var afterExplicit []explicitFlagEntry

	addFinding := func(line int, msg string) {
		findings = append(findings, Finding{
			Rule:    emptyObjectRuleName,
			File:    f.Path,
			LineNum: line,
			Line:    lineAt(f.After, line),
			Message: msg,
		})
	}

	// Checks 1 & 2: preserve empty-object flags on EmptyObject -> NestedObject
	// promotion and NestedObject -> NestedObject edits.
	for _, af := range afterFields {
		if af.isEmptyNestedObject() {
			afterEmpty = append(afterEmpty, af)
		}
		if af.fieldType == "EmptyObject" {
			afterExplicit = appendExplicitFlags(afterExplicit, af)
		}
		if af.fieldType != "NestedObject" || isEmptyObjectExcluded(f.Path, af.path) {
			continue
		}

		var promotedFromEmpty, hadAEO, hadSEV bool
		for _, bf := range beforeByPath[af.path] {
			if !bf.version.overlaps(af.version) {
				continue
			}
			switch bf.fieldType {
			case "EmptyObject":
				promotedFromEmpty = true
			case "NestedObject":
				if bf.allowEmptyObject.value {
					hadAEO = true
				}
				if bf.sendEmptyValue.value {
					hadSEV = true
				}
			}
		}

		if promotedFromEmpty {
			// Promotion requirements are a strict superset of flag-drop checks,
			// so handle both in one branch to avoid duplicate findings when
			// versioned siblings collapse into a single field.
			var missing []string
			line := af.typeLine
			if !af.allowEmptyObject.value {
				missing = append(missing, "`allow_empty_object: true`")
				line = flagOrFallbackLine(af.allowEmptyObject, af.typeLine)
			}
			if !af.output && !af.sendEmptyValue.value {
				missing = append(missing, "`send_empty_value: true`")
				line = flagOrFallbackLine(af.sendEmptyValue, af.typeLine)
			}
			if len(missing) > 1 {
				line = af.typeLine
			}
			if len(missing) > 0 {
				addFinding(line, fmt.Sprintf(
					"promoting `%s` from `EmptyObject` to `NestedObject` must set %s to preserve empty-block behavior",
					af.name, strings.Join(missing, " and "),
				))
			}
			continue
		}

		if hadAEO && !af.allowEmptyObject.value {
			addFinding(
				flagOrFallbackLine(af.allowEmptyObject, af.typeLine),
				fmt.Sprintf("`NestedObject` field `%s` must keep `allow_empty_object: true` (removing it or setting it to `false` breaks empty blocks)", af.name),
			)
		}
		if hadSEV && !af.output && !af.sendEmptyValue.value {
			addFinding(
				flagOrFallbackLine(af.sendEmptyValue, af.typeLine),
				fmt.Sprintf("`NestedObject` field `%s` must keep `send_empty_value: true` (removing it or setting it to `false` stops sending empty blocks)", af.name),
			)
		}
	}

	// Check 3: prefer EmptyObject over newly added/emptied direct NestedObject
	// fields with raw `properties: []`.
	addedEmpty := filterAddedVersioned(
		beforeEmpty, afterEmpty, f.Before, f.After,
		func(rf resourceField) string { return rf.path },
		func(rf resourceField) versionSpec { return rf.version },
		func(rf resourceField) int { return rf.emptyPropsLine },
		func(rf resourceField) bool {
			for _, bf := range beforeByPath[rf.path] {
				if bf.version.overlaps(rf.version) && !bf.isEmptyNestedObject() {
					return true
				}
			}
			return false
		},
	)
	for _, af := range addedEmpty {
		if isEmptyObjectExcluded(f.Path, af.path) {
			continue
		}
		addFinding(
			af.emptyPropsLine,
			fmt.Sprintf("`NestedObject` field `%s` has `properties: []`; use `type: EmptyObject` instead (and omit `properties`, `allow_empty_object`, and `send_empty_value`)", af.name),
		)
	}

	// Check 4: disallow newly introduced or changed explicit
	// allow_empty_object / send_empty_value on EmptyObject.
	addedExplicit := filterAddedVersioned(
		beforeExplicit, afterExplicit, f.Before, f.After,
		func(e explicitFlagEntry) explicitFlagKey {
			return explicitFlagKey{path: e.path, flag: e.flag, raw: e.raw}
		},
		func(e explicitFlagEntry) versionSpec { return e.version },
		func(e explicitFlagEntry) int { return e.line },
		func(e explicitFlagEntry) bool {
			for _, bf := range beforeByPath[e.path] {
				if !bf.version.overlaps(e.version) {
					continue
				}
				if bf.fieldType != "EmptyObject" || !hasExplicitFlagValue(bf, e.flag, e.raw) {
					return true
				}
			}
			return false
		},
	)
	for _, e := range addedExplicit {
		if isEmptyObjectExcluded(f.Path, e.path) {
			continue
		}
		var msg string
		if e.flag == "allow_empty_object" {
			msg = fmt.Sprintf("`EmptyObject` field `%s` must not explicitly set `allow_empty_object`; it defaults to `true` automatically", e.name)
		} else {
			msg = fmt.Sprintf("`EmptyObject` field `%s` must not explicitly set `send_empty_value`; it defaults automatically based on whether the field is writable", e.name)
		}
		addFinding(e.line, msg)
	}

	return findings
}

func appendExplicitFlags(out []explicitFlagEntry, rf resourceField) []explicitFlagEntry {
	if rf.allowEmptyObject.present {
		out = append(out, explicitFlagEntry{
			path:    rf.path,
			name:    rf.name,
			flag:    "allow_empty_object",
			raw:     rf.allowEmptyObject.raw,
			line:    rf.allowEmptyObject.line,
			version: rf.version,
		})
	}
	if rf.sendEmptyValue.present {
		out = append(out, explicitFlagEntry{
			path:    rf.path,
			name:    rf.name,
			flag:    "send_empty_value",
			raw:     rf.sendEmptyValue.raw,
			line:    rf.sendEmptyValue.line,
			version: rf.version,
		})
	}
	return out
}

func hasExplicitFlagValue(rf resourceField, flag, raw string) bool {
	switch flag {
	case "allow_empty_object":
		return rf.allowEmptyObject.present && rf.allowEmptyObject.raw == raw
	case "send_empty_value":
		return rf.sendEmptyValue.present && rf.sendEmptyValue.raw == raw
	default:
		return false
	}
}

func flagOrFallbackLine(flag yamlFlag, fallback int) int {
	if flag.present && flag.line > 0 {
		return flag.line
	}
	return fallback
}

type versionedKey[K comparable] struct {
	key     K
	version versionSpec
}

// filterAddedVersioned returns items in after that are not matched by a
// pre-existing item in before with the same key and compatible version scope.
// Exact version-scope matches are paired first via filterAddedItems (preferring
// unchanged lines). Remaining items may pair 1:1 with an unused overlapping
// before item (for example, removing `min_version: beta` during GA promotion),
// unless blocked reports that the after item also overlaps a before field that
// did not satisfy the condition.
func filterAddedVersioned[T any, K comparable](
	before, after []T,
	beforeSrc, afterSrc []byte,
	keyFn func(T) K,
	versionFn func(T) versionSpec,
	lineFn func(T) int,
	blocked func(T) bool,
) []T {
	if len(before) == 0 || len(after) == 0 {
		return after
	}

	unmatched := filterAddedItems(
		before, after, beforeSrc, afterSrc,
		func(item T) versionedKey[K] {
			return versionedKey[K]{key: keyFn(item), version: versionFn(item)}
		},
		lineFn,
	)
	if len(unmatched) == 0 {
		return nil
	}

	afterCounts := make(map[versionedKey[K]]int, len(after))
	for _, item := range after {
		afterCounts[versionedKey[K]{key: keyFn(item), version: versionFn(item)}]++
	}
	var unusedBefore []T
	for _, item := range before {
		vk := versionedKey[K]{key: keyFn(item), version: versionFn(item)}
		if afterCounts[vk] > 0 {
			afterCounts[vk]--
			continue
		}
		unusedBefore = append(unusedBefore, item)
	}
	if len(unusedBefore) == 0 {
		return unmatched
	}

	used := make([]bool, len(unusedBefore))
	skipped := make([]bool, len(unmatched))
	tryMatch := func(i int) {
		item := unmatched[i]
		if blocked != nil && blocked(item) {
			return
		}
		k := keyFn(item)
		v := versionFn(item)
		for j, b := range unusedBefore {
			if used[j] || keyFn(b) != k || !versionFn(b).overlaps(v) {
				continue
			}
			used[j] = true
			skipped[i] = true
			return
		}
	}

	if len(unmatched) > 1 {
		unchanged := unchangedAfterLines(beforeSrc, afterSrc)
		for i, item := range unmatched {
			if unchanged[lineFn(item)] {
				tryMatch(i)
			}
		}
	}
	for i := range unmatched {
		if !skipped[i] {
			tryMatch(i)
		}
	}

	var added []T
	for i, item := range unmatched {
		if !skipped[i] {
			added = append(added, item)
		}
	}
	return added
}

// parseResourceFields parses all non-excluded direct fields from an MMv1
// resource YAML (excluding resources with exclude/exclude_resource: true and
// fields with exclude: true or an excluded ancestor). Array item_type and Map
// value_type mappings are traversed for nested fields but are not themselves
// emitted as direct fields.
func parseResourceFields(data []byte) ([]resourceField, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var out []resourceField
	visited := make(map[*yaml.Node]bool)
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if doc.Kind != yaml.DocumentNode {
			continue
		}
		for _, root := range doc.Content {
			walkResourceRoot(root, visited, &out)
		}
	}
	return out, nil
}

func walkResourceRoot(node *yaml.Node, visited map[*yaml.Node]bool, out *[]resourceField) {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	entries := resolveMapping(m, make(map[*yaml.Node]bool))
	if mappingBoolTrue(entries, "exclude_resource") || mappingBoolTrue(entries, "exclude") {
		return
	}

	rootVersion := versionSpec{mask: allVersionsMask}
	for _, section := range []string{"parameters", "properties", "virtual_fields"} {
		if mv, ok := entries[section]; ok {
			walkFieldSequence(mv.node, section, false, rootVersion, visited, out)
		}
	}
}

func walkFieldSequence(node *yaml.Node, seqPath string, ancestorOutput bool, ancestorVersion versionSpec, visited map[*yaml.Node]bool, out *[]resourceField) {
	seq := unwrapAlias(node)
	if seq == nil || seq.Kind != yaml.SequenceNode || visited[seq] {
		return
	}
	visited[seq] = true
	defer delete(visited, seq)

	for idx, item := range seq.Content {
		aliasLine := 0
		if item.Kind == yaml.AliasNode {
			aliasLine = item.Line
		}
		m := unwrapAlias(item)
		if m == nil || m.Kind != yaml.MappingNode || visited[m] {
			continue
		}
		entries := resolveMapping(m, make(map[*yaml.Node]bool))
		if mappingBoolTrue(entries, "exclude") {
			continue
		}

		name, hasName := mappingString(entries, "name")
		fieldPath := fmt.Sprintf("%s[%d]", seqPath, idx)
		displayName := fmt.Sprintf("[%d]", idx)
		if hasName {
			fieldPath = fmt.Sprintf("%s[%s]", seqPath, name)
			displayName = name
		}

		fieldType, _ := mappingString(entries, "type")
		typeLine := item.Line
		if mv, ok := entries["type"]; ok && mv.line > 0 {
			typeLine = mv.line
		}
		if aliasLine > 0 {
			typeLine = aliasLine
		}

		exactVer, _ := mappingString(entries, "exact_version")
		minVer, _ := mappingString(entries, "min_version")
		ver := narrowVersion(ancestorVersion, strings.ToLower(exactVer), strings.ToLower(minVer))
		output := ancestorOutput || mappingBoolTrue(entries, "output")

		var hasEmptyProps bool
		var emptyPropsLine int
		propsMV, hasProps := entries["properties"]
		if hasProps {
			if propsNode := unwrapAlias(propsMV.node); propsNode != nil && propsNode.Kind == yaml.SequenceNode && len(propsNode.Content) == 0 {
				hasEmptyProps = true
				emptyPropsLine = propsMV.line
				if aliasLine > 0 {
					emptyPropsLine = aliasLine
				}
			}
		}

		*out = append(*out, resourceField{
			path:             fieldPath,
			name:             displayName,
			fieldType:        fieldType,
			typeLine:         typeLine,
			version:          ver,
			output:           output,
			allowEmptyObject: parseYAMLFlag(entries, "allow_empty_object", aliasLine),
			sendEmptyValue:   parseYAMLFlag(entries, "send_empty_value", aliasLine),
			hasEmptyProps:    hasEmptyProps,
			emptyPropsLine:   emptyPropsLine,
		})

		visited[m] = true
		if hasProps {
			walkFieldSequence(propsMV.node, fieldPath+".properties", output, ver, visited, out)
		}
		for _, containerKey := range []string{"item_type", "value_type"} {
			if cmv, ok := entries[containerKey]; ok {
				walkContainerType(cmv.node, fieldPath+"."+containerKey, output, ver, visited, out)
			}
		}
		delete(visited, m)
	}
}

func walkContainerType(node *yaml.Node, containerPath string, ancestorOutput bool, ancestorVersion versionSpec, visited map[*yaml.Node]bool, out *[]resourceField) {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode || visited[m] {
		return
	}
	entries := resolveMapping(m, make(map[*yaml.Node]bool))
	if mappingBoolTrue(entries, "exclude") {
		return
	}

	exactVer, _ := mappingString(entries, "exact_version")
	minVer, _ := mappingString(entries, "min_version")
	ver := narrowVersion(ancestorVersion, strings.ToLower(exactVer), strings.ToLower(minVer))
	output := ancestorOutput || mappingBoolTrue(entries, "output")

	visited[m] = true
	defer delete(visited, m)

	if mv, ok := entries["properties"]; ok {
		walkFieldSequence(mv.node, containerPath+".properties", output, ver, visited, out)
	}
	for _, containerKey := range []string{"item_type", "value_type"} {
		if cmv, ok := entries[containerKey]; ok {
			walkContainerType(cmv.node, containerPath+"."+containerKey, output, ver, visited, out)
		}
	}
}

type mappedValue struct {
	node *yaml.Node
	line int
}

// resolveMapping collects effective key/value entries for a YAML mapping,
// expanding `<<` merge keys with direct keys (and earlier sequence entries in
// `<<: [*a, *b]`) taking precedence. Merged entries report the `<<` line.
func resolveMapping(node *yaml.Node, seen map[*yaml.Node]bool) map[string]mappedValue {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode || seen[m] {
		return nil
	}
	seen[m] = true
	defer delete(seen, m)

	out := make(map[string]mappedValue, len(m.Content)/2)
	type mergeRef struct {
		val  *yaml.Node
		line int
	}
	var merges []mergeRef
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		v := m.Content[i+1]
		if k.ShortTag() == "!!merge" {
			merges = append(merges, mergeRef{val: v, line: k.Line})
			continue
		}
		line := v.Line
		if line == 0 {
			line = k.Line
		}
		out[k.Value] = mappedValue{node: v, line: line}
	}
	for _, mr := range merges {
		target := unwrapAlias(mr.val)
		if target == nil {
			continue
		}
		var sources []*yaml.Node
		switch target.Kind {
		case yaml.MappingNode:
			sources = []*yaml.Node{target}
		case yaml.SequenceNode:
			sources = target.Content
		}
		for _, src := range sources {
			for k, mv := range resolveMapping(src, seen) {
				if _, exists := out[k]; !exists {
					out[k] = mappedValue{node: mv.node, line: mr.line}
				}
			}
		}
	}
	return out
}

func mappingString(entries map[string]mappedValue, key string) (string, bool) {
	mv, ok := entries[key]
	if !ok {
		return "", false
	}
	n := unwrapAlias(mv.node)
	if n == nil || n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" {
		return "", false
	}
	s := strings.TrimSpace(n.Value)
	if s == "" {
		return "", false
	}
	return s, true
}

func mappingBoolTrue(entries map[string]mappedValue, key string) bool {
	return parseYAMLFlag(entries, key, 0).value
}

func parseYAMLFlag(entries map[string]mappedValue, key string, aliasLine int) yamlFlag {
	mv, ok := entries[key]
	if !ok {
		return yamlFlag{}
	}
	line := mv.line
	if aliasLine > 0 {
		line = aliasLine
	}
	n := unwrapAlias(mv.node)
	if n == nil || n.Kind != yaml.ScalarNode {
		return yamlFlag{present: true, raw: "<non-scalar>", line: line}
	}
	if n.ShortTag() == "!!null" {
		return yamlFlag{present: true, raw: "null", line: line}
	}
	raw := strings.ToLower(strings.TrimSpace(n.Value))
	return yamlFlag{
		present: true,
		value:   raw == "true",
		raw:     raw,
		line:    line,
	}
}
