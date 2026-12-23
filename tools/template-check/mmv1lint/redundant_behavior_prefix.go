package mmv1lint

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const redundantBehaviorPrefixRuleName = "redundant-behavior-prefix"

var (
	// nonBannedBehaviorPrefixRe matches standalone allowed leading tags that may
	// precede a banned prefix (for example, "Identifier. Output only. ..."):
	//   - Identifier
	//   - Read only
	//   - Write only
	//   - Beta
	nonBannedBehaviorPrefixRe = regexp.MustCompile(`(?i)^\s*(?:(?:identifier|read[\s_-]+only|write[\s_-]+only|beta)\s*[.:]|[\[\(]\s*(?:identifier|read[\s_-]+only|write[\s_-]+only|beta)\s*[\]\)](?:\s*[:.\-])?)(?:\s+|$)`)

	// redundantBehaviorPrefixRe matches standalone leading field-behavior and
	// status tags that must be omitted from descriptions:
	//   - Optional
	//   - Required
	//   - Output only (and bare Output inside [...] or (...))
	//   - Input only
	//   - Immutable
	//   - Non-empty default
	//   - Unordered list
	//   - Deprecated
	//   - Response only
	//
	// Matches space/hyphen/underscore separators in bracketed ([...]),
	// parenthesized ((...)), punctuated (. or :), and line-standalone forms.
	// Identifier is intentionally allowed.
	redundantBehaviorPrefixRe = regexp.MustCompile(`(?i)^\s*([\[\(]\s*(?:optional|required|output(?:[\s_-]+only)?|input[\s_-]+only|immutable|non[\s_-]+empty[\s_-]+default|unordered[\s_-]+list|deprecated|response[\s_-]+only)\s*[\]\)]|(?:optional|required|output[\s_-]+only|input[\s_-]+only|immutable|non[\s_-]+empty[\s_-]+default|unordered[\s_-]+list|deprecated|response[\s_-]+only)(?:\s*[.:]|[ \t]*(?:\r?\n|$)))`)
)

var redundantBehaviorPrefixRule = Rule{
	Name: redundantBehaviorPrefixRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
	},
	Check: checkRedundantBehaviorPrefix,
}

type behaviorPrefixEntry struct {
	path   string
	prefix string
	line   int
}

func checkRedundantBehaviorPrefix(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/products/") || !strings.HasSuffix(f.Path, ".yaml") {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterLines := strings.Split(string(f.After), "\n")
		afterEntries, err := parseBehaviorPrefixEntries(f.After, afterLines)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		var beforeEntries []behaviorPrefixEntry
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeLines := strings.Split(string(f.Before), "\n")
			beforeEntries, err = parseBehaviorPrefixEntries(f.Before, beforeLines)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		// Key by structural YAML path only so edits to the body of an already-
		// prefixed legacy description (or partial removal of stacked prefixes)
		// do not re-flag pre-existing fields.
		added := filterAddedItems(
			beforeEntries,
			afterEntries,
			f.Before,
			f.After,
			func(e behaviorPrefixEntry) string {
				return e.path
			},
			func(e behaviorPrefixEntry) int {
				return e.line
			},
		)

		for _, e := range added {
			findings = append(findings, Finding{
				Rule:    redundantBehaviorPrefixRuleName,
				File:    f.Path,
				LineNum: e.line,
				Line:    lineAt(f.After, e.line),
				Message: fmt.Sprintf("strip redundant leading %q prefix from field `description` (see docs/content/reference/field.md)", e.prefix),
			})
		}
	}
	return findings, nil
}

func parseBehaviorPrefixEntries(data []byte, lines []string) ([]behaviorPrefixEntry, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var entries []behaviorPrefixEntry
	walkFieldDescriptions(&doc, "", false, lines, &entries)
	return entries, nil
}

