package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestTestFuncNaming(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
	}{
		{
			name: "misnamed acceptance and unit tests fail",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte(`package foo_test

import "testing"

func TestFooBar_basic(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}

func TestAccFooBar_diffSuppress(t *testing.T) {
	if got := mySuppress("a", "b"); !got {
		t.Fatal("expected true")
	}
}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "test-func-naming",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 5,
					Line:    "func TestFooBar_basic(t *testing.T) {",
					Message: "handwritten acceptance test \"TestFooBar_basic\" invokes VcrTest/resource.Test and must be named `TestAcc...`",
				},
				{
					Rule:    "test-func-naming",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 9,
					Line:    "func TestAccFooBar_diffSuppress(t *testing.T) {",
					Message: "handwritten unit test \"TestAccFooBar_diffSuppress\" must not use the `TestAcc` prefix (reserved for acceptance tests)",
				},
			},
		},
		{
			name: "properly named tests, comments mentioning VcrTest, TestAccess*, TestMain, and helpers pass",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/bigquery/iam_bigquery_member_dataset_test.go",
					After: []byte(`package bigquery_test

import "testing"

func TestAccFooBar_basic(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}

func TestFooBar_diffSuppress(t *testing.T) {
	// Unlike acctest.VcrTest(t, ...), this is a pure unit test.
	if got := mySuppress("a", "b"); !got {
		t.Fatal("expected true")
	}
}

func TestAccessToPolicyForIamMemberRejectsCondition(t *testing.T) {
	if got := check(); got != nil {
		t.Fatal(got)
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func TestHelper(t *testing.T, extra string) {
	acctest.VcrTest(t, resource.TestCase{})
}
`),
				},
			},
		},
		{
			name: "template if/else func headers sharing one body pass",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/clouddeploy/pipeline_test.go.tmpl",
					After: []byte(`package clouddeploy_test

import "testing"

{{- if eq $.TargetVersionName "ga" }}
func TestAccClouddeploy_ga(t *testing.T) {
{{- else }}
func TestAccClouddeploy_beta(t *testing.T) {
{{- end }}
	t.Parallel()
	acctest.VcrTest(t, resource.TestCase{})
}
`),
				},
			},
		},
		{
			name: "AccTestPreCheck, TestEnvVar, and ExecuteSweepers satisfy TestAcc naming",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/transport/config_test.go",
					After: []byte(`package transport

import "testing"

func TestAccConfigLoad(t *testing.T) {
	envvar.AccTestPreCheck(t)
	_ = envvar.TestEnvVar
}

func TestAccExecuteSweepers(t *testing.T) {
	ExecuteSweepers(t)
}
`),
				},
			},
		},
		{
			name: "pre-existing misnamed test unchanged in Before is not re-flagged while renamed one is flagged",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					Before: []byte(`package foo_test

import "testing"

func TestLegacyBad(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}

func TestOldName(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}
`),
					After: []byte(`package foo_test

import "testing"

func TestLegacyBad(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}

func TestRenamedBad(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}
`),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "test-func-naming",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 9,
					Line:    "func TestRenamedBad(t *testing.T) {",
					Message: "handwritten acceptance test \"TestRenamedBad\" invokes VcrTest/resource.Test and must be named `TestAcc...`",
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := testFuncNamingRule.Check(tc.files)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.wantFindings, got); diff != "" {
				t.Errorf("findings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
