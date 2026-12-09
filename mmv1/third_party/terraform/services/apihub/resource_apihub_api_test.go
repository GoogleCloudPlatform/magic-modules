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

func TestAccApihubApi_selectedVersionAndDeletionPolicy(t *testing.T) {
	t.Parallel()

	project := BootstrapApihubInstanceProject(t)
	randomSuffix := acctest.RandString(t, 10)
	apiID := "tf-test-api-ver-" + randomSuffix

	context := map[string]interface{}{
		"project":  project,
		"location": bootstrapApihubLocation,
		"api_id":   apiID,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApihubApiDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApihubApi_selectedVersionBase(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_api.default", "deletion_policy", "DELETE"),
				),
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "location"},
			},
			{
				PreConfig: func() {
					testAccApihubApiCreateVersion(t, project, apiID, "version-1", "Version 1")
					testAccApihubApiCreateVersion(t, project, apiID, "version-2", "Version 2")
				},
				Config: testAccApihubApi_selectedVersionPrevent(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_api.default", "deletion_policy", "PREVENT"),
				),
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "deletion_policy", "location"},
			},
			{
				Config:      testAccApihubApi_selectedVersionPrevent(context),
				Destroy:     true,
				ExpectError: regexp.MustCompile("cannot destroy"),
			},
			{
				Config: testAccApihubApi_selectedVersionUpdateDelete(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_api.default", "deletion_policy", "DELETE"),
				),
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "location"},
			},
			{
				Config:      testAccApihubApi_selectedVersionUpdateDelete(context),
				Destroy:     true,
				ExpectError: regexp.MustCompile("has nested resources"),
			},
			{
				Config: testAccApihubApi_deletionPolicyAbandon(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_api.default", "deletion_policy", "ABANDON"),
				),
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "deletion_policy", "location"},
			},
			{
				Config:  testAccApihubApi_deletionPolicyAbandon(context),
				Destroy: true,
			},
			{
				Config:             testAccApihubApi_deletionPolicyForce(context),
				ResourceName:       "google_apihub_api.default",
				ImportState:        true,
				ImportStateId:      fmt.Sprintf("projects/%s/locations/%s/apis/%s", project, bootstrapApihubLocation, apiID),
				ImportStatePersist: true,
			},
			{
				Config: testAccApihubApi_deletionPolicyForce(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_api.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apihub_api.default", "deletion_policy", "FORCE"),
				),
			},
			{
				ResourceName:            "google_apihub_api.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_id", "deletion_policy", "location"},
			},
		},
	})
}

func testAccApihubApiCreateVersion(t *testing.T, project, apiID, versionID, displayName string) {
	t.Helper()

	config := acctest.GoogleProviderConfig(t)
	url := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions?versionId=%s",
		transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation, apiID, versionID)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    url,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"displayName": displayName,
		},
		Timeout: 2 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Error creating API Hub version %s for API %s: %s", versionID, apiID, err)
	}
}

func testAccApihubApi_selectedVersionBase(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project      = "%{project}"
  location     = "%{location}"
  api_id       = "%{api_id}"
  display_name = "API With Versions"
}
`, context)
}

func testAccApihubApi_selectedVersionPrevent(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project          = "%{project}"
  location         = "%{location}"
  api_id           = "%{api_id}"
  display_name     = "API With Versions"
  selected_version = "projects/%{project}/locations/%{location}/apis/%{api_id}/versions/version-1"
  deletion_policy  = "PREVENT"
}
`, context)
}

func testAccApihubApi_selectedVersionUpdateDelete(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project          = "%{project}"
  location         = "%{location}"
  api_id           = "%{api_id}"
  display_name     = "API With Versions"
  selected_version = "projects/%{project}/locations/%{location}/apis/%{api_id}/versions/version-2"
  deletion_policy  = "DELETE"
}
`, context)
}

func testAccApihubApi_deletionPolicyAbandon(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project         = "%{project}"
  location        = "%{location}"
  api_id          = "%{api_id}"
  display_name    = "API With Versions"
  deletion_policy = "ABANDON"
}
`, context)
}

func testAccApihubApi_deletionPolicyForce(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_api" "default" {
  project         = "%{project}"
  location        = "%{location}"
  api_id          = "%{api_id}"
  display_name    = "API With Versions"
  deletion_policy = "FORCE"
}
`, context)
}
