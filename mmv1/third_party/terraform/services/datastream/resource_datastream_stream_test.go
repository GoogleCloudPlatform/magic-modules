package datastream_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/datastream"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/sql"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storage"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccDatastreamStream_update(t *testing.T) {
	// this test uses the random provider
	acctest.SkipIfVcr(t)
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"bucket_name":                       "tf-test-my-bucket" + randomSuffix,
		"database_instance_name":            "tf-test-my-instance" + randomSuffix,
		"deletion_protection":               false,
		"destination_connection_profile_id": "tf-test-destination-profile" + randomSuffix,
		"network_name":                      "tf-test-my-network" + randomSuffix,
		"private_connection_id":             "tf-test-my-connection" + randomSuffix,
		"source_connection_profile_id":      "tf-test-source-profile" + randomSuffix,
		"stream_id":                         "tf-test-my-stream" + randomSuffix,
		"random_suffix":                     randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"random": {},
		},
		CheckDestroy: testAccCheckDatastreamStreamDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDatastreamStream_datastreamStreamBasicExample(context),
				Check:  resource.TestCheckResourceAttr("google_datastream_stream.default", "state", "NOT_STARTED"),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state", "labels", "terraform_labels"},
			},
			{
				Config: testAccDatastreamStream_datastreamStreamBasicUpdate(context, "RUNNING", true),
				Check:  resource.TestCheckResourceAttr("google_datastream_stream.default", "state", "RUNNING"),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state", "labels", "terraform_labels"},
			},
			{
				Config: testAccDatastreamStream_datastreamStreamBasicUpdate(context, "PAUSED", true),
				Check:  resource.TestCheckResourceAttr("google_datastream_stream.default", "state", "PAUSED"),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state", "labels", "terraform_labels"},
			},
			{
				Config: testAccDatastreamStream_datastreamStreamBasicUpdate(context, "RUNNING", true),
				Check:  resource.TestCheckResourceAttr("google_datastream_stream.default", "state", "RUNNING"),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state", "labels", "terraform_labels"},
			},
			{
				ResourceName:            "google_datastream_stream.gtid",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state", "labels", "terraform_labels"},
			},
			{
				// Disable prevent_destroy
				Config: testAccDatastreamStream_datastreamStreamBasicUpdate(context, "RUNNING", false),
			},
			{
				Config: testAccDatastreamStream_datastreamStreamBasicExample(context),
				Check:  resource.TestCheckResourceAttr("google_datastream_stream.gtid", "state", "NOT_STARTED"),
			},
		},
	})
}

