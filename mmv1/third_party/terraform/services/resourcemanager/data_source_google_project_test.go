package resourcemanager_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccDataSourceGoogleProject_basic(t *testing.T) {
	t.Parallel()
	org := envvar.GetTestOrgFromEnv(t)
	project := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckGoogleProjectConfig(project, org),
				Check: resource.ComposeTestCheckFunc(
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_project.project",
						"google_project.project",
						[]string{
							// Virtual fields
							"auto_create_network",
							"skip_delete",
							"deletion_policy",
						}),
				),
			},
		},
	})
}

func TestAccDataSourceGoogleProject_default(t *testing.T) {
	t.Parallel()
	project := envvar.GetTestProjectFromEnv()

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckGoogleProjectDefaultConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_project.default", "project_id", project),
					resource.TestCheckResourceAttrSet("data.google_project.default", "number"),
					resource.TestCheckResourceAttrSet("data.google_project.default", "name"),
					resource.TestCheckResourceAttrSet("data.google_project.default", "create_time"),
					resource.TestCheckResourceAttr("data.google_project.default", "lifecycle_state", "ACTIVE"),
					resource.TestCheckResourceAttrSet("data.google_project.default", "is_management_project"),
				),
			},
		},
	})
}

func testAccCheckGoogleProjectDefaultConfig() string {
	return `
data "google_project" "default" {
}
`
}

func testAccCheckGoogleProjectConfig(project, org string) string {
	return fmt.Sprintf(`
resource "google_project" "project" {
  project_id = "%s"
  name       = "%s"
  org_id     = "%s"
  deletion_policy = "DELETE"
  labels = {
    my-label = "my-label-value"
  }
}

data "google_project" "project" {
  project_id = google_project.project.project_id
}
`, project, project, org)
}
