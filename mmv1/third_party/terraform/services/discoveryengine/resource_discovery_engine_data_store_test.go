package discoveryengine_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/discoveryengine"
)

func TestAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDiscoveryEngineDataStoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_basic(context),
			},
			{
				ResourceName:            "google_discovery_engine_data_store.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
			{
				Config: testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_data_store.basic", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_discovery_engine_data_store.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
			{
				Config: testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_updatePolicy(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_data_store.basic", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_discovery_engine_data_store.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
			{
				Config: testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_basic(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_data_store.basic", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_discovery_engine_data_store.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
		},
	})
}

func testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_data_store" "basic" {
  location                    = "global"
  data_store_id               = "tf-test-data-store-id%{random_suffix}"
  display_name                = "tf-test-structured-datastore"
  industry_vertical           = "GENERIC"
  content_config              = "NO_CONTENT"
}
`, context)
}

// Same config as the document_processing_config_layout example, which runs in global, but in the eu multi-region.
func TestAccDiscoveryEngineDataStore_documentProcessingConfigLayoutEuNoDiff(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDiscoveryEngineDataStoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineDataStore_documentProcessingConfigLayoutEu(context),
			},
			{
				Config:             testAccDiscoveryEngineDataStore_documentProcessingConfigLayoutEu(context),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func testAccDiscoveryEngineDataStore_documentProcessingConfigLayoutEu(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_data_store" "layout_eu" {
  location                    = "eu"
  data_store_id               = "tf-test-dpc-eu-ds%{random_suffix}"
  display_name                = "tf-test-dpc-eu-datastore"
  industry_vertical           = "GENERIC"
  content_config              = "CONTENT_REQUIRED"
  solution_types              = ["SOLUTION_TYPE_SEARCH"]
  create_advanced_site_search = false
  document_processing_config {
    default_parsing_config {
      layout_parsing_config {}
    }
    chunking_config {
      layout_based_chunking_config {
        chunk_size                = 500
        include_ancestor_headings = true
      }
    }
  }
}
`, context)
}

// The v1 API can't update document_processing_config, so changing a nested field must plan a replacement.
// The plan isn't applied: recreating a data store under the same ID fails until its deletion completes, which takes hours.
func TestAccDiscoveryEngineDataStore_documentProcessingConfigChangeForcesReplacement(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDiscoveryEngineDataStoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineDataStore_documentProcessingConfigDigitalEu(context),
			},
			{
				ResourceName:            "google_discovery_engine_data_store.dpc_change",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
			{
				Config:             testAccDiscoveryEngineDataStore_documentProcessingConfigLayoutChangeEu(context),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_discovery_engine_data_store.dpc_change", plancheck.ResourceActionReplace),
					},
				},
			},
		},
	})
}

func testAccDiscoveryEngineDataStore_documentProcessingConfigDigitalEu(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_data_store" "dpc_change" {
  location                    = "eu"
  data_store_id               = "tf-test-dpc-change-ds%{random_suffix}"
  display_name                = "tf-test-dpc-change-datastore"
  industry_vertical           = "GENERIC"
  content_config              = "CONTENT_REQUIRED"
  solution_types              = ["SOLUTION_TYPE_SEARCH"]
  create_advanced_site_search = false
  document_processing_config {
    default_parsing_config {
      digital_parsing_config {}
    }
  }
}
`, context)
}

func testAccDiscoveryEngineDataStore_documentProcessingConfigLayoutChangeEu(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_data_store" "dpc_change" {
  location                    = "eu"
  data_store_id               = "tf-test-dpc-change-ds%{random_suffix}"
  display_name                = "tf-test-dpc-change-datastore"
  industry_vertical           = "GENERIC"
  content_config              = "CONTENT_REQUIRED"
  solution_types              = ["SOLUTION_TYPE_SEARCH"]
  create_advanced_site_search = false
  document_processing_config {
    default_parsing_config {
      layout_parsing_config {}
    }
    chunking_config {
      layout_based_chunking_config {
        chunk_size                = 500
        include_ancestor_headings = true
      }
    }
  }
}
`, context)
}

func testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_data_store" "basic" {
  location                    = "global"
  data_store_id               = "tf-test-data-store-id%{random_suffix}"
  display_name                = "updated-tf-test-structured-datastore"
  industry_vertical           = "GENERIC"
  content_config              = "NO_CONTENT"
  data_protection_policy {
    sensitive_data_protection_policy {
      policy = "projects/%{project_name}/locations/global/contentPolicies/policy1"
    }
  }
}
`, context)
}

func testAccDiscoveryEngineDataStore_discoveryengineDatastoreBasicExample_updatePolicy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_discovery_engine_data_store" "basic" {
  location                    = "global"
  data_store_id               = "tf-test-data-store-id%{random_suffix}"
  display_name                = "updated-tf-test-structured-datastore"
  industry_vertical           = "GENERIC"
  content_config              = "NO_CONTENT"
  data_protection_policy {
    sensitive_data_protection_policy {
      policy = "projects/%{project_name}/locations/global/contentPolicies/policy2"
    }
  }
}
`, context)
}

func TestAccDiscoveryEngineDataStore_federatedSearchConfigNotebooklm(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDiscoveryEngineDataStoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineDataStore_federatedSearchConfigNotebooklm(context),
			},
			{
				ResourceName:            "google_discovery_engine_data_store.notebooklm",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
		},
	})
}

func testAccDiscoveryEngineDataStore_federatedSearchConfigNotebooklm(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_discovery_engine_data_store" "notebooklm" {
  location                    = "global"
  data_store_id               = "tf-test-nb-ds%{random_suffix}"
  display_name                = "tf-test-notebooklm-datastore"
  industry_vertical           = "GENERIC"
  solution_types              = ["SOLUTION_TYPE_SEARCH"]

  federated_search_config {
    notebooklm_config {
      search_config = "projects/${data.google_project.project.project_id}/locations/global/notebooklmSearchConfigs/test-cfg-%{random_suffix}"
      notebooks     = ["projects/${data.google_project.project.project_id}/locations/global/notebooks/test-nb-1"]
    }
  }
}
`, context)
}

func TestAccDiscoveryEngineDataStore_federatedSearchConfigNotebooklmMinimal(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDiscoveryEngineDataStoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDiscoveryEngineDataStore_federatedSearchConfigNotebooklmMinimal(context),
			},
			{
				ResourceName:            "google_discovery_engine_data_store.notebooklm",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "data_store_id", "create_advanced_site_search", "skip_default_schema_creation"},
			},
		},
	})
}

func testAccDiscoveryEngineDataStore_federatedSearchConfigNotebooklmMinimal(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_discovery_engine_data_store" "notebooklm" {
  location                    = "global"
  data_store_id               = "tf-test-nb-min-ds%{random_suffix}"
  display_name                = "tf-test-notebooklm-minimal-datastore"
  industry_vertical           = "GENERIC"
  solution_types              = ["SOLUTION_TYPE_SEARCH"]

  federated_search_config {
    notebooklm_config {
      search_config = "projects/${data.google_project.project.project_id}/locations/global/notebooklmSearchConfigs/test-min-cfg-%{random_suffix}"
    }
  }
}
`, context)
}
