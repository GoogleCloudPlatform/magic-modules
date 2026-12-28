package compute_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccComputePreviewFeature_outputFields(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"feature_name":      "ai-zones-visibility",
		"activation_status": "ACTIVATION_STATE_UNSPECIFIED",
	}

	resourceName := "google_compute_preview_feature.gce_preview_feature"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputePreviewFeature_outputFields(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "ai-zones-visibility"),
					resource.TestCheckResourceAttr(resourceName, "activation_status", "ACTIVATION_STATE_UNSPECIFIED"),
					resource.TestCheckResourceAttrSet(resourceName, "creation_timestamp"),
					testAccCheckComputePreviewFeatureAttrPresent(resourceName, "description"),
					resource.TestCheckResourceAttrSet(resourceName, "status.0.description"),
					resource.TestCheckResourceAttrSet(resourceName, "status.0.help_link"),
					resource.TestCheckResourceAttrSet(resourceName, "status.0.release_status.0.stage"),
					resource.TestCheckResourceAttrSet(resourceName, "status.0.release_status.0.update_date.0.day"),
					resource.TestCheckResourceAttrSet(resourceName, "status.0.release_status.0.update_date.0.month"),
					resource.TestCheckResourceAttrSet(resourceName, "status.0.release_status.0.update_date.0.year"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				// rollout_operation is input-only (ignore_read) and not returned by the API on GET.
				ImportStateVerifyIgnore: []string{"rollout_operation"},
			},
		},
	})
}

func testAccCheckComputePreviewFeatureAttrPresent(resourceName, attr string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found: %s", resourceName)
		}
		if _, exists := rs.Primary.Attributes[attr]; !exists {
			return fmt.Errorf("attribute %q missing from state for %s", attr, resourceName)
		}
		return nil
	}
}

func testAccComputePreviewFeature_outputFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_preview_feature" "gce_preview_feature" {
  name              = "%{feature_name}"
  activation_status = "%{activation_status}"
  rollout_operation {
    rollout_input {
      predefined_rollout_plan = "ROLLOUT_PLAN_FAST_ROLLOUT"
    }
  }
}
`, context)
}
