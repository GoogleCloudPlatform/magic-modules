package faulttesting_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/faulttesting"
)

func TestAccDataSourceFaultTestingExperimentTemplate_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultTestingExperimentTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultTestingExperimentTemplate_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only on the API and excluded from the data source schema.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_testing_experiment_template.default",
						"google_fault_testing_experiment_template.default",
						[]string{"tags.%"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultTestingExperimentTemplate_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_fault_testing_experiment_template" "default" {
  location               = "us-central1"
  experiment_template_id = "tf-test-ds-tmpl-%{random_suffix}"
  display_name           = "Data Source Template"
  description            = "Template for data source test"
  duration               = "3600s"

  action {
    cloud_sql_failover {
      instance = "projects/${data.google_project.project.project_id}/instances/my-sql-instance"
    }
  }
}

data "google_fault_testing_experiment_template" "default" {
  project                = data.google_project.project.project_id
  location               = google_fault_testing_experiment_template.default.location
  experiment_template_id = google_fault_testing_experiment_template.default.experiment_template_id
}
`, context)
}
