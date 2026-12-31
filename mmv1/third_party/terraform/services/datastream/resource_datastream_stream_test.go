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
// the test finishes. This allows GA Stream tests to reference source connection profile
// types (e.g. salesforceProfile, salesforceMarketingCloudProfile) that are not yet
// exposed in GA google_datastream_connection_profile.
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

func TestAccDatastreamStream_salesforceFieldsUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	sourceProfile := testAccDatastreamBootstrapConnectionProfile(
		t,
		"us-central1",
		"tf-test-sf-profile"+randomSuffix,
		"salesforceProfile",
		map[string]interface{}{
			"domain": "example.my.salesforce.com",
			"oauth2ClientCredentials": map[string]interface{}{
				"clientId":     "test-client-id",
				"clientSecret": "test-client-secret",
			},
		},
	)

	context := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDatastreamStreamDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDatastreamStream_salesforceFieldsBasic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_datastream_stream.default", "source_config.0.salesforce_source_config.0.include_objects.0.objects.0.fields.0.nillable", "false"),
					resource.TestCheckResourceAttr("google_datastream_stream.default", "source_config.0.salesforce_source_config.0.exclude_objects.0.objects.0.fields.0.nillable", "false"),
				),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_salesforceFieldsModify(context),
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
				Config: testAccDatastreamStream_salesforceFieldsUnset(context),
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

