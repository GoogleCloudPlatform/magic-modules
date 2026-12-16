package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestYAMLAnchor(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
		wantErr      bool
	}{
		{
			name: "newly added block anchor and alias fail",
			files: []ChangedFile{
				{
					Path: "mmv1/products/translate/Glossary.yaml",
					After: []byte(`name: Glossary
properties:
  - name: languagePair
    exactly_one_of: &languages
      - language_pair
      - language_codes_set
  - name: languageCodesSet
    exactly_one_of: *languages
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/translate/Glossary.yaml",
					LineNum: 4,
					Line:    "    exactly_one_of: &languages",
					Message: "YAML anchor `&languages` is not allowed in MMv1 product YAML; inline the value instead",
				},
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/translate/Glossary.yaml",
					LineNum: 8,
					Line:    "    exactly_one_of: *languages",
					Message: "YAML alias `*languages` is not allowed in MMv1 product YAML; inline the value instead",
				},
			},
		},
		{
			name: "scalar, mapping, flow, and merge-key anchors and aliases fail",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yml",
					After: []byte(`name: &res Bar
defaults: &defs
  type: String
properties:
  - name: a
    <<: *defs
    enum_values: &vals [A, B]
  - name: b
    description: *res
    enum_values: *vals
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yml",
					LineNum: 1,
					Line:    "name: &res Bar",
					Message: "YAML anchor `&res` is not allowed in MMv1 product YAML; inline the value instead",
				},
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yml",
					LineNum: 2,
					Line:    "defaults: &defs",
					Message: "YAML anchor `&defs` is not allowed in MMv1 product YAML; inline the value instead",
				},
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yml",
					LineNum: 6,
					Line:    "    <<: *defs",
					Message: "YAML alias `*defs` is not allowed in MMv1 product YAML; inline the value instead",
				},
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yml",
					LineNum: 7,
					Line:    "    enum_values: &vals [A, B]",
					Message: "YAML anchor `&vals` is not allowed in MMv1 product YAML; inline the value instead",
				},
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yml",
					LineNum: 9,
					Line:    "    description: *res",
					Message: "YAML alias `*res` is not allowed in MMv1 product YAML; inline the value instead",
				},
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yml",
					LineNum: 10,
					Line:    "    enum_values: *vals",
					Message: "YAML alias `*vals` is not allowed in MMv1 product YAML; inline the value instead",
				},
			},
		},
		{
			name: "ampersands and asterisks in strings and comments pass",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
# &not_an_anchor *not_an_alias
description: |
  Supports &foo and *bar syntax in descriptions.
properties:
  - name: query
    description: "a &b *c"
`),
				},
			},
		},
		{
			name: "pre-existing anchors and aliases are ignored while newly added alias is flagged",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: a
    exactly_one_of: &group
      - a
      - b
  - name: b
    exactly_one_of: *group
`),
					After: []byte(`name: Bar
properties:
  - name: a
    exactly_one_of: &group
      - a
      - b
      - c
  - name: b
    exactly_one_of: *group
  - name: c
    exactly_one_of: *group
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "yaml-anchor",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 11,
					Line:    "    exactly_one_of: *group",
					Message: "YAML alias `*group` is not allowed in MMv1 product YAML; inline the value instead",
				},
			},
		},
		{
			name: "removing anchors and aliases passes",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
properties:
  - name: a
    exactly_one_of: &group
      - a
      - b
  - name: b
    exactly_one_of: *group
`),
					After: []byte(`name: Bar
properties:
  - name: a
    exactly_one_of:
      - a
      - b
  - name: b
    exactly_one_of:
      - a
      - b
`),
				},
			},
		},
		{
			name: "excluded chronicle/Feed.yaml is allowed to use anchors and aliases",
			files: []ChangedFile{
				{
					Path: "mmv1/products/chronicle/Feed.yaml",
					After: []byte(`name: Feed
properties:
  - name: a
    exactly_one_of: &all_feed_settings
      - a
      - b
  - name: b
    exactly_one_of: *all_feed_settings
`),
				},
			},
		},
		{
			name: "non-product YAML files are ignored",
			files: []ChangedFile{
				{
					Path:  "docs/example.yaml",
					After: []byte("a: &x 1\nb: *x\n"),
				},
				{
					Path:  ".github/workflows/test.yml",
					After: []byte("a: &x 1\nb: *x\n"),
				},
			},
		},
		{
			name: "invalid YAML returns an error",
			files: []ChangedFile{
				{
					Path:  "mmv1/products/foo/Broken.yaml",
					After: []byte("name: [unterminated\n"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkYAMLAnchor(tc.files)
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
