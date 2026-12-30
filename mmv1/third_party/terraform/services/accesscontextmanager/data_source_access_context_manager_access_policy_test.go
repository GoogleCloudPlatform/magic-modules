package accesscontextmanager_test

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/accesscontextmanager"
)

func testAccDataSourceAccessContextManagerServicePerimeter_basicTest(t *testing.T) {

	org := envvar.GetTestOrgTargetFromEnv(t)
	policyTitle := "my title"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccAccessContextManagerServicePerimeterDataSource_basic(org, policyTitle),
				Check: resource.ComposeTestCheckFunc(
					acctest.CheckDataSourceStateMatchesResourceState("data.google_access_context_manager_access_policy.policy", "google_access_context_manager_access_policy.policy"),
				),
			},
		},
	})
}

func testAccAccessContextManagerServicePerimeterDataSource_basic(org, policyTitle string) string {
	return acctest.Nprintf(`
resource "google_access_context_manager_access_policy" "policy" {
  parent = "organizations/%{org}"
  title  = "%{policyTitle}"
}

data "google_access_context_manager_access_policy" "policy" {
  parent = "organizations/%{org}"
  depends_on = [ google_access_context_manager_access_policy.policy ]
}
`, map[string]interface{}{"org": org, "policyTitle": policyTitle})
}

func testAccDataSourceAccessContextManagerServicePerimeter_scopedPolicyTest(t *testing.T) {
	if os.Getenv("GOOGLE_ACM_SCOPED_POLICIES_ENABLED") == "" {
		t.Skip("GOOGLE_ACM_SCOPED_POLICIES_ENABLED is not set; skipping test that requires a scoped AccessPolicy")
	}

	org := envvar.GetTestOrgTargetFromEnv(t)
	projectSuffix := acctest.RandString(t, 10)
	policyTitle := "my title"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccAccessContextManagerServicePerimeterDataSource_scopedPolicy(org, projectSuffix, policyTitle),
				Check: resource.ComposeTestCheckFunc(
					acctest.CheckDataSourceStateMatchesResourceState("data.google_access_context_manager_access_policy.policy", "google_access_context_manager_access_policy.policy"),
				),
			},
		},
	})
}

func testAccAccessContextManagerServicePerimeterDataSource_scopedPolicy(org, projectSuffix, policyTitle string) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test-acm-%{projectSuffix}"
  name            = "tf-test-acm-%{projectSuffix}"
  org_id          = "%{org}"
  deletion_policy = "DELETE"
}

resource "google_access_context_manager_access_policy" "policy" {
  parent = "organizations/%{org}"
  title  = "%{policyTitle}"
  scopes = ["projects/${google_project.project.number}"]
}

data "google_access_context_manager_access_policy" "policy" {
  parent = "organizations/%{org}"
  scopes = ["projects/${google_project.project.number}"]
  depends_on = [ google_access_context_manager_access_policy.policy ]
}
`, map[string]interface{}{"org": org, "policyTitle": policyTitle, "projectSuffix": projectSuffix})
}
