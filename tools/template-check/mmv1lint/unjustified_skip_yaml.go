package mmv1lint

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const unjustifiedSkipRuleName = "unjustified-skip"

var skipTestUntilYAMLRe = regexp.MustCompile(`SkipTestUntil\([^,]+,\s*"([^"]*)"\s*\)`)

var unjustifiedSkipYAMLRule = Rule{
	Name: unjustifiedSkipRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
	},
	Check: checkUnjustifiedSkipYAML,
}

type yamlSkipEntry struct {
	path        string
	flag        string
	line        int
	justified   bool
	invalidDate bool
}

type yamlSkipKey struct {
	path string
	flag string
}

func checkUnjustifiedSkipYAML(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/products/") || !strings.HasSuffix(f.Path, ".yaml") {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterEntries, err := parseYAMLSkipEntries(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		beforeCounts := make(map[yamlSkipKey]int)
		beforeInvalidCounts := make(map[yamlSkipKey]int)
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeEntries, err := parseYAMLSkipEntries(f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
			for _, e := range beforeEntries {
				key := yamlSkipKey{path: e.path, flag: e.flag}
				beforeCounts[key]++
				if e.invalidDate {
					beforeInvalidCounts[key]++
				}
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, e := range afterEntries {
			key := yamlSkipKey{path: e.path, flag: e.flag}
			isNew := true
			if beforeCounts[key] > 0 {
				beforeCounts[key]--
				isNew = false
			}
			isNewInvalid := false
			if e.invalidDate {
				if beforeInvalidCounts[key] > 0 {
					beforeInvalidCounts[key]--
				} else {
					isNewInvalid = true
				}
			}

			lineText := ""
			if e.line > 0 && e.line <= len(afterLines) {
				lineText = afterLines[e.line-1]
			}
			if isNew && !e.justified {
				findings = append(findings, Finding{
					Rule:    unjustifiedSkipRuleName,
					File:    f.Path,
					LineNum: e.line,
					Line:    lineText,
					Message: yamlSkipMessage(e.flag),
				})
			}
			if isNewInvalid {
				findings = append(findings, Finding{
					Rule:    unjustifiedSkipRuleName,
					File:    f.Path,
					LineNum: e.line,
					Line:    lineText,
					Message: invalidSkipTestUntilDateMsg,
				})
			}
		}
	}
	return findings, nil
}

func yamlSkipMessage(flag string) string {
	if flag == "skip_func" {
		return "`skip_func` requires an adjacent `#` comment justifying the API/test constraint"
	}
	return fmt.Sprintf("`%s: true` requires an adjacent `#` comment justifying the API/test constraint", flag)
}

func parseYAMLSkipEntries(data []byte) ([]yamlSkipEntry, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var entries []yamlSkipEntry
	walkYAMLSkips(&doc, "", nil, &entries)
	return entries, nil
}

func walkYAMLSkips(node *yaml.Node, path string, sampleNode *yaml.Node, out *[]yamlSkipEntry) {
	node = unwrapAlias(node)
	if node == nil {
		return
	}

	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			walkYAMLSkips(child, path, nil, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i]
			v := node.Content[i+1]

			keyName := k.Value
			if path == "" && keyName == "examples" {
				// Normalize legacy top-level examples: to samples: so migrations do not re-flag.
				keyName = "samples"
			}
			childPath := keyName
			if path != "" {
				childPath = path + "." + keyName
			}

			switch k.Value {
			case "skip_vcr", "exclude_test":
				val := unwrapAlias(v)
				if val != nil && val.Kind == yaml.ScalarNode && val.Value == "true" {
					*out = append(*out, yamlSkipEntry{
						path:      path,
						flag:      k.Value,
						line:      v.Line,
						justified: isYAMLSkipJustified(k, v, sampleNode),
					})
				}
				continue
			case "skip_func":
				val := unwrapAlias(v)
				if val != nil && val.Kind == yaml.ScalarNode && val.ShortTag() != "!!null" && strings.TrimSpace(val.Value) != "" {
					*out = append(*out, yamlSkipEntry{
						path:        path,
						flag:        k.Value,
						line:        v.Line,
						justified:   isYAMLSkipJustified(k, v, sampleNode),
						invalidDate: hasInvalidYAMLSkipTestUntilDate(val.Value),
					})
				}
				continue
			}

			if path == "" && keyName == "samples" {
				seq := unwrapAlias(v)
				if seq != nil && seq.Kind == yaml.SequenceNode {
					for idx, item := range seq.Content {
						var itemPath string
						if name, ok := mappingScalarField(item, "name"); ok {
							itemPath = fmt.Sprintf("samples[%s]", name)
						} else {
							itemPath = fmt.Sprintf("samples[%d]", idx)
						}
						walkYAMLSkips(item, itemPath, item, out)
					}
				}
				continue
			}

			walkYAMLSkips(v, childPath, nil, out)
		}
	case yaml.SequenceNode:
		for idx, item := range node.Content {
			var itemPath string
			if name, ok := mappingScalarField(item, "name"); ok {
				itemPath = fmt.Sprintf("%s[%s]", path, name)
			} else {
				itemPath = fmt.Sprintf("%s[%d]", path, idx)
			}
			walkYAMLSkips(item, itemPath, nil, out)
		}
	}
}

func hasInvalidYAMLSkipTestUntilDate(val string) bool {
	for _, m := range skipTestUntilYAMLRe.FindAllStringSubmatch(val, -1) {
		if len(m) >= 2 && !isValidSkipTestUntilDate(m[1]) {
			return true
		}
	}
	return false
}

func isYAMLSkipJustified(keyNode, valNode, sampleNode *yaml.Node) bool {
	if hasYAMLCommentText(keyNode.HeadComment) ||
		hasYAMLCommentText(keyNode.LineComment) ||
		hasYAMLCommentText(valNode.HeadComment) ||
		hasYAMLCommentText(valNode.LineComment) {
		return true
	}
	if sampleNode != nil {
		if hasYAMLCommentText(sampleNode.HeadComment) {
			return true
		}
		if sm := unwrapAlias(sampleNode); sm != nil && sm.Kind == yaml.MappingNode && len(sm.Content) > 0 {
			if hasYAMLCommentText(sm.Content[0].HeadComment) {
				return true
			}
		}
	}
	return false
}

func hasYAMLCommentText(comment string) bool {
	for _, line := range strings.Split(comment, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.TrimSpace(strings.TrimPrefix(trimmed, "#")) != "" {
			return true
		}
	}
	return false
}