func testAccDatastreamStream_datastreamStreamBasicUpdate(context map[string]interface{}, desiredState string, preventDestroy bool) string {
	context["lifecycle_block"] = ""
	if preventDestroy {
		context["lifecycle_block"] = `
        lifecycle {
            prevent_destroy = true
        }`
	}
	context["desired_state"] = desiredState
	return acctest.Nprintf(`
data "google_project" "project" {
}

resource "google_sql_database_instance" "instance" {
    name             = "%{database_instance_name}"
    database_version = "MYSQL_8_0"
    region           = "us-central1"
    settings {
        tier = "db-f1-micro"
        backup_configuration {
            enabled            = true
            binary_log_enabled = true
        }

        ip_configuration {

            // Datastream IPs will vary by region.
            authorized_networks {
                value = "34.71.242.81"
            }

            authorized_networks {
                value = "34.72.28.29"
            }

            authorized_networks {
                value = "34.67.6.157"
            }

            authorized_networks {
                value = "34.67.234.134"
            }

            authorized_networks {
                value = "34.72.239.218"
            }
        }
    }

    deletion_protection  = %{deletion_protection}
}

resource "google_sql_database" "db" {
    instance = google_sql_database_instance.instance.name
    name     = "db"
}

resource "random_password" "pwd" {
    length = 16
    special = false
}

resource "google_sql_user" "user" {
    name     = "user"
    instance = google_sql_database_instance.instance.name
    host     = "%"
    password = random_password.pwd.result
}

resource "google_datastream_connection_profile" "source_connection_profile" {
    display_name          = "Source connection profile"
    location              = "us-central1"
    connection_profile_id = "%{source_connection_profile_id}"
    create_without_validation = true

    mysql_profile {
        hostname = google_sql_database_instance.instance.public_ip_address
        username = google_sql_user.user.name
        password = google_sql_user.user.password
    }
}

resource "google_storage_bucket" "bucket" {
  name                        = "%{bucket_name}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_storage_bucket_iam_member" "viewer" {
    bucket = google_storage_bucket.bucket.name
    role   = "roles/storage.objectViewer"
    member = "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com"
}

resource "google_storage_bucket_iam_member" "creator" {
    bucket = google_storage_bucket.bucket.name
    role   = "roles/storage.objectCreator"
    member = "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com"
}

resource "google_storage_bucket_iam_member" "reader" {
    bucket = google_storage_bucket.bucket.name
    role   = "roles/storage.legacyBucketReader"
    member = "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com"
}

resource "google_datastream_connection_profile" "destination_connection_profile" {
    display_name          = "Connection profile"
    location              = "us-central1"
    connection_profile_id = "%{destination_connection_profile_id}"

    gcs_profile {
        bucket    = google_storage_bucket.bucket.name
        root_path = "/path"
    }
}

resource "google_datastream_stream" "default" {
    stream_id = "%{stream_id}"
    location = "us-central1"
    display_name = "my stream update"
    desired_state = "%{desired_state}"
    create_without_validation = true

    labels = {
    	key = "updated"
    }

    source_config {
        source_connection_profile = google_datastream_connection_profile.source_connection_profile.id

        mysql_source_config {
	        binary_log_position {}
	    }
    }
    destination_config {
        destination_connection_profile = google_datastream_connection_profile.destination_connection_profile.id
        gcs_destination_config {
            path = "mydata"
            file_rotation_mb = 200
            file_rotation_interval = "60s"
            json_file_format {
                schema_file_format = "NO_SCHEMA_FILE"
                compression = "GZIP"
            }
        }
    }

    backfill_all {
    }
	%{lifecycle_block}
}

resource "google_datastream_stream" "gtid" {
    stream_id = "tf-test-my-stream-gtid%{random_suffix}"
    location = "us-central1"
    display_name = "my gtid stream update"
    desired_state = "%{desired_state}"
    create_without_validation = true

    labels = {
    	key = "updated"
    }

    source_config {
        source_connection_profile = google_datastream_connection_profile.source_connection_profile.id

        mysql_source_config {
	        gtid {}
	    }
    }
    destination_config {
        destination_connection_profile = google_datastream_connection_profile.destination_connection_profile.id
        gcs_destination_config {
            path = "mydata"
            file_rotation_mb = 200
            file_rotation_interval = "60s"
            json_file_format {
                schema_file_format = "NO_SCHEMA_FILE"
                compression = "GZIP"
            }
        }
    }

    backfill_all {
    }
	%{lifecycle_block}
}
`, context)
}

func TestAccDatastreamStream_mongoDb(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"location":      "us-central1",
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDatastreamStreamDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDatastreamStream_mongoDbBasicExample(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_datastream_stream.default", "state", "NOT_STARTED"),
				),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_mongoDbUpdateExample(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
		},
	})
}

func testAccDatastreamStream_mongoDbBasicExample(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_datastream_connection_profile" "mongo_source" {
    display_name          = "tf-mongodb-profile"
    location              = "us-central1"
    connection_profile_id = "tf-test-mongo-source-profile%{random_suffix}"
    create_without_validation = true

    mongodb_profile {
        host_addresses {
          hostname = "1.1.1.1"
          port = 27017
        }
        replica_set = "rs0"
        username = "user"
        password = "password"
        standard_connection_format {}
    }
}

resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-mongo-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

data "google_iam_policy" "datastream_service_agent" {
    binding {
        role = "roles/storage.objectViewer"
        members = [
            "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com",
        ]
    }
    binding {
        role = "roles/storage.objectCreator"
        members = [
            "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com",
        ]
    }
    binding {
        role = "roles/storage.legacyBucketReader"
        members = [
            "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com",
        ]
    }
}

resource "google_datastream_connection_profile" "gcs_destination" {
    display_name          = "GCS Destination Profile"
    location              = "us-central1"
    connection_profile_id = "tf-test-gcs-dest-profile%{random_suffix}"
    create_without_validation = true

    gcs_profile {
        bucket  = google_storage_bucket.bucket.name
        root_path = "/path"
    }
}

