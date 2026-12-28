package apihub_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apihub"
)

func TestAccApihubAttribute_preferRegionalEndpoints(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":      BootstrapApihubInstanceProject(t),
		"attribute_id": "tf-test-rep-attribute" + randomSuffix,
		"display_name": "REP Test Attribute",
		"description":  "Attribute created via API Hub regional endpoint",
	}

	contextUpdate := map[string]interface{}{
		"project":      context["project"],
		"attribute_id": context["attribute_id"],
		"display_name": "REP Test Attribute Updated",
		"description":  "Attribute updated via API Hub regional endpoint",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApihubAttributeDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApihubAttribute_preferRegionalEndpoints(context),
			},
			{
				ResourceName:            "google_apihub_attribute.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"attribute_id", "location"},
			},
			{
				Config: testAccApihubAttribute_preferRegionalEndpoints(contextUpdate),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_attribute.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_apihub_attribute.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"attribute_id", "location"},
			},
		},
	})
}

func testAccApihubAttribute_preferRegionalEndpoints(context map[string]interface{}) string {
	return acctest.Nprintf(`
provider "google" {
  prefer_regional_endpoints = true
}

resource "google_apihub_attribute" "default" {
  project      = "%{project}"
  location     = "us-central1"
  attribute_id = "%{attribute_id}"
  display_name = "%{display_name}"
  description  = "%{description}"
  scope        = "API"
  data_type    = "STRING"
}
`, context)
}
