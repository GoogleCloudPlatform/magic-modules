package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestUnjustifiedSkipYAML(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
		wantErr      bool
	}{
		{
			name: "unjustified skip_vcr and exclude_test fail including quoted true",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
samples:
  - name: 'bar_basic'
    skip_vcr: true
  - name: 'bar_doc_only'
    exclude_test: 'true'
  - name: 'bar_quoted_double'
    skip_vcr: "true"
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 4,
					Line:    "    skip_vcr: true",
					Message: "`skip_vcr: true` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 6,
					Line:    "    exclude_test: 'true'",
					Message: "`exclude_test: true` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 8,
					Line:    `    skip_vcr: "true"`,
					Message: "`skip_vcr: true` requires an adjacent `#` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "inline comment, comment above flag, sample header comment, and ignore_read pass",
			files: []ChangedFile{
				{
					Path: "mmv1/products/monitoring/AlertPolicy.yaml",
					After: []byte(`name: AlertPolicy
properties:
  - name: 'tags'
    ignore_read: true
datasource_experimental:
  generate: true
  # Generated data source test hardcodes a region
  exclude_test: true
samples:
  - name: 'bar_inline'
    skip_vcr: true # external provider bypasses VCR transport
  - name: 'bar_above'
    # API is eventually consistent beyond VCR playback
    exclude_test: true
  # skipping tests because the API is full of race conditions
  - name: 'bar_sample_header'
    primary_resource_id: 'alert_policy'
    external_providers: ["random"]
    exclude_test: true
`),
				},
			},
		},
		{
			name: "comment from prior sample, nested field, parent key, or empty hash do not justify skip",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`# general samples section
samples:
  # comment on sample 1
  - name: 'sample_1'
    primary_resource_id: 's1'
  - name: 'sample_2'
    primary_resource_id: 's2'
    exclude_test: true
  - name: 'sample_3'
    vars:
      # comment for vars block
      a: b
    skip_vcr: true
  - name: 'sample_4'
    #
    skip_vcr: true #
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 8,
					Line:    "    exclude_test: true",
					Message: "`exclude_test: true` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 13,
					Line:    "    skip_vcr: true",
					Message: "`skip_vcr: true` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 16,
					Line:    "    skip_vcr: true #",
					Message: "`skip_vcr: true` requires an adjacent `#` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "pre-existing unjustified skip and examples->samples migration do not re-flag",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
examples:
  - name: 'bar_legacy'
    exclude_test: true
`),
					After: []byte(`name: Bar
samples:
  - name: 'bar_new_ok'
    primary_resource_id: 'ok'
  - name: 'bar_legacy'
    exclude_test: true
`),
				},
			},
		},
		{
			name: "invalid YAML returns parse error",
			files: []ChangedFile{
				{
					Path:  "mmv1/products/foo/Broken.yaml",
					After: []byte("samples:\n  - [unclosed\n"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := unjustifiedSkipYAMLRule.Check(tc.files)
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
