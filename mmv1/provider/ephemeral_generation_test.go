package provider

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestEphemeralArtifactGeneration(t *testing.T) {
	for _, version := range []string{"ga", "beta"} {
		t.Run(version, func(t *testing.T) {
			r, _ := newEphemeralTestResource()
			r.ProductMetadata.Name = "testproduct"
			r.ProductMetadata.ApiName = "testproduct"
			r.ProductMetadata.DisplayName = "Test Product"
			r.ProductMetadata.Versions = []*product.Version{{Name: "ga"}, {Name: "beta"}}
			r.TargetVersionName = version
			r.SourceYamlFile = "products/testproduct/TestResource.yaml"
			r.References = resource.ReferenceLinks{}
			fixture := func(name, minVersion string) *resource.Sample {
				return &resource.Sample{
					Name: name, MinVersion: minVersion, PrimaryResourceId: "test",
					Steps: []*resource.Step{{Name: "read", ConfigPath: "read.tf.tmpl", EphemeralAssertions: map[string]string{
						"has_value": "length(ephemeral.google_test_product_test_resource.test.name) > 0",
					}}},
				}
			}
			r.Ephemeral = &resource.Ephemeral{Generate: true, Samples: []*resource.Sample{fixture("basic", "ga"), fixture("beta", "beta")}}
			r.TestSampleSetUp(fstest.MapFS{"read.tf.tmpl": {Data: []byte(`ephemeral "google_test_product_test_resource" "test" { name = "existing" }`)}})
			if len(r.Samples) != 0 {
				t.Fatal("ephemeral samples leaked into managed-resource samples")
			}
			generator := NewTerraform(r.ProductMetadata, version, time.Now(), os.DirFS(".."))
			r.ImportPath = ImportPathFromVersion(version)
			for _, mode := range []struct {
				name       string
				code, docs bool
			}{
				{"code", true, false}, {"docs", false, true}, {"both", true, true},
			} {
				t.Run(mode.name, func(t *testing.T) {
					out := t.TempDir()
					td := NewTemplateData(out, version, os.DirFS(".."))
					generator.GenerateEphemeralResource(*r, *td, out, mode.code, mode.docs)
					testPath := filepath.Join(out, generator.FolderName(), "services/testproduct", "ephemeral_"+generator.ResourceGoFilename(*r)+"_generated_test.go")
					docPath := filepath.Join(out, "website/docs/ephemeral-resources", generator.FullResourceName(*r)+".html.markdown")
					for path, expected := range map[string]bool{testPath: mode.code, docPath: mode.docs} {
						b, err := os.ReadFile(path)
						if !expected {
							if !os.IsNotExist(err) {
								t.Fatalf("unexpected output: %s", path)
							}
							continue
						}
						if err != nil {
							t.Fatal(err)
						}
						text := string(b)
						if path == testPath {
							if _, err := parser.ParseFile(token.NewFileSet(), path, b, parser.AllErrors); err != nil {
								t.Fatal(err)
							}
							if strings.Contains(text, "_betaGenerated") != (version == "beta") {
								t.Fatal("incorrect sample version filtering")
							}
							for _, want := range []string{"_basicGenerated", `"data.has_value", "true"`, r.ImportPath + "/acctest"} {
								if !strings.Contains(text, want) {
									t.Fatalf("missing %q in test", want)
								}
							}
						} else {
							arguments := strings.Split(strings.Split(text, "## Argument Reference")[1], "## Attributes Reference")[0]
							if !strings.Contains(arguments, "`name` - (Required)") || strings.Contains(arguments, "edition_config") {
								t.Fatal("documentation uses incorrect ephemeral input roles")
							}
							for _, want := range []string{"## Attributes Reference", "`edition_config`", "effective_intelligence_config.inner.inner_value", "Terraform 1.10 or later", "Terraform 1.11 or later"} {
								if !strings.Contains(text, want) {
									t.Fatalf("documentation missing %q", want)
								}
							}
							if strings.Contains(text, "### beta") != (version == "beta") {
								t.Fatal("incorrect documentation example filtering")
							}
						}
					}
				})
			}
			r.Ephemeral.ExcludeTest = true
			outExcluded := t.TempDir()
			generator.GenerateEphemeralResource(*r, *NewTemplateData(outExcluded, version, os.DirFS("..")), outExcluded, true, true)
			matches, err := filepath.Glob(filepath.Join(outExcluded, generator.FolderName(), "services/testproduct/*_test.go"))
			if err != nil || len(matches) != 0 {
				t.Fatal("exclude_test emitted acceptance tests")
			}
			if _, err := os.Stat(filepath.Join(outExcluded, "website/docs/ephemeral-resources", generator.FullResourceName(*r)+".html.markdown")); err != nil {
				t.Fatal("exclude_test must not suppress documentation")
			}
			r.Ephemeral.Generate = false
			out := t.TempDir()
			generator.GenerateEphemeralResource(*r, *NewTemplateData(out, version, os.DirFS("..")), out, true, true)
			entries, err := os.ReadDir(out)
			if err != nil || len(entries) != 0 {
				t.Fatal("disabled generation emitted artifacts")
			}
		})
	}
}

