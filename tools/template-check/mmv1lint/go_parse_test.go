package mmv1lint

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestMaskGoTemplate(t *testing.T) {
	src := []byte(`{{- if eq $.TargetVersionName "ga" }}
func TestAccClouddeploy_ga(t *testing.T) {
{{- else }}
func TestAccClouddeploy_beta(t *testing.T) {
{{- end }}
	{{/* package ignored */}}
	t.Parallel()
{{- if ne $.TargetVersionName ` + "`ga`" + ` }}
	_ = acctest.ProtoV5ProviderBetaFactories(t)
{{- end }}
}
`)

	ga, err := maskGoTemplate(src, "ga")
	if err != nil {
		t.Fatalf("maskGoTemplate(ga) error: %v", err)
	}
	if got, want := len(ga), len(src); got != want {
		t.Fatalf("ga masked len = %d, want %d", got, want)
	}
	if got := lineAt(ga, 2); got != "func TestAccClouddeploy_ga(t *testing.T) {" {
		t.Errorf("ga line 2 = %q", got)
	}
	if got := strings.TrimSpace(lineAt(ga, 4)); got != "" {
		t.Errorf("ga line 4 should be masked, got %q", got)
	}
	if got := strings.TrimSpace(lineAt(ga, 6)); got != "" {
		t.Errorf("ga line 6 template comment should be masked, got %q", got)
	}
	if got := strings.TrimSpace(lineAt(ga, 9)); got != "" {
		t.Errorf("ga line 9 beta-only code should be masked, got %q", got)
	}

	beta, err := maskGoTemplate(src, "beta")
	if err != nil {
		t.Fatalf("maskGoTemplate(beta) error: %v", err)
	}
	if got := strings.TrimSpace(lineAt(beta, 2)); got != "" {
		t.Errorf("beta line 2 ga-only header should be masked, got %q", got)
	}
	if got := lineAt(beta, 4); got != "func TestAccClouddeploy_beta(t *testing.T) {" {
		t.Errorf("beta line 4 = %q", got)
	}
	if got := lineAt(beta, 9); got != "\t_ = acctest.ProtoV5ProviderBetaFactories(t)" {
		t.Errorf("beta line 9 = %q", got)
	}
}

func TestParseGoFiles_TemplateBranchesAndLineNumbers(t *testing.T) {
	src := []byte(`package clouddeploy_test

import "testing"

{{- if eq $.TargetVersionName "ga" }}
func TestAccPipeline_ga(t *testing.T) {
{{- else }}
func TestAccPipeline_beta(t *testing.T) {
{{- end }}
	t.Parallel()
}
`)

	parsed, err := parseGoFiles("mmv1/third_party/terraform/services/clouddeploy/p_test.go.tmpl", src, 0)
	if err != nil {
		t.Fatalf("parseGoFiles error: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("got %d parsed versions, want 2 (beta + ga)", len(parsed))
	}

	type funcPos struct {
		name string
		line int
	}
	var got []funcPos
	for _, p := range parsed {
		for _, decl := range p.file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				got = append(got, funcPos{name: fn.Name.Name, line: p.fset.Position(fn.Pos()).Line})
			}
		}
	}
	want := []funcPos{
		{name: "TestAccPipeline_beta", line: 8},
		{name: "TestAccPipeline_ga", line: 6},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(funcPos{})); diff != "" {
		t.Errorf("parsed func positions mismatch (-want +got):\n%s", diff)
	}
}

func TestParseGoFiles_BetaOnlyFileSkipsEmptyGA(t *testing.T) {
	src := []byte(`{{- if ne $.TargetVersionName "ga" }}
package foo_test

func TestAccFooBeta(t *testing.T) {}
{{- end }}
`)
	parsed, err := parseGoFiles("mmv1/third_party/terraform/services/foo/foo_test.go.tmpl", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parseGoFiles error: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("got %d parsed versions, want 1 (empty GA skipped)", len(parsed))
	}
}

func TestParseGoFiles_PlainGoRenameFromTemplateFallback(t *testing.T) {
	// Simulates f.Before when a .go.tmpl file is renamed to .go on GA promotion.
	beforeTmpl := []byte(`{{- if ne $.TargetVersionName "ga" }}
package dataflow_test

func TestAccDataflow(t *testing.T) {}
{{- end }}
`)
	parsed, err := parseGoFiles("mmv1/third_party/terraform/services/dataflow/job_test.go", beforeTmpl, 0)
	if err != nil {
		t.Fatalf("parseGoFiles rename fallback error: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("got %d parsed versions, want 1", len(parsed))
	}
}

func TestParseGoFiles_EscapedBraceLiterals(t *testing.T) {
	src := []byte(`package container

func flatten() any {
	return []map[string]any{{"{{"}}
		"enabled": true,
	{{"}}"}}
}
`)
	parsed, err := parseGoFiles("mmv1/third_party/terraform/services/container/c.go.tmpl", src, 0)
	if err != nil {
		t.Fatalf("parseGoFiles error: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("got %d parsed versions, want 1", len(parsed))
	}
}

func TestMaskGoTemplate_PreservesDefineBlocks(t *testing.T) {
	src := []byte("{{- define \"helper\" }}\n_, _ = time.ParseDuration(s)\n{{- end }}\n")
	masked, err := maskGoTemplate(src, "beta")
	if err != nil {
		t.Fatalf("maskGoTemplate error: %v", err)
	}
	if got := lineAt(masked, 2); got != "_, _ = time.ParseDuration(s)" {
		t.Errorf("line 2 = %q, want define body preserved", got)
	}
}
