package provider

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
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

	fsys := os.DirFS("..")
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
			name:    "valid ga root go.mod with leading comment and quotes",
			target:  "go.mod",
			content: "// header comment\n\nmodule \"github.com/hashicorp/terraform-provider-google\" // inline\n\ngo 1.26.0\n",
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
			name:    "beta scripts go.mod rejected",
			target:  "scripts/go.mod",
			content: "module github.com/hashicorp/terraform-provider-google-beta/scripts\n\ngo 1.26.0\n",
			wantErr: true,
		},
		{
			name:    "missing module directive rejected",
			target:  "go.mod",
			content: "go 1.26.0\n",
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

func TestThirdPartyGoModModulePath(t *testing.T) {
	for _, target := range []string{"go.mod", "scripts/go.mod"} {
		t.Run(target, func(t *testing.T) {
			goModPath := filepath.Join("..", "third_party", "terraform", target)
			raw, err := os.ReadFile(goModPath)
			if errors.Is(err, os.ErrNotExist) {
				t.Skipf("%s not present", goModPath)
			}
			if err != nil {
				t.Fatalf("reading %s: %v", goModPath, err)
			}
			if err := validateImportPathBytes(target, raw); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestReplaceImportPathBytesGoMod(t *testing.T) {
	src := []byte("module github.com/hashicorp/terraform-provider-google\n\ngo 1.26.0\n")

	for _, tc := range []struct {
		version      string
		wantModule   string
		wantReplaced bool
	}{
		{version: "ga", wantModule: TERRAFORM_PROVIDER_GA, wantReplaced: false},
		{version: "beta", wantModule: TERRAFORM_PROVIDER_BETA, wantReplaced: true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			tf := Terraform{TargetVersionName: tc.version}
			gotBytes, replaced := tf.replaceImportPathBytes("go.mod", src)
			if replaced != tc.wantReplaced {
				t.Errorf("replaced = %v, want %v", replaced, tc.wantReplaced)
			}
			if got := goModModulePath(gotBytes); got != tc.wantModule {
				t.Errorf("module = %q, want %q", got, tc.wantModule)
			}
		})
	}
}
