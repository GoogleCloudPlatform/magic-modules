package mmv1lint

import (
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func wantPrefixMsg(prefix string) string {
	return fmt.Sprintf("strip redundant leading %q prefix from field `description` (see docs/content/reference/field.md)", prefix)
}

func TestRedundantBehaviorPrefix(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
		wantErr      bool
	}{
		{
			name: "catches AIP-203 (except Identifier), Deprecated, Response only, and bracket/colon/paren variants",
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
  - name: f13
    description: "Input only. The client secret."
  - name: f14
    description: "Immutable. The resource name."
  - name: f15
    description: "Non-empty default. Configures sampling rate."
  - name: f16
    description: "Unordered list. Items in arbitrary order."
  - name: f17
    description: "Deprecated. Use new_field instead."
  - name: f18
    description: "Response only. Creation timestamp."
  - name: f19
    description: "[Immutable] Bracketed immutable field."
  - name: f20
    description: "Input-only: Colon hyphenated variant."
`),
				},
			},
			wantFindings: []Finding{
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 4, Line: `    description: "Optional. A field."`, Message: wantPrefixMsg("Optional.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 6, Line: `    description: "Required. A required field."`, Message: wantPrefixMsg("Required.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 8, Line: `    description: "Output only. A computed field."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 10, Line: `    description: "Output-only. Hyphenated output field."`, Message: wantPrefixMsg("Output-only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 12, Line: `    description: "[Output only] Bracketed output field."`, Message: wantPrefixMsg("[Output only]")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 14, Line: `    description: "[Output Only] Titlecase bracketed output field."`, Message: wantPrefixMsg("[Output Only]")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 16, Line: `    description: "[Optional] Bracketed optional field."`, Message: wantPrefixMsg("[Optional]")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 18, Line: `    description: "[Required] Bracketed required field."`, Message: wantPrefixMsg("[Required]")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 20, Line: `    description: "Output only: Colon variant."`, Message: wantPrefixMsg("Output only:")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 22, Line: `    description: "Optional: Colon variant."`, Message: wantPrefixMsg("Optional:")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 24, Line: `    description: "(Output-only) Paren variant."`, Message: wantPrefixMsg("(Output-only)")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 26, Line: `    description: "Optional.Missing space after dot."`, Message: wantPrefixMsg("Optional.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 28, Line: `    description: "Input only. The client secret."`, Message: wantPrefixMsg("Input only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 30, Line: `    description: "Immutable. The resource name."`, Message: wantPrefixMsg("Immutable.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 32, Line: `    description: "Non-empty default. Configures sampling rate."`, Message: wantPrefixMsg("Non-empty default.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 34, Line: `    description: "Unordered list. Items in arbitrary order."`, Message: wantPrefixMsg("Unordered list.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 36, Line: `    description: "Deprecated. Use new_field instead."`, Message: wantPrefixMsg("Deprecated.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 38, Line: `    description: "Response only. Creation timestamp."`, Message: wantPrefixMsg("Response only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 40, Line: `    description: "[Immutable] Bracketed immutable field."`, Message: wantPrefixMsg("[Immutable]")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 42, Line: `    description: "Input-only: Colon hyphenated variant."`, Message: wantPrefixMsg("Input-only:")},
			},
		},
		{
			name: "allows normal prose, Identifier, conditional notes, and non-field descriptions",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
description: "Optional. Resource-level descriptions are not field descriptions."
samples:
  - name: basic
    description: "Output only. Sample descriptions are not field descriptions."
properties:
  - name: identifier_ok
    description: "Identifier. The resource name of the resource."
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
  - name: immutable_prose
    description: "Immutable ranges cannot have their fields modified."
  - name: conditional_bracket
    description: "[Output only for type PARTNER. Not present for DEDICATED]. The opaque ID."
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
    description: "Identifier. Output only. The resource name."
  - name: stacked_multiline
    description: |
      Identifier.
      Immutable. Stacked on second line.
  - name: stacked_two_banned
    description: "Deprecated. Output only. Endpoints clients can connect to."
  - name: next_line_plain
    description:
      Required. Next line plain.
  - name: quoted_multiline_stacked
    description: "Identifier.
      Output only. Quoted multiline."
`),
				},
			},
			wantFindings: []Finding{
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 5, Line: "      Optional. Block pipe description.", Message: wantPrefixMsg("Optional.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 9, Line: "      Required", Message: wantPrefixMsg("Required")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 13, Line: "      [Output only] Folded description.", Message: wantPrefixMsg("[Output only]")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 15, Line: `    description: "Identifier. Output only. The resource name."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 19, Line: "      Immutable. Stacked on second line.", Message: wantPrefixMsg("Immutable.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 21, Line: `    description: "Deprecated. Output only. Endpoints clients can connect to."`, Message: wantPrefixMsg("Deprecated.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 24, Line: "      Required. Next line plain.", Message: wantPrefixMsg("Required.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 27, Line: `      Output only. Quoted multiline."`, Message: wantPrefixMsg("Output only.")},
			},
		},
		{
			name: "bounds line scanning for quotes, sibling keys, and next-line colons",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
properties:
  - name: double_space_quoted
    description: "Output  only. Foo."
  - name: trailing_output_only
    description: "Output only. Bar."
  - name: opening_quote_wrapped
    description: "
      Output
      only. Wrapped after quote."
  - name: after_opening_quote
    description: "Output only. Baz."
  - name: opening_single_quote
    description: '
      Output only. Single quoted.'
  - name: next_line_opening_quote
    description:
      "
      Output only. Next line quote."
  - description: >
      Output
      only. First-key folded.
    other: "Output only."
  - name: next_line_ident_colon
    description:
      "Identifier:
      Output only. Stacked colon."
  - name: next_line_quoted_colon
    description:
      "Output  only: Identifier. Foo."
  - name: next_line_plain_colon
    description:
      Output  only:Identifier. Foo.
  - name: trailing_output_colon
    description: "Output only: Qux."
  - name: stacked_double_space_multi
    description: "Identifier. Output  only.
      More text."
`),
				},
			},
			wantFindings: []Finding{
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 4, Line: `    description: "Output  only. Foo."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 6, Line: `    description: "Output only. Bar."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 9, Line: `      Output`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 12, Line: `    description: "Output only. Baz."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 15, Line: `      Output only. Single quoted.'`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 19, Line: `      Output only. Next line quote."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 21, Line: `      Output`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 27, Line: `      Output only. Stacked colon."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 30, Line: `      "Output  only: Identifier. Foo."`, Message: wantPrefixMsg("Output only:")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 33, Line: `      Output  only:Identifier. Foo.`, Message: wantPrefixMsg("Output only:")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 35, Line: `    description: "Output only: Qux."`, Message: wantPrefixMsg("Output only:")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 37, Line: `    description: "Identifier. Output  only.`, Message: wantPrefixMsg("Output only.")},
			},
		},
		{
			name: "change-scoped: skips pre-existing prefixed fields across reorder, reformat, body edits, and partial stacked removal",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: legacy_output
    description: "Output only. Legacy output."
  - name: legacy_optional
    description: "Optional. Legacy optional."
  - name: legacy_body_edit
    description: "Optional. Old body. Possible values: A, B."
  - name: legacy_stacked
    description: "Required. Immutable. Principal set."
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
  - name: legacy_body_edit
    description: "Optional. Old body."
  - name: legacy_stacked
    description: "Immutable. Principal set."
  - name: clean_field
    description: "Optional. Newly prefixed description."
`),
				},
			},
			wantFindings: []Finding{
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 4, Line: `    description: "Required. Newly added field."`, Message: wantPrefixMsg("Required.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 16, Line: `    description: "Optional. Newly prefixed description."`, Message: wantPrefixMsg("Optional.")},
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
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 4, Line: `    description: "Optional. Virtual field."`, Message: wantPrefixMsg("Optional.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 9, Line: `    description: "Required. New param."`, Message: wantPrefixMsg("Required.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 14, Line: `        description: "Optional. Nested field."`, Message: wantPrefixMsg("Optional.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 17, Line: `      description: "Output only. Item description."`, Message: wantPrefixMsg("Output only.")},
				{Rule: "redundant-behavior-prefix", File: "mmv1/products/foo/Bar.yaml", LineNum: 20, Line: `      description: "Optional. Value description."`, Message: wantPrefixMsg("Optional.")},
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
