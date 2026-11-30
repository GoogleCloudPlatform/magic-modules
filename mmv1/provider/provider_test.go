package provider

import (
	"bytes"
	"errors"
	"go/format"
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

func newTestApiVersionResource(t *testing.T, fsys google.ReadDirReadFileFS, apiVersions map[string]string, iamBaseUrl string, exclude bool) *api.Resource {
	t.Helper()
	step := &resource.Step{
		Name:       "widget_basic",
		ConfigPath: "templates/terraform/samples/services/example/widget_basic.tf.tmpl",
	}
	res := &api.Resource{
		Name:              "Widget",
		BaseUrl:           "projects/{{project}}/locations/{{location}}/widgets",
		SelfLink:          "projects/{{project}}/locations/{{location}}/widgets/{{name}}",
		TargetVersionName: "ga",
		Exclude:           exclude,
		ApiVersions:       apiVersions,
		CollectionUrlKey:  "items",
		Properties: []*api.Type{
			{Name: "name", Type: "String", Required: true},
		},
		Parameters: []*api.Type{
			{Name: "location", Type: "String", Required: true, UrlParamOnly: true},
		},
		Samples: []*resource.Sample{
			{
				Name:              "widget_basic",
				PrimaryResourceId: "default",
				TargetVersionName: "ga",
				Steps:             []*resource.Step{step},
			},
		},
		IamPolicy: &resource.IamPolicy{
			BaseUrl:              iamBaseUrl,
			MethodNameSeparator:  ":",
			FetchIamPolicyVerb:   "GET",
			FetchIamPolicyMethod: "getIamPolicy",
			SetIamPolicyVerb:     "POST",
			SetIamPolicyMethod:   "setIamPolicy",
			AllowedIamRole:       "roles/viewer",
			SampleConfigBody:     "templates/terraform/iam/iam_attributes.go.tmpl",
			ListResource: &resource.IamListResources{
				MemberIamResource: &resource.IamListResourceOptions{
					Generate: true,
				},
			},
		},
	}
	p := &api.Product{
		Name:        "Example",
		Versions:    []*product.Version{{Name: "ga", BaseUrl: "https://example.googleapis.com/v1/"}},
		Objects:     []*api.Resource{res},
		PackagePath: "products/example",
	}
	p.Version = p.Versions[0]
	res.SetDefault(p)
	res.ImportPath = ImportPathFromVersion("ga")
	res.Runtime.ResourcePrefixPkgMap = map[string]string{
		"google_example_": "services/example",
	}
	res.TestSampleSetUp(fsys)
	return res
}

func TestGeneratedTemplatesApiVersion(t *testing.T) {
	overlayDir := t.TempDir()
	samplePath := filepath.Join(overlayDir, "templates", "terraform", "samples", "services", "example", "widget_basic.tf.tmpl")
	if err := os.MkdirAll(filepath.Dir(samplePath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(samplePath, []byte(`resource "google_example_widget" "default" {
  name     = "tf-test-widget"
  location = "us-central1"
}
`), 0644); err != nil {
		t.Fatal(err)
	}

	fsys, err := google.NewOverlayFS(overlayDir, "..")
	if err != nil {
		t.Fatalf("NewOverlayFS: %v", err)
	}

	const (
		baseUrl         = "projects/{{project}}/locations/{{location}}/widgets"
		suffixIamUrl    = "projects/{{project}}/locations/{{location}}/widgets/{{name}}"
		distinctIamUrl  = "v1/projects/{{project}}/locations/{{location}}/widgets/{{name}}"
		apiVer          = "2026-11-01"
		wantConstDecl   = `const ExampleWidgetApiVersion = "2026-11-01"`
		wantBaseAssert  = `acctest.AssertRequestApiVersion(t, "projects/{{project}}/locations/{{location}}/widgets", example.ExampleWidgetApiVersion)`
		wantIamAssert   = `acctest.AssertRequestApiVersion(t, "v1/projects/{{project}}/locations/{{location}}/widgets/{{name}}", example.ExampleWidgetApiVersion)`
		wantSuffixAsset = `acctest.AssertRequestApiVersion(t, "projects/{{project}}/locations/{{location}}/widgets/{{name}}", example.ExampleWidgetApiVersion)`
		wantSvcImport   = `"github.com/hashicorp/terraform-provider-google/google/services/example"`
	)

	td := NewTemplateData(t.TempDir(), "ga", fsys)

	t.Run("resource and sample test file", func(t *testing.T) {
		for _, withApiVersion := range []bool{true, false} {
			var vers map[string]string
			if withApiVersion {
				vers = map[string]string{"ga": apiVer}
			}
			res := newTestApiVersionResource(t, fsys, vers, "", false)
			dir := t.TempDir()

			resOut := filepath.Join(dir, "resource_example_widget.go")
			td.GenerateResourceFile(resOut, *res)
			resBytes, err := os.ReadFile(resOut)
			if err != nil {
				t.Fatal(err)
			}
			resGot := string(resBytes)
			if strings.Contains(resGot, wantConstDecl) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected const declaration in resource file", withApiVersion)
			}
			if strings.Contains(resGot, `ApiVersion: ExampleWidgetApiVersion,`) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected const reference in resource file", withApiVersion)
			}
			if strings.Contains(resGot, `ApiVersion: "2026-11-01"`) {
				t.Errorf("resource file should not contain magic ApiVersion string literal")
			}

			testOut := filepath.Join(dir, "resource_example_widget_generated_test.go")
			td.GenerateTestFile(testOut, *res)
			testBytes, err := os.ReadFile(testOut)
			if err != nil {
				t.Fatal(err)
			}
			testGot := string(testBytes)
			if strings.Contains(testGot, wantBaseAssert) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected AssertRequestApiVersion in sample test", withApiVersion)
			}
			if strings.Contains(testGot, `ApiVersion: example.ExampleWidgetApiVersion,`) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected CheckDestroy ApiVersion in sample test", withApiVersion)
			}
		}
	})

	t.Run("datasource test file", func(t *testing.T) {
		for _, withApiVersion := range []bool{true, false} {
			var vers map[string]string
			if withApiVersion {
				vers = map[string]string{"ga": apiVer}
			}
			res := newTestApiVersionResource(t, fsys, vers, "", false)
			out := filepath.Join(t.TempDir(), "data_source_example_widget_test.go")
			td.GenerateDataSourceTestFile(out, *res)
			gotBytes, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			got := string(gotBytes)
			if strings.Contains(got, wantBaseAssert) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected AssertRequestApiVersion presence in datasource test:\n%s", withApiVersion, got)
			}
			if strings.Contains(got, wantSvcImport) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected service import in datasource test", withApiVersion)
			}
		}
	})

	t.Run("list query test file", func(t *testing.T) {
		for _, withApiVersion := range []bool{true, false} {
			var vers map[string]string
			if withApiVersion {
				vers = map[string]string{"ga": apiVer}
			}
			res := newTestApiVersionResource(t, fsys, vers, "", false)
			out := filepath.Join(t.TempDir(), "list_example_widget_generated_test.go")
			td.GenerateQueryTestFile(out, *res)
			gotBytes, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			got := string(gotBytes)
			if strings.Contains(got, wantBaseAssert) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected AssertRequestApiVersion presence in query test:\n%s", withApiVersion, got)
			}
			if count := strings.Count(got, wantSvcImport); count != 1 {
				t.Errorf("withApiVersion=%v: service import count = %d, want 1 (deduped against TestDependencies)", withApiVersion, count)
			}
			if withApiVersion && strings.Contains(got, `_ `+wantSvcImport) {
				t.Errorf("withApiVersion=true: should not emit blank import for own service package")
			}
		}
	})

	t.Run("iam test files and iam policy", func(t *testing.T) {
		cases := []struct {
			name         string
			apiVersions  map[string]string
			iamBaseUrl   string
			exclude      bool
			compiler     string
			wantIamConst bool
			wantSubstrs  []string
			denySubstrs  []string
		}{
			{
				name:        "default iam base url",
				apiVersions: map[string]string{"ga": apiVer},
				wantSubstrs: []string{wantBaseAssert, wantSvcImport},
				denySubstrs: []string{wantIamAssert, wantSuffixAsset, `_ ` + wantSvcImport},
			},
			{
				name:        "iam base url is suffix of resource base url",
				apiVersions: map[string]string{"ga": apiVer},
				iamBaseUrl:  suffixIamUrl,
				wantSubstrs: []string{wantBaseAssert},
				denySubstrs: []string{wantSuffixAsset},
			},
			{
				name:        "distinct iam base url",
				apiVersions: map[string]string{"ga": apiVer},
				iamBaseUrl:  distinctIamUrl,
				wantSubstrs: []string{wantIamAssert, wantBaseAssert},
			},
			{
				name:         "excluded parent with distinct iam base url",
				apiVersions:  map[string]string{"ga": apiVer},
				iamBaseUrl:   distinctIamUrl,
				exclude:      true,
				wantIamConst: true,
				wantSubstrs:  []string{wantIamAssert},
				denySubstrs:  []string{wantBaseAssert},
			},
			{
				name:         "tgc compiler emits const in iam policy",
				apiVersions:  map[string]string{"ga": apiVer},
				compiler:     "terraformgoogleconversion-codegen",
				wantIamConst: true,
				wantSubstrs:  []string{wantBaseAssert},
			},
			{
				name:        "no api version",
				denySubstrs: []string{"AssertRequestApiVersion"},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res := newTestApiVersionResource(t, fsys, tc.apiVersions, tc.iamBaseUrl, tc.exclude)
				res.ProductMetadata.Compiler = tc.compiler
				dir := t.TempDir()

				iamTestOut := filepath.Join(dir, "iam_example_widget_generated_test.go")
				td.GenerateIamPolicyTestFile(iamTestOut, *res)
				iamListTestOut := filepath.Join(dir, "list_iam_example_widget_generated_test.go")
				td.GenerateIamQueryTestFile(iamListTestOut, *res)

				for _, f := range []string{iamTestOut, iamListTestOut} {
					gotBytes, err := os.ReadFile(f)
					if err != nil {
						t.Fatal(err)
					}
					got := string(gotBytes)
					for _, want := range tc.wantSubstrs {
						if !strings.Contains(got, want) {
							t.Errorf("%s: missing %q", filepath.Base(f), want)
						}
					}
					for _, deny := range tc.denySubstrs {
						if strings.Contains(got, deny) {
							t.Errorf("%s: unexpected %q", filepath.Base(f), deny)
						}
					}
					if len(tc.apiVersions) > 0 && strings.Count(got, wantSvcImport) != 1 {
						t.Errorf("%s: service import count = %d, want 1", filepath.Base(f), strings.Count(got, wantSvcImport))
					}
				}

				iamPolicyOut := filepath.Join(dir, "iam_example_widget.go")
				td.GenerateIamPolicyFile(iamPolicyOut, *res)
				iamPolicyBytes, err := os.ReadFile(iamPolicyOut)
				if err != nil {
					t.Fatal(err)
				}
				iamPolicyGot := string(iamPolicyBytes)
				if strings.Contains(iamPolicyGot, wantConstDecl) != tc.wantIamConst {
					t.Errorf("iam_example_widget.go: const presence = %v, want %v", strings.Contains(iamPolicyGot, wantConstDecl), tc.wantIamConst)
				}
				wantCount := 0
				if len(tc.apiVersions) > 0 {
					wantCount = 2
				}
				if gotCount := strings.Count(iamPolicyGot, `ApiVersion: ExampleWidgetApiVersion,`); gotCount != wantCount {
					t.Errorf("iam_example_widget.go: ApiVersion const ref count = %d, want %d", gotCount, wantCount)
				}
			})
		}
	})

	t.Run("sweeper file formatting and ApiVersion", func(t *testing.T) {
		for _, withApiVersion := range []bool{true, false} {
			var vers map[string]string
			if withApiVersion {
				vers = map[string]string{"ga": apiVer}
			}
			res := newTestApiVersionResource(t, fsys, vers, "", false)
			out := filepath.Join(t.TempDir(), "resource_example_widget_sweeper.go")
			td.GenerateSweeperFile(out, *res)
			gotBytes, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			formatted, err := format.Source(gotBytes)
			if err != nil {
				t.Fatalf("withApiVersion=%v: invalid Go in generated sweeper: %v", withApiVersion, err)
			}
			if !bytes.Equal(gotBytes, formatted) {
				t.Errorf("withApiVersion=%v: generated sweeper is not gofmt-clean", withApiVersion)
			}
			if strings.Contains(string(gotBytes), `ApiVersion: ExampleWidgetApiVersion,`) != withApiVersion {
				t.Errorf("withApiVersion=%v: unexpected ApiVersion presence in sweeper", withApiVersion)
			}
		}
	})

	t.Run("list resource method", func(t *testing.T) {
		for _, isArray := range []bool{false, true} {
			for _, withApiVersion := range []bool{true, false} {
				var vers map[string]string
				if withApiVersion {
					vers = map[string]string{"ga": apiVer}
				}
				res := newTestApiVersionResource(t, fsys, vers, "", false)
				res.ListResponseIsArray = isArray
				out := filepath.Join(t.TempDir(), "list_example_widget.go")
				td.GenerateFile(out, "templates/terraform/list_resource.go.tmpl", *res, true,
					"templates/terraform/list_resource.go.tmpl",
					"templates/terraform/list_resource_method.go.tmpl",
				)
				gotBytes, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				got := string(gotBytes)
				hasApiVersion := strings.Contains(got, `ApiVersion:     ExampleWidgetApiVersion,`)
				if hasApiVersion != withApiVersion {
					t.Errorf("isArray=%v withApiVersion=%v: unexpected ApiVersion presence in list resource:\n%s", isArray, withApiVersion, got)
				}
			}
		}
	})
}
