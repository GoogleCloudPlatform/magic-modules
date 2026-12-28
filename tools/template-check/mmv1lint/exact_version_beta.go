package mmv1lint

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

const exactVersionBetaRuleName = "exact-version-beta"

var exactVersionBetaRule = Rule{
	Name: exactVersionBetaRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
	},
	Check: checkExactVersionBeta,
}

type exactVersionBetaEntry struct {
	path  string
	value string
	line  int
}

type exactVersionBetaKey struct {
	path  string
	value string
}

func checkExactVersionBeta(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isProductYAMLPath(f.Path) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterEntries, err := parseExactVersionBeta(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		var beforeEntries []exactVersionBetaEntry
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeEntries, err = parseExactVersionBeta(f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, e := range filterAddedItems(beforeEntries, afterEntries, f.Before, f.After,
			func(e exactVersionBetaEntry) exactVersionBetaKey {
				return exactVersionBetaKey{path: e.path, value: e.value}
			},
			func(e exactVersionBetaEntry) int { return e.line },
		) {
			lineText := ""
			if e.line > 0 && e.line <= len(afterLines) {
				lineText = afterLines[e.line-1]
			}
			findings = append(findings, Finding{
				Rule:    exactVersionBetaRuleName,
				File:    f.Path,
				LineNum: e.line,
				Line:    lineText,
				Message: "`exact_version: beta` excludes the field from nightly/private/internal providers; use `min_version: beta` instead",
			})
		}
	}
	return findings, nil
}

func parseExactVersionBeta(data []byte) ([]exactVersionBetaEntry, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var entries []exactVersionBetaEntry
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		walkExactVersionBeta(&doc, "", &entries)
	}
	return entries, nil
}

func walkExactVersionBeta(node *yaml.Node, path string, out *[]exactVersionBetaEntry) {
	node = unwrapAlias(node)
	if node == nil {
		return
	}

	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			walkExactVersionBeta(child, path, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i]
			v := node.Content[i+1]
			childPath := k.Value
			if path != "" {
				childPath = path + "." + k.Value
			}
			if k.Value == "exact_version" {
				val := unwrapAlias(v)
				if val != nil && val.Kind == yaml.ScalarNode && strings.EqualFold(strings.TrimSpace(val.Value), "beta") {
					*out = append(*out, exactVersionBetaEntry{
						path:  childPath,
						value: strings.ToLower(strings.TrimSpace(val.Value)),
						line:  v.Line,
					})
				}
				continue
			}
			walkExactVersionBeta(v, childPath, out)
		}
	case yaml.SequenceNode:
		for idx, item := range node.Content {
			var itemPath string
			if name, ok := mappingScalarField(item, "name"); ok {
				itemPath = fmt.Sprintf("%s[%s]", path, name)
			} else {
				itemPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			walkExactVersionBeta(item, itemPath, out)
		}
	}
}
