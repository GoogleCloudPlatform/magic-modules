package biglakeiceberg_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/biglakeiceberg"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storage"
)

// TestAccBiglakeIcebergIcebergTable_partitionEvolution checks that partition
// field ids follow Iceberg v2 partition evolution: a new partition field gets
// the next unused id, and a field that matches one in an earlier spec (same
// source and transform) gets that field's id back.
func TestAccBiglakeIcebergIcebergTable_partitionEvolution(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckBiglakeIcebergIcebergTableDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBiglakeIcebergIcebergTable_partitionEvolutionUnpartitioned(context),
				Check:  resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.#", "0"),
			},
			// Unpartitioned to partitioned.
			{
				Config: testAccBiglakeIcebergIcebergTable_partitionEvolutionOneField(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.#", "1"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.name", "id_bucket"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.field_id", "1000"),
				),
			},
			// Add a second partition field.
			{
				Config: testAccBiglakeIcebergIcebergTable_partitionEvolutionTwoFields(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.#", "2"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.name", "id_bucket"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.field_id", "1000"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.1.name", "data"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.1.field_id", "1001"),
				),
			},
			// Drop a field and add a new one: the new field must not reuse 1000.
			{
				Config: testAccBiglakeIcebergIcebergTable_partitionEvolutionReplacedField(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.#", "2"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.name", "data"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.field_id", "1001"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.1.name", "event_day"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.1.field_id", "1002"),
				),
			},
			// Re-add the dropped field: it gets its old id back.
			{
				Config: testAccBiglakeIcebergIcebergTable_partitionEvolutionRestoredField(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.#", "3"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.name", "data"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.0.field_id", "1001"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.1.name", "event_day"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.1.field_id", "1002"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.2.name", "id_bucket"),
					resource.TestCheckResourceAttr("google_biglake_iceberg_table.my_iceberg_table", "partition_spec.0.fields.2.field_id", "1000"),
				),
			},
			{
				ResourceName:            "google_biglake_iceberg_table.my_iceberg_table",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"catalog", "namespace"},
			},
		},
	})
}

func testAccBiglakeIcebergIcebergTable_partitionEvolutionUnpartitioned(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "event_time"
      type     = "timestamptz"
      required = false
    }
  }
}
`, context)
}

func testAccBiglakeIcebergIcebergTable_partitionEvolutionOneField(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "event_time"
      type     = "timestamptz"
      required = false
    }
  }
  partition_spec {
    fields {
      source_id = 1
      name      = "id_bucket"
      transform = "bucket[8]"
    }
  }
}
`, context)
}

func testAccBiglakeIcebergIcebergTable_partitionEvolutionTwoFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "event_time"
      type     = "timestamptz"
      required = false
    }
  }
  partition_spec {
    fields {
      source_id = 1
      name      = "id_bucket"
      transform = "bucket[8]"
    }
    fields {
      source_id = 2
      name      = "data"
      transform = "identity"
    }
  }
}
`, context)
}

func testAccBiglakeIcebergIcebergTable_partitionEvolutionReplacedField(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "event_time"
      type     = "timestamptz"
      required = false
    }
  }
  partition_spec {
    fields {
      source_id = 2
      name      = "data"
      transform = "identity"
    }
    fields {
      source_id = 3
      name      = "event_day"
      transform = "day"
    }
  }
}
`, context)
}

func testAccBiglakeIcebergIcebergTable_partitionEvolutionRestoredField(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "event_time"
      type     = "timestamptz"
      required = false
    }
  }
  partition_spec {
    fields {
      source_id = 2
      name      = "data"
      transform = "identity"
    }
    fields {
      source_id = 3
      name      = "event_day"
      transform = "day"
    }
    fields {
      source_id = 1
      name      = "id_bucket"
      transform = "bucket[8]"
    }
  }
}
`, context)
}

// TestAccBiglakeIcebergIcebergTable_schemaEvolution checks schema changes
// beyond adding a column: a column added in the middle is renamed, renamed back
// (a schema the table already had) and dropped. Each step is followed by an
// import, which reads the schema back from the API.
func TestAccBiglakeIcebergIcebergTable_schemaEvolution(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	importStep := resource.TestStep{
		ResourceName:            "google_biglake_iceberg_table.my_iceberg_table",
		ImportState:             true,
		ImportStateVerify:       true,
		ImportStateVerifyIgnore: []string{"catalog", "namespace"},
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckBiglakeIcebergIcebergTableDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBiglakeIcebergIcebergTable_schemaEvolutionInitial(context),
			},
			{
				Config: testAccBiglakeIcebergIcebergTable_schemaEvolutionAdded(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
			},
			importStep,
			{
				Config: testAccBiglakeIcebergIcebergTable_schemaEvolutionRenamed(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
			},
			importStep,
			{
				Config: testAccBiglakeIcebergIcebergTable_schemaEvolutionAdded(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
			},
			importStep,
			{
				Config: testAccBiglakeIcebergIcebergTable_schemaEvolutionInitial(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_biglake_iceberg_table.my_iceberg_table", plancheck.ResourceActionUpdate),
					},
				},
			},
			importStep,
		},
	})
}

func testAccBiglakeIcebergIcebergTable_schemaEvolutionInitial(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
  }
}
`, context)
}

func testAccBiglakeIcebergIcebergTable_schemaEvolutionAdded(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "note"
      type     = "string"
      required = false
      doc      = "Added after the table was created."
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
  }
}
`, context)
}

func testAccBiglakeIcebergIcebergTable_schemaEvolutionRenamed(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name          = "tf-test-my-bucket-%{random_suffix}"
  location      = "us-central1"
  force_destroy = true
  uniform_bucket_level_access = true
}

resource "google_biglake_iceberg_catalog" "catalog" {
  name = google_storage_bucket.bucket.name
  catalog_type = "CATALOG_TYPE_GCS_BUCKET"
}

resource "google_biglake_iceberg_namespace" "namespace" {
  catalog = google_biglake_iceberg_catalog.catalog.name
  namespace_id = "tf_test_my_namespace_%{random_suffix}"
}

resource "google_biglake_iceberg_table" "my_iceberg_table" {
  catalog   = google_biglake_iceberg_catalog.catalog.name
  namespace = google_biglake_iceberg_namespace.namespace.namespace_id
  name      = "tf_test_my_table_%{random_suffix}"
  schema {
    type = "struct"
    fields {
      id       = 1
      name     = "id"
      type     = "long"
      required = true
    }
    fields {
      id       = 3
      name     = "comment"
      type     = "string"
      required = false
    }
    fields {
      id       = 2
      name     = "data"
      type     = "long"
      required = true
    }
  }
}
`, context)
}
