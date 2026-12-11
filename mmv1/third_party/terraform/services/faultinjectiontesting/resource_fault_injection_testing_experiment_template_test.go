package faultinjectiontesting_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/faultinjectiontesting"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
)

func TestAccFaultInjectionTestingExperimentTemplate_tags(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	tagKey := tags.BootstrapSharedTestProjectTagKey(t, "fit_experiment_template-tagkey", map[string]interface{}{})

	context := map[string]interface{}{
		"pid":           envvar.GetTestProjectFromEnv(),
		"tagKey":        tagKey,
		"tagValue":      tags.BootstrapSharedTestProjectTagValue(t, "fit_experiment_template-tagvalue", tagKey),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingExperimentTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccFaultInjectionTestingExperimentTemplate_tags(context),
			},
			{
				ResourceName:            "google_fault_injection_testing_experiment_template.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "experiment_template_id", "tags"},
			},
		},
	})
}

func testAccFaultInjectionTestingExperimentTemplate_tags(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_fault_injection_testing_experiment_template" "default" {
  location               = "us-central1"
  experiment_template_id = "tf-test-tmpl-tags-%{random_suffix}"
  duration               = "3600s"

  action {
    cloud_sql_failover {
      instance = "projects/${data.google_project.project.project_id}/instances/my-sql-instance"
    }
  }

  tags = {
    "%{pid}/%{tagKey}" = "%{tagValue}"
  }
}
`, context)
}
