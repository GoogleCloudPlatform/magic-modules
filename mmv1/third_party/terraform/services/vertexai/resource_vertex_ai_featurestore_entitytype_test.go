package vertexai_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/vertexai"
)

func TestAccVertexAIFeaturestoreEntitytype_offlineStorageTtlDays(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"name":          "tf_test_entitytype" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVertexAIFeaturestoreEntitytypeDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccVertexAIFeaturestoreEntitytype_offlineStorageTtlDaysOmitted(context),
			},
			{
				ResourceName:            "google_vertex_ai_featurestore_entitytype.entity",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "featurestore", "labels", "name", "terraform_labels"},
			},
			{
				Config: testAccVertexAIFeaturestoreEntitytype_offlineStorageTtlDaysSet(context, 30),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_featurestore_entitytype.entity", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_featurestore_entitytype.entity",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "featurestore", "labels", "name", "terraform_labels"},
			},
			{
				Config: testAccVertexAIFeaturestoreEntitytype_offlineStorageTtlDaysSet(context, 60),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_featurestore_entitytype.entity", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_vertex_ai_featurestore_entitytype.entity",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "featurestore", "labels", "name", "terraform_labels"},
			},
		},
	})
}

func testAccVertexAIFeaturestoreEntitytype_offlineStorageTtlDaysOmitted(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_featurestore" "featurestore" {
  name   = "%{name}"
  region = "us-central1"
  online_serving_config {
    fixed_node_count = 2
  }
}

resource "google_vertex_ai_featurestore_entitytype" "entity" {
  name         = "%{name}"
  description  = "test description"
  featurestore = google_vertex_ai_featurestore.featurestore.id
}
`, context)
}

func testAccVertexAIFeaturestoreEntitytype_offlineStorageTtlDaysSet(context map[string]interface{}, ttlDays int) string {
	ctx := map[string]interface{}{
		"name":                     context["name"],
		"random_suffix":            context["random_suffix"],
		"offline_storage_ttl_days": ttlDays,
	}
	return acctest.Nprintf(`
resource "google_vertex_ai_featurestore" "featurestore" {
  name   = "%{name}"
  region = "us-central1"
  online_serving_config {
    fixed_node_count = 2
  }
}

resource "google_vertex_ai_featurestore_entitytype" "entity" {
  name                     = "%{name}"
  description              = "test description"
  featurestore             = google_vertex_ai_featurestore.featurestore.id
  offline_storage_ttl_days = %{offline_storage_ttl_days}
}
`, ctx)
}
