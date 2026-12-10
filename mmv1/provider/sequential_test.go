// Copyright 2026 Google Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"bytes"
	"errors"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/google/go-cmp/cmp"
)

type overlayMapFS struct {
	overlay fstest.MapFS
	base    fs.FS
}

func (o overlayMapFS) Open(name string) (fs.File, error) {
	if f, err := o.overlay.Open(name); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	return o.base.Open(name)
}

func newSeqTestFS(t *testing.T) fs.FS {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return overlayMapFS{
		overlay: fstest.MapFS{
			"templates/terraform/samples/services/seqdemo/s.tf.tmpl": {Data: []byte(`resource "google_seqdemo_item" "{{$.PrimaryResourceId}}" {}`)},
		},
		base: os.DirFS(root),
	}
}

func newSeqResource(name string, samples ...*resource.Sample) *api.Resource {
	lower := strings.ToLower(name)
	return &api.Resource{
		Name:        name,
		BaseUrl:     "projects/{{project}}/locations/{{location}}/" + lower + "s",
		SelfLink:    "projects/{{project}}/locations/{{location}}/" + lower + "s/{{name}}",
		IdFormat:    "projects/{{project}}/locations/{{location}}/" + lower + "s/{{name}}",
		Description: "Synthetic resource",
		Properties: []*api.Type{
			{Name: "name", Type: "String", Required: true, UrlParamOnly: true, Description: "Name"},
			{Name: "location", Type: "String", Required: true, UrlParamOnly: true, Description: "Location"},
		},
		Samples: samples,
	}
}

func buildSeqProduct(fsys fs.FS, versionName string, objects ...*api.Resource) *api.Product {
	p := &api.Product{
		Name: "SeqDemo",
		Versions: []*product.Version{
			{Name: "ga", BaseUrl: "https://seqdemo.googleapis.com/v1/"},
			{Name: "beta", BaseUrl: "https://seqdemo.googleapis.com/v1beta1/"},
		},
		Objects: objects,
	}
	p.SetApiName()
	p.SetDisplayName()
	p.Version = p.VersionObjOrClosest(versionName)
	for _, r := range p.Objects {
		r.TargetVersionName = versionName
		r.SetDefault(p)
		if fsys != nil {
			r.TestSampleSetUp(fsys)
		}
	}
	return p
}

func formatFuncDecl(t *testing.T, src, funcName string) string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "generated_test.go", src, 0)
	if err != nil {
		t.Fatalf("parse failed: %v\n%s", err, src)
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == funcName {
			var buf bytes.Buffer
			if err := format.Node(&buf, fset, fn); err != nil {
				t.Fatalf("format.Node(%s): %v", funcName, err)
			}
			return buf.String()
		}
	}
	return ""
}

