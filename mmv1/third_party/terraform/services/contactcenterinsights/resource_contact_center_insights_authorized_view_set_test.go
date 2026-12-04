package contactcenterinsights_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/contactcenterinsights"
)

func TestAccContactCenterInsightsAuthorizedViewSet_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContactCenterInsightsAuthorizedViewSetDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContactCenterInsightsAuthorizedViewSet_serverGeneratedId(context),
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view_set.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedViewSet_addDisplayName(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view_set.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view_set.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedViewSet_updateDisplayName(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view_set.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view_set.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedViewSet_serverGeneratedId(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view_set.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view_set.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedViewSet_explicitId(context),
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view_set.explicit",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContactCenterInsightsAuthorizedViewSet_serverGeneratedId(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "default" {
  location = "us-central1"
}
`, context)
}

func testAccContactCenterInsightsAuthorizedViewSet_addDisplayName(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "default" {
  location     = "us-central1"
  display_name = "My Authorized View Set"
}
`, context)
}

func testAccContactCenterInsightsAuthorizedViewSet_updateDisplayName(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "default" {
  location     = "us-central1"
  display_name = "Updated Authorized View Set"
}
`, context)
}

func testAccContactCenterInsightsAuthorizedViewSet_explicitId(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "explicit" {
  location               = "us-central1"
  authorized_view_set_id = "tf-test-avs-%{random_suffix}"
  display_name           = "Explicit ID View Set"
}
`, context)
}
