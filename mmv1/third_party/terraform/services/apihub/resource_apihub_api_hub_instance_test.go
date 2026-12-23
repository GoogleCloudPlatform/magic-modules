// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package apihub_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apihub"
)

func TestAccApihubApiHubInstance_agentRegistrySyncConfigUpdate(t *testing.T) {
	project, instanceID := BootstrapApihubInstance(t)

	context := map[string]interface{}{
		"project":     project,
		"location":    bootstrapApihubLocation,
		"instance_id": instanceID,
		"disabled":    true,
	}
	contextDisableFalse := map[string]interface{}{
		"project":     project,
		"location":    bootstrapApihubLocation,
		"instance_id": instanceID,
		"disabled":    false,
	}
	contextUnset := map[string]interface{}{
		"project":     project,
		"location":    bootstrapApihubLocation,
		"instance_id": instanceID,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApihubApiHubInstance_agentRegistrySyncConfigImport(context),
			},
			{
				ResourceName:      "google_apihub_api_hub_instance.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccApihubApiHubInstance_agentRegistrySyncConfig(contextDisableFalse),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api_hub_instance.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_apihub_api_hub_instance.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccApihubApiHubInstance_agentRegistrySyncConfig(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api_hub_instance.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_apihub_api_hub_instance.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccApihubApiHubInstance_agentRegistrySyncConfigUnset(contextUnset),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api_hub_instance.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_apihub_api_hub_instance.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccApihubApiHubInstance_agentRegistrySyncConfigImport(context map[string]interface{}) string {
	return acctest.Nprintf(`
import {
  to = google_apihub_api_hub_instance.default
  id = "projects/%{project}/locations/%{location}/apiHubInstances/%{instance_id}"
}

resource "google_apihub_api_hub_instance" "default" {
  project             = "%{project}"
  location            = "%{location}"
  api_hub_instance_id = "%{instance_id}"

  config {
    disable_search = true
    agent_registry_sync_config {
      disabled = %{disabled}
    }
  }
}
`, context)
}

func testAccApihubApiHubInstance_agentRegistrySyncConfig(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api_hub_instance" "default" {
  project             = "%{project}"
  location            = "%{location}"
  api_hub_instance_id = "%{instance_id}"

  config {
    disable_search = true
    agent_registry_sync_config {
      disabled = %{disabled}
    }
  }
}
`, context)
}

func testAccApihubApiHubInstance_agentRegistrySyncConfigUnset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api_hub_instance" "default" {
  project             = "%{project}"
  location            = "%{location}"
  api_hub_instance_id = "%{instance_id}"

  config {
    disable_search = true
  }
}
`, context)
}