func TestCollectSequentialTestGroups(t *testing.T) {
	t.Parallel()
	mkSample := func(name, group, minVer, stepMinVer, targetVer string) *resource.Sample {
		return &resource.Sample{
			Name: name, SequentialTestGroup: group, MinVersion: minVer, TargetVersionName: targetVer,
			Steps: []*resource.Step{{Name: name, MinVersion: stepMinVer}},
		}
	}
	build := func(ver string) (Terraform, *api.Resource) {
		betaRes := newSeqResource("BetaRes", mkSample("basic", "Shared", "", "", ver))
		betaRes.MinVersion = "beta"
		excluded := newSeqResource("Excluded", mkSample("basic", "Shared", "", "", ver))
		excluded.Exclude = true
		iamOnly := newSeqResource("IamOnly", mkSample("basic", "Shared", "", "", ver))
		iamOnly.ExcludeResource = true
		excludedSample := mkSample("excluded_sample", "Shared", "", "", ver)
		excludedSample.ExcludeTest = true
		excludedGroup := mkSample("excluded_only", "ExcludedGroup", "", "", ver)
		excludedGroup.ExcludeTest = true
		alpha := newSeqResource("Alpha",
			mkSample("standalone", "", "", "", ver),
			mkSample("basic", "Shared", "", "", ver),
			excludedSample,
			excludedGroup,
			mkSample("beta_sample", "Shared", "beta", "", ver),
			mkSample("beta_step", "Shared", "", "beta", ver),
		)
		return NewTerraform(buildSeqProduct(nil, ver, betaRes, excluded, iamOnly, alpha), ver, time.Now(), nil), betaRes
	}

	gaTF, betaRes := build("ga")
	wantGA := []SequentialTestGroup{{
		TestFuncName: "TestAccSeqDemoShared",
		Members:      []SequentialTestMember{{SubtestName: "Alpha_basicExample", TestFuncName: "testAccSeqDemoAlpha_basicExampleTest"}},
	}}
	if diff := cmp.Diff(wantGA, gaTF.collectSequentialTestGroups()); diff != "" {
		t.Errorf("GA groups mismatch (-want +got):\n%s", diff)
	}
	if betaRes.Exclude {
		t.Errorf("collectSequentialTestGroups mutated betaRes.Exclude")
	}

	betaTF, _ := build("beta")
	wantBeta := []SequentialTestGroup{{
		TestFuncName: "TestAccSeqDemoShared",
		Members: []SequentialTestMember{
			{SubtestName: "Alpha_basicExample", TestFuncName: "testAccSeqDemoAlpha_basicExampleTest"},
			{SubtestName: "Alpha_betaSampleExample", TestFuncName: "testAccSeqDemoAlpha_betaSampleExampleTest"},
			{SubtestName: "Alpha_betaStepExample", TestFuncName: "testAccSeqDemoAlpha_betaStepExampleTest"},
			{SubtestName: "BetaRes_basicExample", TestFuncName: "testAccSeqDemoBetaRes_basicExampleTest"},
		},
	}}
	if diff := cmp.Diff(wantBeta, betaTF.collectSequentialTestGroups()); diff != "" {
		t.Errorf("Beta groups mismatch (-want +got):\n%s", diff)
	}

	ungroupedTF := NewTerraform(buildSeqProduct(nil, "ga", newSeqResource("Only", mkSample("basic", "", "", "", "ga"))), "ga", time.Now(), nil)
	if got := ungroupedTF.collectSequentialTestGroups(); got != nil {
		t.Errorf("ungrouped product returned %v, want nil", got)
	}
}

