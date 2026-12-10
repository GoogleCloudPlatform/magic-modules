package storage_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storage"
)

func TestAccStorageBucketAccessControl_update(t *testing.T) {
	t.Parallel()

	bucketName := acctest.TestBucketName(t)
	context := map[string]interface{}{
		"bucket_name":       bucketName,
		"default_role":      "READER",
		"project_team_role": "READER",
	}
	contextUpdate := map[string]interface{}{
		"bucket_name":       bucketName,
		"default_role":      "OWNER",
		"project_team_role": "WRITER",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckStorageBucketAccessControlDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleStorageBucketAccessControlBasic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair("google_storage_bucket_access_control.project_team", "project_team.0.project_number", "data.google_project.project", "number"),
					resource.TestCheckResourceAttr("google_storage_bucket_access_control.project_team", "project_team.0.team", "viewers"),
				),
			},
			{
				ResourceName:      "google_storage_bucket_access_control.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "google_storage_bucket_access_control.project_team",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testGoogleStorageBucketAccessControlBasic(contextUpdate),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_storage_bucket_access_control.default", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("google_storage_bucket_access_control.project_team", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair("google_storage_bucket_access_control.project_team", "project_team.0.project_number", "data.google_project.project", "number"),
					resource.TestCheckResourceAttr("google_storage_bucket_access_control.project_team", "project_team.0.team", "viewers"),
				),
			},
			{
				ResourceName:      "google_storage_bucket_access_control.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "google_storage_bucket_access_control.project_team",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testGoogleStorageBucketAccessControlBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_storage_bucket" "bucket" {
  name     = "%{bucket_name}"
  location = "US"
}

resource "google_storage_bucket_access_control" "default" {
  bucket = google_storage_bucket.bucket.name
  role   = "%{default_role}"
  entity = "allUsers"
}

resource "google_storage_bucket_access_control" "project_team" {
  bucket = google_storage_bucket.bucket.name
  role   = "%{project_team_role}"
  entity = "project-viewers-${data.google_project.project.number}"
}
`, context)
}
