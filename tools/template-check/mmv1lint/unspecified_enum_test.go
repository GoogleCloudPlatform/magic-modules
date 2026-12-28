package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestUnspecifiedEnum(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
		wantErr      bool
	}{
		{
			name: "newly added block and flow *_UNSPECIFIED values fail",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: mode
    enum_values:
      - 'ACTIVE'
`),
					After: []byte(`name: Bar
properties:
  - name: mode
    enum_values:
      - 'MODE_UNSPECIFIED'
      - 'ACTIVE'
  - name: state
    enum_values: ['STATE_UNSPECIFIED', 'READY']
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unspecified-enum",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 5,
					Line:    "      - 'MODE_UNSPECIFIED'",
					Message: "omit `MODE_UNSPECIFIED` from `enum_values`",
				},
				{
					Rule:    "unspecified-enum",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 8,
					Line:    "    enum_values: ['STATE_UNSPECIFIED', 'READY']",
					Message: "omit `STATE_UNSPECIFIED` from `enum_values`",
				},
			},
		},
		{
			name: "bare UNSPECIFIED, comments, and description bullets pass",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
properties:
  - name: mode
    description: |
      Supported values:
      - MODE_UNSPECIFIED
      - ACTIVE
    # omits MODE_UNSPECIFIED
    enum_values:
      - 'UNSPECIFIED'
      - 'ACTIVE' # omits STATE_UNSPECIFIED
`),
				},
			},
		},
		{
			name: "pre-existing *_UNSPECIFIED unchanged across sibling reorder, re-indent, re-quoting, and flow/block conversion",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: alpha
    enum_values:
      - 'ALPHA_UNSPECIFIED'
      - 'A'
  - name: beta
    enum_values: ['BETA_UNSPECIFIED', 'B']
`),
					After: []byte(`name: Bar
properties:
  - name: inserted
    type: String
  - name: beta
    enum_values:
      - "BETA_UNSPECIFIED"
      - "B"
  - name: alpha
    enum_values: [ALPHA_UNSPECIFIED, A]
`),
				},
			},
		},
		{
			name: "nested properties, item_type, and value_type enum_values are checked",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: nested
    properties:
      - name: kept
        enum_values:
          - 'KEPT_UNSPECIFIED'
`),
					After: []byte(`name: Bar
properties:
  - name: nested
    properties:
      - name: kept
        enum_values:
          - 'KEPT_UNSPECIFIED'
      - name: added
        enum_values:
          - 'ADDED_UNSPECIFIED'
  - name: listField
    item_type:
      enum_values:
        - 'ITEM_UNSPECIFIED'
  - name: mapField
    value_type:
      enum_values:
        - 'VAL_UNSPECIFIED'
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unspecified-enum",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 10,
					Line:    "          - 'ADDED_UNSPECIFIED'",
					Message: "omit `ADDED_UNSPECIFIED` from `enum_values`",
				},
				{
					Rule:    "unspecified-enum",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 14,
					Line:    "        - 'ITEM_UNSPECIFIED'",
					Message: "omit `ITEM_UNSPECIFIED` from `enum_values`",
				},
				{
					Rule:    "unspecified-enum",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 18,
					Line:    "        - 'VAL_UNSPECIFIED'",
					Message: "omit `VAL_UNSPECIFIED` from `enum_values`",
				},
			},
		},
		{
			name: "new or untracked file with Before == nil catches *_UNSPECIFIED",
			files: []ChangedFile{
				{
					Path:   "mmv1/products/foo/New.yaml",
					Before: nil,
					After: []byte(`name: New
parameters:
  - name: kind
    enum_values:
      - KIND_UNSPECIFIED
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unspecified-enum",
					File:    "mmv1/products/foo/New.yaml",
					LineNum: 5,
					Line:    "      - KIND_UNSPECIFIED",
					Message: "omit `KIND_UNSPECIFIED` from `enum_values`",
				},
			},
		},
		{
			name: "non-product YAML and .yml files are ignored",
			files: []ChangedFile{
				{
					Path:  "docs/example.yaml",
					After: []byte("enum_values:\n  - FOO_UNSPECIFIED\n"),
				},
				{
					Path:  "mmv1/products/foo/Bar.yml",
					After: []byte("enum_values:\n  - FOO_UNSPECIFIED\n"),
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
			got, err := unspecifiedEnumRule.Check(tc.files)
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
