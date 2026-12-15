package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRedundantBehaviorPrefix(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
		wantErr      bool
	}{
		{
			name: "catches Optional, Required, Output only, and bracket/colon/paren variants",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
properties:
  - name: f1
    description: "Optional. A field."
  - name: f2
    description: "Required. A required field."
  - name: f3
    description: "Output only. A computed field."
  - name: f4
    description: "Output-only. Hyphenated output field."
  - name: f5
    description: "[Output only] Bracketed output field."
  - name: f6
    description: "[Output Only] Titlecase bracketed output field."
  - name: f7
    description: "[Optional] Bracketed optional field."
  - name: f8
    description: "[Required] Bracketed required field."
  - name: f9
    description: "Output only: Colon variant."
  - name: f10
    description: "Optional: Colon variant."
  - name: f11
    description: "(Output-only) Paren variant."
  - name: f12
    description: "Optional.Missing space after dot."
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 4,
					Line:    `    description: "Optional. A field."`,
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 6,
					Line:    `    description: "Required. A required field."`,
					Message: `strip redundant leading "Required." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 8,
					Line:    `    description: "Output only. A computed field."`,
					Message: `strip redundant leading "Output only." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 10,
					Line:    `    description: "Output-only. Hyphenated output field."`,
					Message: `strip redundant leading "Output-only." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 12,
					Line:    `    description: "[Output only] Bracketed output field."`,
					Message: `strip redundant leading "[Output only]" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 14,
					Line:    `    description: "[Output Only] Titlecase bracketed output field."`,
					Message: `strip redundant leading "[Output Only]" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 16,
					Line:    `    description: "[Optional] Bracketed optional field."`,
					Message: `strip redundant leading "[Optional]" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 18,
					Line:    `    description: "[Required] Bracketed required field."`,
					Message: `strip redundant leading "[Required]" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 20,
					Line:    `    description: "Output only: Colon variant."`,
					Message: `strip redundant leading "Output only:" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 22,
					Line:    `    description: "Optional: Colon variant."`,
					Message: `strip redundant leading "Optional:" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 24,
					Line:    `    description: "(Output-only) Paren variant."`,
					Message: `strip redundant leading "(Output-only)" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 26,
					Line:    `    description: "Optional.Missing space after dot."`,
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
			},
		},
		{
			name: "allows normal prose, Immutable, Deprecated, conditional notes, and non-field descriptions",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
description: "Optional. Resource-level descriptions are not field descriptions."
samples:
  - name: basic
    description: "Output only. Sample descriptions are not field descriptions."
properties:
  - name: opt_prose
    description: "Optional label for the resource."
  - name: opt_comma_prose
    description: "Optional, additional actions that are performed on headers."
  - name: req_prose
    description: "Required permissions for accessing the resource."
  - name: req_if_prose
    description: "Required if clientAuthEnabled is true."
  - name: out_prose
    description: "Output configuration for asset feed destination."
  - name: out_only_prose
    description: "Output only fields for replication configuration."
  - name: conditional_bracket
    description: "[Output only for type PARTNER. Not present for DEDICATED]. The opaque ID."
  - name: immutable_only
    description: "Immutable. The name of the resource."
  - name: deprecated_only
    description: "Deprecated. Use new_field instead."
  - name: deprecated_note
    description: "[Deprecated, please use commonRepository instead] Settings."
  - name: wrapped_folded
    description: >
      Optional
      label for the resource.
  - name: mid_sentence
    description: "The name of the resource. Output only."
`),
				},
			},
		},
		{
			name: "handles block scalars, leading blank lines, stacked prefixes, and reports exact line",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
properties:
  - name: block_pipe
    description: |
      Optional. Block pipe description.
  - name: block_strip_blank
    description: |-

      Required
      Mount Folder name
  - name: block_folded
    description: >
      [Output only] Folded description.
  - name: stacked_single_line
    description: "Deprecated. Output only. Endpoints clients can connect to."
  - name: stacked_multiline
    description: |
      Immutable.
      Optional. Stacked on second line.
  - name: next_line_plain
    description:
      Required. Next line plain.
  - name: quoted_multiline_stacked
    description: "Deprecated.
      Output only. Quoted multiline."
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 5,
					Line:    "      Optional. Block pipe description.",
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 9,
					Line:    "      Required",
					Message: `strip redundant leading "Required" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 13,
					Line:    "      [Output only] Folded description.",
					Message: `strip redundant leading "[Output only]" prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 15,
					Line:    `    description: "Deprecated. Output only. Endpoints clients can connect to."`,
					Message: `strip redundant leading "Output only." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 19,
					Line:    "      Optional. Stacked on second line.",
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 22,
					Line:    "      Required. Next line plain.",
					Message: `strip redundant leading "Required." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 25,
					Line:    `      Output only. Quoted multiline."`,
					Message: `strip redundant leading "Output only." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
			},
		},
		{
			name: "change-scoped: skips pre-existing descriptions across sibling reorder and reformatting, flags newly added or modified",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: legacy_output
    description: "Output only. Legacy output."
  - name: legacy_optional
    description: "Optional. Legacy optional."
  - name: clean_field
    description: "Clean description."
`),
					After: []byte(`name: Bar
properties:
  - name: added_field
    description: "Required. Newly added field."
  - name: legacy_optional
    description: |-
      Optional. Legacy optional.
  - name: legacy_output
    immutable: true
    description: 'Output only. Legacy output.'
  - name: clean_field
    description: "Optional. Newly prefixed description."
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 4,
					Line:    `    description: "Required. Newly added field."`,
					Message: `strip redundant leading "Required." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 12,
					Line:    `    description: "Optional. Newly prefixed description."`,
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
			},
		},
		{
			name: "checks parameters, virtual_fields, nested properties, item_type, and value_type",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
parameters:
  - name: kept_param
    description: "Required. Kept param."
`),
					After: []byte(`name: Bar
virtual_fields:
  - name: vf
    description: "Optional. Virtual field."
parameters:
  - name: kept_param
    description: "Required. Kept param."
  - name: new_param
    description: "Required. New param."
properties:
  - name: parent
    properties:
      - name: nested
        description: "Optional. Nested field."
  - name: list_field
    item_type:
      description: "Output only. Item description."
  - name: map_field
    value_type:
      description: "Optional. Value description."
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 4,
					Line:    `    description: "Optional. Virtual field."`,
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 9,
					Line:    `    description: "Required. New param."`,
					Message: `strip redundant leading "Required." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 14,
					Line:    `        description: "Optional. Nested field."`,
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 17,
					Line:    `      description: "Output only. Item description."`,
					Message: `strip redundant leading "Output only." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
				{
					Rule:    "redundant-behavior-prefix",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 20,
					Line:    `      description: "Optional. Value description."`,
					Message: `strip redundant leading "Optional." prefix from field ` + "`description`" + ` (MMv1 auto-prepends field behavior in docs)`,
				},
			},
		},
		{
			name: "non-product YAML and .yml files are ignored",
			files: []ChangedFile{
				{
					Path: "docs/example.yaml",
					After: []byte(`properties:
  - name: f
    description: "Optional. Ignored."
`),
				},
				{
					Path: "mmv1/products/foo/Bar.yml",
					After: []byte(`properties:
  - name: f
    description: "Optional. Ignored."
`),
				},
			},
		},
		{
			name: "invalid YAML returns an error",
			files: []ChangedFile{
				{
					Path:  "mmv1/products/foo/Broken.yaml",
					After: []byte("properties:\n  - [unclosed\n"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := redundantBehaviorPrefixRule.Check(tc.files)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (findings: %+v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.wantFindings, got); diff != "" {
				t.Errorf("findings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
