package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestTimeSleepInTest(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
	}{
		{
			name: "time.Sleep and aliased time import in service Go tests and templates fail",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte(`package foo_test

import stdtime "time"

func TestAccFoo(t *testing.T) {
	stdtime.Sleep(10 * stdtime.Second)
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_beta_test.go.tmpl",
					After: []byte(`{{- if ne $.TargetVersionName "ga" }}
package foo_test

import "time"

func TestAccFooBeta(t *testing.T) {
	time.Sleep(5 * time.Second)
}
{{- end }}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 6,
					Line:    "\tstdtime.Sleep(10 * stdtime.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_beta_test.go.tmpl",
					LineNum: 7,
					Line:    "\ttime.Sleep(5 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
			},
		},
		{
			name: "time.Sleep in test fragment template dirs fails",
			files: []ChangedFile{
				{
					Path:  "mmv1/templates/terraform/custom_check_destroy/foo.go.tmpl",
					After: []byte("time.Sleep(5 * time.Second)\n"),
				},
				{
					Path:  "mmv1/templates/terraform/test_check_destroy/bar.go.tmpl",
					After: []byte("time.Sleep(5 * time.Second)\n"),
				},
				{
					Path:  "mmv1/templates/terraform/test_constants/baz.go.tmpl",
					After: []byte("func wait() {\n\ttime.Sleep(5 * time.Second)\n}\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/templates/terraform/custom_check_destroy/foo.go.tmpl",
					LineNum: 1,
					Line:    "time.Sleep(5 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/templates/terraform/test_check_destroy/bar.go.tmpl",
					LineNum: 1,
					Line:    "time.Sleep(5 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/templates/terraform/test_constants/baz.go.tmpl",
					LineNum: 2,
					Line:    "\ttime.Sleep(5 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
			},
		},
		{
			name: "acctest.Sleep, comments, strings, pre-existing sleeps, and non-service/runtime files pass",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					Before: []byte(`package foo_test

import "time"

func TestAccLegacy(t *testing.T) {
	time.Sleep(1 * time.Second)
}
`),
					After: []byte(`package foo_test

import "time"

func TestAccLegacy(t *testing.T) {
	time.Sleep(1 * time.Second)
}

func TestAccClean(t *testing.T) {
	// Prefer acctest.Sleep over time.Sleep(10 * time.Second)
	/* time.Sleep(1 * time.Second) */
	_ = "avoid time.Sleep(1)"
	acctest.Sleep(10 * time.Second)
}
`),
				},
				{
					Path: "mmv1/templates/terraform/custom_check_destroy/commented.go.tmpl",
					After: []byte(`{{/* time.Sleep(5 * time.Second) */}}
// time.Sleep(5 * time.Second)
_ = "time.Sleep(5 * time.Second)"
`),
				},
				{
					Path:  "mmv1/third_party/terraform/transport/batcher_test.go",
					After: []byte("package transport\nimport \"time\"\nfunc TestBatcher(t *testing.T) { time.Sleep(time.Millisecond) }\n"),
				},
				{
					Path:  "mmv1/templates/terraform/post_create/foo.go.tmpl",
					After: []byte("time.Sleep(5 * config.SleepUnit)\n"),
				},
			},
		},
		{
			name: "new time.Sleep inserted above an existing one flags the new line",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					Before: []byte(`package foo_test

import "time"

func TestAccFoo(t *testing.T) {
	setup()
	time.Sleep(5 * time.Second)
	verify()
}
`),
					After: []byte(`package foo_test

import "time"

func TestAccFoo(t *testing.T) {
	time.Sleep(10 * time.Second)
	setup()
	time.Sleep(5 * time.Second)
	verify()
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_same_test.go",
					Before: []byte(`package foo_test

import "time"

func TestAccFooSame(t *testing.T) {
	setup()
	time.Sleep(5 * time.Second)
	verify()
}
`),
					After: []byte(`package foo_test

import "time"

func TestAccFooSame(t *testing.T) {
	time.Sleep(5 * time.Second)
	setup()
	time.Sleep(5 * time.Second)
	verify()
}
`),
				},
				{
					Path:   "mmv1/templates/terraform/custom_check_destroy/foo.go.tmpl",
					Before: []byte("setup()\ntime.Sleep(5 * time.Second)\n"),
					After:  []byte("time.Sleep(10 * time.Second)\nsetup()\ntime.Sleep(5 * time.Second)\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 6,
					Line:    "\ttime.Sleep(10 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_same_test.go",
					LineNum: 6,
					Line:    "\ttime.Sleep(5 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
				{
					Rule:    "time-sleep-in-test",
					File:    "mmv1/templates/terraform/custom_check_destroy/foo.go.tmpl",
					LineNum: 1,
					Line:    "time.Sleep(10 * time.Second)",
					Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := timeSleepInTestRule.Check(tc.files)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.wantFindings, got); diff != "" {
				t.Errorf("findings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
