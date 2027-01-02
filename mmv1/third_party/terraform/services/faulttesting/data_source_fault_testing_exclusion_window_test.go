package faulttesting_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/faulttesting"
)

func TestAccDataSourceFaultTestingExclusionWindow_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultTestingExclusionWindowDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultTestingExclusionWindow_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only on the API and excluded from the data source schema.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_testing_exclusion_window.default",
						"google_fault_testing_exclusion_window.default",
						[]string{"tags.%"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultTestingExclusionWindow_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_fault_testing_exclusion_window" "default" {
  location            = "us-central1"
  exclusion_window_id = "tf-test-ds-exwin-%{random_suffix}"
  description         = "Exclusion window for data source test"
  duration            = "3600s"
}

data "google_fault_testing_exclusion_window" "default" {
  location            = google_fault_testing_exclusion_window.default.location
  exclusion_window_id = google_fault_testing_exclusion_window.default.exclusion_window_id
}
`, context)
}
