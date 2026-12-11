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

func TestAccFaultInjectionTestingExclusionWindow_tags(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	tagKey := tags.BootstrapSharedTestProjectTagKey(t, "fit_exclusion_window-tagkey", map[string]interface{}{})

	context := map[string]interface{}{
		"pid":           envvar.GetTestProjectFromEnv(),
		"tagKey":        tagKey,
		"tagValue":      tags.BootstrapSharedTestProjectTagValue(t, "fit_exclusion_window-tagvalue", tagKey),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingExclusionWindowDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccFaultInjectionTestingExclusionWindow_tags(context),
			},
			{
				ResourceName:            "google_fault_injection_testing_exclusion_window.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "exclusion_window_id", "tags"},
			},
		},
	})
}

func testAccFaultInjectionTestingExclusionWindow_tags(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_fault_injection_testing_exclusion_window" "default" {
  location            = "us-central1"
  exclusion_window_id = "tf-test-exwin-tags-%{random_suffix}"
  duration            = "3600s"

  tags = {
    "%{pid}/%{tagKey}" = "%{tagValue}"
  }
}
`, context)
}
