package mmv1lint

import (
	"bytes"
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const emptyObjectRuleName = "empty-object"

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

type yamlFlag struct {
	present bool
	value   bool
	line    int
}

type resourceField struct {
	path             string
	name             string
	fieldType        string
	typeLine         int
	version          uint
	output           bool // effective: self or any ancestor has output: true
	allowEmptyObject yamlFlag
	sendEmptyValue   yamlFlag
	hasEmptyProps    bool // raw properties node is an empty YAML sequence
	emptyPropsLine   int
}

func (f resourceField) isEmptyNestedObject() bool {
	return f.fieldType == "NestedObject" && f.hasEmptyProps
}

func checkEmptyObject(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isResourceYAMLPath(f.Path) || len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterFields, err := parseResourceFields(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		var hasNested, hasEmpty bool
		for _, af := range afterFields {
			hasNested = hasNested || af.fieldType == "NestedObject"
			hasEmpty = hasEmpty || af.fieldType == "EmptyObject"
		}
		if !hasNested && !hasEmpty {
			continue
		}

		var beforeFields []resourceField
		if hasNested && len(bytes.TrimSpace(f.Before)) > 0 {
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

func checkEmptyObjectFile(f ChangedFile, beforeFields, afterFields []resourceField) []Finding {
	beforeByPath := make(map[string][]resourceField, len(beforeFields))
	var beforeEmpty []resourceField
	for _, bf := range beforeFields {
		beforeByPath[bf.path] = append(beforeByPath[bf.path], bf)
		if bf.isEmptyNestedObject() {
			beforeEmpty = append(beforeEmpty, bf)
		}
	}

	var findings []Finding
	addFinding := func(line int, msg string) {
		findings = append(findings, Finding{
			Rule:    emptyObjectRuleName,
			File:    f.Path,
			LineNum: line,
			Line:    lineAt(f.After, line),
			Message: msg,
		})
	}

	var afterEmpty []resourceField
	for _, af := range afterFields {
		// Disallow explicit allow_empty_object / send_empty_value on EmptyObject.
		if af.fieldType == "EmptyObject" {
			if af.allowEmptyObject.present {
				addFinding(af.allowEmptyObject.line, fmt.Sprintf(
					"`EmptyObject` field `%s` must not explicitly set `allow_empty_object`; it defaults to `true` automatically", af.name,
				))
			}
			if af.sendEmptyValue.present {
				addFinding(af.sendEmptyValue.line, fmt.Sprintf(
					"`EmptyObject` field `%s` must not explicitly set `send_empty_value`; it defaults automatically based on whether the field is writable", af.name,
				))
			}
			continue
		}
		if af.fieldType != "NestedObject" {
			continue
		}
		if af.isEmptyNestedObject() {
			afterEmpty = append(afterEmpty, af)
		}

		// Preserve empty-block flags on EmptyObject -> NestedObject promotion
		// and on NestedObject -> NestedObject edits.
		var promotedFromEmpty, hadAEO, hadSEV bool
		for _, bf := range beforeByPath[af.path] {
			if bf.version&af.version == 0 {
				continue
			}
			switch bf.fieldType {
			case "EmptyObject":
				promotedFromEmpty = true
			case "NestedObject":
				if bf.allowEmptyObject.value {
					hadAEO = true
					if bf.sendEmptyValue.value {
						hadSEV = true
					}
				}
			}
		}

		if promotedFromEmpty {
			// Promotion requirements subsume flag-drop checks, so handle both
			// here to avoid duplicate findings when versioned siblings collapse.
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

	// Prefer EmptyObject over newly added or emptied direct NestedObject fields
	// with raw `properties: []`.
	for _, af := range filterAddedItems(
		beforeEmpty, afterEmpty, f.Before, f.After,
		func(rf resourceField) string { return rf.path },
		func(rf resourceField) int { return rf.emptyPropsLine },
	) {
		addFinding(
			af.emptyPropsLine,
			fmt.Sprintf("`NestedObject` field `%s` has `properties: []`; use `type: EmptyObject` instead (and omit `properties`, `allow_empty_object`, and `send_empty_value`)", af.name),
		)
	}

	return findings
}

func flagOrFallbackLine(flag yamlFlag, fallback int) int {
	if flag.present && flag.line > 0 {
		return flag.line
	}
	return fallback
}

// parseResourceFields returns all non-excluded direct fields in an MMv1
// resource YAML. Array item_type and Map value_type mappings are traversed for
// nested fields but are not themselves emitted as direct fields.
func parseResourceFields(data []byte) ([]resourceField, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var out []resourceField
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		walkResourceRoot(doc.Content[0], &out)
	}
	return out, nil
}

func walkResourceRoot(node *yaml.Node, out *[]resourceField) {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	if mappingBoolFlag(m, "exclude_resource").value || mappingBoolFlag(m, "exclude").value {
		return
	}
	for _, section := range []string{"parameters", "properties", "virtual_fields"} {
		walkFieldSequence(mappingValueNode(m, section), section, false, allVersionsMask, out)
	}
}

func walkFieldSequence(node *yaml.Node, seqPath string, ancestorOutput bool, ancestorVersion uint, out *[]resourceField) {
	seq := unwrapAlias(node)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return
	}
	for idx, item := range seq.Content {
		m := unwrapAlias(item)
		if m == nil || m.Kind != yaml.MappingNode || mappingBoolFlag(m, "exclude").value {
			continue
		}

		fieldPath := fmt.Sprintf("%s[%d]", seqPath, idx)
		displayName := fmt.Sprintf("[%d]", idx)
		if name, ok := mappingScalarField(m, "name"); ok {
			fieldPath = fmt.Sprintf("%s[%s]", seqPath, name)
			displayName = name
		}

		fieldType, _ := mappingScalarField(m, "type")
		typeLine := item.Line
		if tn := mappingValueNode(m, "type"); tn != nil && tn.Line > 0 {
			typeLine = tn.Line
		}

		ver := narrowVersion(ancestorVersion, m)
		output := ancestorOutput || mappingBoolFlag(m, "output").value

		propsRaw := mappingValueNode(m, "properties")
		props := unwrapAlias(propsRaw)
		hasEmptyProps := props != nil && props.Kind == yaml.SequenceNode && len(props.Content) == 0
		emptyPropsLine := 0
		if hasEmptyProps {
			emptyPropsLine = propsRaw.Line
		}

		*out = append(*out, resourceField{
			path:             fieldPath,
			name:             displayName,
			fieldType:        fieldType,
			typeLine:         typeLine,
			version:          ver,
			output:           output,
			allowEmptyObject: mappingBoolFlag(m, "allow_empty_object"),
			sendEmptyValue:   mappingBoolFlag(m, "send_empty_value"),
			hasEmptyProps:    hasEmptyProps,
			emptyPropsLine:   emptyPropsLine,
		})

		walkFieldSequence(props, fieldPath+".properties", output, ver, out)
		walkContainerType(mappingValueNode(m, "item_type"), fieldPath+".item_type", output, ver, out)
		walkContainerType(mappingValueNode(m, "value_type"), fieldPath+".value_type", output, ver, out)
	}
}

func walkContainerType(node *yaml.Node, containerPath string, ancestorOutput bool, ancestorVersion uint, out *[]resourceField) {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode || mappingBoolFlag(m, "exclude").value {
		return
	}
	ver := narrowVersion(ancestorVersion, m)
	output := ancestorOutput || mappingBoolFlag(m, "output").value

	walkFieldSequence(mappingValueNode(m, "properties"), containerPath+".properties", output, ver, out)
	walkContainerType(mappingValueNode(m, "item_type"), containerPath+".item_type", output, ver, out)
	walkContainerType(mappingValueNode(m, "value_type"), containerPath+".value_type", output, ver, out)
}

func narrowVersion(mask uint, m *yaml.Node) uint {
	if exact, ok := mappingScalarField(m, "exact_version"); ok {
		idx := slices.Index(mmv1VersionOrder[:], strings.ToLower(strings.TrimSpace(exact)))
		if idx < 0 {
			return 0
		}
		mask &= 1 << idx
	}
	if min, ok := mappingScalarField(m, "min_version"); ok {
		idx := slices.Index(mmv1VersionOrder[:], strings.ToLower(strings.TrimSpace(min)))
		if idx < 0 {
			return 0
		}
		mask &= allVersionsMask &^ ((1 << idx) - 1)
	}
	return mask
}

func mappingValueNode(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func mappingBoolFlag(m *yaml.Node, key string) yamlFlag {
	raw := mappingValueNode(m, key)
	if raw == nil {
		return yamlFlag{}
	}
	n := unwrapAlias(raw)
	val := n != nil && n.Kind == yaml.ScalarNode && n.ShortTag() == "!!bool" && strings.EqualFold(n.Value, "true")
	return yamlFlag{present: true, value: val, line: raw.Line}
}
