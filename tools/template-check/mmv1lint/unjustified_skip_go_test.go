package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestUnjustifiedSkipGo(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
	}{
		{
			name: "bare skips, whitespace skips, SkipNow, and SkipIfVcr fail",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte("package foo_test\n" +
						"import \"testing\"\n" +
						"func TestAccFoo(t *testing.T) {\n" +
						"\tt.Skip()\n" +
						"\tt.Skip(\"\")\n" +
						"\tt.Skip(\"   \")\n" +
						"\tt.Skip(``)\n" +
						"\tt.Skipf(\"\")\n" +
						"\tt.Skipf(\"  \", env)\n" +
						"\tt.SkipNow()\n" +
						"\tacctest.SkipIfVcr(t)\n" +
						"}\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 4,
					Line:    "\tt.Skip()",
					Message: "`t.Skip` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 5,
					Line:    "\tt.Skip(\"\")",
					Message: "`t.Skip` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 6,
					Line:    "\tt.Skip(\"   \")",
					Message: "`t.Skip` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 7,
					Line:    "\tt.Skip(``)",
					Message: "`t.Skip` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 8,
					Line:    "\tt.Skipf(\"\")",
					Message: "`t.Skipf` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 9,
					Line:    "\tt.Skipf(\"  \", env)",
					Message: "`t.Skipf` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 10,
					Line:    "\tt.SkipNow()",
					Message: "`t.SkipNow` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 11,
					Line:    "\tacctest.SkipIfVcr(t)",
					Message: "`acctest.SkipIfVcr` requires an adjacent `//` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "skips with message, inline comments, preceding comments, and block comments pass",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte(`package foo_test

import "testing"

func TestAccFoo(t *testing.T) {
	t.Skip("Data Catalog has been deprecated and shut down")
	t.Skipf("unsupported in %s", env)
	// Requires real org billing account unavailable in VCR
	acctest.SkipIfVcr(t)
	// Uses real time-sensitive token
	t.Parallel()
	acctest.SkipIfVcr(t)
	acctest.SkipIfVcr(t) // uses random external provider
	acctest.SkipIfVcr(t) /* uses non-deterministic IDs */
	/*
	 * Multi-line justification
	 */
	t.SkipNow()
	/*
		acctest.SkipIfVcr(t)
	*/
	// t.Skip()
}
`),
				},
			},
		},
		{
			name: "empty inline comment and distant comment fail",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte(`package foo_test

import "testing"

func TestAccFoo(t *testing.T) {
	// distant comment
	a := 1
	b := 2
	_ = a + b
	acctest.SkipIfVcr(t) //
	t.SkipNow() /* */
}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 10,
					Line:    "\tacctest.SkipIfVcr(t) //",
					Message: "`acctest.SkipIfVcr` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 11,
					Line:    "\tt.SkipNow() /* */",
					Message: "`t.SkipNow` requires an adjacent `//` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "pre-existing skip on .go.tmpl -> .go GA promotion rename does not false-positive",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/dataflow/job_test.go",
					Before: []byte(`{{- if ne $.TargetVersionName "ga" }}
package dataflow_test

import "testing"

func TestAccDataflow(t *testing.T) {
	acctest.SkipIfVcr(t)
}
{{- end }}
`),
					After: []byte(`package dataflow_test

import "testing"

func TestAccDataflow(t *testing.T) {
	acctest.SkipIfVcr(t)
}
`),
				},
			},
		},
		{
			name: "template test file with new unjustified skip fails once across beta/ga",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_test.go.tmpl",
					After: []byte(`package foo_test

import "testing"

{{- if eq $.TargetVersionName "ga" }}
func TestAccFoo(t *testing.T) {
{{- else }}
func TestAccFoo(t *testing.T) {
{{- end }}
	acctest.SkipIfVcr(t)
}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_test.go.tmpl",
					LineNum: 10,
					Line:    "\tacctest.SkipIfVcr(t)",
					Message: "`acctest.SkipIfVcr` requires an adjacent `//` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "new skip inserted above an existing skip checks the new line only",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_unjustified_above_test.go",
					Before: []byte(`package foo_test

import "testing"

func TestAccFoo(t *testing.T) {
	t.Run("legacy", func(t *testing.T) {
		// Pre-existing justified skip
		acctest.SkipIfVcr(t)
	})
}
`),
					After: []byte(`package foo_test

import "testing"

func TestAccFoo(t *testing.T) {
	t.Run("added", func(t *testing.T) {
		acctest.SkipIfVcr(t)
	})
	t.Run("legacy", func(t *testing.T) {
		// Pre-existing justified skip
		acctest.SkipIfVcr(t)
	})
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_justified_above_test.go",
					Before: []byte(`package foo_test

import "testing"

func TestAccBar(t *testing.T) {
	t.Run("legacy", func(t *testing.T) {
		t.Skip()
	})
}
`),
					After: []byte(`package foo_test

import "testing"

func TestAccBar(t *testing.T) {
	t.Run("added", func(t *testing.T) {
		// Requires external fixture
		t.Skip()
	})
	t.Run("legacy", func(t *testing.T) {
		t.Skip()
	})
}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_unjustified_above_test.go",
					LineNum: 7,
					Line:    "\t\tacctest.SkipIfVcr(t)",
					Message: "`acctest.SkipIfVcr` requires an adjacent `//` comment justifying the API/test constraint",
				},
			},
		},
		{
			name: "SkipTestUntil requires comment and validates YYYY-MM-DD literal",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_until_test.go",
					After: []byte("package foo_test\n" +
						"import \"testing\"\n" +
						"func TestAccFoo(t *testing.T) {\n" +
						"\tacctest.SkipTestUntil(t, \"2027-01-15\")\n" +
						"\t// Waiting for API rollout\n" +
						"\tacctest.SkipTestUntil(t, \"2027-01-15\")\n" +
						"\t// Non-literal date variable\n" +
						"\tacctest.SkipTestUntil(t, enableDate)\n" +
						"\t// Commented invalid date still fails\n" +
						"\tacctest.SkipTestUntil(t, \"2027-13-01\")\n" +
						"\tacctest.SkipTestUntil(t, `not-a-date`)\n" +
						"}\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_until_test.go",
					LineNum: 4,
					Line:    "\tacctest.SkipTestUntil(t, \"2027-01-15\")",
					Message: "`acctest.SkipTestUntil` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_until_test.go",
					LineNum: 10,
					Line:    "\tacctest.SkipTestUntil(t, \"2027-13-01\")",
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_until_test.go",
					LineNum: 11,
					Line:    "\tacctest.SkipTestUntil(t, `not-a-date`)",
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
				},
			},
		},
		{
			name: "uncommented SkipTestUntil with invalid date reports both issues and ignores pre-existing",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_until_diff_test.go",
					Before: []byte(`package foo_test
import "testing"
func TestAccLegacy(t *testing.T) {
	acctest.SkipTestUntil(t, "bad-date")
}
func TestAccEdited(t *testing.T) {
	// Waiting for rollout
	acctest.SkipTestUntil(t, "2027-01-01")
}
`),
					After: []byte(`package foo_test
import "testing"
func TestAccLegacy(t *testing.T) {
	acctest.SkipTestUntil(t, "bad-date")
}
func TestAccEdited(t *testing.T) {
	// Waiting for rollout
	acctest.SkipTestUntil(t, "2027-1-1")
}
func TestAccNew(t *testing.T) {
	acctest.SkipTestUntil(t, "2027-02-30")
}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_until_diff_test.go",
					LineNum: 11,
					Line:    "\tacctest.SkipTestUntil(t, \"2027-02-30\")",
					Message: "`acctest.SkipTestUntil` requires an adjacent `//` comment justifying the API/test constraint",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_until_diff_test.go",
					LineNum: 8,
					Line:    "\tacctest.SkipTestUntil(t, \"2027-1-1\")",
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
				},
				{
					Rule:    "unjustified-skip",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_until_diff_test.go",
					LineNum: 11,
					Line:    "\tacctest.SkipTestUntil(t, \"2027-02-30\")",
					Message: "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal",
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := unjustifiedSkipGoRule.Check(tc.files)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.wantFindings, got); diff != "" {
				t.Errorf("findings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
