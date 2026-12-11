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
		if !strings.Contains(findings[0].Message, `reference "_Default" directly`) {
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

	t.Run("flags single-line resource block", func(t *testing.T) {
		after := `resource "google_logging_project_sink" "s" { name = "_Default" destination = "storage.googleapis.com/b" }
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/oneline.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 1 {
			t.Errorf("LineNum = %d, want 1", findings[0].LineNum)
		}
	})

	t.Run("flags _Default even when unrelated google_project exists in file", func(t *testing.T) {
		after := `resource "google_project" "destination" {
  project_id      = "tf-test-dest"
  name            = "tf-test-dest"
  deletion_policy = "DELETE"
}

resource "google_logging_project_sink" "shared" {
  name        = "_Default"
  destination = "logging.googleapis.com/projects/${google_project.destination.project_id}"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/unrelated_project.tf.tmpl",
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

	t.Run("flags project referencing data.google_project", func(t *testing.T) {
		after := `data "google_project" "project" {}

resource "google_logging_project_bucket_config" "b" {
  project   = data.google_project.project.project_id
  location  = "global"
  bucket_id = "_Default"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/data_project.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 6 {
			t.Errorf("LineNum = %d, want 6", findings[0].LineNum)
		}
	})

	t.Run("flags google_project_service tied to shared project", func(t *testing.T) {
		after := `resource "google_project_service" "shared_logging" {
  project = "{{index $.TestEnvVars "project"}}"
  service = "logging.googleapis.com"
}

resource "google_logging_project_sink" "default" {
  name        = "_Default"
  project     = google_project_service.shared_logging.project
  destination = "storage.googleapis.com/my-bucket"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/shared_svc.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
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

	t.Run("allows _Default when project references ephemeral google_project", func(t *testing.T) {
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

	t.Run("allows nested exclusions named _Default inside custom sink", func(t *testing.T) {
		after := `resource "google_logging_project_sink" "custom" {
  name        = "tf-test-sink"
  destination = "storage.googleapis.com/my-bucket"

  exclusions {
    name   = "_Default"
    filter = "severity < ERROR"
  }
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/nested_exclusion.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 0 {
			t.Fatalf("expected 0 findings, got %+v", findings)
		}
	})

	t.Run("handles heredocs with braces and comments without losing block tracking", func(t *testing.T) {
		after := `resource "google_logging_project_sink" "heredoc" {
  filter = <<EOS
  jsonPayload.msg = "}" // not a comment
  name = "_Required"
EOS
  name        = "_Default"
  destination = "storage.googleapis.com/my-bucket"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/heredoc.tf.tmpl",
			After: []byte(after),
		}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 6 {
			t.Errorf("LineNum = %d, want 6", findings[0].LineNum)
		}
	})

	t.Run("handles Go template inner quotes inside HCL strings", func(t *testing.T) {
		after := `resource "google_logging_project_bucket_config" "example" {
  project     = "{{index $.TestEnvVars "project"}}"
  description = "{{index $.Vars "a{b"}}"
  location    = "global"
  bucket_id   = "_Default"
}
`
		findings, err := defaultLoggingMutationRule.Check([]ChangedFile{{
			Path:  "mmv1/templates/terraform/samples/services/logging/template_quotes.tf.tmpl",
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
	})

	t.Run("ignores /* */ block comments and # comments", func(t *testing.T) {
		after := `resource "google_logging_project_bucket_config" "example" {
  project   = "{{index $.TestEnvVars "project"}}"
  location  = "global"
  /*
  bucket_id = "_Default"
  */
  # bucket_id = "_Required"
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

	t.Run("handles string concatenation splitting a resource block", func(t *testing.T) {
		after := `package logging_test

func testAccConcat() string {
	return ` + "`" + `
resource "google_logging_project_sink" "s" {
` + "`" + ` + ` + "`" + `
  name        = "_Default"
  destination = "storage.googleapis.com/b"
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
		if len(findings) != 1 {
			t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
		}
		if findings[0].LineNum != 7 {
			t.Errorf("LineNum = %d, want 7", findings[0].LineNum)
		}
	})

	t.Run("allows _Default when project references google_project_service from helper", func(t *testing.T) {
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

	t.Run("allows interpolated google_project project_id reference", func(t *testing.T) {
		after := `package logging_test

func testAccInterpolated() string {
	return ` + "`" + `
resource "google_project" "p" {
  project_id = "tf-test-p"
}
resource "google_logging_project_bucket_config" "b" {
  project   = "${google_project.p.project_id}"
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
}
