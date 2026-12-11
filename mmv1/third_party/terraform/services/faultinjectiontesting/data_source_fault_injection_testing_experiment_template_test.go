package faultinjectiontesting_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/faultinjectiontesting"
)

func TestAccDataSourceFaultInjectionTestingExperimentTemplate_basic(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingExperimentTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultInjectionTestingExperimentTemplate_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only on the API and excluded from the data source schema.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_injection_testing_experiment_template.default",
						"google_fault_injection_testing_experiment_template.default",
						[]string{"tags.%"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultInjectionTestingExperimentTemplate_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_fault_injection_testing_experiment_template" "default" {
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

data "google_fault_injection_testing_experiment_template" "default" {
  project                = data.google_project.project.project_id
  location               = google_fault_injection_testing_experiment_template.default.location
  experiment_template_id = google_fault_injection_testing_experiment_template.default.experiment_template_id
}
`, context)
}