func TestSequentialCodegen_GroupsAndAttributes(t *testing.T) {
	t.Parallel()
	fsys := newSeqTestFS(t)
	const cfg = "templates/terraform/samples/services/seqdemo/s.tf.tmpl"
	p := buildSeqProduct(fsys, "ga",
		newSeqResource("Zeta",
			&resource.Sample{Name: "plain", PrimaryResourceId: "z", ConfigPath: cfg, SequentialTestGroup: "GAlpha"},
			&resource.Sample{Name: "excluded", PrimaryResourceId: "z", ConfigPath: cfg, SequentialTestGroup: "GAlpha", ExcludeTest: true},
			&resource.Sample{Name: "solo", PrimaryResourceId: "z", ConfigPath: cfg, SequentialTestGroup: "GZeta"},
			&resource.Sample{Name: "standalone", PrimaryResourceId: "z", ConfigPath: cfg},
		),
		newSeqResource("Alpha",
			&resource.Sample{
				Name: "with_attrs", PrimaryResourceId: "a", ConfigPath: cfg, SequentialTestGroup: "GAlpha",
				SkipTest: "https://example.com/1", SkipFunc: "customSkip(t)", SkipVcr: true,
				BootstrapIam: []resource.IamMember{{Member: "user:a@example.com", Role: "roles/viewer"}},
			},
		),
		newSeqResource("Ungrouped", &resource.Sample{Name: "basic", PrimaryResourceId: "u", ConfigPath: cfg}),
	)

	outDir := filepath.Join(t.TempDir(), "terraform-provider-google")
	NewTerraform(p, "ga", time.Now(), fsys).Generate(outDir, "", true, false)

	svcDir := filepath.Join(outDir, "google", "services", "seqdemo")
	runnerBytes, err := os.ReadFile(filepath.Join(svcDir, "seq_demo_generated_test.go"))
	if err != nil {
		t.Fatalf("missing runner file: %v", err)
	}
	wantAlpha := `func TestAccSeqDemoGAlpha(t *testing.T) {
	t.Parallel()

	testCases := map[string]func(t *testing.T){
		"Alpha_withAttrsExample": testAccSeqDemoAlpha_withAttrsExampleTest,
		"Zeta_plainExample":      testAccSeqDemoZeta_plainExampleTest,
	}

	for name, tc := range testCases {
		acctest.RunVcrSubtest(t, name, tc)
	}
}`
	if diff := cmp.Diff(wantAlpha, formatFuncDecl(t, string(runnerBytes), "TestAccSeqDemoGAlpha")); diff != "" {
		t.Errorf("GAlpha runner mismatch (-want +got):\n%s", diff)
	}
	if got := formatFuncDecl(t, string(runnerBytes), "TestAccSeqDemoGZeta"); !strings.Contains(got, `"Zeta_soloExample": testAccSeqDemoZeta_soloExampleTest`) {
		t.Errorf("GZeta runner missing Zeta_soloExample:\n%s", got)
	}

	zetaBytes, err := os.ReadFile(filepath.Join(svcDir, "resource_seq_demo_zeta_generated_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if fn := formatFuncDecl(t, string(zetaBytes), "testAccSeqDemoZeta_plainExampleTest"); strings.Contains(fn, "t.Parallel()") || !strings.HasPrefix(fn, "func testAccSeqDemoZeta_plainExampleTest(t *testing.T) {\n\trandomSuffix :=") {
		t.Errorf("plain grouped helper should be unexported, non-parallel, with no leading blank line:\n%s", fn)
	}
	if fn := formatFuncDecl(t, string(zetaBytes), "testAccSeqDemoZeta_excludedExampleTest"); fn != "" {
		t.Errorf("exclude_test grouped sample unexpectedly emitted helper:\n%s", fn)
	}
	if fn := formatFuncDecl(t, string(zetaBytes), "TestAccSeqDemoZeta_standaloneExample"); !strings.Contains(fn, "t.Parallel()") {
		t.Errorf("ungrouped sample should stay exported and parallel:\n%s", fn)
	}

	alphaBytes, err := os.ReadFile(filepath.Join(svcDir, "resource_seq_demo_alpha_generated_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	attrFn := formatFuncDecl(t, string(alphaBytes), "testAccSeqDemoAlpha_withAttrsExampleTest")
	for _, want := range []string{`t.Skip("https://example.com/1")`, "customSkip(t)", "acctest.SkipIfVcr(t)", "resourcemanager.BootstrapIamMembers(t,"} {
		if !strings.Contains(attrFn, want) {
			t.Errorf("attributed helper missing %q:\n%s", want, attrFn)
		}
	}
	if strings.Contains(attrFn, "t.Parallel()") {
		t.Errorf("attributed grouped helper must not call t.Parallel():\n%s", attrFn)
	}

	ungroupedOut := filepath.Join(t.TempDir(), "terraform-provider-google")
	NewTerraform(buildSeqProduct(fsys, "ga", newSeqResource("Only",
		&resource.Sample{Name: "basic", PrimaryResourceId: "o", ConfigPath: cfg},
		&resource.Sample{Name: "excluded_grouped", PrimaryResourceId: "o", ConfigPath: cfg, SequentialTestGroup: "Shared", ExcludeTest: true},
	)), "ga", time.Now(), fsys).Generate(ungroupedOut, "", true, false)
	if _, err := os.Stat(filepath.Join(ungroupedOut, "google", "services", "seqdemo", "seq_demo_generated_test.go")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ungrouped/exclude_test-only product unexpectedly emitted runner file (err=%v)", err)
	}
}

func TestSequentialCodegen_VersionsAndRunModes(t *testing.T) {
	t.Parallel()
	fsys := newSeqTestFS(t)
	const cfg = "templates/terraform/samples/services/seqdemo/s.tf.tmpl"

	// GA omits beta-only group; Beta emits google-beta imports and per-sample provider factories.
	gaOut := filepath.Join(t.TempDir(), "terraform-provider-google")
	NewTerraform(buildSeqProduct(fsys, "ga", newSeqResource("Alpha", &resource.Sample{Name: "beta_only", PrimaryResourceId: "a", ConfigPath: cfg, MinVersion: "beta", SequentialTestGroup: "Shared"})), "ga", time.Now(), fsys).Generate(gaOut, "", true, false)
	if _, err := os.Stat(filepath.Join(gaOut, "google", "services", "seqdemo", "seq_demo_generated_test.go")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("GA build emitted runner for beta-only group (err=%v)", err)
	}

	betaOut := filepath.Join(t.TempDir(), "terraform-provider-google-beta")
	betaProd := buildSeqProduct(fsys, "beta", newSeqResource("Alpha",
		&resource.Sample{Name: "ga_sample", PrimaryResourceId: "a", ConfigPath: cfg, SequentialTestGroup: "Shared"},
		&resource.Sample{Name: "beta_only", PrimaryResourceId: "a", ConfigPath: cfg, MinVersion: "beta", SequentialTestGroup: "Shared"},
	))
	NewTerraform(betaProd, "beta", time.Now(), fsys).Generate(betaOut, "", true, false)
	betaSvc := filepath.Join(betaOut, "google-beta", "services", "seqdemo")
	betaRunner, err := os.ReadFile(filepath.Join(betaSvc, "seq_demo_generated_test.go"))
	if err != nil || !strings.Contains(string(betaRunner), `"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"`) {
		t.Fatalf("Beta runner missing or wrong acctest import (err=%v):\n%s", err, betaRunner)
	}
	betaAlpha, err := os.ReadFile(filepath.Join(betaSvc, "resource_seq_demo_alpha_generated_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if fn := formatFuncDecl(t, string(betaAlpha), "testAccSeqDemoAlpha_betaOnlyExampleTest"); !strings.Contains(fn, "ProtoV5ProviderBetaFactories") {
		t.Errorf("beta sample missing ProtoV5ProviderBetaFactories:\n%s", fn)
	}
	if fn := formatFuncDecl(t, string(betaAlpha), "testAccSeqDemoAlpha_gaSampleExampleTest"); !strings.Contains(fn, "ProtoV5ProviderFactories") {
		t.Errorf("GA sample in beta build missing ProtoV5ProviderFactories:\n%s", fn)
	}

	// --no-code docs-only pass must not clobber existing runner.
	const sentinel = "// sentinel\n"
	runnerPath := filepath.Join(betaSvc, "seq_demo_generated_test.go")
	if err := os.WriteFile(runnerPath, []byte(sentinel), 0644); err != nil {
		t.Fatal(err)
	}
	NewTerraform(buildSeqProduct(fsys, "beta", newSeqResource("Alpha", &resource.Sample{Name: "ga_sample", PrimaryResourceId: "a", ConfigPath: cfg, SequentialTestGroup: "Shared"})), "beta", time.Now(), fsys).Generate(betaOut, "", false, true)
	if got, _ := os.ReadFile(runnerPath); string(got) != sentinel {
		t.Errorf("--no-code pass modified runner: got %q, want %q", string(got), sentinel)
	}

	// Single-resource run (RESOURCE=Alpha) must keep all non-excluded product resources in the runner.
	singleOut := filepath.Join(t.TempDir(), "terraform-provider-google")
	singleProd := buildSeqProduct(fsys, "ga",
		newSeqResource("Alpha", &resource.Sample{Name: "basic", PrimaryResourceId: "a", ConfigPath: cfg, SequentialTestGroup: "Shared"}),
		newSeqResource("Beta", &resource.Sample{Name: "basic", PrimaryResourceId: "b", ConfigPath: cfg, SequentialTestGroup: "Shared"}),
	)
	NewTerraform(singleProd, "ga", time.Now(), fsys).Generate(singleOut, "Alpha", true, false)
	singleRunner, err := os.ReadFile(filepath.Join(singleOut, "google", "services", "seqdemo", "seq_demo_generated_test.go"))
	if err != nil {
		t.Fatalf("single-resource run missing runner: %v", err)
	}
	wantSingle := `func TestAccSeqDemoShared(t *testing.T) {
	t.Parallel()

	testCases := map[string]func(t *testing.T){
		"Alpha_basicExample": testAccSeqDemoAlpha_basicExampleTest,
		"Beta_basicExample":  testAccSeqDemoBeta_basicExampleTest,
	}

	for name, tc := range testCases {
		acctest.RunVcrSubtest(t, name, tc)
	}
}`
	if diff := cmp.Diff(wantSingle, formatFuncDecl(t, string(singleRunner), "TestAccSeqDemoShared")); diff != "" {
		t.Errorf("single-resource runner mismatch (-want +got):\n%s", diff)
	}
}
