package config_test

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/cloudbuild"
	_ "github.com/hashicorp/terraform-provider-google/google/services/config"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storage"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"google.golang.org/api/googleapi"
)

func TestAccConfigDeployment_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckConfigDeploymentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccConfigDeployment_basic(context),
			},
			{
				ResourceName:            "google_config_deployment.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy", "labels", "annotations"},
			},
			{
				Config: testAccConfigDeployment_update(context),
			},
			{
				ResourceName:            "google_config_deployment.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy", "labels", "annotations"},
			},
		},
	})
}

func testAccConfigDeployment_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-basic-%{random_suffix}"
  display_name = "Infra Manager Basic Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "network_admin" {
  project = "%{project}"
  role    = "roles/compute.networkAdmin"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_config_deployment" "basic" {
  name            = "tf-test-basic-deployment-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    git_source {
      repo      = "https://github.com/terraform-google-modules/terraform-google-network"
      directory = "modules/vpc"
      ref       = "main"
    }
    
    input_values {
      variable_name = "project_id"
      input_value   = jsonencode("%{project}")
    }
    input_values {
      variable_name = "network_name"
      input_value   = jsonencode("tf-test-network-%{random_suffix}")
    }
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.network_admin
  ]
}
`, context)
}

func testAccConfigDeployment_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-basic-%{random_suffix}"
  display_name = "Infra Manager Basic Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "network_admin" {
  project = "%{project}"
  role    = "roles/compute.networkAdmin"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_cloudbuild_worker_pool" "pool" {
  name = "tf-test-wp-%{random_suffix}"
  location = "us-central1"
  worker_config {
    disk_size_gb = 100
    machine_type = "e2-standard-8"
    no_external_ip = false
  }
}

resource "google_config_deployment" "basic" {
  name            = "tf-test-basic-deployment-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  labels = {
    env = "test"
  }

  quota_validation          = "ENABLED"
  import_existing_resources = true
  tf_version_constraint     = "=1.5.7"
  worker_pool               = google_cloudbuild_worker_pool.pool.id

  terraform_blueprint {
    git_source {
      repo      = "https://github.com/terraform-google-modules/terraform-google-network"
      directory = "modules/vpc"
      ref       = "main"
    }
    
    input_values {
      variable_name = "project_id"
      input_value   = jsonencode("%{project}")
    }
    input_values {
      variable_name = "network_name"
      input_value   = jsonencode("tf-test-network-%{random_suffix}")
    }
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.network_admin
  ]
}
`, context)
}

func TestAccConfigDeployment_full(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckConfigDeploymentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccConfigDeployment_full(context),
			},
			{
				ResourceName:            "google_config_deployment.full",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy", "labels", "annotations"},
			},
			{
				Config: testAccConfigDeployment_fullUpdate(context),
			},
			{
				ResourceName:            "google_config_deployment.full",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy", "labels", "annotations"},
			},
		},
	})
}

func testAccConfigDeployment_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-full-%{random_suffix}"
  display_name = "Infra Manager Full Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "storage_viewer" {
  project = "%{project}"
  role    = "roles/storage.objectViewer"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_storage_bucket" "blueprint_bucket" {
  name          = "tf-test-im-blueprint-bucket-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_storage_bucket_object" "blueprint_object" {
  name   = "blueprint.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "test-fixtures/blueprint.zip"
}