func testAccDatastreamStream_salesforceFieldsBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sf-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sf-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-salesforce-fields-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sf-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_source_config {
      polling_interval = "600s"
      include_objects {
        objects {
          object_name = "Account"
          fields {
            name      = "Id"
            data_type = "id"
          }
          fields {
            name      = "Name"
            data_type = "string"
          }
        }
        objects {
          object_name = "Contact"
        }
      }
      exclude_objects {
        objects {
          object_name = "Contact"
          fields {
            name      = "Email"
            data_type = "email"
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

func testAccDatastreamStream_salesforceFieldsModify(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sf-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sf-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-salesforce-fields-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sf-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_source_config {
      polling_interval = "600s"
      include_objects {
        objects {
          object_name = "Account"
          fields {
            name      = "Id"
            data_type = "string"
          }
          fields {
            name      = "Name"
            data_type = "textarea"
          }
        }
        objects {
          object_name = "Contact"
        }
      }
      exclude_objects {
        objects {
          object_name = "Contact"
          fields {
            name      = "Email"
            data_type = "string"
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

func testAccDatastreamStream_salesforceFieldsUnset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sf-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sf-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-salesforce-fields-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sf-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_source_config {
      polling_interval = "600s"
      include_objects {
        objects {
          object_name = "Account"
          fields {
            name = "Id"
          }
          fields {
            name = "Name"
          }
        }
        objects {
          object_name = "Contact"
        }
      }
      exclude_objects {
        objects {
          object_name = "Contact"
          fields {
            name = "Email"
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

func TestAccDatastreamStream_salesforceMarketingCloudUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	sourceProfile := testAccDatastreamBootstrapConnectionProfile(
		t,
		"us-central1",
		"tf-test-sfmc-profile"+randomSuffix,
		"salesforceMarketingCloudProfile",
		map[string]interface{}{
			"subdomain": "example-subdomain",
			"oauthClientCredentials": map[string]interface{}{
				"clientId": "test-client-id",
				"clientSecret": map[string]interface{}{
					"rawValue": "test-client-secret",
				},
			},
		},
	)

	context := map[string]interface{}{
		"random_suffix":             randomSuffix,
		"source_connection_profile": sourceProfile,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDatastreamStreamDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDatastreamStream_sfmcBasic(context),
			},
			{
				ResourceName:            "google_datastream_stream.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"create_without_validation", "stream_id", "location", "desired_state"},
			},
			{
				Config: testAccDatastreamStream_sfmcModify(context),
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
				Config: testAccDatastreamStream_sfmcUnsetPropertyOptionals(context),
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
				Config: testAccDatastreamStream_sfmcUnsetPropertiesBlock(context),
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
				Config: testAccDatastreamStream_sfmcUnsetObjectsBlocks(context),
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

func testAccDatastreamStream_sfmcBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sfmc-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sfmc-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-sfmc-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sfmc-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_marketing_cloud_source_config {
      polling_interval              = "600s"
      full_refresh_polling_interval = "7200s"
      include_objects {
        objects {
          object_name = "campaigns"
          properties {
            property_name = "id"
            primary_key   = true
            properties = jsonencode([
              {
                propertyName = "nested_id"
                primaryKey   = true
              }
            ])
          }
          properties {
            property_name = "name"
            primary_key   = false
          }
        }
        objects {
          object_name = "assets"
        }
      }
      exclude_objects {
        objects {
          object_name = "assets"
          properties {
            property_name = "excluded_field"
            primary_key   = true
            properties = jsonencode([
              {
                propertyName = "excluded_nested"
                primaryKey   = true
              }
            ])
          }
          properties {
            property_name = "excluded_secondary"
            primary_key   = false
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

func testAccDatastreamStream_sfmcModify(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sfmc-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sfmc-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-sfmc-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sfmc-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_marketing_cloud_source_config {
      polling_interval              = "900s"
      full_refresh_polling_interval = "10800s"
      include_objects {
        objects {
          object_name = "campaigns_updated"
          properties {
            property_name = "id_updated"
            primary_key   = false
            properties = jsonencode([
              {
                propertyName = "nested_id_updated"
              }
            ])
          }
          properties {
            property_name = "name_updated"
            primary_key   = true
          }
        }
        objects {
          object_name = "assets_updated"
        }
      }
      exclude_objects {
        objects {
          object_name = "assets_updated"
          properties {
            property_name = "excluded_field_updated"
            primary_key   = false
            properties = jsonencode([
              {
                propertyName = "excluded_nested_updated"
              }
            ])
          }
          properties {
            property_name = "excluded_secondary_updated"
            primary_key   = true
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

func testAccDatastreamStream_sfmcUnsetPropertyOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sfmc-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sfmc-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-sfmc-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sfmc-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_marketing_cloud_source_config {
      polling_interval              = "900s"
      full_refresh_polling_interval = "10800s"
      include_objects {
        objects {
          object_name = "campaigns_updated"
          properties {
            property_name = "id_updated"
          }
          properties {
            property_name = "name_updated"
          }
        }
        objects {
          object_name = "assets_updated"
        }
      }
      exclude_objects {
        objects {
          object_name = "assets_updated"
          properties {
            property_name = "excluded_field_updated"
          }
          properties {
            property_name = "excluded_secondary_updated"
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

func testAccDatastreamStream_sfmcUnsetPropertiesBlock(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sfmc-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sfmc-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-sfmc-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sfmc-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_marketing_cloud_source_config {
      polling_interval              = "900s"
      full_refresh_polling_interval = "10800s"
      include_objects {
        objects {
          object_name = "campaigns_updated"
        }
        objects {
          object_name = "assets_updated"
        }
      }
      exclude_objects {
        objects {
          object_name = "assets_updated"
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

func testAccDatastreamStream_sfmcUnsetObjectsBlocks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "bucket" {
  name                        = "tf-test-sfmc-gcs-bucket%{random_suffix}"
  location                    = "US"
  uniform_bucket_level_access = true
}

resource "google_datastream_connection_profile" "gcs_destination" {
  display_name              = "GCS Destination Profile"
  location                  = "us-central1"
  connection_profile_id     = "tf-test-sfmc-gcs-dest%{random_suffix}"
  create_without_validation = true

  gcs_profile {
    bucket    = google_storage_bucket.bucket.name
    root_path = "/path"
  }
}

resource "google_datastream_stream" "default" {
  display_name              = "tf-sfmc-stream"
  location                  = "us-central1"
  stream_id                 = "tf-test-sfmc-stream%{random_suffix}"
  create_without_validation = true

  source_config {
    source_connection_profile = "%{source_connection_profile}"
    salesforce_marketing_cloud_source_config {
      polling_interval              = "900s"
      full_refresh_polling_interval = "10800s"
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
