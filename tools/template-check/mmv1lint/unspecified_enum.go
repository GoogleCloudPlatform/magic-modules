package mmv1lint

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const unspecifiedEnumRuleName = "unspecified-enum"

var unspecifiedEnumValueRe = regexp.MustCompile(`^[A-Z0-9_]+_UNSPECIFIED$`)

var unspecifiedEnumRule = Rule{
	Name: unspecifiedEnumRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
	},
	Check: checkUnspecifiedEnum,
}

type unspecifiedEnumEntry struct {
	path  string
	value string
	line  int
}

type enumKey struct {
	path  string
	value string
}

func checkUnspecifiedEnum(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/products/") || !strings.HasSuffix(f.Path, ".yaml") {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterEntries, err := parseUnspecifiedEnums(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		beforeCounts := make(map[enumKey]int)
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeEntries, err := parseUnspecifiedEnums(f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
			for _, e := range beforeEntries {
				beforeCounts[enumKey{path: e.path, value: e.value}]++
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, e := range afterEntries {
			key := enumKey{path: e.path, value: e.value}
			if beforeCounts[key] > 0 {
				beforeCounts[key]--
				continue
			}

			lineText := ""
			if e.line > 0 && e.line <= len(afterLines) {
				lineText = afterLines[e.line-1]
			}
			findings = append(findings, Finding{
				Rule:    unspecifiedEnumRuleName,
				File:    f.Path,
				LineNum: e.line,
				Line:    lineText,
				Message: fmt.Sprintf("omit `%s` from `enum_values`", e.value),
			})
		}
	}
	return findings, nil
}

func parseUnspecifiedEnums(data []byte) ([]unspecifiedEnumEntry, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var entries []unspecifiedEnumEntry
	walkYAMLNode(&doc, "", &entries)
	return entries, nil
}

func walkYAMLNode(node *yaml.Node, path string, out *[]unspecifiedEnumEntry) {
	node = unwrapAlias(node)
	if node == nil {
		return
	}

	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			walkYAMLNode(child, path, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i]
			v := node.Content[i+1]
			childPath := k.Value
			if path != "" {
				childPath = path + "." + k.Value
			}
			if k.Value == "enum_values" {
				seq := unwrapAlias(v)
				if seq != nil && seq.Kind == yaml.SequenceNode {
					for _, item := range seq.Content {
						line := item.Line
						scalar := unwrapAlias(item)
						if scalar != nil && scalar.Kind == yaml.ScalarNode && unspecifiedEnumValueRe.MatchString(scalar.Value) {
							*out = append(*out, unspecifiedEnumEntry{
								path:  childPath,
								value: scalar.Value,
								line:  line,
							})
						}
					}
				}
				continue
			}
			walkYAMLNode(v, childPath, out)
		}
	case yaml.SequenceNode:
		for idx, item := range node.Content {
			var itemPath string
			if name, ok := mappingScalarField(item, "name"); ok {
				itemPath = fmt.Sprintf("%s[%s]", path, name)
			} else {
				itemPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			walkYAMLNode(item, itemPath, out)
		}
	}
}

func unwrapAlias(node *yaml.Node) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

func mappingScalarField(node *yaml.Node, key string) (string, bool) {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode {
		return "", false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			v := unwrapAlias(m.Content[i+1])
			if v != nil && v.Kind == yaml.ScalarNode && v.Value != "" {
				return v.Value, true
			}
		}
	}
	return "", false
}
