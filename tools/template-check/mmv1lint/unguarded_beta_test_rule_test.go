package mmv1lint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestUnguardedBetaTest(t *testing.T) {
	tests := []struct {
		name         string
		files        []ChangedFile
		wantFindings []Finding
		wantErr      bool
	}{
		{
			name: "ProtoV5ProviderBetaFactories, provider = google-beta, quoted provider, and provider block fail",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte("package foo_test\n" +
						"func TestAccFooBar_beta(t *testing.T) {\n" +
						"\tacctest.VcrTest(t, resource.TestCase{\n" +
						"\t\tProtoV5ProviderBetaFactories: acctest.ProtoV5ProviderBetaFactories(t),\n" +
						"\t})\n" +
						"}\n" +
						"const cfg = `\n" +
						"provider \"google-beta\" {}\n" +
						"resource \"google_foo\" \"bar\" {\n" +
						"  provider = google-beta\n" +
						"  provider = \"google-beta\"\n" +
						"}\n" +
						"`\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unguarded-beta-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 4,
					Line:    "\t\tProtoV5ProviderBetaFactories: acctest.ProtoV5ProviderBetaFactories(t),",
					Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
				},
				{
					Rule:    "unguarded-beta-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 8,
					Line:    "provider \"google-beta\" {}",
					Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
				},
				{
					Rule:    "unguarded-beta-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 10,
					Line:    "  provider = google-beta",
					Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
				},
				{
					Rule:    "unguarded-beta-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 11,
					Line:    "  provider = \"google-beta\"",
					Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
				},
			},
		},
		{
			name: "template test file and non-services test file are ignored",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go.tmpl",
					After: []byte("package foo_test\n" +
						"func TestAccFooBar_beta(t *testing.T) {\n" +
						"\t_ = acctest.ProtoV5ProviderBetaFactories(t)\n" +
						"}\n"),
				},
				{
					Path:  "mmv1/third_party/terraform/acctest/diff_utils_test.go",
					After: []byte("package acctest\nconst hcl = `\n  provider = google-beta\n`\n"),
				},
			},
		},
		{
			name: "Go comments and HCL hash/slash comments do not false-positive",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					After: []byte("package foo_test\n" +
						"func TestAccFooBar_ga(t *testing.T) {\n" +
						"\t// ProtoV5ProviderBetaFactories is only for beta tests\n" +
						"\t/* ProtoV5ProviderBetaFactories */\n" +
						"\tconst cfg = `\n" +
						"\t# provider = google-beta\n" +
						"\t# provider \"google-beta\" {}\n" +
						"\t// provider = google-beta\n" +
						"\tname = \"https://example.com\" // provider = google-beta\n" +
						"\tname = \"foo\" # provider = google-beta\n" +
						"\t`\n" +
						"\t_ = cfg\n" +
						"}\n"),
				},
			},
		},
		{
			name: "pre-existing beta reference unchanged while another func is added does not re-flag",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					Before: []byte("package foo_test\n" +
						"func TestAccExisting(t *testing.T) {\n" +
						"\t_ = acctest.ProtoV5ProviderBetaFactories(t)\n" +
						"}\n"),
					After: []byte("package foo_test\n" +
						"func TestAccExisting(t *testing.T) {\n" +
						"\t_ = acctest.ProtoV5ProviderBetaFactories(t)\n" +
						"}\n" +
						"func TestAccNewGA(t *testing.T) {}\n"),
				},
			},
		},
		{
			name: "GA promotion rename from .go.tmpl to .go flags leftover beta reference",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					Before: []byte("{{- if ne $.TargetVersionName \"ga\" }}\n" +
						"package foo_test\n" +
						"func TestAccFoo(t *testing.T) {\n" +
						"\t_ = acctest.ProtoV5ProviderBetaFactories(t)\n" +
						"}\n" +
						"{{- end }}\n"),
					After: []byte("package foo_test\n" +
						"func TestAccFoo(t *testing.T) {\n" +
						"\t_ = acctest.ProtoV5ProviderBetaFactories(t)\n" +
						"}\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unguarded-beta-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 3,
					Line:    "\t_ = acctest.ProtoV5ProviderBetaFactories(t)",
					Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
				},
			},
		},
		{
			name: "new beta reference inserted above an existing one flags the new line",
			files: []ChangedFile{
				{
					Path: "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					Before: []byte("package foo_test\n" +
						"func testConfig() string {\n" +
						"\treturn `\n" +
						"resource \"google_foo\" \"existing\" {\n" +
						"  provider = google-beta\n" +
						"}\n" +
						"`\n" +
						"}\n"),
					After: []byte("package foo_test\n" +
						"func testConfig() string {\n" +
						"\treturn `\n" +
						"resource \"google_foo\" \"added\" {\n" +
						"  provider = google-beta\n" +
						"}\n" +
						"resource \"google_foo\" \"existing\" {\n" +
						"  provider = google-beta\n" +
						"}\n" +
						"`\n" +
						"}\n"),
				},
			},
			wantFindings: []Finding{
				{
					Rule:    "unguarded-beta-test",
					File:    "mmv1/third_party/terraform/services/foo/resource_foo_bar_test.go",
					LineNum: 5,
					Line:    "  provider = google-beta",
					Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
				},
			},
		},
		{
			name: "invalid Go returns parse error",
			files: []ChangedFile{
				{
					Path:  "mmv1/third_party/terraform/services/foo/broken_test.go",
					After: []byte("package foo_test\nfunc (\n"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := unguardedBetaTestRule.Check(tc.files)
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
