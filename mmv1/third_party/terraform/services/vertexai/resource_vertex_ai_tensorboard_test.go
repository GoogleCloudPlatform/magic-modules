package vertexai_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/vertexai"
)

func TestAccVertexAITensorboard_Update(t *testing.T) {
	t.Parallel()

	randomSuffix := "tf-test-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVertexAITensorboardDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccVertexAITensorboard_Update(map[string]interface{}{
					"display_name": randomSuffix,
					"description":  randomSuffix,
					"label_key":    randomSuffix,
					"label_val":    randomSuffix,
					"is_default":   nil,
				}),
			},
			{
				ResourceName:            "google_vertex_ai_tensorboard.tensorboard",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region", "project", "labels", "terraform_labels"},
			},
			{
				Config: testAccVertexAITensorboard_Update(map[string]interface{}{
					"display_name": randomSuffix + "new",
					"description":  randomSuffix,
					"label_key":    randomSuffix,
					"label_val":    randomSuffix,
					"is_default":   true,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_tensorboard.tensorboard", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_tensorboard.tensorboard",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region", "project", "labels", "terraform_labels"},
			},
			{
				Config: testAccVertexAITensorboard_Update(map[string]interface{}{
					"display_name": randomSuffix + "new",
					"description":  randomSuffix + "new",
					"label_key":    randomSuffix,
					"label_val":    randomSuffix,
					"is_default":   false,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_tensorboard.tensorboard", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_tensorboard.tensorboard",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region", "project", "labels", "terraform_labels"},
			},
			{
				Config: testAccVertexAITensorboard_Update(map[string]interface{}{
					"display_name": randomSuffix + "new",
					"description":  randomSuffix + "new",
					"label_key":    randomSuffix + "new",
					"label_val":    randomSuffix,
					"is_default":   false,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_tensorboard.tensorboard", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_tensorboard.tensorboard",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region", "project", "labels", "terraform_labels"},
			},
			{
				Config: testAccVertexAITensorboard_Update(map[string]interface{}{
					"display_name": randomSuffix + "new",
					"description":  randomSuffix + "new",
					"label_key":    randomSuffix + "new",
					"label_val":    randomSuffix + "new",
					"is_default":   true,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_tensorboard.tensorboard", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_tensorboard.tensorboard",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region", "project", "labels", "terraform_labels"},
			},
			{
				Config: testAccVertexAITensorboard_Update(map[string]interface{}{
					"display_name": randomSuffix,
					"description":  randomSuffix,
					"label_key":    randomSuffix,
					"label_val":    randomSuffix,
					"is_default":   nil,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_tensorboard.tensorboard", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_tensorboard.tensorboard",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region", "project", "labels", "terraform_labels"},
			},
		},
	})
}

func testAccVertexAITensorboard_Update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_tensorboard" "tensorboard" {
  display_name = "%{display_name}"
  description  = "%{description}"
  labels       = {
    "%{label_key}" : "%{label_val}",
  }
  is_default   = %{is_default}
  region       = "us-central1"
}
`, context)
}
