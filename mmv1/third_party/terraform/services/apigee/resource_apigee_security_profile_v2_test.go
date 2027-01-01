package apigee_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apigee"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apihub"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccApigeeSecurityProfileV2_apihub(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	projectID := "tf-test-apihub-" + randomSuffix
	orgID := "organizations/" + projectID
	profileID := "tf-test-my-apihub-profile" + randomSuffix
	importID := fmt.Sprintf("%s/securityProfilesV2/%s/API_HUB", orgID, profileID)

	context := map[string]interface{}{
		"org_id":          envvar.GetTestOrgFromEnv(t),
		"billing_account": envvar.GetTestBillingAccountFromEnv(t),
		"project_id":      projectID,
		"profile_id":      profileID,
		"random_suffix":   randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {},
		},
		CheckDestroy: testAccCheckApigeeSecurityProfileV2DestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApigeeSecurityProfileV2_apihub(context),
			},
			{
				ResourceName:            "google_apigee_security_profile_v2.security_profile_v2",
				ImportState:             true,
				ImportStateId:           importID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"org_id", "profile_id"},
			},
			{
				Config: testAccApigeeSecurityProfileV2_apihubUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apigee_security_profile_v2.security_profile_v2", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_apigee_security_profile_v2.security_profile_v2",
				ImportState:             true,
				ImportStateId:           importID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"org_id", "profile_id"},
			},
		},
	})
}

func testAccApigeeSecurityProfileV2_apihubPrereqs() string {
	return `
resource "google_project" "project" {
  project_id      = "%{project_id}"
  name            = "%{project_id}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "time_sleep" "wait_60_seconds" {
  create_duration = "60s"
  depends_on      = [google_project.project]
}

resource "google_project_service" "apihub_service" {
  project            = google_project.project.project_id
  service            = "apihub.googleapis.com"
  disable_on_destroy = false
  depends_on         = [time_sleep.wait_60_seconds]
}

resource "google_project_service" "apigee_service" {
  project            = google_project.project.project_id
  service            = "apigee.googleapis.com"
  disable_on_destroy = false
  depends_on         = [google_project_service.apihub_service]
}

resource "google_apihub_host_project_registration" "host_project_registration" {
  project                      = google_project.project.project_id
  location                     = "us-central1"
  host_project_registration_id = google_project.project.project_id
  gcp_project                  = "projects/${google_project.project.project_id}"

  depends_on = [google_project_service.apigee_service]
}

resource "google_apihub_api_hub_instance" "apihub_instance" {
  project  = google_project.project.project_id
  location = "us-central1"

  config {
    disable_search = true
  }

  timeouts {
    create = "60m"
  }

  depends_on = [google_apihub_host_project_registration.host_project_registration]
}

resource "google_apihub_plugin_instance" "plugin_instance" {
  project            = google_project.project.project_id
  location           = "us-central1"
  plugin             = "system-edge-public-cloud"
  plugin_instance_id = "tf-test-edge-%{random_suffix}"
  display_name       = "Test Edge Public Cloud Plugin Instance"
  source_project_id  = "tf-test-edge-org-%{random_suffix}"

  actions {
    action_id = "sync-metadata"
  }

  actions {
    action_id = "sync-runtime-data"
  }

  depends_on = [google_apihub_api_hub_instance.apihub_instance]
}

resource "google_apihub_addon" "advanced_api_security" {
  project  = google_project.project.project_id
  location = "us-central1"
  addon_id = "system-advanced-api-security"

  config {
    gateway_plugin_addon_config {
      gateway_plugin_configs {
        plugin_instance = google_apihub_plugin_instance.plugin_instance.id
        apigee_edge_config {
          environment_filter {
            all_environments = false
            environments     = ["test"]
          }
        }
      }
    }
  }
}

resource "time_sleep" "wait_addon_ready" {
  create_duration = "60s"
  depends_on      = [google_apihub_addon.advanced_api_security]
}
`
}

func testAccApigeeSecurityProfileV2_apihub(context map[string]interface{}) string {
	return acctest.Nprintf(testAccApigeeSecurityProfileV2_apihubPrereqs()+`
resource "google_apigee_security_profile_v2" "security_profile_v2" {
  org_id               = "organizations/${google_project.project.project_id}"
  profile_id           = "%{profile_id}"
  description          = "API Hub security profile"
  risk_assessment_type = "API_HUB"

  profile_assessment_configs {
    assessment = "auth-policies-check"
    weight     = "MAJOR"
    include {
      gateway_types = ["APIGEE_X", "APIGEE_EDGE"]
    }
  }

  profile_assessment_configs {
    assessment = "mediation-policies-check"
    weight     = "MODERATE"
    include {
      gateway_types = ["APIGEE_X"]
    }
  }

  depends_on = [
    time_sleep.wait_addon_ready,
  ]
}
`, context)
}

func testAccApigeeSecurityProfileV2_apihubUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(testAccApigeeSecurityProfileV2_apihubPrereqs()+`
resource "google_apigee_security_profile_v2" "security_profile_v2" {
  org_id               = "organizations/${google_project.project.project_id}"
  profile_id           = "%{profile_id}"
  description          = "Updated API Hub security profile"
  risk_assessment_type = "API_HUB"

  profile_assessment_configs {
    assessment = "auth-policies-check"
    weight     = "MINOR"
    include {
      gateway_types = ["APIGEE_X", "APIGEE_HYBRID", "APIGEE_OPDK"]
    }
  }

  profile_assessment_configs {
    assessment = "threat-policies-check"
    weight     = "MODERATE"
    include {
      gateway_types = ["APIGEE_EDGE"]
    }
  }

  depends_on = [
    time_sleep.wait_addon_ready,
  ]
}
`, context)
}