resource "google_datastream_stream" "default" {
    display_name = "tf-mongodb-gcs"
    location     = "us-central1"
    stream_id    = "tf-test-mongo-stream%{random_suffix}"
    create_without_validation = true

    source_config {
        source_connection_profile = google_datastream_connection_profile.mongo_source.id
        mongodb_source_config {
            max_concurrent_backfill_tasks = 14
            include_objects {
                databases {
                    database = "test"
                    collections {
                        collection = "orders"
												fields {
                            field = "name"
                        }
                    }
                    collections {
                        collection = "users"
                    }
                }
            }
            exclude_objects {
                databases {
                    database = "test"
                    collections {
                        collection = "users"
                        fields {
                           field = "name"
                        }
                    }
                }
            }
        }
    }

    destination_config {
        destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
        gcs_destination_config {
          path = "/mydata"
          file_rotation_mb = 50
          file_rotation_interval = "60s"
          json_file_format {
            schema_file_format = "NO_SCHEMA_FILE"
            compression = "GZIP"
          }
        }
    }

    backfill_all {
			  mongodb_excluded_objects {
          databases {
            collections {
						  collection = "orders"
						  fields {
							  field = "name"
              }
					  }
					 database = "test"
				  }
        }
    }
}
`, context)
}

func testAccDatastreamStream_mongoDbUpdateExample(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_datastream_connection_profile" "mongo_source" {
    display_name            = "tf-mongodb-profile"
    location                = "us-central1"
    connection_profile_id   = "tf-test-mongo-source-profile%{random_suffix}"
    create_without_validation = true

    mongodb_profile {
        host_addresses {
            hostname = "1.1.1.1"
            port = 27017
        }
        replica_set = "rs0"
        username = "user"
        password = "password"
        standard_connection_format {}
    }
}

resource "google_storage_bucket" "bucket" {
    name                        = "tf-test-mongo-gcs-bucket%{random_suffix}"
    location                    = "US"
    uniform_bucket_level_access = true
}

data "google_iam_policy" "datastream_service_agent" {
    binding {
        role = "roles/storage.objectViewer"
        members = [
            "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com",
        ]
    }
    binding {
        role = "roles/storage.objectCreator"
        members = [
            "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com",
        ]
    }
    binding {
        role = "roles/storage.legacyBucketReader"
        members = [
            "serviceAccount:service-${data.google_project.project.number}@gcp-sa-datastream.iam.gserviceaccount.com",
        ]
    }
}

resource "google_datastream_connection_profile" "gcs_destination" {
    display_name            = "GCS Destination Profile"
    location                = "us-central1"
    connection_profile_id   = "tf-test-gcs-dest-profile%{random_suffix}"
    create_without_validation = true

    gcs_profile {
        bucket    = google_storage_bucket.bucket.name
        root_path = "/path"
    }
}

resource "google_datastream_stream" "default" {
    display_name = "tf-mongodb-gcs"
    location     = "us-central1"
    stream_id    = "tf-test-mongo-stream%{random_suffix}"
    create_without_validation = true

    source_config {
        source_connection_profile = google_datastream_connection_profile.mongo_source.id
        mongodb_source_config {
            max_concurrent_backfill_tasks = 25
            include_objects {
                databases {
                    database = "test"
                    collections {
                        collection = "orders"
                        fields {
                            field = "name"
                        }
                    }
                    collections {
                        collection = "users"
                    }
                    // ADDED: New collection to include
                    collections {
                        collection = "products"
                    }
                }
            }
            exclude_objects {
                databases {
                    database = "test"
                    collections {
                        collection = "users"
                        fields {
                           field = "name"
                        }
                        // ADDED: New field to exclude
                        fields {
                            field = "address"
                        }
                    }
                }
            }
        }
    }

    destination_config {
        destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
        gcs_destination_config {
            path = "/mydata"
            file_rotation_mb = 50
            file_rotation_interval = "60s"
            json_file_format {
                schema_file_format = "NO_SCHEMA_FILE"
                compression = "GZIP"
            }
        }
    }

    backfill_all {
        mongodb_excluded_objects {
            databases {
                database = "test"
                collections {
                    collection = "orders"
                    fields {
                        field = "name"
                    }
                }
                // ADDED: New collection to exclude from backfill
                collections {
                    collection = "inventory"
                }
            }
        }
    }
}
`, context)
}

