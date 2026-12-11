package mmv1lint

import (
	"strings"
	"testing"
)

func TestDuplicateConstantFunc(t *testing.T) {
	tests := []struct {
		name            string
		files           []ChangedFile
		wantCount       int
		wantLine        int
		wantMsgContains string
	}{
		{
			name: "duplicate constants func in internal test package reports redeclaration compile error",
			files: []ChangedFile{
				{
					Path: "mmv1/templates/terraform/constants/network_services_mesh.go.tmpl",
					After: []byte(`func myDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	return old == new
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/networkservices/mesh_test.go",
					After: []byte(`package networkservices

import "testing"

func myDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	return old == new
}

func TestMyDiffSuppress(t *testing.T) {
	_ = myDiffSuppress("k", "a", "a", nil)
}
`),
				},
			},
			wantCount:       1,
			wantLine:        5,
			wantMsgContains: "redeclaration error",
		},
		{
			name: "duplicate custom_code func in external _test package reports duplicate helper copy",
			files: []ChangedFile{
				{
					Path: "mmv1/templates/terraform/custom_code/foo_hash.go.tmpl",
					After: []byte(`func hashResources(v interface{}) int {
	return 42
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/foo/foo_test.go",
					After: []byte(`package foo_test

func hashResources(v interface{}) int {
	return 42
}
`),
				},
			},
			wantCount:       1,
			wantLine:        3,
			wantMsgContains: "external test package",
		},
		{
			name: "pre-existing constant func not newly added in diff does not fire",
			files: []ChangedFile{
				{
					Path: "mmv1/templates/terraform/constants/foo.go.tmpl",
					Before: []byte(`func existingHelper() int {
	return 1
}
`),
					After: []byte(`func existingHelper() int {
	return 2
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/foo/foo_test.go",
					After: []byte(`package foo

func existingHelper() int {
	return 1
}
`),
				},
			},
			wantCount: 0,
		},
		{
			name: "distinct helper names, testAcc helpers, and commented funcs pass",
			files: []ChangedFile{
				{
					Path: "mmv1/templates/terraform/constants/foo.go.tmpl",
					After: []byte(`// func commentedHelper() int { return 0 }
func myDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	return old == new
}
`),
				},
				{
					Path: "mmv1/third_party/terraform/services/foo/foo_test.go",
					After: []byte(`package foo_test

import "testing"

func commentedHelper() int {
	return 0
}

func testAccFooConfig() string {
	return ""
}

func TestMyDiffSuppress(t *testing.T) {
	_ = myDiffSuppress("k", "a", "a", nil)
}
`),
				},
			},
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := duplicateConstantFuncRule.Check(tc.files)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tc.wantCount {
				t.Fatalf("got %d findings (%+v), want %d", len(got), got, tc.wantCount)
			}
			if tc.wantCount > 0 {
				if got[0].Rule != duplicateConstantFuncRuleName {
					t.Errorf("Rule = %q, want %q", got[0].Rule, duplicateConstantFuncRuleName)
				}
				if got[0].LineNum != tc.wantLine {
					t.Errorf("LineNum = %d, want %d", got[0].LineNum, tc.wantLine)
				}
				if tc.wantMsgContains != "" && !strings.Contains(got[0].Message, tc.wantMsgContains) {
					t.Errorf("Message %q does not contain %q", got[0].Message, tc.wantMsgContains)
				}
			}
		})
	}
}