func TestEphemeralInputIdentifierNormalization(t *testing.T) {
	r := &api.Resource{ExcludeRead: true, CreateUrl: "objects/{{key_id}}"}
	p := &api.Type{Name: "keyId", ResourceMetadata: r}
	if !p.IsEphemeralInput() {
		t.Fatal("snake_case URL identifier must match camelCase property")
	}
}

func TestEphemeralSetupThenReadGeneration(t *testing.T) {
	r, _ := newEphemeralTestResource()
	r.TargetVersionName = "ga"
	r.ImportPath = ImportPathFromVersion("ga")
	r.Runtime.ResourcePrefixPkgMap = map[string]string{"google_compute_": "services/compute"}
	r.Ephemeral = &resource.Ephemeral{Generate: true, Samples: []*resource.Sample{{
		Name: "nested_read", ExcludeBasicDoc: true,
		Steps: []*resource.Step{
			{Name: "setup", ConfigPath: "setup.tf.tmpl", ResourceIdVars: map[string]string{"network": "example-network"}, EphemeralAssertions: map[string]string{"ready": "google_compute_network.fixture.name != \"\""}},
			{Name: "read", ConfigPath: "read.tf.tmpl", IncludeStepDoc: true, ResourceIdVars: map[string]string{"network": "example-network"}, EphemeralAssertions: map[string]string{"nested": "ephemeral.google_test_product_test_resource.test.edition_config != null"}},
		},
	}}}
	config := `resource "google_compute_network" "fixture" { name = "{{index $.ResourceIdVars "network"}}" }`
	r.TestSampleSetUp(fstest.MapFS{
		"setup.tf.tmpl": {Data: []byte(config)},
		"read.tf.tmpl": {Data: []byte(config + `
ephemeral "google_test_product_test_resource" "test" { name = google_compute_network.fixture.name }
`)},
	})
	td := NewTemplateData(t.TempDir(), "ga", os.DirFS(".."))
	testPath := filepath.Join(td.OutputFolder, "ephemeral_test.go")
	docPath := filepath.Join(td.OutputFolder, "ephemeral.md")
	td.GenerateEphemeralResourceTestFile(testPath, *r)
	td.GenerateEphemeralResourceDocumentationFile(docPath, *r)
	b, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), testPath, b, parser.AllErrors); err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{`_ "` + r.ImportPath + `/services/compute"`, "context0", "context1", `"echo.test_step_0", "data.ready", "true"`, `"echo.test_step_1", "data.nested", "true"`, `resource "echo" "test_step_0"`, `resource "echo" "test_step_1"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("generated multi-step test missing %q", want)
		}
	}
	steps := r.Ephemeral.Samples[0].Steps
	if steps[0].TestContextVars["network"] != steps[1].TestContextVars["network"] {
		t.Fatal("fixture names must remain stable across setup and read")
	}
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(doc), `resource "google_compute_network"`) != 1 || !strings.Contains(string(doc), `ephemeral "google_test_product_test_resource"`) {
		t.Fatal("documentation must show only selected complete examples")
	}
}

func TestEphemeralActionDocumentation(t *testing.T) {
	r, _ := newEphemeralTestResource()
	r.ExcludeRead = true
	r.CreateUrl = "projects/{{project}}/things:run"
	r.Properties = []*api.Type{
		{Name: "project", Type: "String", Required: true},
		{Name: "options", Type: "NestedObject", Required: true, Properties: []*api.Type{{Name: "audience", Type: "String", Required: true, Sensitive: true}}},
		{Name: "result", Type: "String", Output: true, Sensitive: true},
	}
	r.SetDefault(r.ProductMetadata)
	r.TargetVersionName = "ga"
	r.Ephemeral = &resource.Ephemeral{Generate: true, Samples: []*resource.Sample{{
		Name: "action", PrimaryResourceId: "test", Steps: []*resource.Step{{Name: "action", ConfigPath: "action.tf.tmpl", IncludeStepDoc: true, EphemeralAssertions: map[string]string{"has_value": "true"}}},
	}}}
	r.TestSampleSetUp(fstest.MapFS{"action.tf.tmpl": {Data: []byte(`ephemeral "google_test_product_test_resource" "test" { project = "example" options = { audience = "example" } }`)}})

	path := filepath.Join(t.TempDir(), "ephemeral.md")
	NewTemplateData(filepath.Dir(path), "ga", os.DirFS("..")).GenerateEphemeralResourceDocumentationFile(path, *r)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if strings.Count(text, "`project`") != 1 || !strings.Contains(text, "`project` - (Optional)") {
		t.Fatal("provider-default project documentation is duplicated or has incorrect requiredness")
	}
	for _, want := range []string{"`options` - (Required)", "`options.audience` - (Required)", "This argument is sensitive.", "`result`", "This attribute is sensitive.", "Terraform 1.10 or later", "Terraform 1.11 or later"} {
		if !strings.Contains(text, want) {
			t.Fatalf("action documentation missing %q", want)
		}
	}
}
