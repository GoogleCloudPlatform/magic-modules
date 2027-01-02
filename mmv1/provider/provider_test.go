package provider

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

func TestTerraformVerboseLogging(t *testing.T) {
	res := &api.Resource{Name: "Instance"}
	p := &api.Product{
		Name:        "Compute",
		Versions:    []*product.Version{{Name: "ga"}},
		Objects:     []*api.Resource{res},
		PackagePath: "products/compute",
	}
	p.Version = p.Versions[0]
	res.SetDefault(p)

	testCases := []struct {
		name         string
		verbose      bool
		expectLogged bool
	}{
		{
			name:         "Default non-verbose suppresses Generating resource log",
			verbose:      false,
			expectLogged: false,
		},
		{
			name:         "Verbose flag enables Generating resource log",
			verbose:      true,
			expectLogged: true,
		},
	}

	fsys := fstest.MapFS{}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			google.VerboseLogging = tc.verbose
			t.Cleanup(func() {
				google.VerboseLogging = false
			})

			var buf bytes.Buffer
			origLogOutput := log.Writer()
			log.SetOutput(&buf)
			t.Cleanup(func() {
				log.SetOutput(origLogOutput)
			})

			providerObj := NewTerraform(p, "ga", time.Now(), fsys)
			// GenerateObjects will call GenerateObject which logs "Generating Instance resource" if google.VerboseLogging is true
			providerObj.GenerateObjects(t.TempDir(), "", false, false)

			output := buf.String()
			containsLog := strings.Contains(output, "Generating Instance resource")
			if containsLog != tc.expectLogged {
				t.Errorf("expected logged=%v, got output: %q", tc.expectLogged, output)
			}
		})
	}
}

func TestCopyDir(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create nested source structure with distinct permissions
	if err := os.MkdirAll(filepath.Join(srcDir, "nested", "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcDir, "services", "compute"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "root.txt"), []byte("new-root-content"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "nested", "sub", "script.sh"), []byte("#!/bin/sh\necho hi\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "nested", "skip.txt"), []byte("should-skip"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "services", "compute", "svc.go"), []byte("package compute"), 0644); err != nil {
		t.Fatal(err)
	}

	// Pre-populate destination file to verify overwriting
	if err := os.WriteFile(filepath.Join(dstDir, "root.txt"), []byte("old-content"), 0644); err != nil {
		t.Fatal(err)
	}

	err := copyDir(srcDir, dstDir, func(src string) bool {
		return strings.Contains(src, "/services/") || strings.HasSuffix(src, "skip.txt")
	})
	if err != nil {
		t.Fatalf("copyDir failed: %v", err)
	}

	// Verify overwritten root.txt
	gotRoot, err := os.ReadFile(filepath.Join(dstDir, "root.txt"))
	if err != nil {
		t.Fatalf("reading root.txt: %v", err)
	}
	if string(gotRoot) != "new-root-content" {
		t.Errorf("root.txt = %q, want %q", string(gotRoot), "new-root-content")
	}

	// Verify nested file and permissions
	scriptPath := filepath.Join(dstDir, "nested", "sub", "script.sh")
	gotScript, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatalf("reading script.sh: %v", err)
	}
	if string(gotScript) != "#!/bin/sh\necho hi\n" {
		t.Errorf("script.sh = %q, want %q", string(gotScript), "#!/bin/sh\necho hi\n")
	}
	info, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatalf("stat script.sh: %v", err)
	}
	if info.Mode().Perm() != 0755 {
		t.Errorf("script.sh mode = %o, want 0755", info.Mode().Perm())
	}

	// Verify skipped file and skipped directory
	if _, err := os.Stat(filepath.Join(dstDir, "nested", "skip.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected skip.txt to be skipped, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "services", "compute", "svc.go")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected services/compute/svc.go to be skipped, stat err = %v", err)
	}

	// Verify non-existent source returns os.ErrNotExist
	if err := copyDir(filepath.Join(srcDir, "does-not-exist"), dstDir, nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected os.ErrNotExist for missing srcDir, got %v", err)
	}
}

