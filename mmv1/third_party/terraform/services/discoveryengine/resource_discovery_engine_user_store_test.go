package discoveryengine_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/discoveryengine"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

// default_user_store is a project+location singleton with no create or delete
// API; extend this test rather than adding another parallel test on it.
func TestAccDiscoveryEngineUserStore_displayName(t *testing.T) {
	t.Parallel()

	suffix := acctest.RandString(t, 10)
	context := map[string]interface{}{
		"random_suffix": suffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineUserStore_minimal(),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:       "google_discovery_engine_user_store.basic",
				ImportState:        true,
				ExpectNonEmptyPlan: true,
				ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			},
			{
				Config: testAccDiscoveryEngineUserStore_displayNameBasic(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_user_store.basic", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("google_discovery_engine_user_store.basic", "display_name", "tf-test-user-store-"+suffix),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDiscoveryEngineUserStore_displayNameUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_user_store.basic", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("google_discovery_engine_user_store.basic", "display_name", "tf-test-user-store-updated-"+suffix),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDiscoveryEngineUserStore_displayNameCreate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_user_store.with_display_name", plancheck.ResourceActionCreate),
					},
				},
				Check: resource.TestCheckResourceAttr("google_discovery_engine_user_store.with_display_name", "display_name", "tf-test-user-store-created-"+suffix),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.with_display_name",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDiscoveryEngineUserStore_displayNameCreateEmpty(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_user_store.with_empty_display_name", plancheck.ResourceActionCreate),
					},
				},
				Check: resource.TestCheckResourceAttr("google_discovery_engine_user_store.with_empty_display_name", "display_name", ""),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.with_empty_display_name",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDiscoveryEngineUserStore_minimal() string {
	return `
resource "google_discovery_engine_user_store" "basic" {
  location = "global"
}
`
}

func testAccDiscoveryEngineUserStore_displayNameBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_user_store" "basic" {
  location     = "global"
  display_name = "tf-test-user-store-%{random_suffix}"
}
`, context)
}

func testAccDiscoveryEngineUserStore_displayNameUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_user_store" "basic" {
  location     = "global"
  display_name = "tf-test-user-store-updated-%{random_suffix}"
}
`, context)
}

func testAccDiscoveryEngineUserStore_displayNameCreate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_user_store" "with_display_name" {
  location     = "global"
  display_name = "tf-test-user-store-created-%{random_suffix}"
}
`, context)
}

func testAccDiscoveryEngineUserStore_displayNameCreateEmpty() string {
	return `
resource "google_discovery_engine_user_store" "with_empty_display_name" {
  location     = "global"
  display_name = ""
}
`
}

func TestAccDiscoveryEngineUserStore_discoveryengineUserstoreBasicExample_update(t *testing.T) {
	t.Skip("License Config creation has been deprecated at the project level for Gemini Enterprise")
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineUserStore_discoveryengineUserstoreBasicExample_basic(context),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDiscoveryEngineUserStore_discoveryengineUserstoreBasicExample_update(context),
			},
			{
				ResourceName:      "google_discovery_engine_user_store.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDiscoveryEngineUserStore_discoveryengineUserstoreBasicExample_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_license_config" "basic" {
  location = "global"
  license_config_id = "tf-test-license-config-id%{random_suffix}"
  license_count = 50
  subscription_tier = "SUBSCRIPTION_TIER_SEARCH_AND_ASSISTANT"
  start_date {
    year = 2099
    month = 1
    day = 1
  }
  end_date {
    year = 2100
    month = 1
    day = 1
  }
  subscription_term = "SUBSCRIPTION_TERM_ONE_YEAR"
}

data "google_project" "project" {}

resource "google_discovery_engine_user_store" "basic" {
  location = google_discovery_engine_license_config.basic.location
  default_license_config = "projects/${data.google_project.project.number}/locations/${google_discovery_engine_license_config.basic.location}/licenseConfigs/${google_discovery_engine_license_config.basic.license_config_id}"
  enable_license_auto_register = true
}
`, context)
}

func testAccDiscoveryEngineUserStore_discoveryengineUserstoreBasicExample_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_license_config" "basic" {
  location = "global"
  license_config_id = "tf-test-license-config-id%{random_suffix}"
  license_count = 50
  subscription_tier = "SUBSCRIPTION_TIER_SEARCH_AND_ASSISTANT"
  start_date {
    year = 2099
    month = 1
    day = 1
  }
  end_date {
    year = 2100
    month = 1
    day = 1
  }
  subscription_term = "SUBSCRIPTION_TERM_ONE_YEAR"
}

resource "google_discovery_engine_user_store" "basic" {
  location = google_discovery_engine_license_config.basic.location
}
`, context)
}
