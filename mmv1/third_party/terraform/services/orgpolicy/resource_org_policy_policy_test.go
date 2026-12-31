package orgpolicy_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/orgpolicy"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccOrgPolicyPolicy_EnforceParameterizedMCPolicy(t *testing.T) {
	// Skip this test as no constraints yet launched in production, verified functionality with manual testing.
	t.Skip()
	t.Parallel()

	context := map[string]interface{}{
		"org_id":        envvar.GetTestOrgTargetFromEnv(t),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckOrgPolicyPolicyDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccOrgPolicyPolicy_EnforceParameterizedMCPolicy(context),
			},
			{
				ResourceName:            "google_org_policy_policy.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "spec.0.rules.0.condition.0.expression"},
			},
		},
	})
}
func testAccOrgPolicyPolicy_EnforceParameterizedMCPolicy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_org_policy_policy" "primary" {
  name   = "projects/${google_project.basic.name}/policies/essentialcontacts.managed.allowedContactDomains"
  parent = "projects/${google_project.basic.name}"

  spec {
    rules {
      enforce = "TRUE"
      parameters = "{\"allowedDomains\": [\"@google.com\"]}"
    }
  }
}

resource "google_project" "basic" {
  project_id = "tf-test-id%{random_suffix}"
  name       = "tf-test-id%{random_suffix}"
  org_id     = "%{org_id}"
  deletion_policy = "DELETE"
}


`, context)
}

func TestAccOrgPolicyPolicy_EnforceParameterizedMCDryRunPolicy(t *testing.T) {
	// Skip this test as no constraints yet launched in production, verified functionality with manual testing.
	t.Skip()
	t.Parallel()

	context := map[string]interface{}{
		"org_id":        envvar.GetTestOrgTargetFromEnv(t),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckOrgPolicyPolicyDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccOrgPolicyPolicy_EnforceParameterizedMCDryRunPolicy(context),
			},
			{
				ResourceName:            "google_org_policy_policy.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "spec.0.rules.0.condition.0.expression"},
			},
		},
	})
}
func testAccOrgPolicyPolicy_EnforceParameterizedMCDryRunPolicy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_org_policy_policy" "primary" {
  name   = "projects/${google_project.basic.name}/policies/essentialcontacts.managed.allowedContactDomains"
  parent = "projects/${google_project.basic.name}"

  dry_run_spec {
    rules {
      enforce = "TRUE"
      parameters = "{\"allowedDomains\": [\"@google.com\"]}"
    }
  }
}

resource "google_project" "basic" {
  project_id = "tf-test-id%{random_suffix}"
  name       = "tf-test-id%{random_suffix}"
  org_id     = "%{org_id}"
  deletion_policy = "DELETE"
}


`, context)
}
