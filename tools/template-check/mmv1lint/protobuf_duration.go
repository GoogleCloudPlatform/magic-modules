package mmv1lint

import (
	"bytes"
	"fmt"
	"regexp"

	"go.yaml.in/yaml/v3"
)

const (
	protobufDurationRuleName  = "protobuf-duration"
	durationToSecondsTemplate = "templates/terraform/custom_expand/duration_to_seconds.go.tmpl"
	durationDiffSuppressFunc  = "tpgresource.DurationDiffSuppress"

	durationKindCustomExpand = "custom_expand"
	durationKindDiffSuppress = "diff_suppress_func"
	durationKindDescription  = "description"

	durationSuffixPattern = `\b(?:ending|terminated|ends?|suffixed|followed)\s+(?:with|by|in)\s+(?:(?:an?|the)\s+)?(?:(?:unit\s+)?suffix\s+|letter\s+)?['"` + "`" + `]+s['"` + "`" + `]+`
)

// protobufDurationDescRe matches standard google.protobuf.Duration phrasing in
// field descriptions. It uses \bseconds\b so RFC3339 timestamps mentioning
// "nanoseconds with up to nine fractional digits" do not match.
var protobufDurationDescRe = regexp.MustCompile(
	`(?i)` +
		`\bseconds\b[^.;]{0,80}\b(?:nine|9)\s+fractional\s+digits\b` +
		`|\b(?:(?:nine|9)\s+fractional\s+digits|duration\s+in\s+seconds|number\s+of\s+seconds)\b[^.;]{0,80}` + durationSuffixPattern +
		`|\bgoogle\.protobuf\.Duration\b` +
		`|\bprotobuf\s+duration\b`,
)

var protobufDurationRule = Rule{
	Name: protobufDurationRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
	},
	Check: checkProtobufDuration,
}

type durationIssue struct {
	path        string
	name        string
	kind        string
	line        int
	isArrayItem bool
}

func checkProtobufDuration(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isResourceYAMLPath(f.Path) || len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterIssues, err := parseDurationIssues(f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterIssues) == 0 {
			continue
		}

		var beforeIssues []durationIssue
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeIssues, err = parseDurationIssues(f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		type issueKey struct {
			path string
			kind string
		}
		for _, issue := range filterAddedItems(beforeIssues, afterIssues, f.Before, f.After,
			func(i durationIssue) issueKey { return issueKey{i.path, i.kind} },
			func(i durationIssue) int { return i.line },
		) {
			findings = append(findings, Finding{
				Rule:    protobufDurationRuleName,
				File:    f.Path,
				LineNum: issue.line,
				Line:    lineAt(f.After, issue.line),
				Message: issue.message(),
			})
		}
	}
	return findings, nil
}

func (i durationIssue) message() string {
	switch i.kind {
	case durationKindCustomExpand:
		return fmt.Sprintf("field `%s` uses `%s`; use `type: Duration` and pass `google.protobuf.Duration` strings straight through instead", i.name, durationToSecondsTemplate)
	case durationKindDiffSuppress:
		if i.isArrayItem {
			return fmt.Sprintf("field `%s` uses `item_type` `type: String` with `%s`; use `type: Duration` on `item_type` and omit `diff_suppress_func` instead", i.name, durationDiffSuppressFunc)
		}
		return fmt.Sprintf("field `%s` uses `type: String` with `%s`; use `type: Duration` and omit `diff_suppress_func` instead", i.name, durationDiffSuppressFunc)
	default:
		if i.isArrayItem {
			return fmt.Sprintf("writable field `%s` describes a protobuf duration; use `type: Duration` instead of `type: String` on `item_type`", i.name)
		}
		return fmt.Sprintf("writable field `%s` describes a protobuf duration; use `type: Duration` instead of `type: String`", i.name)
	}
}

func parseDurationIssues(data []byte) ([]durationIssue, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil
	}
	root := unwrapAlias(doc.Content[0])
	if root == nil || root.Kind != yaml.MappingNode {
		return nil, nil
	}
	if mappingBoolFlag(root, "exclude_resource").value || mappingBoolFlag(root, "exclude").value {
		return nil, nil
	}

	var out []durationIssue
	for _, section := range []string{"parameters", "properties", "virtual_fields"} {
		walkDurationFields(mappingValueNode(root, section), section, false, &out)
	}
	return out, nil
}

func walkDurationFields(node *yaml.Node, seqPath string, ancestorOutput bool, out *[]durationIssue) {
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

		output := ancestorOutput || mappingBoolFlag(m, "output").value
		fieldType, _ := mappingScalarField(m, "type")
		itemType := unwrapAlias(mappingValueNode(m, "item_type"))

		flagged := false
		if ce, ok := mappingScalarField(m, "custom_expand"); ok && ce == durationToSecondsTemplate {
			*out = append(*out, durationIssue{
				path: fieldPath,
				name: displayName,
				kind: durationKindCustomExpand,
				line: mappingValueNode(m, "custom_expand").Line,
			})
			flagged = true
		}

		var strNode *yaml.Node
		isArrayItem := false
		strOutput := output
		if fieldType == "String" {
			strNode = m
		} else if fieldType == "Array" && itemType != nil && itemType.Kind == yaml.MappingNode && !mappingBoolFlag(itemType, "exclude").value {
			if it, ok := mappingScalarField(itemType, "type"); ok && it == "String" {
				strNode = itemType
				isArrayItem = true
				strOutput = output || mappingBoolFlag(itemType, "output").value
			}
		}

		if strNode != nil {
			if dsf, ok := mappingScalarField(strNode, "diff_suppress_func"); ok && dsf == durationDiffSuppressFunc {
				*out = append(*out, durationIssue{
					path:        fieldPath,
					name:        displayName,
					kind:        durationKindDiffSuppress,
					line:        mappingValueNode(strNode, "diff_suppress_func").Line,
					isArrayItem: isArrayItem,
				})
				flagged = true
			}
			if !flagged && !strOutput {
				if desc, ok := mappingScalarField(m, "description"); ok && protobufDurationDescRe.MatchString(desc) {
					*out = append(*out, durationIssue{
						path:        fieldPath,
						name:        displayName,
						kind:        durationKindDescription,
						line:        mappingValueNode(strNode, "type").Line,
						isArrayItem: isArrayItem,
					})
				}
			}
		}

		walkDurationFields(mappingValueNode(m, "properties"), fieldPath+".properties", output, out)
		walkDurationContainer(itemType, fieldPath+".item_type", output, out)
		walkDurationContainer(mappingValueNode(m, "value_type"), fieldPath+".value_type", output, out)
	}
}

func walkDurationContainer(node *yaml.Node, containerPath string, ancestorOutput bool, out *[]durationIssue) {
	m := unwrapAlias(node)
	if m == nil || m.Kind != yaml.MappingNode || mappingBoolFlag(m, "exclude").value {
		return
	}
	output := ancestorOutput || mappingBoolFlag(m, "output").value
	walkDurationFields(mappingValueNode(m, "properties"), containerPath+".properties", output, out)
	walkDurationContainer(mappingValueNode(m, "item_type"), containerPath+".item_type", output, out)
	walkDurationContainer(mappingValueNode(m, "value_type"), containerPath+".value_type", output, out)
}
