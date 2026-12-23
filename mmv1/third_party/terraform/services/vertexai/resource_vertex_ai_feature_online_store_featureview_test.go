package vertexai_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/bigquery"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/vertexai"
)

func TestAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_updated(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVertexAIFeatureOnlineStoreFeatureviewDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_agent_type", "SERVICE_AGENT_TYPE_PROJECT"),
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_account_email", ""),
				),
			},
			{
				ResourceName:      "google_vertex_ai_feature_online_store_featureview.featureview",
				ImportState:       true,
				ImportStateVerify: true,
				// service_agent_type is ignore_read because the API does not reliably return the updated value on GET.
				ImportStateVerifyIgnore: []string{"name", "etag", "feature_online_store", "labels", "terraform_labels", "service_agent_type"},
			},
			{
				// Unset service_agent_type in-place from SERVICE_AGENT_TYPE_PROJECT.
				Config: testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_unsetServiceAgentType(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_feature_online_store_featureview.featureview", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_agent_type", ""),
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_account_email", ""),
				),
			},
			{
				ResourceName:      "google_vertex_ai_feature_online_store_featureview.featureview",
				ImportState:       true,
				ImportStateVerify: true,
				// service_agent_type is ignore_read because the API does not reliably return the updated value on GET.
				ImportStateVerifyIgnore: []string{"name", "etag", "feature_online_store", "labels", "terraform_labels", "service_agent_type"},
			},
			{
				// Re-set service_agent_type to SERVICE_AGENT_TYPE_PROJECT in-place before upgrading to SERVICE_AGENT_TYPE_FEATURE_VIEW.
				Config: testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_basic(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_feature_online_store_featureview.featureview", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_agent_type", "SERVICE_AGENT_TYPE_PROJECT"),
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_account_email", ""),
				),
			},
			{
				ResourceName:      "google_vertex_ai_feature_online_store_featureview.featureview",
				ImportState:       true,
				ImportStateVerify: true,
				// service_agent_type is ignore_read because the API does not reliably return the updated value on GET.
				ImportStateVerifyIgnore: []string{"name", "etag", "feature_online_store", "labels", "terraform_labels", "service_agent_type"},
			},
			{
				Config: testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_feature_online_store_featureview.featureview", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_vertex_ai_feature_online_store_featureview.featureview", "service_agent_type", "SERVICE_AGENT_TYPE_FEATURE_VIEW"),
					resource.TestCheckResourceAttrSet("google_vertex_ai_feature_online_store_featureview.featureview", "service_account_email"),
				),
			},
			{
				ResourceName:      "google_vertex_ai_feature_online_store_featureview.featureview",
				ImportState:       true,
				ImportStateVerify: true,
				// service_agent_type is ignore_read because the API does not reliably return the updated value on GET.
				ImportStateVerifyIgnore: []string{"name", "feature_online_store", "labels", "terraform_labels", "service_agent_type"},
			},
			{
				// Reverting from SERVICE_AGENT_TYPE_FEATURE_VIEW to SERVICE_AGENT_TYPE_PROJECT must force replacement.
				Config:             testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_basic(context),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_feature_online_store_featureview.featureview", plancheck.ResourceActionReplace),
					},
				},
			},
		},
	})
}

func testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_vertex_ai_feature_online_store" "featureonlinestore" {
    name = "tf_test_featureonlinestore%{random_suffix}"
    labels = {
      foo = "bar"
    }
    region = "us-central1"
    bigtable {
      auto_scaling {
        min_node_count         = 1
        max_node_count         = 2
        cpu_utilization_target = 80
      }
    }
  }
  
  resource "google_bigquery_dataset" "tf-test-dataset" {
  
    dataset_id    = "tf_test_dataset1_featureview%{random_suffix}"
    friendly_name = "test"
    description   = "This is a test description"
    location      = "US"
  }
  
  resource "google_bigquery_table" "tf-test-table" {
    deletion_protection = false
  
    dataset_id = google_bigquery_dataset.tf-test-dataset.dataset_id
    table_id   = "tf_test_bq_table%{random_suffix}"
    schema     = <<EOF
      [
      {
        "name": "entity_id",
        "mode": "NULLABLE",
        "type": "STRING",
        "description": "Test default entity_id"
      },
        {
        "name": "test_entity_column",
        "mode": "NULLABLE",
        "type": "STRING",
        "description": "test secondary entity column"
      },
      {
        "name": "feature_timestamp",
        "mode": "NULLABLE",
        "type": "TIMESTAMP",
        "description": "Default timestamp value"
      }
    ]
    EOF
  }
  
  resource "google_vertex_ai_feature_online_store_featureview" "featureview" {
    name               = "tf_test_fv%{random_suffix}"
    region             = "us-central1"
    service_agent_type = "SERVICE_AGENT_TYPE_PROJECT"
    labels = {
      foo = "bar"
    }
    feature_online_store = google_vertex_ai_feature_online_store.featureonlinestore.name
    sync_config {
      cron = "0 0 * * *"
    }
    big_query_source {
      uri               = "bq://${google_bigquery_table.tf-test-table.project}.${google_bigquery_table.tf-test-table.dataset_id}.${google_bigquery_table.tf-test-table.table_id}"
      entity_id_columns = ["test_entity_column"]
  
    }
  }
  
  data "google_project" "project" {
    provider = google
  }  
