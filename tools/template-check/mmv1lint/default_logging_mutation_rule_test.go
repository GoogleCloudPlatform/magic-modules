package mmv1lint

import (
	"strings"
	"testing"
)

func TestDefaultLoggingMutationRule_SampleTemplates(t *testing.T) {
	t.Run("flags _Default bucket_id without ephemeral project", func(t *testing.T) {
		after := `resource "google_logging_project_bucket_config" "example" {
    project        = "{{index $.TestEnvVars "project"}}"
    location       = "global"
    retention_days = 30
    bucket_id      = "_Default"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/logging_log_view_basic.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 5 {
			t.Errorf("LineNum = %d, want 5", findings[0].LineNum)
		}
		if !strings.Contains(findings[0].Message, "custom `bucket_id`") {
			t.Errorf("unexpected message: %s", findings[0].Message)
		}
	})

	t.Run("flags _Required sink without ephemeral project", func(t *testing.T) {
		after := `resource "google_logging_project_sink" "example" {
  name        = "_Required"
  destination = "storage.googleapis.com/my-bucket"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/bad_sink.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 2 {
			t.Errorf("LineNum = %d, want 2", findings[0].LineNum)
		}
	})

	t.Run("allows custom bucket_id on shared project", func(t *testing.T) {
		after := `resource "google_logging_project_bucket_config" "example" {
    project        = "{{index $.TestEnvVars "project"}}"
    location       = "global"
    retention_days = 30
    bucket_id      = "{{index $.ResourceIdVars "bucket_id"}}"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/logging_log_view_basic.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})

	t.Run("allows _Default when ephemeral google_project is present", func(t *testing.T) {
		after := `resource "google_project" "project" {
  project_id      = "tf-test-proj"
  name            = "tf-test-proj"
  org_id          = "{{index $.TestEnvVars "org_id"}}"
  deletion_policy = "DELETE"
}

resource "google_logging_project_sink" "default" {
  name        = "_Default"
  project     = google_project.project.project_id
  destination = "storage.googleapis.com/my-bucket"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/isolated_sink.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})

	t.Run("allows non-bucket resource referencing _Default view path", func(t *testing.T) {
		after := `resource "google_logging_log_scope" "example" {
  resource_names = [
    "projects/{{index $.TestEnvVars "project"}}/locations/global/buckets/_Default/views/my-view"
  ]
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/logging_log_scope_basic.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})
}

func TestDefaultLoggingMutationRule_GoTests(t *testing.T) {
	t.Run("flags newly added _Default bucket in handwritten Go test", func(t *testing.T) {
		after := `package logging_test

func testAccBad() string {
	return ` + "`" + `
resource "google_logging_project_bucket_config" "b" {
  project   = "%{project}"
  location  = "global"
  bucket_id = "_Default"
}
` + "`" + `
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/third_party/terraform/services/logging/resource_logging_log_view_test.go",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 8 {
			t.Errorf("LineNum = %d, want 8", findings[0].LineNum)
		}
	})

	t.Run("allows _Default when project references google_project_service", func(t *testing.T) {
		after := `package logging_test

func testAccIsolated() string {
	return testAccProjectHelper() + ` + "`" + `
resource "google_logging_project_sink" "default" {
  name        = "_Default"
  project     = google_project_service.logging.project
  destination = "storage.googleapis.com/my-bucket"
}
` + "`" + `
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/third_party/terraform/services/logging/resource_logging_project_sink_test.go",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})

	t.Run("allows _Default on folder or org bucket configs", func(t *testing.T) {
		after := `package logging_test

func testAccFolderBucket() string {
	return ` + "`" + `
resource "google_logging_folder_bucket_config" "basic" {
  folder    = google_folder.default.name
  location  = "global"
  bucket_id = "_Default"
}
` + "`" + `
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/third_party/terraform/services/logging/resource_logging_bucket_config_test.go",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})

	t.Run("ignores pre-existing violations when unrelated lines change", func(t *testing.T) {
		before := `package logging_test

func testAccLegacy() string {
	return ` + "`" + `
resource "google_logging_project_bucket_config" "b" {
  project   = "%{project}"
  location  = "global"
  bucket_id = "_Default"
}
` + "`" + `
}
`
		after := before + "\n// unrelated comment\n"
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:   "mmv1/third_party/terraform/services/logging/resource_logging_metric_test.go",
			Before: []byte(before),
			After:  []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings for pre-existing violation, got %+v", findings)
		}
	})

	t.Run("handles .go.tmpl files with version guards", func(t *testing.T) {
		after := `package logging_test

{{ if ne $.TargetVersionName "ga" }}
func testAccBetaBad() string {
	return ` + "`" + `
resource "google_logging_project_sink" "s" {
  name        = "_Default"
  destination = "storage.googleapis.com/my-bucket"
}
` + "`" + `
}
{{ end }}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/third_party/terraform/services/logging/resource_logging_sink_test.go.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 7 {
			t.Errorf("LineNum = %d, want 7", findings[0].LineNum)
		}
	})

	t.Run("ignores commented out _Default lines", func(t *testing.T) {
		after := `resource "google_logging_project_bucket_config" "example" {
  project   = "{{index $.TestEnvVars "project"}}"
  location  = "global"
  # bucket_id = "_Default"
  bucket_id = "{{index $.ResourceIdVars "bucket_id"}}"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/commented.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})
}
