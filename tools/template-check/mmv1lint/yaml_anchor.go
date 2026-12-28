package mmv1lint

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

const yamlAnchorRuleName = "yaml-anchor"

// yamlAnchorExcludedPaths lists grandfathered product YAML files permitted to
// use YAML anchors. Do not add new entries without strong justification.
var yamlAnchorExcludedPaths = map[string]bool{
	// 75-variant feed details `exactly_one_of` union; inlining would add ~5.5k lines.
	"mmv1/products/chronicle/Feed.yaml": true,
}

var yamlAnchorRule = Rule{
	Name: yamlAnchorRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
	},
	Check: checkYAMLAnchor,
}

type yamlAnchorEntry struct {
	path string
	kind string // "anchor" or "alias"
	name string
	line int
}

type yamlAnchorKey struct {
	path string
	kind string
	name string
}

func checkYAMLAnchor(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isProductYAMLPath(f.Path) || yamlAnchorExcludedPaths[f.Path] {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterEntries, err := parseYAMLAnchors(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		var beforeEntries []yamlAnchorEntry
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeEntries, err = parseYAMLAnchors(f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, e := range filterAddedItems(beforeEntries, afterEntries, f.Before, f.After,
			func(e yamlAnchorEntry) yamlAnchorKey {
				return yamlAnchorKey{path: e.path, kind: e.kind, name: e.name}
			},
			func(e yamlAnchorEntry) int { return e.line },
		) {
			lineText := ""
			if e.line > 0 && e.line <= len(afterLines) {
				lineText = afterLines[e.line-1]
			}
			var msg string
			if e.kind == "anchor" {
				msg = fmt.Sprintf("YAML anchor `&%s` is not allowed in MMv1 product YAML; inline the value instead", e.name)
			} else {
				msg = fmt.Sprintf("YAML alias `*%s` is not allowed in MMv1 product YAML; inline the value instead", e.name)
			}
			findings = append(findings, Finding{
				Rule:    yamlAnchorRuleName,
				File:    f.Path,
				LineNum: e.line,
				Line:    lineText,
				Message: msg,
			})
		}
	}
	return findings, nil
}

func isProductYAMLPath(path string) bool {
	if !strings.HasPrefix(path, "mmv1/products/") {
		return false
	}
	return strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")
}

func parseYAMLAnchors(data []byte) ([]yamlAnchorEntry, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var entries []yamlAnchorEntry
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		walkYAMLAnchors(&doc, "", &entries)
	}
	return entries, nil
}

func walkYAMLAnchors(node *yaml.Node, path string, out *[]yamlAnchorEntry) {
	if node == nil {
		return
	}
	if node.Kind == yaml.AliasNode {
		*out = append(*out, yamlAnchorEntry{
			path: path,
			kind: "alias",
			name: node.Value,
			line: node.Line,
		})
		return
	}
	if node.Anchor != "" {
		*out = append(*out, yamlAnchorEntry{
			path: path,
			kind: "anchor",
			name: node.Anchor,
			line: node.Line,
		})
	}

	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			walkYAMLAnchors(child, path, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i]
			v := node.Content[i+1]
			childPath := k.Value
			if path != "" {
				childPath = path + "." + k.Value
			}
			walkYAMLAnchors(k, childPath+"(key)", out)
			walkYAMLAnchors(v, childPath, out)
		}
	case yaml.SequenceNode:
		for idx, item := range node.Content {
			var itemPath string
			if name, ok := mappingScalarField(item, "name"); ok {
				itemPath = fmt.Sprintf("%s[%s]", path, name)
			} else {
				itemPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			walkYAMLAnchors(item, itemPath, out)
		}
	}
}
