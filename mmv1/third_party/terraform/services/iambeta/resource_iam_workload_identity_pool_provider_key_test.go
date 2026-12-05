package iambeta_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/iambeta"
)

func TestAccIAMBetaWorkloadIdentityPoolProviderKey_replaceAndDestroy(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"key_id_prefix": "tf-test-key1-",
		"key_spec":      "RSA_2048",
	}
	contextReplace := map[string]interface{}{
		"random_suffix": context["random_suffix"],
		"key_id_prefix": "tf-test-key2-",
		"key_spec":      "RSA_3072",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckIAMBetaWorkloadIdentityPoolProviderKeyDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIAMBetaWorkloadIdentityPoolProviderKey_config(context),
			},
			{
				ResourceName:      "google_iam_workload_identity_pool_provider_key.example",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccIAMBetaWorkloadIdentityPoolProviderKey_config(contextReplace),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_iam_workload_identity_pool_provider_key.example", plancheck.ResourceActionReplace),
					},
				},
			},
			{
				ResourceName:      "google_iam_workload_identity_pool_provider_key.example",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccIAMBetaWorkloadIdentityPoolProviderKey_destroy(context),
			},
		},
	})
}

func testAccIAMBetaWorkloadIdentityPoolProviderKey_config(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_iam_workload_identity_pool" "pool" {
  workload_identity_pool_id = "tf-test-pool-%{random_suffix}"
}

resource "google_iam_workload_identity_pool_provider" "provider" {
  workload_identity_pool_id          = google_iam_workload_identity_pool.pool.workload_identity_pool_id
  workload_identity_pool_provider_id = "tf-test-prvdr-%{random_suffix}"
  attribute_mapping = {
    "google.subject" = "assertion.sub"
  }
  saml {
    idp_metadata_xml = file("test-fixtures/metadata.xml")
  }
}

resource "google_iam_workload_identity_pool_provider_key" "example" {
  workload_identity_pool_id              = google_iam_workload_identity_pool.pool.workload_identity_pool_id
  workload_identity_pool_provider_id     = google_iam_workload_identity_pool_provider.provider.workload_identity_pool_provider_id
  workload_identity_pool_provider_key_id = "%{key_id_prefix}%{random_suffix}"
  key_data {
    key_spec = "%{key_spec}"
  }
  use = "ENCRYPTION"
}
`, context)
}

func testAccIAMBetaWorkloadIdentityPoolProviderKey_destroy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_iam_workload_identity_pool" "pool" {
  workload_identity_pool_id = "tf-test-pool-%{random_suffix}"
}

resource "google_iam_workload_identity_pool_provider" "provider" {
  workload_identity_pool_id          = google_iam_workload_identity_pool.pool.workload_identity_pool_id
  workload_identity_pool_provider_id = "tf-test-prvdr-%{random_suffix}"
  attribute_mapping = {
    "google.subject" = "assertion.sub"
  }
  saml {
    idp_metadata_xml = file("test-fixtures/metadata.xml")
  }
}
`, context)
}