resource "google_storage_bucket" "artifacts_bucket" {
  name          = "tf-test-im-artifacts-bucket-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_config_deployment" "full" {
  name            = "tf-test-full-deployment-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true
  
  labels = {
    environment = "test"
  }
  
  annotations = {
    purpose = "full-field-testing"
  }

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.blueprint_object.name}"
    
    input_values {
      variable_name = "instance_name"
      input_value   = jsonencode("tf-test-instance-%{random_suffix}")
    }
  }

  artifacts_gcs_bucket = "gs://${google_storage_bucket.artifacts_bucket.name}"

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer
  ]
}
`, context)
}

func testAccConfigDeployment_fullUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-full-%{random_suffix}"
  display_name = "Infra Manager Full Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "storage_viewer" {
  project = "%{project}"
  role    = "roles/storage.objectViewer"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_storage_bucket" "blueprint_bucket" {
  name          = "tf-test-im-blueprint-bucket-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_storage_bucket_object" "blueprint_object" {
  name   = "blueprint.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "test-fixtures/blueprint.zip"
}

resource "google_storage_bucket" "artifacts_bucket" {
  name          = "tf-test-im-artifacts-bucket-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_config_deployment" "full" {
  name            = "tf-test-full-deployment-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  labels = {
    environment = "updated"
  }

  annotations = {
    purpose = "full-field-testing"
  }

  provider_config {
    source_type = "SERVICE_MAINTAINED"
  }

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.blueprint_object.name}"

    input_values {
      variable_name = "instance_name"
      input_value   = jsonencode("tf-test-instance-%{random_suffix}")
    }
  }

  artifacts_gcs_bucket = "gs://${google_storage_bucket.artifacts_bucket.name}"

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer
  ]
}
`, context)
}

func TestAccConfigDeployment_externalValues(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sourceZip := writeTestBlueprintZip(t, tmpDir, "source.zip", `
output "output_one" {
  value = "value_one"
}

output "output_two" {
  value = "value_two"
}
`)
	targetZip := writeTestBlueprintZip(t, tmpDir, "target.zip", `
variable "var_one" {
  type    = string
  default = "default_one"
}

variable "var_two" {
  type    = string
  default = "default_two"
}

output "result" {
  value = "${var.var_one}-${var.var_two}"
}
`)

	context := map[string]interface{}{
		"project":              envvar.GetTestProjectFromEnv(),
		"random_suffix":        acctest.RandString(t, 10),
		"source_blueprint_zip": sourceZip,
		"target_blueprint_zip": targetZip,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckConfigDeploymentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccConfigDeployment_externalValues(context),
			},
			{
				ResourceName:            "google_config_deployment.target",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy"},
			},
			{
				Config: testAccConfigDeployment_externalValuesUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_config_deployment.target", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_config_deployment.target",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy"},
			},
			{
				Config: testAccConfigDeployment_externalValuesUnset(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_config_deployment.target", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_config_deployment.target",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "force_destroy"},
			},
		},
	})
}

