package faultinjectiontesting_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/faultinjectiontesting"
)

func TestAccDataSourceFaultInjectionTestingExclusionWindow_basic(t *testing.T) {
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
		CheckDestroy:             testAccCheckFaultInjectionTestingExclusionWindowDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultInjectionTestingExclusionWindow_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only on the API and excluded from the data source schema.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_injection_testing_exclusion_window.default",
						"google_fault_injection_testing_exclusion_window.default",
						[]string{"tags.%"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultInjectionTestingExclusionWindow_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_fault_injection_testing_exclusion_window" "default" {
  location            = "us-central1"
  exclusion_window_id = "tf-test-ds-exwin-%{random_suffix}"
  description         = "Exclusion window for data source test"
  duration            = "3600s"
}

data "google_fault_injection_testing_exclusion_window" "default" {
  location            = google_fault_injection_testing_exclusion_window.default.location
  exclusion_window_id = google_fault_injection_testing_exclusion_window.default.exclusion_window_id
}
`, context)
}