// testAccDatastreamBootstrapConnectionProfile creates a Datastream ConnectionProfile
// directly via the v1 API with force=true and registers t.Cleanup to delete it after
// the test finishes. This allows Stream tests to reference source connection profile
// types (dataverseProfile, serviceNowProfile) that are not yet supported in
// google_datastream_connection_profile.
func testAccDatastreamBootstrapConnectionProfile(t *testing.T, location, profileID, profileField string, profileConfig map[string]interface{}) string {
	t.Helper()

	project := envvar.GetTestProjectFromEnv()
	profileName := fmt.Sprintf("projects/%s/locations/%s/connectionProfiles/%s", project, location, profileID)
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return profileName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return profileName
	}

	baseURL := transport_tpg.BaseUrl(datastream.Product, config)
	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/connectionProfiles?connectionProfileId=%s&force=true", baseURL, project, location, profileID)

	body := map[string]interface{}{
		"displayName": profileID,
		profileField:  profileConfig,
	}

	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body:      body,
	})
	if err != nil {
		t.Fatalf("Error creating bootstrap Datastream ConnectionProfile %q: %s", profileName, err)
	}

	if err := datastream.DatastreamOperationWaitTime(config, op, project, "Creating bootstrap ConnectionProfile", config.UserAgent, 10*time.Minute); err != nil {
		t.Fatalf("Error waiting for bootstrap Datastream ConnectionProfile %q creation: %s", profileName, err)
	}

	t.Cleanup(func() {
		deleteURL := fmt.Sprintf("%s%s", baseURL, profileName)
		delOp, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "DELETE",
			Project:   project,
			RawURL:    deleteURL,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
				return
			}
			t.Logf("Error deleting bootstrap Datastream ConnectionProfile %q: %s", profileName, err)
			return
		}
		if err := datastream.DatastreamOperationWaitTime(config, delOp, project, "Deleting bootstrap ConnectionProfile", config.UserAgent, 10*time.Minute); err != nil {
			t.Logf("Error waiting for bootstrap Datastream ConnectionProfile %q deletion: %s", profileName, err)
		}
	})

	return profileName
}

func TestAccDatastreamStream_dataverseUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	sourceProfile := testAccDatastreamBootstrapConnectionProfile(
		t,
		"us-central1",
		"tf-test-dv-profile"+randomSuffix,
		"dataverseProfile",
		map[string]interface{}{
			"tenantId":       "00000000-0000-0000-0000-000000000001",
			"environmentUrl": "example.crm.dynamics.com",
			"oauthClientCredentials": map[string]interface{}{
				"clientId": "test-client-id",
				"clientSecret": map[string]interface{}{
					"rawValue": "test-client-secret",
				},
			},
		},
	)

	contextCreate := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "600s",
		"include_object_name":       "accounts",
		"exclude_object_name":       "contacts",
		"include_property_name":     "account_id",
		"include_primary_key":       true,
		"include_nested_properties": `jsonencode([{"propertyName":"nested_id","primaryKey":true}])`,
		"exclude_property_name":     "excluded_field",
		"exclude_primary_key":       true,
		"exclude_nested_properties": `jsonencode([{"propertyName":"excluded_nested","primaryKey":true}])`,
	}
	contextModifyFalse := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "accounts_updated",
		"exclude_object_name":       "contacts_updated",
		"include_property_name":     "account_id_updated",
		"include_primary_key":       false,
		"include_nested_properties": `jsonencode([{"propertyName":"nested_id_updated"}])`,
		"exclude_property_name":     "excluded_field_updated",
		"exclude_primary_key":       false,
		"exclude_nested_properties": `jsonencode([{"propertyName":"excluded_nested_updated"}])`,
	}
	contextModifyTrue := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "accounts_updated",
		"exclude_object_name":       "contacts_updated",
		"include_property_name":     "account_id_updated",
		"include_primary_key":       true,
		"include_nested_properties": `jsonencode([{"propertyName":"nested_id_updated"}])`,
		"exclude_property_name":     "excluded_field_updated",
		"exclude_primary_key":       true,
		"exclude_nested_properties": `jsonencode([{"propertyName":"excluded_nested_updated"}])`,
	}
	contextUnsetScalars := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "accounts_updated",
		"exclude_object_name":       "contacts_updated",
		"include_property_name":     "account_id_updated",
		"include_primary_key":       nil,
		"include_nested_properties": nil,
		"exclude_property_name":     "excluded_field_updated",
		"exclude_primary_key":       nil,
		"exclude_nested_properties": nil,
	}
	contextObjectsOnly := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "accounts_updated",
		"exclude_object_name":       "contacts_updated",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDatastreamStreamDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDatastreamStream_dataverseWithProperties(contextCreate),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_dataverseWithProperties(contextModifyFalse),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_dataverseWithProperties(contextModifyTrue),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_dataverseWithProperties(contextUnsetScalars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_dataverseUnsetPropertiesBlock(contextObjectsOnly),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_dataverseUnsetObjectsBlocks(contextObjectsOnly),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
		},
	})
}

