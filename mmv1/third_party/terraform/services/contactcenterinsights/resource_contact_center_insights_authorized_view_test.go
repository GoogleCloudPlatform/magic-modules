package contactcenterinsights_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/contactcenterinsights"
)

func TestAccContactCenterInsightsAuthorizedView_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContactCenterInsightsAuthorizedViewDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContactCenterInsightsAuthorizedView_basic(context),
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedView_basicUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedView_basicUpdateFilter(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedView_basic(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContactCenterInsightsAuthorizedView_explicitId(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContactCenterInsightsAuthorizedViewDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContactCenterInsightsAuthorizedView_full(context),
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsAuthorizedView_fullUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_authorized_view.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_authorized_view.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContactCenterInsightsAuthorizedView_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "set" {
  location     = "us-central1"
  display_name = "tf-test-avs-%{random_suffix}"
}

resource "google_contact_center_insights_authorized_view" "default" {
  location            = "us-central1"
  authorized_view_set = google_contact_center_insights_authorized_view_set.set.authorized_view_set_id
  display_name        = "Basic Authorized View %{random_suffix}"
}
`, context)
}

func testAccContactCenterInsightsAuthorizedView_basicUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "set" {
  location     = "us-central1"
  display_name = "tf-test-avs-%{random_suffix}"
}

resource "google_contact_center_insights_authorized_view" "default" {
  location            = "us-central1"
  authorized_view_set = google_contact_center_insights_authorized_view_set.set.authorized_view_set_id
  display_name        = "Updated Authorized View %{random_suffix}"
  conversation_filter = "agent_id=\"123\""
}
`, context)
}

func testAccContactCenterInsightsAuthorizedView_basicUpdateFilter(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "set" {
  location     = "us-central1"
  display_name = "tf-test-avs-%{random_suffix}"
}

resource "google_contact_center_insights_authorized_view" "default" {
  location            = "us-central1"
  authorized_view_set = google_contact_center_insights_authorized_view_set.set.authorized_view_set_id
  display_name        = "Updated Authorized View 2 %{random_suffix}"
  conversation_filter = "quality_metadata.agent_info.teams:\"support\""
}
`, context)
}

func testAccContactCenterInsightsAuthorizedView_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "set" {
  location               = "us-central1"
  authorized_view_set_id = "tf-test-avs-%{random_suffix}"
  display_name           = "tf-test-avs-%{random_suffix}"
}

resource "google_contact_center_insights_authorized_view" "default" {
  location            = "us-central1"
  authorized_view_set = google_contact_center_insights_authorized_view_set.set.authorized_view_set_id
  authorized_view_id  = "tf-test-av-%{random_suffix}"
  display_name        = "Full Authorized View %{random_suffix}"
  conversation_filter = "agent_id=\"123\""
}
`, context)
}

func testAccContactCenterInsightsAuthorizedView_fullUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_authorized_view_set" "set" {
  location               = "us-central1"
  authorized_view_set_id = "tf-test-avs-%{random_suffix}"
  display_name           = "tf-test-avs-%{random_suffix}"
}

resource "google_contact_center_insights_authorized_view" "default" {
  location            = "us-central1"
  authorized_view_set = google_contact_center_insights_authorized_view_set.set.authorized_view_set_id
  authorized_view_id  = "tf-test-av-%{random_suffix}"
  display_name        = "Full Authorized View Updated %{random_suffix}"
  conversation_filter = "quality_metadata.agent_info.teams:\"support\""
}
`, context)
}
