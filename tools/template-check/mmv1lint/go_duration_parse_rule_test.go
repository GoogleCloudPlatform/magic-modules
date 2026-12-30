package mmv1lint

import (
	"strings"
	"testing"
)

func TestGoDurationParseRule(t *testing.T) {
	t.Parallel()

	type wantRef struct {
		line   int
		symbol string
	}
	cases := []struct {
		name   string
		path   string // defaults to services/foo/resource_foo.go
		before string
		after  string
		want   []wantRef
	}{
		{
			name: "flags all five symbols including import aliases and BoundedGoDuration struct literal",
			after: `package foo

import (
	stdtime "time"
	v "github.com/hashicorp/terraform-provider-google/google/verify"
	"github.com/hashicorp/terraform-provider-google/google/fwvalidators"
)

func build(s string) {
	_, _ = stdtime.ParseDuration(s)
	_ = v.ValidateGoDuration()
	_ = v.ValidateNonNegativeGoDuration()
	_ = fwvalidators.BoundedGoDuration{}
	_ = fwvalidators.NonNegativeGoDurationValidator()
}
`,
			want: []wantRef{
				{10, "time.ParseDuration"},
				{11, "verify.ValidateGoDuration"},
				{12, "verify.ValidateNonNegativeGoDuration"},
				{13, "fwvalidators.BoundedGoDuration"},
				{14, "fwvalidators.NonNegativeGoDurationValidator"},
			},
		},
		{
			name: "flags version-guarded service .go.tmpl and tgc_next imports",
			path: "mmv1/third_party/tgc_next/pkg/services/foo/resource_foo.go.tmpl",
			after: `package foo

import (
	"time"
	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/verify"
)

{{- if ne $.TargetVersionName "ga" }}
func beta(s string) {
	_, _ = time.ParseDuration(s)
	_ = verify.ValidateGoDuration()
}
{{- end }}
`,
			want: []wantRef{
				{10, "time.ParseDuration"},
				{11, "verify.ValidateGoDuration"},
			},
		},
		{
			name: "flags runtime template fragment and ignores comments and strings",
			path: "mmv1/templates/terraform/constants/foo.tmpl",
			after: `{{/* time.ParseDuration(s) */}}
// time.ParseDuration(s)
_ = "verify.ValidateGoDuration()"
d, err := time.ParseDuration(s)
_ = fwvalidators.BoundedGoDuration{}
`,
			want: []wantRef{
				{4, "time.ParseDuration"},
				{5, "fwvalidators.BoundedGoDuration"},
			},
		},
		{
			name: "ignores local helper, unrelated package, and unchanged pre-existing calls",
			before: `package foo

import "time"

func legacy(s string) { _, _ = time.ParseDuration(s) }
`,
			after: `package foo

import (
	stdtime "time"
	"example.com/other/verify"
)

func legacy(s string) {
	_, _ = stdtime.ParseDuration(s)
	_, _ = ParseDuration(s)
	_ = verify.ValidateGoDuration()
}
`,
		},
		{
			name: "flags newly added call alongside pre-existing one",
			before: `package foo

import "time"

func f(s string) {
	_, _ = time.ParseDuration(s)
}
`,
			after: `package foo

import "time"

func f(s string) {
	_, _ = time.ParseDuration(s)
	_, _ = time.ParseDuration("1m")
}
`,
			want: []wantRef{{7, "time.ParseDuration"}},
		},
		{
			name: "allows 1-for-1 pre-rename migration and flags extra call",
			before: `package foo

import (
	"github.com/hashicorp/terraform-provider-google/google/fwvalidators"
	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func f() {
	_ = verify.ValidateDuration()
	_ = fwvalidators.BoundedDuration{}
}
`,
			after: `package foo

import (
	"github.com/hashicorp/terraform-provider-google/google/fwvalidators"
	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func f() {
	_ = verify.ValidateGoDuration()
	_ = verify.ValidateGoDuration()
	_ = fwvalidators.BoundedGoDuration{}
}
`,
			want: []wantRef{{10, "verify.ValidateGoDuration"}},
		},
		{
			name:  "skips service test files",
			path:  "mmv1/third_party/terraform/services/foo/resource_foo_test.go",
			after: "package foo_test\nimport \"time\"\nfunc f() { _, _ = time.ParseDuration(\"1s\") }\n",
		},
		{
			name:  "skips tgc_next test template files",
			path:  "mmv1/third_party/tgc_next/pkg/services/foo/resource_foo_test.go.tmpl",
			after: "package foo_test\nimport \"time\"\nfunc f() { _, _ = time.ParseDuration(\"1s\") }\n",
		},
		{
			name:  "skips infra packages outside services",
			path:  "mmv1/third_party/terraform/transport/config.go.tmpl",
			after: "package transport\nimport \"time\"\nfunc f() { _, _ = time.ParseDuration(\"1s\") }\n",
		},
		{
			name:  "skips test-only template fragments",
			path:  "mmv1/templates/terraform/custom_check_destroy/foo.go.tmpl",
			after: "_, _ = time.ParseDuration(\"1s\")\n",
		},
		{
			name:  "skips samples template",
			path:  "mmv1/templates/terraform/samples/foo/main.go.tmpl",
			after: "_, _ = time.ParseDuration(\"1s\")\n",
		},
		{
			name:  "skips examples template",
			path:  "mmv1/templates/terraform/examples/foo.tmpl",
			after: "time.ParseDuration(\"1s\")\n",
		},
		{
			name:  "skips tf template",
			path:  "mmv1/templates/terraform/iam/foo.tf.tmpl",
			after: "time.ParseDuration(\"1s\")\n",
		},
		{
			name:  "skips markdown template",
			path:  "mmv1/templates/terraform/resource.html.markdown.tmpl",
			after: "time.ParseDuration(\"1s\")\n",
		},
		{
			name:  "skips iam test setup template",
			path:  "mmv1/templates/terraform/iam/iam_test_setup.go.tmpl",
			after: "_, _ = time.ParseDuration(\"1s\")\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			filePath := tc.path
			if filePath == "" {
				filePath = "mmv1/third_party/terraform/services/foo/resource_foo.go"
			}
			got, err := checkGoDurationParse([]ChangedFile{{
				Path:   filePath,
				Before: []byte(tc.before),
				After:  []byte(tc.after),
			}})
			if err != nil {
				t.Fatalf("checkGoDurationParse() unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d findings, want %d: %+v", len(got), len(tc.want), got)
			}
			for i, w := range tc.want {
				f := got[i]
				if f.Rule != goDurationParseRuleName || f.LineNum != w.line || !strings.Contains(f.Message, "`"+w.symbol+"`") {
					t.Errorf("finding[%d] = %+v, want line=%d symbol=%q", i, f, w.line, w.symbol)
				}
			}
		})
	}
}

func TestGoDurationParseRule_Registered(t *testing.T) {
	t.Parallel()
	got, err := CheckFiles([]ChangedFile{{
		Path:  "mmv1/templates/terraform/custom_expand/foo.go.tmpl",
		After: []byte("_, _ = time.ParseDuration(v.(string))\n"),
	}})
	if err != nil {
		t.Fatalf("CheckFiles() unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Rule != goDurationParseRuleName || got[0].LineNum != 1 {
		t.Fatalf("got %+v, want 1 %s finding on line 1", got, goDurationParseRuleName)
	}
}