func testAccDatastreamStream_dataverseWithProperties(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-dv-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-dv-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-dataverse-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-dv-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    dataverse_source_config {
      polling_interval = "%{polling_interval}"
      include_objects {
        objects {
          object_name = "%{include_object_name}"
          properties {
            property_name = "%{include_property_name}"
            primary_key   = %{include_primary_key}
            properties    = %{include_nested_properties}
          }
        }
        objects {
          object_name = "%{exclude_object_name}"
        }
      }
      exclude_objects {
        objects {
          object_name = "%{exclude_object_name}"
          properties {
            property_name = "%{exclude_property_name}"
            primary_key   = %{exclude_primary_key}
            properties    = %{exclude_nested_properties}
          }
        }
      }
    }
  }

  destination_config {
    destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
    gcs_destination_config {
      path                   = "/mydata"
      file_rotation_mb       = 50
      file_rotation_interval = "60s"
      json_file_format {
        schema_file_format = "NO_SCHEMA_FILE"
        compression        = "GZIP"
      }
    }
  }

  backfill_none {}
}
`, context)
}

func testAccDatastreamStream_dataverseUnsetPropertiesBlock(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-dv-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-dv-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-dataverse-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-dv-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    dataverse_source_config {
      polling_interval = "%{polling_interval}"
      include_objects {
        objects {
          object_name = "%{include_object_name}"
        }
        objects {
          object_name = "%{exclude_object_name}"
        }
      }
      exclude_objects {
        objects {
          object_name = "%{exclude_object_name}"
        }
      }
    }
  }

  destination_config {
    destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
    gcs_destination_config {
      path                   = "/mydata"
      file_rotation_mb       = 50
      file_rotation_interval = "60s"
      json_file_format {
        schema_file_format = "NO_SCHEMA_FILE"
        compression        = "GZIP"
      }
    }
  }

  backfill_none {}
}
`, context)
}

