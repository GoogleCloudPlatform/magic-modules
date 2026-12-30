package firebasedataconnect_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/firebasedataconnect"
	_ "github.com/hashicorp/terraform-provider-google/google/services/sql"
)

func TestAccFirebaseDataConnectSchema_cloudSqlUnlink(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFirebaseDataConnectSchemaDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccFirebaseDataConnectSchema_cloudSqlUnlink_linked(context),
			},
			{
				ResourceName:            "google_firebase_data_connect_schema.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "schema_id", "service", "terraform_labels"},
			},
			{
				Config: testAccFirebaseDataConnectSchema_cloudSqlUnlink_unlinked(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_firebase_data_connect_schema.default", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
			{
				ResourceName:            "google_firebase_data_connect_schema.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "schema_id", "service", "terraform_labels"},
			},
			{
				Config: testAccFirebaseDataConnectSchema_cloudSqlUnlink_linked(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_firebase_data_connect_schema.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_firebase_data_connect_schema.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "schema_id", "service", "terraform_labels"},
			},
		},
	})
}

func testAccFirebaseDataConnectSchema_cloudSqlUnlink_linked(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_firebase_data_connect_service" "default" {
  location        = "us-central1"
  service_id      = "tf-test-fdc-schema-unlink%{random_suffix}"
  deletion_policy = "DEFAULT"
}

resource "google_sql_database_instance" "primary" {
  name                = "tf-test-fdc-pg-unlink%{random_suffix}"
  region              = "us-central1"
  database_version    = "POSTGRES_15"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

resource "google_firebase_data_connect_schema" "default" {
  location  = google_firebase_data_connect_service.default.location
  service   = google_firebase_data_connect_service.default.service_id
  schema_id = "main"

  datasources {
    postgresql {
      database         = "fdcdb"
      schema_migration = "MIGRATE_COMPATIBLE"
      cloud_sql {
        instance = "projects/${google_sql_database_instance.primary.project}/locations/${google_sql_database_instance.primary.region}/instances/${google_sql_database_instance.primary.name}"
      }
    }
  }

  source {
    files {
      path    = "schema.gql"
      content = <<-EOT
        type Foo @table {
          id: UUID! @default(expr: "uuidV4()")
          content: String!
        }
      EOT
    }
  }
}
`, context)
}

func testAccFirebaseDataConnectSchema_cloudSqlUnlink_unlinked(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_firebase_data_connect_service" "default" {
  location        = "us-central1"
  service_id      = "tf-test-fdc-schema-unlink%{random_suffix}"
  deletion_policy = "DEFAULT"
}

resource "google_sql_database_instance" "primary" {
  name                = "tf-test-fdc-pg-unlink%{random_suffix}"
  region              = "us-central1"
  database_version    = "POSTGRES_15"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

resource "google_firebase_data_connect_schema" "default" {
  location  = google_firebase_data_connect_service.default.location
  service   = google_firebase_data_connect_service.default.service_id
  schema_id = "main"

  datasources {
    postgresql {}
  }

  source {
    files {
      path    = "schema.gql"
      content = <<-EOT
        type Foo @table {
          id: UUID! @default(expr: "uuidV4()")
          content: String!
        }
      EOT
    }
  }
}
`, context)
}
