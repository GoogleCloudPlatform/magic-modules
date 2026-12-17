package mmv1lint

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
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

type redundantConfigPathKind int

const (
	redundantSampleDefault redundantConfigPathKind = iota
	redundantStepDefault
	redundantStepInherited
)

type redundantConfigPathEntry struct {
	path  string
	value string
	clean string
	line  int
	kind  redundantConfigPathKind
}

type redundantConfigPathKey struct {
	path  string
	clean string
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
		packageName, ok := productPackageName(f.Path)
		if !ok {
			continue
		}

		afterEntries, err := parseRedundantConfigPaths(f.After, packageName)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterEntries) == 0 {
			continue
		}

		var beforeEntries []redundantConfigPathEntry
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeEntries, err = parseRedundantConfigPaths(f.Before, packageName)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, e := range filterAddedItems(beforeEntries, afterEntries, f.Before, f.After,
			func(e redundantConfigPathEntry) redundantConfigPathKey {
				return redundantConfigPathKey{path: e.path, clean: e.clean}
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
				Message: redundantConfigPathMessage(e),
			})
		}
	}
	return findings, nil
}

func redundantConfigPathMessage(e redundantConfigPathEntry) string {
	switch e.kind {
	case redundantSampleDefault:
		return fmt.Sprintf("omit redundant `config_path` %q; MMv1 already defaults to this template path (unnamed steps inherit `sample.name`)", e.value)
	case redundantStepInherited:
		return fmt.Sprintf("omit redundant step `config_path` %q; steps inherit `config_path` from the parent sample", e.value)
	default:
		return fmt.Sprintf("omit redundant `config_path` %q; MMv1 already defaults to this template path", e.value)
	}
}

func productPackageName(filePath string) (string, bool) {
	clean := path.Clean(filepath.ToSlash(filePath))
	rel, ok := strings.CutPrefix(clean, "mmv1/products/")
	if !ok {
		return "", false
	}
	dir := path.Dir(rel)
	if dir == "." || dir == "/" {
		return "", false
	}
	return path.Base(dir), true
}

func defaultSampleConfigPath(packageName, name string) string {
	return fmt.Sprintf("templates/terraform/samples/services/%s/%s.tf.tmpl", packageName, name)
}

func parseRedundantConfigPaths(data []byte, packageName string) ([]redundantConfigPathEntry, error) {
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
		collectDocRedundantConfigPaths(&doc, packageName, &entries)
	}
	return entries, nil
}