func testAccDatastreamStream_dataverseUnsetObjectsBlocks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-dv-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-dv-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-dataverse-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-dv-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    dataverse_source_config {
      polling_interval = "%{polling_interval}"
    }
  }

  destination_config {
    destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
    gcs_destination_config {
      path                   = "/mydata"
      file_rotation_mb       = 50
      file_rotation_interval = "60s"
      json_file_format {
        schema_file_format = "NO_SCHEMA_FILE"
        compression        = "GZIP"
      }
    }
  }

  backfill_none {}
}
`, context)
}

func TestAccDatastreamStream_serviceNowUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	sourceProfile := testAccDatastreamBootstrapConnectionProfile(
		t,
		"us-central1",
		"tf-test-sn-profile"+randomSuffix,
		"serviceNowProfile",
		map[string]interface{}{
			"instance": "example-instance",
			"oauthClientCredentials": map[string]interface{}{
				"clientId": "test-client-id",
				"clientSecret": map[string]interface{}{
					"rawValue": "test-client-secret",
				},
			},
		},
	)

	contextCreate := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "600s",
		"include_object_name":       "incident",
		"exclude_object_name":       "problem",
		"include_property_name":     "sys_id",
		"include_primary_key":       true,
		"include_nested_properties": `jsonencode([{"propertyName":"nested_id","primaryKey":true}])`,
		"exclude_property_name":     "excluded_field",
		"exclude_primary_key":       true,
		"exclude_nested_properties": `jsonencode([{"propertyName":"excluded_nested","primaryKey":true}])`,
	}
	contextModifyFalse := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "incident_updated",
		"exclude_object_name":       "problem_updated",
		"include_property_name":     "sys_id_updated",
		"include_primary_key":       false,
		"include_nested_properties": `jsonencode([{"propertyName":"nested_id_updated"}])`,
		"exclude_property_name":     "excluded_field_updated",
		"exclude_primary_key":       false,
		"exclude_nested_properties": `jsonencode([{"propertyName":"excluded_nested_updated"}])`,
	}
	contextModifyTrue := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "incident_updated",
		"exclude_object_name":       "problem_updated",
		"include_property_name":     "sys_id_updated",
		"include_primary_key":       true,
		"include_nested_properties": `jsonencode([{"propertyName":"nested_id_updated"}])`,
		"exclude_property_name":     "excluded_field_updated",
		"exclude_primary_key":       true,
		"exclude_nested_properties": `jsonencode([{"propertyName":"excluded_nested_updated"}])`,
	}
	contextUnsetScalars := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "incident_updated",
		"exclude_object_name":       "problem_updated",
		"include_property_name":     "sys_id_updated",
		"include_primary_key":       nil,
		"include_nested_properties": nil,
		"exclude_property_name":     "excluded_field_updated",
		"exclude_primary_key":       nil,
		"exclude_nested_properties": nil,
	}
	contextObjectsOnly := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
		"polling_interval":          "900s",
		"include_object_name":       "incident_updated",
		"exclude_object_name":       "problem_updated",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDatastreamStreamDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDatastreamStream_serviceNowWithProperties(contextCreate),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_serviceNowWithProperties(contextModifyFalse),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_serviceNowWithProperties(contextModifyTrue),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_serviceNowWithProperties(contextUnsetScalars),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_serviceNowUnsetPropertiesBlock(contextObjectsOnly),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_serviceNowUnsetObjectsBlocks(contextObjectsOnly),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_datastream_stream.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
		},
	})
}

func testAccDatastreamStream_serviceNowWithProperties(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sn-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sn-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-servicenow-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sn-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    service_now_source_config {
      polling_interval = "%{polling_interval}"
      include_objects {
        objects {
          object_name = "%{include_object_name}"
          properties {
            property_name = "%{include_property_name}"
            primary_key   = %{include_primary_key}
            properties    = %{include_nested_properties}
          }
        }
        objects {
          object_name = "%{exclude_object_name}"
        }
      }
      exclude_objects {
        objects {
          object_name = "%{exclude_object_name}"
          properties {
            property_name = "%{exclude_property_name}"
            primary_key   = %{exclude_primary_key}
            properties    = %{exclude_nested_properties}
          }
        }
      }
    }
  }

  destination_config {
    destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
    gcs_destination_config {
      path                   = "/mydata"
      file_rotation_mb       = 50
      file_rotation_interval = "60s"
      json_file_format {
        schema_file_format = "NO_SCHEMA_FILE"
        compression        = "GZIP"
      }
    }
  }

  backfill_none {}
}
`, context)
}

func testAccDatastreamStream_serviceNowUnsetPropertiesBlock(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sn-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sn-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-servicenow-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sn-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    service_now_source_config {
      polling_interval = "%{polling_interval}"
      include_objects {
        objects {
          object_name = "%{include_object_name}"
        }
        objects {
          object_name = "%{exclude_object_name}"
        }
      }
      exclude_objects {
        objects {
          object_name = "%{exclude_object_name}"
        }
      }
    }
  }

  destination_config {
    destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
    gcs_destination_config {
      path                   = "/mydata"
      file_rotation_mb       = 50
      file_rotation_interval = "60s"
      json_file_format {
        schema_file_format = "NO_SCHEMA_FILE"
        compression        = "GZIP"
      }
    }
  }

  backfill_none {}
}
`, context)
}

func testAccDatastreamStream_serviceNowUnsetObjectsBlocks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sn-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sn-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-servicenow-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sn-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    service_now_source_config {
      polling_interval = "%{polling_interval}"
    }
  }

  destination_config {
    destination_connection_profile = google_datastream_connection_profile.gcs_destination.id
    gcs_destination_config {
      path                   = "/mydata"
      file_rotation_mb       = 50
      file_rotation_interval = "60s"
      json_file_format {
        schema_file_format = "NO_SCHEMA_FILE"
        compression        = "GZIP"
      }
    }
  }

  backfill_none {}
}
`, context)
}