`, context)
}

func testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_unsetServiceAgentType(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_vertex_ai_feature_online_store" "featureonlinestore" {
    name = "tf_test_featureonlinestore%{random_suffix}"
    labels = {
      foo = "bar"
    }
    region = "us-central1"
    bigtable {
      auto_scaling {
        min_node_count         = 1
        max_node_count         = 2
        cpu_utilization_target = 80
      }
    }
  }
  
  resource "google_bigquery_dataset" "tf-test-dataset" {
  
    dataset_id    = "tf_test_dataset1_featureview%{random_suffix}"
    friendly_name = "test"
    description   = "This is a test description"
    location      = "US"
  }
  
  resource "google_bigquery_table" "tf-test-table" {
    deletion_protection = false
  
    dataset_id = google_bigquery_dataset.tf-test-dataset.dataset_id
    table_id   = "tf_test_bq_table%{random_suffix}"
    schema     = <<EOF
      [
      {
        "name": "entity_id",
        "mode": "NULLABLE",
        "type": "STRING",
        "description": "Test default entity_id"
      },
        {
        "name": "test_entity_column",
        "mode": "NULLABLE",
        "type": "STRING",
        "description": "test secondary entity column"
      },
      {
        "name": "feature_timestamp",
        "mode": "NULLABLE",
        "type": "TIMESTAMP",
        "description": "Default timestamp value"
      }
    ]
    EOF
  }
  
  resource "google_vertex_ai_feature_online_store_featureview" "featureview" {
    name   = "tf_test_fv%{random_suffix}"
    region = "us-central1"
    labels = {
      foo = "bar"
    }
    feature_online_store = google_vertex_ai_feature_online_store.featureonlinestore.name
    sync_config {
      cron = "0 0 * * *"
    }
    big_query_source {
      uri               = "bq://${google_bigquery_table.tf-test-table.project}.${google_bigquery_table.tf-test-table.dataset_id}.${google_bigquery_table.tf-test-table.table_id}"
      entity_id_columns = ["test_entity_column"]
    }
  }
  
  data "google_project" "project" {
    provider = google
  }  
`, context)
}

func testAccVertexAIFeatureOnlineStoreFeatureview_vertexAiFeatureonlinestoreFeatureview_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_vertex_ai_feature_online_store" "featureonlinestore" {
    name = "tf_test_featureonlinestore%{random_suffix}"
    labels = {
      foo = "bar"
    }
    region = "us-central1"
    bigtable {
      auto_scaling {
        min_node_count         = 1
        max_node_count         = 2
        cpu_utilization_target = 80
      }
    }
  }
  
  resource "google_bigquery_dataset" "tf-test-dataset" {
  
    dataset_id    = "tf_test_dataset1_featureview%{random_suffix}"
    friendly_name = "test"
    description   = "This is a test description"
    location      = "US"
  }
  
  resource "google_bigquery_table" "tf-test-table" {
    deletion_protection = false
  
    dataset_id = google_bigquery_dataset.tf-test-dataset.dataset_id
    table_id   = "tf_test_bq_table%{random_suffix}"
    schema     = <<EOF
  [
  {
  "name": "entity_id",
  "mode": "NULLABLE",
  "type": "STRING",
  "description": "Test default entity_id"
  },
  {
  "name": "test_entity_column",
  "mode": "NULLABLE",
  "type": "STRING",
  "description": "test secondary entity column"
  },
  {
  "name": "feature_timestamp",
  "mode": "NULLABLE",
  "type": "TIMESTAMP",
  "description": "Default timestamp value"
  }
  ]
  EOF
  }
  
  resource "google_vertex_ai_feature_online_store_featureview" "featureview" {
    name               = "tf_test_fv%{random_suffix}"
    region             = "us-central1"
    service_agent_type = "SERVICE_AGENT_TYPE_FEATURE_VIEW"
    labels = {
      foo1 = "bar1"
    }
    feature_online_store = google_vertex_ai_feature_online_store.featureonlinestore.name
    sync_config {
      cron = "0 4 * * *"
    }
    big_query_source {
      uri               = "bq://${google_bigquery_table.tf-test-table.project}.${google_bigquery_table.tf-test-table.dataset_id}.${google_bigquery_table.tf-test-table.table_id}"
      entity_id_columns = ["test_entity_column"]
  
    }
  }
  
  data "google_project" "project" {
    provider = google
  }
`, context)
}