func walkFieldDescriptions(node *yaml.Node, path string, inField bool, lines []string, out *[]behaviorPrefixEntry) {
	node = unwrapAlias(node)
	if node == nil {
		return
	}

	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			walkFieldDescriptions(child, path, inField, lines, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i]
			v := node.Content[i+1]
			childPath := k.Value
			if path != "" {
				childPath = path + "." + k.Value
			}

			switch k.Value {
			case "description":
				if !inField {
					continue
				}
				scalar := unwrapAlias(v)
				if scalar == nil || scalar.Kind != yaml.ScalarNode {
					continue
				}
				if prefix, ok := matchRedundantBehaviorPrefix(scalar.Value); ok {
					line := findBehaviorPrefixLine(k, v, prefix, lines)
					*out = append(*out, behaviorPrefixEntry{
						path:   childPath,
						prefix: prefix,
						line:   line,
					})
				}
			case "properties", "parameters", "virtual_fields":
				if path == "" || inField {
					walkFieldDescriptions(v, childPath, true, lines, out)
				}
			case "item_type", "value_type":
				if inField {
					walkFieldDescriptions(v, childPath, true, lines, out)
				}
			}
		}
	case yaml.SequenceNode:
		if !inField {
			return
		}
		for idx, item := range node.Content {
			var itemPath string
			if name, ok := mappingScalarField(item, "name"); ok {
				itemPath = fmt.Sprintf("%s[%s]", path, name)
			} else {
				itemPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			walkFieldDescriptions(item, itemPath, true, lines, out)
		}
	}
}

func matchRedundantBehaviorPrefix(desc string) (string, bool) {
	rest := desc
	for {
		loc := nonBannedBehaviorPrefixRe.FindStringIndex(rest)
		if loc == nil || loc[1] == 0 {
			break
		}
		rest = rest[loc[1]:]
	}

	m := redundantBehaviorPrefixRe.FindStringSubmatch(rest)
	if len(m) < 2 {
		return "", false
	}
	prefix := strings.Join(strings.Fields(m[1]), " ")
	if prefix == "" {
		return "", false
	}
	return prefix, true
}

func findBehaviorPrefixLine(keyNode, valNode *yaml.Node, prefix string, lines []string) int {
	if valNode.Kind == yaml.AliasNode {
		return valNode.Line
	}

	minIndent := keyNode.Column
	if minIndent < 1 {
		minIndent = 1
	}

	isBlock := valNode.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
	if !isBlock {
		if valNode.Line > 0 && valNode.Line <= len(lines) {
			valText := scalarFirstLineValue(keyNode, valNode, lines[valNode.Line-1])
			unquoted := strings.TrimLeft(valText, `"'`)
			if matched, ok := matchRedundantBehaviorPrefix(unquoted); ok && strings.EqualFold(matched, prefix) {
				return valNode.Line
			}
			if containsFolded(valText, prefix) {
				return valNode.Line
			}
			// If the scalar starts with only an opening quote on this line or
			// only non-banned prefix(es) (stacked onto a later line), scan forward.
			if valText == `"` || valText == `'` || isOnlyNonBannedPrefixes(unquoted) {
				return scanPrefixLine(valNode.Line, minIndent, prefix, lines, valNode.Line)
			}
		}
		return valNode.Line
	}

	// Block scalar body lines start on the line immediately after `description: |`.
	return scanPrefixLine(valNode.Line, minIndent, prefix, lines, valNode.Line+1)
}

func scalarFirstLineValue(keyNode, valNode *yaml.Node, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if valNode.Line == keyNode.Line {
		if idx := strings.Index(trimmed, ":"); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[idx+1:])
		}
	}
	return trimmed
}

func isOnlyNonBannedPrefixes(s string) bool {
	rest := s
	matched := false
	for {
		loc := nonBannedBehaviorPrefixRe.FindStringIndex(rest)
		if loc == nil || loc[1] == 0 {
			break
		}
		matched = true
		rest = rest[loc[1]:]
	}
	return matched && strings.TrimSpace(rest) == ""
}

func scanPrefixLine(startIdx, minIndent int, prefix string, lines []string, fallback int) int {
	candidateLine := 0
	for i := startIdx; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if minIndent > 0 && leadingSpaces(raw) < minIndent {
			break
		}
		if candidateLine == 0 && !isOnlyNonBannedPrefixes(trimmed) {
			candidateLine = i + 1
		}
		if matched, ok := matchRedundantBehaviorPrefix(trimmed); ok && strings.EqualFold(matched, prefix) {
			return i + 1
		}
		if containsFolded(trimmed, prefix) {
			return i + 1
		}
	}
	if candidateLine > 0 {
		return candidateLine
	}
	return fallback
}

func containsFolded(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

func leadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else {
			break
		}
	}
	return n
}