func testAccConfigDeployment_externalValues(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-ext-%{random_suffix}"
  display_name = "Infra Manager External Values Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "storage_viewer" {
  project = "%{project}"
  role    = "roles/storage.objectViewer"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_storage_bucket" "blueprint_bucket" {
  name          = "tf-test-im-ext-bp-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_storage_bucket_object" "source_blueprint" {
  name   = "source.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "%{source_blueprint_zip}"
}

resource "google_storage_bucket_object" "target_blueprint" {
  name   = "target.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "%{target_blueprint_zip}"
}

resource "google_config_deployment" "source_1" {
  name            = "tf-test-ext-src1-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.source_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}

resource "google_config_deployment" "source_2" {
  name            = "tf-test-ext-src2-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.source_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}

resource "google_config_deployment" "target" {
  name            = "tf-test-ext-tgt-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.target_blueprint.name}"

    external_values {
      variable_name = "var_one"
      deployment_source {
        deployment  = google_config_deployment.source_1.id
        output_name = "output_one"
      }
    }
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}
`, context)
}

func testAccConfigDeployment_externalValuesUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-ext-%{random_suffix}"
  display_name = "Infra Manager External Values Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "storage_viewer" {
  project = "%{project}"
  role    = "roles/storage.objectViewer"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_storage_bucket" "blueprint_bucket" {
  name          = "tf-test-im-ext-bp-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_storage_bucket_object" "source_blueprint" {
  name   = "source.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "%{source_blueprint_zip}"
}

resource "google_storage_bucket_object" "target_blueprint" {
  name   = "target.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "%{target_blueprint_zip}"
}

resource "google_config_deployment" "source_1" {
  name            = "tf-test-ext-src1-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.source_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}

resource "google_config_deployment" "source_2" {
  name            = "tf-test-ext-src2-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.source_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}

resource "google_config_deployment" "target" {
  name            = "tf-test-ext-tgt-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.target_blueprint.name}"

    external_values {
      variable_name = "var_two"
      deployment_source {
        deployment  = google_config_deployment.source_2.id
        output_name = "output_two"
      }
    }
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}
`, context)
}

func testAccConfigDeployment_externalValuesUnset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "sa" {
  account_id   = "tf-test-im-ext-%{random_suffix}"
  display_name = "Infra Manager External Values Test SA"
}

resource "google_project_iam_member" "binding" {
  project = "%{project}"
  role    = "roles/config.agent"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "storage_viewer" {
  project = "%{project}"
  role    = "roles/storage.objectViewer"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_storage_bucket" "blueprint_bucket" {
  name          = "tf-test-im-ext-bp-%{random_suffix}"
  location      = "US"
  force_destroy = true
}

resource "google_storage_bucket_object" "source_blueprint" {
  name   = "source.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "%{source_blueprint_zip}"
}

resource "google_storage_bucket_object" "target_blueprint" {
  name   = "target.zip"
  bucket = google_storage_bucket.blueprint_bucket.name
  source = "%{target_blueprint_zip}"
}

resource "google_config_deployment" "source_1" {
  name            = "tf-test-ext-src1-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.source_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}

resource "google_config_deployment" "source_2" {
  name            = "tf-test-ext-src2-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.source_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}

resource "google_config_deployment" "target" {
  name            = "tf-test-ext-tgt-%{random_suffix}"
  location        = "us-central1"
  service_account = "projects/%{project}/serviceAccounts/${google_service_account.sa.email}"
  force_destroy   = true

  terraform_blueprint {
    gcs_source = "gs://${google_storage_bucket.blueprint_bucket.name}/${google_storage_bucket_object.target_blueprint.name}"
  }

  depends_on = [
    google_project_iam_member.binding,
    google_project_iam_member.storage_viewer,
  ]
}
`, context)
}

func writeTestBlueprintZip(t *testing.T, dir, filename, mainTF string) string {
	t.Helper()
	zipPath := filepath.Join(dir, filename)
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("failed to create blueprint zip %s: %v", zipPath, err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{
		Name:     "main.tf",
		Method:   zip.Deflate,
		Modified: time.Unix(0, 0).UTC(),
	}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatalf("failed to create zip entry: %v", err)
	}
	if _, err := w.Write([]byte(mainTF)); err != nil {
		t.Fatalf("failed to write zip entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("failed to close zip writer: %v", err)
	}
	return zipPath
}

func testAccCheckConfigDeploymentDestroyProducer(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)

		for _, rs := range s.RootModule().Resources {
			if rs.Type != "google_config_deployment" {
				continue
			}

			if rs.Primary.ID == "" {
				return fmt.Errorf("Unable to verify delete of deployment ID is empty")
			}

			project, err := acctest.GetTestProject(rs.Primary, config)
			if err != nil {
				return err
			}

			parts := strings.Split(rs.Primary.ID, "/")
			deployment_id := parts[len(parts)-1]
			location := rs.Primary.Attributes["location"]

			url := fmt.Sprintf("https://config.googleapis.com/v1/projects/%s/locations/%s/deployments/%s", project, location, deployment_id)
			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   project,
				RawURL:    url,
				UserAgent: config.UserAgent,
			})
			if err != nil {
				if gerr, ok := err.(*googleapi.Error); ok && gerr.Code == 404 {
					return nil
				} else if ok {
					return fmt.Errorf("Error making GCP platform call: http code error : %d, http message error: %s", gerr.Code, gerr.Message)
				}
				return fmt.Errorf("Error making GCP platform call: %s", err.Error())
			}
			return fmt.Errorf("Deployment still exists")
		}

		return nil
	}
}
