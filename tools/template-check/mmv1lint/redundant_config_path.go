package mmv1lint

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

const redundantConfigPathRuleName = "redundant-config-path"

var redundantConfigPathRule = Rule{
	Name: redundantConfigPathRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
	},
	Check: checkRedundantConfigPath,
}

type redundantConfigPathEntry struct {
	path    string
	value   string
	line    int
	message string
}

type redundantConfigPathKey struct {
	path  string
	value string
}

// configPathLine is a non-empty `config_path` set on a sample or step.
type configPathLine struct {
	value string
	line  int
}

func checkRedundantConfigPath(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isProductYAMLPath(f.Path) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		// MMv1 resolves default sample templates under the resource YAML's
		// product directory (see Resource.TestSampleSetUp).
		pkg := path.Base(path.Dir(f.Path))

		afterEntries, err := parseRedundantConfigPaths(f.After, pkg)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		var beforeEntries []redundantConfigPathEntry
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeEntries, err = parseRedundantConfigPaths(f.Before, pkg)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, e := range filterAddedItems(beforeEntries, afterEntries, f.Before, f.After,
			func(e redundantConfigPathEntry) redundantConfigPathKey {
				return redundantConfigPathKey{path: e.path, value: e.value}
			},
			func(e redundantConfigPathEntry) int { return e.line },
		) {
			lineText := ""
			if e.line > 0 && e.line <= len(afterLines) {
				lineText = afterLines[e.line-1]
			}
			findings = append(findings, Finding{
				Rule:    redundantConfigPathRuleName,
				File:    f.Path,
				LineNum: e.line,
				Line:    lineText,
				Message: e.message,
			})
		}
	}
	return findings, nil
}

func parseRedundantConfigPaths(data []byte, pkg string) ([]redundantConfigPathEntry, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var entries []redundantConfigPathEntry
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, root := range doc.Content {
			samples := unwrapAlias(mappingValueNode(root, "samples"))
			if samples == nil || samples.Kind != yaml.SequenceNode {
				continue
			}
			for idx, sample := range samples.Content {
				findRedundantSampleConfigPaths(sample, idx, pkg, &entries)
			}
		}
	}
	return entries, nil
}

// findRedundantSampleConfigPaths appends the `config_path` lines in a sample
// that do not change the template any step resolves to. Each reported line can
// be removed on its own, and all of them can be removed together, without
// changing the generated output.
func findRedundantSampleConfigPaths(sampleNode *yaml.Node, idx int, pkg string, out *[]redundantConfigPathEntry) {
	sample := unwrapAlias(sampleNode)
	if sample == nil || sample.Kind != yaml.MappingNode {
		return
	}
	sampleName, _ := mappingScalarField(sample, "name")
	samplePath := fmt.Sprintf("samples[%d]", idx)
	if sampleName != "" {
		samplePath = fmt.Sprintf("samples[%s]", sampleName)
	}

	type step struct {
		path        string
		defaultPath string
		configPath  *configPathLine
	}
	var steps []step
	if seq := unwrapAlias(mappingValueNode(sample, "steps")); seq != nil && seq.Kind == yaml.SequenceNode && len(seq.Content) > 0 {
		for _, item := range seq.Content {
			name, ok := mappingScalarField(item, "name")
			if !ok {
				name = sampleName
			}
			st := step{
				path:        fmt.Sprintf("%s.steps[%s]", samplePath, name),
				defaultPath: defaultSampleConfigPath(pkg, name),
			}
			if cp, ok := configPathOf(item); ok {
				st.configPath = &cp
			}
			steps = append(steps, st)
		}
	} else {
		// 0-step shorthand: MMv1 expands the sample into one step named after it.
		steps = append(steps, step{path: samplePath, defaultPath: defaultSampleConfigPath(pkg, sampleName)})
	}

	add := func(path string, cp configPathLine, msg string) {
		*out = append(*out, redundantConfigPathEntry{path: path, value: cp.value, line: cp.line, message: msg})
	}
	matchesDefault := func(cp configPathLine) string {
		return fmt.Sprintf("`config_path` matches the default `%s`; remove it", cp.value)
	}

	// The sample-level config_path is needed if a step that inherits it would
	// otherwise resolve to a different default. Steps that repeat the
	// sample-level value count as inheriting it: those step lines are reported
	// below, and removing them along with the sample-level line must not change
	// the step's template.
	sampleCP, hasSampleCP := configPathOf(sample)
	sampleNeeded := false
	if hasSampleCP {
		inheriting := 0
		for _, st := range steps {
			if st.configPath != nil && st.configPath.value != sampleCP.value {
				continue
			}
			inheriting++
			if st.defaultPath != sampleCP.value {
				sampleNeeded = true
			}
		}
		if !sampleNeeded {
			msg := matchesDefault(sampleCP)
			if inheriting == 0 {
				msg = "sample-level `config_path` is unused because every step sets its own `config_path`; remove it"
			}
			add(samplePath, sampleCP, msg)
		}
	}

	for _, st := range steps {
		if st.configPath == nil {
			continue
		}
		// Without its own config_path, a step inherits the sample-level value
		// or falls back to the default derived from its name.
		inherited := st.defaultPath
		if hasSampleCP {
			inherited = sampleCP.value
		}
		if st.configPath.value != inherited {
			continue
		}
		if sampleNeeded {
			add(st.path, *st.configPath, "`config_path` repeats the sample-level `config_path` that this step already inherits; remove it")
		} else {
			add(st.path, *st.configPath, matchesDefault(*st.configPath))
		}
	}
}

// defaultSampleConfigPath mirrors the step config_path default in
// Resource.TestSampleSetUp.
func defaultSampleConfigPath(pkg, stepName string) string {
	return fmt.Sprintf("templates/terraform/samples/services/%s/%s.tf.tmpl", pkg, stepName)
}

// configPathOf returns the `config_path` set on a sample or step mapping.
// Empty and null values are treated as unset, matching MMv1.
func configPathOf(node *yaml.Node) (configPathLine, bool) {
	v := mappingValueNode(node, "config_path")
	if v == nil {
		return configPathLine{}, false
	}
	s := unwrapAlias(v)
	if s == nil || s.Kind != yaml.ScalarNode || s.ShortTag() == "!!null" || s.Value == "" {
		return configPathLine{}, false
	}
	return configPathLine{value: s.Value, line: v.Line}, true
}

// mappingValueNode returns the value node for key in a mapping node, or nil.
func mappingValueNode(node *yaml.Node, key string) *yaml.Node {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}
