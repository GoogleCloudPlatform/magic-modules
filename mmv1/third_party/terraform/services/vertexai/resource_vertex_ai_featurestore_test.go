package vertexai_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
)

func TestAccVertexAIFeaturestore_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVertexAIFeaturestoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccVertexAIFeaturestore_basic(context),
			},
			{
				ResourceName:            "google_vertex_ai_featurestore.featurestore",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "force_destroy", "labels", "name", "region", "terraform_labels"},
			},
			{
				Config: testAccVertexAIFeaturestore_withFields(context),
			},
			{
				ResourceName:            "google_vertex_ai_featurestore.featurestore",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "force_destroy", "labels", "name", "region", "terraform_labels"},
			},
			{
				Config: testAccVertexAIFeaturestore_updatedFields(context),
			},
			{
				ResourceName:            "google_vertex_ai_featurestore.featurestore",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"etag", "force_destroy", "labels", "name", "region", "terraform_labels"},
			},
		},
	})
}

func testAccVertexAIFeaturestore_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_featurestore" "featurestore" {
  name   = "tf_test_featurestore_%{random_suffix}"
  region = "us-central1"
  labels = {
    foo = "bar"
  }
  online_serving_config {
    scaling {
      min_node_count = 2
      max_node_count = 10
    }
  }
  force_destroy = true
}
`, context)
}

func testAccVertexAIFeaturestore_withFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_featurestore" "featurestore" {
  name   = "tf_test_featurestore_%{random_suffix}"
  region = "us-central1"
  labels = {
    foo = "bar"
  }
  online_serving_config {
    scaling {
      min_node_count         = 2
      max_node_count         = 10
      cpu_utilization_target = 60
    }
  }
  online_storage_ttl_days = 30
  force_destroy           = true
}
`, context)
}

func testAccVertexAIFeaturestore_updatedFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_featurestore" "featurestore" {
  name   = "tf_test_featurestore_%{random_suffix}"
  region = "us-central1"
  labels = {
    foo = "updated"
  }
  online_serving_config {
    scaling {
      min_node_count         = 2
      max_node_count         = 10
      cpu_utilization_target = 70
    }
  }
  online_storage_ttl_days = 60
  force_destroy           = true
}
`, context)
}
