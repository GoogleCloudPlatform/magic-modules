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
			name: "unjustified skip_func fails for scalar forms and empty hash comments",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					After: []byte(`name: Bar
samples:
  - name: 'bar_plain'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
  - name: 'bar_quoted'
    skip_func: 't.Skip("broken")'
  - name: 'bar_block'
    skip_func: |
      t.Skip("broken")
  - name: 'bar_empty_comment'
    #
    skip_func: acctest.SkipTestUntil(t, "2026-03-05") #
  - name: 'bar_quoted_null'
    skip_func: "null"
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 4,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "2026-03-05")`,
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 6,
					Line:    `    skip_func: 't.Skip("broken")'`,
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 8,
					Line:    "    skip_func: |",
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 12,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "2026-03-05") #`,
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 14,
					Line:    `    skip_func: "null"`,
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "commented skip_func passes with inline, above, next-line, block, and sample header comments",
			files: []ChangedFile{
				{
					Path: "mmv1/products/iamworkforcepool/WorkforcePoolProvider.yaml",
					After: []byte(`name: WorkforcePoolProvider
samples:
  - name: 'bar_inline'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05") # waiting for rollout
  - name: 'bar_above'
    # Feature rolls out in March
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
  # Waiting for upstream feature launch
  - name: 'bar_sample_header'
    primary_resource_id: 'example'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
  - name: 'bar_block_inline'
    skip_func: | # waiting for rollout
      acctest.SkipTestUntil(t, "2026-03-05")
  - name: 'bar_nextline_comment'
    skip_func:
      # waiting for rollout
      acctest.SkipTestUntil(t, "2026-03-05")
`),
				},
			},
		},
		{
			name: "unchanged pre-existing skip_func and examples->samples migration pass",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
examples:
  - name: 'bar_legacy_example'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
samples:
  - name: 'bar_legacy_sample'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
`),
					After: []byte(`name: Bar
samples:
  - name: 'bar_legacy_example'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
  - name: 'bar_legacy_sample'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
  - name: 'bar_new_ok'
    primary_resource_id: 'ok'
`),
				},
			},
		},
		{
			name: "empty and null skip_func pass while transitioning from empty to non-empty fails",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
samples:
  - name: 'bar_filled'
    skip_func: ""
`),
					After: []byte(`name: Bar
samples:
  - name: 'bar_empty_double'
    skip_func: ""
  - name: 'bar_empty_single'
    skip_func: ''
  - name: 'bar_whitespace'
    skip_func: "   "
  - name: 'bar_bare'
    skip_func:
  - name: 'bar_null'
    skip_func: null
  - name: 'bar_tilde'
    skip_func: ~
  - name: 'bar_filled'
    skip_func: acctest.SkipTestUntil(t, "2026-03-05")
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 16,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "2026-03-05")`,
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "skip_func SkipTestUntil validates YYYY-MM-DD date even when commented",
			files: []ChangedFile{
				{
					Path: "mmv1/products/foo/Bar.yaml",
					Before: []byte(`name: Bar
samples:
  - name: 'legacy_invalid'
    # pre-existing invalid date
    skip_func: acctest.SkipTestUntil(t, "bad-date")
  - name: 'edited_to_invalid'
    # waiting for rollout
    skip_func: acctest.SkipTestUntil(t, "2027-01-15")
`),
					After: []byte(`name: Bar
samples:
  - name: 'legacy_invalid'
    # pre-existing invalid date
    skip_func: acctest.SkipTestUntil(t, "bad-date")
  - name: 'edited_to_invalid'
    # waiting for rollout
    skip_func: acctest.SkipTestUntil(t, "2027-13-01")
  - name: 'commented_invalid'
    skip_func: acctest.SkipTestUntil(t, "2027-02-30") # waiting for rollout
  - name: 'uncommented_invalid'
    skip_func: acctest.SkipTestUntil(t, "not-a-date")
  - name: 'commented_valid'
    skip_func: acctest.SkipTestUntil(t, "2027-06-30") # waiting for rollout
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 8,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "2027-13-01")`,
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 10,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "2027-02-30") # waiting for rollout`,
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 12,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "not-a-date")`,
					Message: "`skip_func` requires an adjacent `#` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/products/foo/Bar.yaml",
					LineNum: 12,
					Line:    `    skip_func: acctest.SkipTestUntil(t, "not-a-date")`,
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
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