func TestTerraformOiCS_GatesOnShouldGenerateDoc(t *testing.T) {
	// Use stub templates instead of the real template tree so the test doesn't
	// depend on the directory it runs from.
	const stepConfigPath = "templates/terraform/samples/services/pubsub/oics_step.tf.tmpl"
	fsys := fstest.MapFS{
		stepConfigPath: &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "primary" {}` + "\n"),
		},
		// Like the real template, this renders the step's OiCS HCL. Its output
		// must be non-empty, or main.tf isn't written.
		"templates/terraform/samples/base_configs/oics_example_file.tf.tmpl": &fstest.MapFile{
			Data: []byte("{{ $.OicsHCLText -}}\n"),
		},
		"templates/terraform/samples/base_configs/tutorial.md.tmpl": &fstest.MapFile{
			Data: []byte("tutorial\n"),
		},
		"templates/terraform/samples/base_configs/example_backing_file.tf.tmpl": &fstest.MapFile{
			Data: []byte("# backing file\n"),
		},
		"templates/terraform/samples/static/motd.tmpl": &fstest.MapFile{
			Data: []byte("motd\n"),
		},
	}
	stepBasic := &resource.Step{
		Name:       "oics_basic",
		ConfigPath: stepConfigPath,
	}
	stepUpdateUndocumented := &resource.Step{
		Name:       "oics_update_undoc",
		ConfigPath: stepConfigPath,
	}
	stepUpdateDocumented := &resource.Step{
		Name:           "oics_update_doc",
		ConfigPath:     stepConfigPath,
		IncludeStepDoc: true,
	}
	stepExcludedSample := &resource.Step{
		Name:       "oics_excluded_basic_doc",
		ConfigPath: stepConfigPath,
	}
	stepBetaOnly := &resource.Step{
		Name:           "oics_beta_step",
		ConfigPath:     stepConfigPath,
		MinVersion:     "beta",
		IncludeStepDoc: true,
	}

	res := &api.Resource{
		Name:              "Topic",
		TargetVersionName: "ga",
		Samples: []*resource.Sample{
			{
				Name:              "sample_main",
				PrimaryResourceId: "primary",
				TargetVersionName: "ga",
				Steps:             []*resource.Step{stepBasic, stepUpdateUndocumented, stepUpdateDocumented, stepBetaOnly},
			},
			{
				Name:              "sample_no_doc",
				PrimaryResourceId: "primary",
				ExcludeBasicDoc:   true,
				TargetVersionName: "ga",
				Steps:             []*resource.Step{stepExcludedSample},
			},
		},
	}
	p := &api.Product{
		Name:        "Pubsub",
		Versions:    []*product.Version{{Name: "ga"}, {Name: "beta"}},
		Objects:     []*api.Resource{res},
		PackagePath: "products/pubsub",
	}
	p.Version = p.Versions[0]
	res.SetDefault(p)
	res.TestSampleSetUp(fsys)

	outDir := t.TempDir()
	toics := NewTerraformOiCS(p, "ga", time.Now(), fsys)
	toics.Generate(outDir, "", false, true)

	for _, wantPresent := range []string{"oics_basic", "oics_update_doc"} {
		if _, err := os.Stat(filepath.Join(outDir, wantPresent, "main.tf")); err != nil {
			t.Errorf("expected OiCS dir %q to be generated, stat err: %v", wantPresent, err)
		}
	}
	for _, wantAbsent := range []string{"oics_update_undoc", "oics_excluded_basic_doc", "oics_beta_step"} {
		if _, err := os.Stat(filepath.Join(outDir, wantAbsent)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected OiCS dir %q NOT to be generated, stat err: %v", wantAbsent, err)
		}
	}
}

func TestGenerateDocumentation_SkipsSamplesAboveTargetVersion(t *testing.T) {
	rootFS := templateRootFS(t)
	readTemplate := func(rel string) []byte {
		t.Helper()
		b, err := fs.ReadFile(rootFS, rel)
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		return b
	}

	const (
		nightlyCfg = "templates/terraform/samples/services/pubsub/topic_nightly.tf.tmpl"
		privateCfg = "templates/terraform/samples/services/pubsub/topic_private.tf.tmpl"
	)
	fsys := fstest.MapFS{
		nightlyCfg: &fstest.MapFile{Data: []byte("resource \"google_pubsub_topic\" \"nightly\" {\n  provider = google-nightly\n}\n")},
		privateCfg: &fstest.MapFile{Data: []byte("resource \"google_pubsub_topic\" \"private\" {\n  provider = google-private\n}\n")},
		"templates/terraform/resource.html.markdown.tmpl":                      &fstest.MapFile{Data: readTemplate("templates/terraform/resource.html.markdown.tmpl")},
		"templates/terraform/datasource.html.markdown.tmpl":                    &fstest.MapFile{Data: readTemplate("templates/terraform/datasource.html.markdown.tmpl")},
		"templates/terraform/property_documentation.html.markdown.tmpl":        &fstest.MapFile{Data: []byte("")},
		"templates/terraform/nested_property_documentation.html.markdown.tmpl": &fstest.MapFile{Data: []byte("")},
	}

	res := &api.Resource{
		Name:              "Topic",
		Description:       "A Pub/Sub topic.",
		BaseUrl:           "projects/{{project}}/topics",
		TargetVersionName: "nightly",
		Samples: []*resource.Sample{
			{
				Name:              "topic_private_only",
				PrimaryResourceId: "private",
				MinVersion:        "private",
				Steps:             []*resource.Step{{Name: "topic_private_only", ConfigPath: privateCfg, MinVersion: "private"}},
			},
			{
				Name:              "topic_nightly",
				PrimaryResourceId: "nightly",
				Steps: []*resource.Step{
					{Name: "topic_nightly", ConfigPath: nightlyCfg},
					{Name: "topic_private_step", ConfigPath: privateCfg, MinVersion: "private", IncludeStepDoc: true},
				},
			},
		},
	}
	p := &api.Product{
		Name:        "Pubsub",
		DisplayName: "Cloud Pub/Sub",
		Versions: []*product.Version{
			{Name: "ga", BaseUrl: "https://pubsub.googleapis.com/v1/"},
			{Name: "nightly", BaseUrl: "https://pubsub.googleapis.com/v1/"},
			{Name: "private", BaseUrl: "https://pubsub.googleapis.com/v1/"},
		},
		Objects:     []*api.Resource{res},
		PackagePath: "products/pubsub",
	}
	p.Version = p.Versions[1]
	res.SetDefault(p)
	res.TestSampleSetUp(fsys)

	td := NewTemplateData("", "nightly", fsys)
	outDir := t.TempDir()

	resDocPath := filepath.Join(outDir, "topic.html.markdown")
	td.GenerateDocumentationFile(resDocPath, *res)
	resDocBytes, err := os.ReadFile(resDocPath)
	if err != nil {
		t.Fatalf("reading generated resource doc: %v", err)
	}
	resDoc := string(resDocBytes)
	if !strings.Contains(resDoc, "Topic Nightly") {
		t.Errorf("expected nightly sample heading in doc, got:\n%s", resDoc)
	}
	for _, forbidden := range []string{"Topic Private Only", "Topic Private Step", "```hcl\n```"} {
		if strings.Contains(resDoc, forbidden) {
			t.Errorf("expected doc not to contain %q, got:\n%s", forbidden, resDoc)
		}
	}

	// Verify DocSamples skips the higher-version first sample in datasource docs too.
	if got := res.DocSamples(); len(got) != 1 || got[0].Name != "topic_nightly" {
		t.Fatalf("DocSamples() = %v, want only [topic_nightly]", got)
	}
}

func TestValidateImportPathBytes(t *testing.T) {
	cases := []struct {
		name    string
		target  string
		content string
		wantErr bool
	}{
		{
			name:    "valid ga root go.mod",
			target:  "go.mod",
			content: "module github.com/hashicorp/terraform-provider-google\n\ngo 1.26.0\n",
		},
		{
			name:    "valid scripts go.mod",
			target:  "scripts/go.mod",
			content: "module github.com/hashicorp/terraform-provider-google/scripts\n\ngo 1.26.0\n",
		},
		{
			name:    "beta root go.mod rejected",
			target:  "go.mod",
			content: "module github.com/hashicorp/terraform-provider-google-beta\n\ngo 1.26.0\n",
			wantErr: true,
		},
		{
			name:    "nightly root go.mod rejected",
			target:  "go.mod",
			content: "module github.com/hashicorp/terraform-provider-google-nightly\n\ngo 1.26.0\n",
			wantErr: true,
		},
		{
			name:    "beta scripts go.mod rejected",
			target:  "scripts/go.mod",
			content: "module github.com/hashicorp/terraform-provider-google-beta/scripts\n\ngo 1.26.0\n",
			wantErr: true,
		},
		{
			name:    "beta go import rejected",
			target:  "google/services/compute/resource.go",
			content: "package compute\nimport _ \"github.com/hashicorp/terraform-provider-google-beta/google-beta/tpgresource\"\n",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateImportPathBytes(tc.target, []byte(tc.content))
			if (err != nil) != tc.wantErr {
				t.Errorf("validateImportPathBytes(%q) err = %v, wantErr %v", tc.target, err, tc.wantErr)
			}
		})
	}
}

func TestReplaceImportPathBytesGoMod(t *testing.T) {
	src := []byte("module github.com/hashicorp/terraform-provider-google\n\ngo 1.26.0\n")

	for _, tc := range []struct {
		version      string
		wantFirst    string
		wantReplaced bool
	}{
		{version: "ga", wantFirst: "module " + TERRAFORM_PROVIDER_GA, wantReplaced: false},
		{version: "beta", wantFirst: "module " + TERRAFORM_PROVIDER_BETA, wantReplaced: true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			tf := Terraform{TargetVersionName: tc.version}
			gotBytes, replaced := tf.replaceImportPathBytes("go.mod", src)
			if replaced != tc.wantReplaced {
				t.Errorf("replaced = %v, want %v", replaced, tc.wantReplaced)
			}
			firstLine, _, _ := strings.Cut(string(gotBytes), "\n")
			if firstLine != tc.wantFirst {
				t.Errorf("line 1 = %q, want %q", firstLine, tc.wantFirst)
			}
		})
	}
}

// assertGeneratedPrefixCallsMatchDecls parses a generated Go file and verifies:
//   - every unqualified expand*/flatten* call references a function declared in the same file,
//   - every expected call site inside a specific enclosing function occurs at least minCount times,
//   - none of the unwanted (default-prefixed) symbols are declared or called.
func assertGeneratedPrefixCallsMatchDecls(
	t *testing.T,
	filePath string,
	wantCallsByFunc map[string]map[string]int,
	unwantedSymbols []string,
) {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, nil, 0)
	if err != nil {
		src, _ := os.ReadFile(filePath)
		t.Fatalf("parsing generated Go file %s: %v\n%s", filePath, err, string(src))
	}

	decls := make(map[string]bool)
	callsByFunc := make(map[string]map[string]int)
	allCalls := make(map[string]int)

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fnName := fn.Name.Name
		if strings.HasPrefix(fnName, "expand") || strings.HasPrefix(fnName, "flatten") {
			decls[fnName] = true
		}
		if fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			ident, ok := call.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			callee := ident.Name
			if !strings.HasPrefix(callee, "expand") && !strings.HasPrefix(callee, "flatten") {
				return true
			}
			if callsByFunc[fnName] == nil {
				callsByFunc[fnName] = make(map[string]int)
			}
			callsByFunc[fnName][callee]++
			allCalls[callee]++
			return true
		})
	}

	for fnName, callees := range callsByFunc {
		for callee := range callees {
			if !decls[callee] {
				t.Errorf("function %s calls %s, which is not declared in %s", fnName, callee, filepath.Base(filePath))
			}
		}
	}

	for fnName, wantCallees := range wantCallsByFunc {
		gotCallees := callsByFunc[fnName]
		for callee, minCount := range wantCallees {
			if !decls[callee] {
				t.Errorf("expected helper %s to be declared in %s", callee, filepath.Base(filePath))
			}
			if got := gotCallees[callee]; got < minCount {
				t.Errorf("function %s called %s %d time(s), want at least %d (observed calls in %s: %v)",
					fnName, callee, got, minCount, fnName, gotCallees)
			}
		}
	}

	for _, unwanted := range unwantedSymbols {
		if decls[unwanted] {
			t.Errorf("generated file %s unexpectedly declared %s", filepath.Base(filePath), unwanted)
		}
		if count := allCalls[unwanted]; count > 0 {
			t.Errorf("generated file %s unexpectedly called %s %d time(s)", filepath.Base(filePath), unwanted, count)
		}
	}
}

func makeCustomPrefixTestProperties() []*api.Type {
	return []*api.Type{
		{
			Name:   "templateDisplayName",
			Type:   "String",
			Prefix: "ComputeExperiment_",
		},
		{
			Name:   "outputId",
			Type:   "String",
			Output: true,
			Prefix: "CustomOut_",
		},
		{
			Name:           "defaultId",
			Type:           "String",
			DefaultFromApi: true,
			Prefix:         "CustomDefault_",
		},
		{
			Name:       "customUpdatedField",
			Type:       "String",
			UpdateUrl:  "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}:setCustom",
			UpdateVerb: "POST",
			Prefix:     "CustomUpdate_",
		},
		{
			Name:          "flattened",
			Type:          "NestedObject",
			FlattenObject: true,
			Prefix:        "CustomFlat_",
			Properties: []*api.Type{
				{
					Name: "flatLeaf",
					Type: "String",
				},
				{
					Name:   "flatOverrideLeaf",
					Type:   "String",
					Prefix: "CustomFlatLeaf_",
				},
			},
		},
		{
			Name:   "config",
			Type:   "NestedObject",
			Prefix: "CustomConfig_",
			Properties: []*api.Type{
				{
					Name: "label",
					Type: "String",
				},
				{
					Name:   "overrideField",
					Type:   "String",
					Prefix: "NestedOverride_",
				},
				{
					Name:          "nestedFlat",
					Type:          "NestedObject",
					FlattenObject: true,
					Prefix:        "CustomNestedFlat_",
					Properties: []*api.Type{
						{
							Name: "deepLeaf",
							Type: "String",
						},
					},
				},
			},
		},
		{
			Name:   "items",
			Type:   "Array",
			Prefix: "CustomItems_",
			ItemType: &api.Type{
				Type: "NestedObject",
				Properties: []*api.Type{
					{
						Name: "defaultItemField",
						Type: "String",
					},
					{
						Name:   "customItemField",
						Type:   "String",
						Prefix: "CustomArrayLeaf_",
					},
				},
			},
		},
		{
			Name:    "entries",
			Type:    "Map",
			KeyName: "entry_key",
			Prefix:  "CustomEntries_",
			ValueType: &api.Type{
				Type: "NestedObject",
				Properties: []*api.Type{
					{
						Name: "defaultMapField",
						Type: "String",
					},
					{
						Name:   "customMapField",
						Type:   "String",
						Prefix: "CustomMapLeaf_",
					},
				},
			},
		},
	}
}

func makeCustomPrefixProduct(compiler string, res *api.Resource) *api.Product {
	p := &api.Product{
		Name:        "Compute",
		ApiName:     "compute",
		Compiler:    compiler,
		Versions:    []*product.Version{{Name: "ga", BaseUrl: "https://compute.googleapis.com/compute/v1/"}},
		Objects:     []*api.Resource{res},
		PackagePath: "products/compute",
	}
	p.Version = p.Versions[0]
	res.SetDefault(p)
	return p
}

// templateRootFS locates the mmv1 directory containing templates/ so tests
// work under both `go test` and Bazel runfiles regardless of working directory.
func templateRootFS(t *testing.T) fs.FS {
	t.Helper()
	const probe = "templates/terraform/resource.go.tmpl"
	var candidates []string
	if _, file, _, ok := runtime.Caller(0); ok {
		relRoot := filepath.Dir(filepath.Dir(file))
		candidates = append(candidates, relRoot)
		if !filepath.IsAbs(relRoot) {
			if srcdir, ws := os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"); srcdir != "" && ws != "" {
				candidates = append(candidates, filepath.Join(srcdir, ws, relRoot))
			}
		}
	}
	candidates = append(candidates, "..")
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, probe)); err == nil {
			return os.DirFS(dir)
		}
	}
	t.Fatalf("could not locate %s (tried %v)", probe, candidates)
	return nil
}

func TestGenerateResourceWithCustomPropertyPrefix(t *testing.T) {
	fsys := templateRootFS(t)
	t.Run("terraform_resource_sync_and_nested_types", func(t *testing.T) {
		res := &api.Resource{
			Name:       "Experiment",
			BaseUrl:    "projects/{{project}}/locations/{{location}}/experiments",
			SelfLink:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			IdFormat:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			Properties: makeCustomPrefixTestProperties(),
		}
		p := makeCustomPrefixProduct("terraform-codegen", res)

		outFile := filepath.Join(t.TempDir(), "resource_compute_experiment.go")
		providerObj := NewTerraform(p, "ga", time.Now(), fsys)
		providerObj.GenerateResourceFile(*res, outFile)

		assertGeneratedPrefixCallsMatchDecls(t, outFile,
			map[string]map[string]int{
				"resourceComputeExperimentCreate": {
					"expandComputeExperiment_TemplateDisplayName": 1,
					"expandCustomFlat_Flattened":                  1,
					"expandCustomConfig_Config":                   1,
					"expandCustomItems_Items":                     1,
					"expandCustomEntries_Entries":                 1,
				},
				"resourceComputeExperimentUpdate": {
					"expandComputeExperiment_TemplateDisplayName": 1,
					"expandCustomFlat_Flattened":                  1,
					"expandCustomUpdate_CustomUpdatedField":       1,
				},
				"resourceComputeExperimentPostCreateSetComputedFields": {
					"flattenCustomOut_OutputId":      1,
					"flattenCustomDefault_DefaultId": 1,
				},
				"ResourceComputeExperimentFlatten": {
					"flattenComputeExperiment_TemplateDisplayName": 1,
					"flattenCustomOut_OutputId":                    1,
					"flattenCustomDefault_DefaultId":               1,
					"flattenCustomFlat_Flattened":                  1,
					"flattenCustomConfig_Config":                   1,
					"flattenCustomItems_Items":                     1,
					"flattenCustomEntries_Entries":                 1,
				},
				"expandCustomFlat_Flattened": {
					"expandCustomFlat_FlattenedFlatLeaf":    1,
					"expandCustomFlatLeaf_FlatOverrideLeaf": 1,
				},
				"flattenCustomFlat_Flattened": {
					"flattenCustomFlat_FlattenedFlatLeaf":    1,
					"flattenCustomFlatLeaf_FlatOverrideLeaf": 1,
				},
				"expandCustomConfig_Config": {
					"expandCustomConfig_ConfigLabel":     1,
					"expandNestedOverride_OverrideField": 1,
					"expandCustomNestedFlat_NestedFlat":  1,
				},
				"flattenCustomConfig_Config": {
					"flattenCustomConfig_ConfigLabel":     1,
					"flattenNestedOverride_OverrideField": 1,
					"flattenCustomNestedFlat_NestedFlat":  1,
				},
				"expandCustomNestedFlat_NestedFlat": {
					"expandCustomNestedFlat_NestedFlatDeepLeaf": 1,
				},
				"flattenCustomNestedFlat_NestedFlat": {
					"flattenCustomNestedFlat_NestedFlatDeepLeaf": 1,
				},
				"expandCustomItems_Items": {
					"expandCustomItems_ItemsDefaultItemField": 1,
					"expandCustomArrayLeaf_CustomItemField":   1,
				},
				"flattenCustomItems_Items": {
					"flattenCustomItems_ItemsDefaultItemField": 1,
					"flattenCustomArrayLeaf_CustomItemField":   1,
				},
				"expandCustomEntries_Entries": {
					"expandCustomEntries_EntriesDefaultMapField": 1,
					"expandCustomMapLeaf_CustomMapField":         1,
				},
				"flattenCustomEntries_Entries": {
					"flattenCustomEntries_EntriesDefaultMapField": 1,
					"flattenCustomMapLeaf_CustomMapField":         1,
				},
			},
			[]string{
				"expandComputeExperimentTemplateDisplayName",
				"flattenComputeExperimentTemplateDisplayName",
				"flattenComputeExperimentOutputId",
				"flattenComputeExperimentDefaultId",
				"expandComputeExperimentCustomUpdatedField",
				"expandComputeExperimentFlattened",
				"flattenComputeExperimentFlattened",
				"expandCustomFlat_FlattenedFlatOverrideLeaf",
				"flattenCustomFlat_FlattenedFlatOverrideLeaf",
				"expandCustomConfig_ConfigNestedFlat",
				"flattenCustomConfig_ConfigNestedFlat",
				"expandComputeExperimentConfig",
				"flattenComputeExperimentConfig",
				"expandCustomConfig_ConfigOverrideField",
				"flattenCustomConfig_ConfigOverrideField",
				"expandCustomItems_ItemsCustomItemField",
				"flattenCustomItems_ItemsCustomItemField",
				"expandCustomEntries_EntriesCustomMapField",
				"flattenCustomEntries_EntriesCustomMapField",
			},
		)
	})

	t.Run("terraform_resource_async_post_create_computed", func(t *testing.T) {
		res := &api.Resource{
			Name:     "AsyncExperiment",
			BaseUrl:  "projects/{{project}}/locations/{{location}}/asyncExperiments",
			SelfLink: "projects/{{project}}/locations/{{location}}/asyncExperiments/{{output_id}}/{{default_id}}",
			IdFormat: "projects/{{project}}/locations/{{location}}/asyncExperiments/{{output_id}}/{{default_id}}",
			Async: &api.Async{
				Type:    "OpAsync",
				Actions: []string{"create"},
				Operation: &api.Operation{
					OpAsyncOperation: api.OpAsyncOperation{BaseUrl: "{{op_id}}"},
				},
				OpAsync: api.OpAsync{
					Result: api.OpAsyncResult{ResourceInsideResponse: true},
				},
			},
			Properties: []*api.Type{
				{
					Name:   "outputId",
					Type:   "String",
					Output: true,
					Prefix: "CustomAsyncOut_",
				},
				{
					Name:           "defaultId",
					Type:           "String",
					DefaultFromApi: true,
					Prefix:         "CustomAsyncDefault_",
				},
			},
		}
		p := makeCustomPrefixProduct("terraform-codegen", res)

		outFile := filepath.Join(t.TempDir(), "resource_compute_async_experiment.go")
		providerObj := NewTerraform(p, "ga", time.Now(), fsys)
		providerObj.GenerateResourceFile(*res, outFile)

		assertGeneratedPrefixCallsMatchDecls(t, outFile,
			map[string]map[string]int{
				"resourceComputeAsyncExperimentCreate": {
					"flattenCustomAsyncOut_OutputId":      1,
					"flattenCustomAsyncDefault_DefaultId": 1,
				},
			},
			[]string{
				"flattenComputeAsyncExperimentOutputId",
				"flattenComputeAsyncExperimentDefaultId",
			},
		)
	})

	t.Run("terraform_nested_query", func(t *testing.T) {
		res := &api.Resource{
			Name:     "NestedItem",
			BaseUrl:  "projects/{{project}}/locations/{{location}}/parents/{{parent}}",
			SelfLink: "projects/{{project}}/locations/{{location}}/parents/{{parent}}",
			IdFormat: "projects/{{project}}/locations/{{location}}/parents/{{parent}}/{{item_key}}",
			Identity: []string{"itemKey"},
			NestedQuery: &resource.NestedQuery{
				Keys:          []string{"items"},
				ModifyByPatch: true,
			},
			Properties: []*api.Type{
				{
					Name:   "itemKey",
					Type:   "String",
					Prefix: "CustomNestedId_",
				},
				{
					Name:   "description",
					Type:   "String",
					Prefix: "CustomNestedDesc_",
				},
			},
		}
		p := makeCustomPrefixProduct("terraform-codegen", res)

		outFile := filepath.Join(t.TempDir(), "resource_compute_nested_item.go")
		providerObj := NewTerraform(p, "ga", time.Now(), fsys)
		providerObj.GenerateResourceFile(*res, outFile)

		assertGeneratedPrefixCallsMatchDecls(t, outFile,
			map[string]map[string]int{
				"resourceComputeNestedItemFindNestedObjectInList": {
					"expandCustomNestedId_ItemKey":  1,
					"flattenCustomNestedId_ItemKey": 2,
				},
				"resourceComputeNestedItemPatchUpdateEncoder": {
					"expandCustomNestedId_ItemKey":  1,
					"flattenCustomNestedId_ItemKey": 2,
				},
				"resourceComputeNestedItemCreate": {
					"expandCustomNestedId_ItemKey":       1,
					"expandCustomNestedDesc_Description": 1,
				},
				"ResourceComputeNestedItemFlatten": {
					"flattenCustomNestedId_ItemKey":       1,
					"flattenCustomNestedDesc_Description": 1,
				},
			},
			[]string{
				"expandNestedComputeNestedItemItemKey",
				"flattenNestedComputeNestedItemItemKey",
				"expandNestedComputeNestedItemDescription",
				"flattenNestedComputeNestedItemDescription",
			},
		)
	})

	t.Run("tgc_legacy_resource_converter", func(t *testing.T) {
		res := &api.Resource{
			Name:       "Experiment",
			BaseUrl:    "projects/{{project}}/locations/{{location}}/experiments",
			SelfLink:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			IdFormat:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			Properties: makeCustomPrefixTestProperties(),
		}
		makeCustomPrefixProduct("terraformgoogleconversion-codegen", res)

		outFile := filepath.Join(t.TempDir(), "compute_experiment.go")
		NewTemplateData("", "ga", fsys).GenerateTGCResourceFile(
			"templates/tgc/resource_converter.go.tmpl",
			outFile,
			*res,
		)

		assertGeneratedPrefixCallsMatchDecls(t, outFile,
			map[string]map[string]int{
				"GetComputeExperimentApiObject": {
					"expandComputeExperiment_TemplateDisplayName": 1,
					"expandCustomFlat_Flattened":                  1,
					"expandCustomConfig_Config":                   1,
					"expandCustomItems_Items":                     1,
					"expandCustomEntries_Entries":                 1,
				},
				"expandCustomFlat_Flattened": {
					"expandCustomFlat_FlattenedFlatLeaf":    1,
					"expandCustomFlatLeaf_FlatOverrideLeaf": 1,
				},
				"expandCustomConfig_Config": {
					"expandCustomConfig_ConfigLabel":     1,
					"expandNestedOverride_OverrideField": 1,
					"expandCustomNestedFlat_NestedFlat":  1,
				},
				"expandCustomItems_Items": {
					"expandCustomItems_ItemsDefaultItemField": 1,
					"expandCustomArrayLeaf_CustomItemField":   1,
				},
				"expandCustomEntries_Entries": {
					"expandCustomEntries_EntriesDefaultMapField": 1,
					"expandCustomMapLeaf_CustomMapField":         1,
				},
			},
			[]string{
				"expandComputeExperimentTemplateDisplayName",
				"expandComputeExperimentFlattened",
				"expandComputeExperimentConfig",
				"expandCustomConfig_ConfigOverrideField",
				"expandCustomItems_ItemsCustomItemField",
				"expandCustomEntries_EntriesCustomMapField",
			},
		)
	})

	t.Run("tgc_next_tfplan2cai_resource_converter", func(t *testing.T) {
		res := &api.Resource{
			Name:       "Experiment",
			BaseUrl:    "projects/{{project}}/locations/{{location}}/experiments",
			SelfLink:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			IdFormat:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			Properties: makeCustomPrefixTestProperties(),
		}
		res.IncludeInTGCNext = true
		makeCustomPrefixProduct("terraformgoogleconversionnext-codegen", res)

		outFile := filepath.Join(t.TempDir(), "compute_experiment_tfplan2cai.go")
		NewTemplateData("", "ga", fsys).GenerateTGCResourceFile(
			"templates/tgc_next/tfplan2cai/resource_converter.go.tmpl",
			outFile,
			*res,
		)

		assertGeneratedPrefixCallsMatchDecls(t, outFile,
			map[string]map[string]int{
				"GetComputeExperimentCaiObject": {
					"expandComputeExperiment_TemplateDisplayName": 1,
					"expandCustomFlat_Flattened":                  1,
					"expandCustomConfig_Config":                   1,
					"expandCustomItems_Items":                     1,
					"expandCustomEntries_Entries":                 1,
				},
				"expandCustomFlat_Flattened": {
					"expandCustomFlat_FlattenedFlatLeaf":    1,
					"expandCustomFlatLeaf_FlatOverrideLeaf": 1,
				},
				"expandCustomConfig_Config": {
					"expandCustomConfig_ConfigLabel":     1,
					"expandNestedOverride_OverrideField": 1,
					"expandCustomNestedFlat_NestedFlat":  1,
				},
				"expandCustomItems_Items": {
					"expandCustomItems_ItemsDefaultItemField": 1,
					"expandCustomArrayLeaf_CustomItemField":   1,
				},
				"expandCustomEntries_Entries": {
					"expandCustomEntries_EntriesDefaultMapField": 1,
					"expandCustomMapLeaf_CustomMapField":         1,
				},
			},
			[]string{
				"expandComputeExperimentTemplateDisplayName",
				"expandComputeExperimentFlattened",
				"expandComputeExperimentConfig",
				"expandCustomConfig_ConfigOverrideField",
				"expandCustomItems_ItemsCustomItemField",
				"expandCustomEntries_EntriesCustomMapField",
			},
		)
	})

	t.Run("tgc_next_cai2hcl_resource_converter", func(t *testing.T) {
		res := &api.Resource{
			Name:       "Experiment",
			BaseUrl:    "projects/{{project}}/locations/{{location}}/experiments",
			SelfLink:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			IdFormat:   "projects/{{project}}/locations/{{location}}/experiments/{{output_id}}/{{default_id}}",
			Properties: makeCustomPrefixTestProperties(),
		}
		res.IncludeInTGCNext = true
		makeCustomPrefixProduct("terraformgoogleconversionnext-codegen", res)

		outFile := filepath.Join(t.TempDir(), "compute_experiment_cai2hcl.go")
		NewTemplateData("", "ga", fsys).GenerateTGCResourceFile(
			"templates/tgc_next/cai2hcl/resource_converter.go.tmpl",
			outFile,
			*res,
		)

		assertGeneratedPrefixCallsMatchDecls(t, outFile,
			map[string]map[string]int{
				"convertResourceData": {
					"flattenComputeExperiment_TemplateDisplayName": 1,
					"flattenCustomFlat_Flattened":                  1,
					"flattenCustomConfig_Config":                   1,
					"flattenCustomItems_Items":                     1,
					"flattenCustomEntries_Entries":                 1,
				},
				"flattenCustomFlat_Flattened": {
					"flattenCustomFlat_FlattenedFlatLeaf":    1,
					"flattenCustomFlatLeaf_FlatOverrideLeaf": 1,
				},
				"flattenCustomConfig_Config": {
					"flattenCustomConfig_ConfigLabel":     1,
					"flattenNestedOverride_OverrideField": 1,
					"flattenCustomNestedFlat_NestedFlat":  1,
				},
				"flattenCustomNestedFlat_NestedFlat": {
					"flattenCustomNestedFlat_NestedFlatDeepLeaf": 1,
				},
				"flattenCustomItems_Items": {
					"flattenCustomItems_ItemsDefaultItemField": 1,
					"flattenCustomArrayLeaf_CustomItemField":   1,
				},
				"flattenCustomEntries_Entries": {
					"flattenCustomEntries_EntriesDefaultMapField": 1,
					"flattenCustomMapLeaf_CustomMapField":         1,
				},
			},
			[]string{
				"flattenComputeExperimentTemplateDisplayName",
				"flattenComputeExperimentFlattened",
				"flattenCustomFlat_FlattenedFlatOverrideLeaf",
				"flattenCustomConfig_ConfigNestedFlat",
				"flattenComputeExperimentConfig",
				"flattenCustomConfig_ConfigOverrideField",
				"flattenCustomItems_ItemsCustomItemField",
				"flattenCustomEntries_EntriesCustomMapField",
			},
		)
	})
}

func TestSequentialTestGroupsIam(t *testing.T) {
	fsys := templateRootFS(t)

	mkSample := func(name, group string) *resource.Sample {
		st := &resource.Step{
			Name:              name,
			StepSlug:          name,
			PrimaryResourceId: "primary",
			TestHCLText:       `resource "google_example_widget" "primary" { name = "test" }`,
		}
		return &resource.Sample{
			Name:                name,
			PrimaryResourceId:   "primary",
			SequentialTestGroup: group,
			Steps:               []*resource.Step{st},
			NewConfigFuncs:      []*resource.Step{st},
		}
	}
	mkProduct := func(version string, objs ...*api.Resource) *api.Product {
		p := &api.Product{
			Name:        "Example",
			ApiName:     "example",
			PackagePath: "products/example",
			Versions:    []*product.Version{{Name: "ga", BaseUrl: "https://example.googleapis.com/v1/"}, {Name: "beta", BaseUrl: "https://example.googleapis.com/v1beta1/"}},
			Objects:     objs,
		}
		p.Version = p.VersionObjOrClosest(version)
		for _, r := range objs {
			r.TargetVersionName = version
			for _, s := range r.Samples {
				s.TargetVersionName = version
			}
			r.SetDefault(p)
		}
		return p
	}
	parseFuncDecls := func(t *testing.T, paths ...string) map[string]*ast.FuncDecl {
		t.Helper()
		fset := token.NewFileSet()
		decls := make(map[string]*ast.FuncDecl)
		for _, p := range paths {
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				t.Fatalf("failed to parse %s: %v", p, err)
			}
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok {
					decls[fn.Name.Name] = fn
				}
			}
		}
		return decls
	}
	hasParallelCall := func(fn *ast.FuncDecl) bool {
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "Parallel" {
				found = true
				return false
			}
			return true
		})
		return found
	}

	t.Run("grouped_iam_conditions_iam_list_and_iam_only", func(t *testing.T) {
		widget := &api.Resource{
			Name:     "Widget",
			BaseUrl:  "projects/{{project}}/locations/{{location}}/widgets",
			SelfLink: "projects/{{project}}/locations/{{location}}/widgets/{{name}}",
			IdFormat: "projects/{{project}}/locations/{{location}}/widgets/{{name}}",
			IamPolicy: &resource.IamPolicy{
				AllowedIamRole:           "roles/viewer",
				ParentResourceAttribute:  "name",
				IamConditionsRequestType: "REQUEST_BODY",
				SampleConfigBody:         "templates/terraform/iam/iam_attributes.go.tmpl",
				ListResource: &resource.IamListResources{
					MemberIamResource: &resource.IamListResourceOptions{Generate: true},
				},
			},
			Properties: []*api.Type{{Name: "name", Type: "String", Required: true}},
			Samples:    []*resource.Sample{mkSample("widget_basic", "Shared")},
		}
		iamOnly := &api.Resource{
			Name:            "SingletonIam",
			ExcludeResource: true,
			BaseUrl:         "projects/{{project}}/singleton",
			SelfLink:        "projects/{{project}}/singleton",
			IdFormat:        "projects/{{project}}/singleton",
			IamPolicy: &resource.IamPolicy{
				AllowedIamRole:          "roles/viewer",
				ParentResourceAttribute: "project",
				SampleConfigBody:        "templates/terraform/iam/iam_attributes.go.tmpl",
			},
			Properties: []*api.Type{{Name: "name", Type: "String"}},
			Samples:    []*resource.Sample{mkSample("singleton_iam", "Shared")},
		}

		tf := NewTerraform(mkProduct("ga", widget, iamOnly), "ga", time.Now(), fsys)
		outDir := t.TempDir()
		td := NewTemplateData(outDir, "ga", fsys)
		svcDir := filepath.Join(outDir, "google", "services", "example")
		if err := os.MkdirAll(svcDir, os.ModePerm); err != nil {
			t.Fatal(err)
		}

		tf.GenerateResourceTests(*widget, *td, outDir)
		tf.GenerateIamPolicy(*widget, *td, outDir, true, false)
		tf.GenerateIamPolicy(*iamOnly, *td, outDir, true, false)
		tf.GenerateSequentialTests(outDir)

		groups := tf.collectSequentialTestGroups()
		// 1 sample + 8 widget IAM + 1 widget IAM list + 3 iamOnly IAM = 13
		if len(groups) != 1 || groups[0].TestFuncName != "TestAccExampleShared" || len(groups[0].Members) != 13 {
			t.Fatalf("unexpected groups: %+v", groups)
		}

		decls := parseFuncDecls(t,
			filepath.Join(svcDir, "resource_example_widget_generated_test.go"),
			filepath.Join(svcDir, "iam_example_widget_generated_test.go"),
			filepath.Join(svcDir, "list_iam_example_widget_generated_test.go"),
			filepath.Join(svcDir, "iam_example_singleton_iam_generated_test.go"),
		)
		for name := range decls {
			if strings.HasPrefix(name, "TestAcc") {
				t.Errorf("unexpected exported test %s in grouped test files", name)
			}
		}
		for _, m := range groups[0].Members {
			fn, ok := decls[m.TestFuncName]
			if !ok {
				t.Errorf("runner references missing helper %s (subtest %s)", m.TestFuncName, m.SubtestName)
				continue
			}
			if hasParallelCall(fn) {
				t.Errorf("grouped helper %s must not call t.Parallel()", m.TestFuncName)
			}
		}
	})

	t.Run("iam_min_version_filtering", func(t *testing.T) {
		mkRes := func() *api.Resource {
			return &api.Resource{
				Name:      "Widget",
				IamPolicy: &resource.IamPolicy{MinVersion: "beta"},
				Samples:   []*resource.Sample{mkSample("widget_basic", "Shared")},
			}
		}

		gaTF := NewTerraform(mkProduct("ga", mkRes()), "ga", time.Now(), fsys)
		gaGroups := gaTF.collectSequentialTestGroups()
		if len(gaGroups) != 1 || len(gaGroups[0].Members) != 1 {
			t.Errorf("GA: got %+v, want 1 sample member only", gaGroups)
		}

		betaTF := NewTerraform(mkProduct("beta", mkRes()), "beta", time.Now(), fsys)
		betaGroups := betaTF.collectSequentialTestGroups()
		if len(betaGroups) != 1 || len(betaGroups[0].Members) != 4 {
			t.Errorf("Beta: got %+v, want 4 members (1 sample + 3 IAM)", betaGroups)
		}
	})

	t.Run("ungrouped_iam_remains_exported_parallel", func(t *testing.T) {
		widget := &api.Resource{
			Name:     "Widget",
			BaseUrl:  "projects/{{project}}/locations/{{location}}/widgets",
			SelfLink: "projects/{{project}}/locations/{{location}}/widgets/{{name}}",
			IdFormat: "projects/{{project}}/locations/{{location}}/widgets/{{name}}",
			IamPolicy: &resource.IamPolicy{
				AllowedIamRole:          "roles/viewer",
				ParentResourceAttribute: "name",
				SampleConfigBody:        "templates/terraform/iam/iam_attributes.go.tmpl",
				ListResource: &resource.IamListResources{
					MemberIamResource: &resource.IamListResourceOptions{Generate: true},
				},
			},
			Properties: []*api.Type{{Name: "name", Type: "String", Required: true}},
			Samples:    []*resource.Sample{mkSample("widget_basic", "")},
		}

		tf := NewTerraform(mkProduct("ga", widget), "ga", time.Now(), fsys)
		outDir := t.TempDir()
		td := NewTemplateData(outDir, "ga", fsys)
		svcDir := filepath.Join(outDir, "google", "services", "example")
		if err := os.MkdirAll(svcDir, os.ModePerm); err != nil {
			t.Fatal(err)
		}

		tf.GenerateIamPolicy(*widget, *td, outDir, true, false)
		tf.GenerateSequentialTests(outDir)

		if _, err := os.Stat(filepath.Join(svcDir, "example_generated_test.go")); !os.IsNotExist(err) {
			t.Fatalf("expected no runner file for ungrouped resource")
		}
		decls := parseFuncDecls(t,
			filepath.Join(svcDir, "iam_example_widget_generated_test.go"),
			filepath.Join(svcDir, "list_iam_example_widget_generated_test.go"),
		)
		for _, want := range []string{
			"TestAccExampleWidgetIamBindingGenerated",
			"TestAccExampleWidgetIamMemberGenerated",
			"TestAccExampleWidgetIamPolicyGenerated",
			"TestAccExampleWidgetIamMemberListQuery_generated",
		} {
			fn, ok := decls[want]
			if !ok {
				t.Errorf("missing expected exported test %s", want)
				continue
			}
			if !hasParallelCall(fn) {
				t.Errorf("ungrouped test %s must call t.Parallel()", want)
			}
		}
	})
}
