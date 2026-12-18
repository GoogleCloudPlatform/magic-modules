// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package apihub_test

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccApihubVersion_deletionPolicy(t *testing.T) {
	t.Parallel()

	project := BootstrapApihubInstanceProject(t)
	apiID := BootstrapApihubApi(t)
	randomSuffix := acctest.RandString(t, 10)
	versionID := "tf-test-ver-del-" + randomSuffix

	context := map[string]interface{}{
		"project":    project,
		"location":   bootstrapApihubLocation,
		"api":        apiID,
		"version_id": versionID,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApihubVersionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApihubVersion_deletionPolicyBase(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_version.default", "deletion_policy", "DELETE"),
				),
			},
			{
				ResourceName:            "google_apihub_version.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api", "location", "version_id"},
			},
			{
				PreConfig: func() {
					testAccApihubVersionCreateSpec(t, project, apiID, versionID, "spec-1")
				},
				Config: testAccApihubVersion_deletionPolicyValue(context, "PREVENT"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_version.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_version.default", "deletion_policy", "PREVENT"),
				),
			},
			{
				Config:      testAccApihubVersion_deletionPolicyValue(context, "PREVENT"),
				Destroy:     true,
				ExpectError: regexp.MustCompile("cannot destroy"),
			},
			{
				Config: testAccApihubVersion_deletionPolicyValue(context, "DELETE"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_version.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config:      testAccApihubVersion_deletionPolicyValue(context, "DELETE"),
				Destroy:     true,
				ExpectError: regexp.MustCompile("has nested resources"),
			},
			{
				Config: testAccApihubVersion_deletionPolicyValue(context, "ABANDON"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_version.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config:  testAccApihubVersion_deletionPolicyValue(context, "ABANDON"),
				Destroy: true,
			},
			{
				Config:             testAccApihubVersion_deletionPolicyValue(context, "FORCE"),
				ResourceName:       "google_apihub_version.default",
				ImportState:        true,
				ImportStateId:      fmt.Sprintf("projects/%s/locations/%s/apis/%s/versions/%s", project, bootstrapApihubLocation, apiID, versionID),
				ImportStatePersist: true,
			},
			{
				Config: testAccApihubVersion_deletionPolicyValue(context, "FORCE"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_version.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_version.default", "deletion_policy", "FORCE"),
				),
			},
			{
				ResourceName:            "google_apihub_version.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api", "deletion_policy", "location", "version_id"},
			},
		},
	})
}

func testAccApihubVersionCreateSpec(t *testing.T, project, apiID, versionID, specID string) {
	t.Helper()

	config := acctest.GoogleProviderConfig(t)
	url := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions/%s/specs?specId=%s",
		transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation, apiID, versionID, specID)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    url,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"displayName": "Child Spec",
			"sourceUri":   "https://example.com/v1/openapi.yaml",
			"specType": map[string]interface{}{
				"enumValues": map[string]interface{}{
					"values": []map[string]interface{}{
						{"id": "openapi"},
					},
				},
			},
		},
		Timeout: 2 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Error creating API Hub spec %s for version %s/%s: %s", specID, apiID, versionID, err)
	}
}

func testAccApihubVersion_deletionPolicyBase(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_version" "default" {
  project      = "%{project}"
  location     = "%{location}"
  api          = "%{api}"
  version_id   = "%{version_id}"
  display_name = "Version With Spec"
}
`, context)
}

func testAccApihubVersion_deletionPolicyValue(context map[string]interface{}, policy string) string {
	ctx := map[string]interface{}{
		"project":         context["project"],
		"location":        context["location"],
		"api":             context["api"],
		"version_id":      context["version_id"],
		"deletion_policy": policy,
	}
	return acctest.Nprintf(`
resource "google_apihub_version" "default" {
  project         = "%{project}"
  location        = "%{location}"
  api             = "%{api}"
  version_id      = "%{version_id}"
  display_name    = "Version With Spec"
  deletion_policy = "%{deletion_policy}"
}
`, ctx)
}
