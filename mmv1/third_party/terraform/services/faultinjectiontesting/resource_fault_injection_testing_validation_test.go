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

func TestAccFaultInjectionTestingValidation_tags(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	tagKey := tags.BootstrapSharedTestProjectTagKey(t, "fit_validation-tagkey", map[string]interface{}{})

	context := map[string]interface{}{
		"pid":           envvar.GetTestProjectFromEnv(),
		"tagKey":        tagKey,
		"tagValue":      tags.BootstrapSharedTestProjectTagValue(t, "fit_validation-tagvalue", tagKey),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingValidationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccFaultInjectionTestingValidation_tags(context),
			},
			{
				ResourceName:            "google_fault_injection_testing_validation.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "validation_id", "tags"},
			},
		},
	})
}

func testAccFaultInjectionTestingValidation_tags(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_fault_injection_testing_validation" "default" {
  location      = "us-central1"
  validation_id = "tf-test-val-tags-%{random_suffix}"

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