func collectDocRedundantConfigPaths(doc *yaml.Node, packageName string, out *[]redundantConfigPathEntry) {
	doc = unwrapAlias(doc)
	if doc == nil {
		return
	}
	if doc.Kind == yaml.DocumentNode {
		for _, child := range doc.Content {
			collectDocRedundantConfigPaths(child, packageName, out)
		}
		return
	}
	if doc.Kind != yaml.MappingNode {
		return
	}

	samplesVal, ok := mappingValueNode(doc, "samples")
	if !ok {
		return
	}
	samplesSeq := unwrapAlias(samplesVal)
	if samplesSeq == nil || samplesSeq.Kind != yaml.SequenceNode {
		return
	}

	for sIdx, sampleNode := range samplesSeq.Content {
		sampleMap := unwrapAlias(sampleNode)
		if sampleMap == nil || sampleMap.Kind != yaml.MappingNode {
			continue
		}

		sampleName, _ := mappingScalarField(sampleMap, "name")
		sampleName = strings.TrimSpace(sampleName)
		samplePath := fmt.Sprintf("samples[%d]", sIdx)
		if sampleName != "" {
			samplePath = fmt.Sprintf("samples[%s]", sampleName)
		}

		sampleConfigRaw, sampleConfigLine, hasSampleConfig := mappingScalarFieldWithLine(sampleMap, "config_path")
		sampleConfigClean := ""
		if hasSampleConfig {
			sampleConfigClean = path.Clean(sampleConfigRaw)
		}

		type parsedStep struct {
			path            string
			effName         string
			configRaw       string
			configClean     string
			configLine      int
			hasExplicitPath bool
		}
		var steps []parsedStep
		if stepsVal, ok := mappingValueNode(sampleMap, "steps"); ok {
			if stepsSeq := unwrapAlias(stepsVal); stepsSeq != nil && stepsSeq.Kind == yaml.SequenceNode {
				for stIdx, stepNode := range stepsSeq.Content {
					stepMap := unwrapAlias(stepNode)
					if stepMap == nil || stepMap.Kind != yaml.MappingNode {
						continue
					}
					stepName, _ := mappingScalarField(stepMap, "name")
					stepName = strings.TrimSpace(stepName)
					effName := stepName
					if effName == "" {
						effName = sampleName
					}
					stepPath := fmt.Sprintf("%s.steps[%d]", samplePath, stIdx)
					if stepName != "" {
						stepPath = fmt.Sprintf("%s.steps[%s]", samplePath, stepName)
					}
					cfgRaw, cfgLine, hasCfg := mappingScalarFieldWithLine(stepMap, "config_path")
					cfgClean := ""
					if hasCfg {
						cfgClean = path.Clean(cfgRaw)
					}
					steps = append(steps, parsedStep{
						path:            stepPath,
						effName:         effName,
						configRaw:       cfgRaw,
						configClean:     cfgClean,
						configLine:      cfgLine,
						hasExplicitPath: hasCfg,
					})
				}
			}
		}

		// Sample-level config_path is redundant when it matches the default path for
		// sample.name and no step inheriting it has a different effective name.
		sampleConfigRedundant := false
		if hasSampleConfig && sampleName != "" && sampleConfigClean == defaultSampleConfigPath(packageName, sampleName) {
			neededForRenamedStep := false
			for _, st := range steps {
				if !st.hasExplicitPath && st.effName != sampleName {
					neededForRenamedStep = true
					break
				}
			}
			if !neededForRenamedStep {
				sampleConfigRedundant = true
				*out = append(*out, redundantConfigPathEntry{
					path:  samplePath + ".config_path",
					value: sampleConfigRaw,
					clean: sampleConfigClean,
					line:  sampleConfigLine,
					kind:  redundantSampleDefault,
				})
			}
		}

		for _, st := range steps {
			if !st.hasExplicitPath {
				continue
			}
			if !hasSampleConfig {
				if st.effName != "" && st.configClean == defaultSampleConfigPath(packageName, st.effName) {
					*out = append(*out, redundantConfigPathEntry{
						path:  st.path + ".config_path",
						value: st.configRaw,
						clean: st.configClean,
						line:  st.configLine,
						kind:  redundantStepDefault,
					})
				}
				continue
			}
			if st.configClean == sampleConfigClean {
				if !sampleConfigRedundant {
					*out = append(*out, redundantConfigPathEntry{
						path:  st.path + ".config_path",
						value: st.configRaw,
						clean: st.configClean,
						line:  st.configLine,
						kind:  redundantStepInherited,
					})
				} else if st.effName != "" && st.configClean == defaultSampleConfigPath(packageName, st.effName) {
					*out = append(*out, redundantConfigPathEntry{
						path:  st.path + ".config_path",
						value: st.configRaw,
						clean: st.configClean,
						line:  st.configLine,
						kind:  redundantStepDefault,
					})
				}
			}
		}
	}
}

func mappingValueNode(m *yaml.Node, key string) (*yaml.Node, bool) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

func mappingScalarFieldWithLine(m *yaml.Node, key string) (string, int, bool) {
	v, ok := mappingValueNode(m, key)
	if !ok {
		return "", 0, false
	}
	line := v.Line
	val := unwrapAlias(v)
	if val == nil || val.Kind != yaml.ScalarNode {
		return "", 0, false
	}
	trimmed := strings.TrimSpace(val.Value)
	if trimmed == "" {
		return "", 0, false
	}
	return trimmed, line, true
}
