package logging_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/logging"
)

func TestAccLoggingLogView_loggingLogViewBasicExampleUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"log_view_name": "tf-test-my-view" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLoggingLogViewDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLoggingLogView_loggingLogViewBasicExample(context),
			},
			{
				ResourceName:            "google_logging_log_view.logging_log_view",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parent", "location", "bucket"},
			},
			{
				Config: testAccLoggingLogView_loggingLogViewBasicExampleUpdate(context),
			},
			{
				ResourceName:            "google_logging_log_view.logging_log_view",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parent", "location", "bucket"},
			},
		},
	})
}

func testAccLoggingLogView_loggingLogViewBasicExampleUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_logging_project_bucket_config" "logging_log_view" {
    project        = "%{project}"
    location       = "global"
    retention_days = 30
    bucket_id      = "_Default"
}

resource "google_logging_log_view" "logging_log_view" {
  name        = "%{log_view_name}"
  bucket      = google_logging_project_bucket_config.logging_log_view.id
  description = "An updated logging view configured with Terraform"
  filter      = "SOURCE(\"projects/myproject\") AND resource.type = \"gce_instance\""
}
`, context)
}

func TestAccLoggingLogView_longNameWithIam(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"log_view_name": "tf-test-my-view" + randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLoggingLogViewDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLoggingLogView_longNameWithIam(context, "A logging view configured with Terraform"),
			},
			{
				ResourceName:      "google_logging_log_view.logging_log_view",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccLoggingLogView_longNameWithIam(context, "An updated logging view configured with Terraform"),
			},
			{
				ResourceName:      "google_logging_log_view.logging_log_view",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccLoggingLogView_longNameWithIam(context map[string]interface{}, description string) string {
	ctx := map[string]interface{}{
		"project":       context["project"],
		"log_view_name": context["log_view_name"],
		"description":   description,
	}
	return acctest.Nprintf(`
resource "google_logging_log_view" "logging_log_view" {
  name        = "projects/%{project}/locations/global/buckets/_Default/views/%{log_view_name}"
  bucket      = "projects/%{project}/locations/global/buckets/_Default"
  description = "%{description}"
  filter      = "SOURCE(\"projects/myproject\") AND resource.type = \"gce_instance\""
}

resource "google_logging_log_view_iam_member" "member" {
  parent   = google_logging_log_view.logging_log_view.parent
  location = google_logging_log_view.logging_log_view.location
  bucket   = google_logging_log_view.logging_log_view.bucket
  name     = google_logging_log_view.logging_log_view.name
  role     = "roles/logging.admin"
  member   = "user:admin@hashicorptest.com"
}
`, ctx)
}
