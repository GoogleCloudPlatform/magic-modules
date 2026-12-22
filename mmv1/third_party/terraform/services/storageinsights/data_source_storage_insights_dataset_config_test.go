package storageinsights_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storageinsights"
)

func TestAccDataSourceGoogleStorageInsightsDatasetConfig_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckStorageInsightsDatasetConfigDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceGoogleStorageInsightsDatasetConfig_basic(context),
				Check: resource.ComposeTestCheckFunc(
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_storage_insights_dataset_config.default",
						"google_storage_insights_dataset_config.default",
						[]string{"link_dataset"},
					),
					resource.TestCheckResourceAttr("data.google_storage_insights_dataset_config.default", "labels.env", "test"),
					resource.TestCheckResourceAttr("data.google_storage_insights_dataset_config.default", "terraform_labels.env", "test"),
					resource.TestCheckResourceAttr("data.google_storage_insights_dataset_config.default", "effective_labels.env", "test"),
				),
			},
		},
	})
}

func testAccDataSourceGoogleStorageInsightsDatasetConfig_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_insights_dataset_config" "default" {
  location              = "us-central1"
  dataset_config_id     = "tf_test_ds_%{random_suffix}"
  retention_period_days = 1
  source_projects {
    project_numbers = ["123"]
  }
  identity {
    type = "IDENTITY_TYPE_PER_CONFIG"
  }
  labels = {
    env = "test"
  }
}

data "google_storage_insights_dataset_config" "default" {
  project           = google_storage_insights_dataset_config.default.project
  location          = google_storage_insights_dataset_config.default.location
  dataset_config_id = google_storage_insights_dataset_config.default.dataset_config_id
}
`, context)
}
