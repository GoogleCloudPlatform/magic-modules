package dataproc_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/dataproc"
	_ "github.com/hashicorp/terraform-provider-google/google/services/dataprocmetastore"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storage"
)

func TestAccDataprocSessionTemplate_update(t *testing.T) {
	t.Parallel()

	resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
		{
			Member: "serviceAccount:service-{project_number}@dataproc-accounts.iam.gserviceaccount.com",
			Role:   "roles/cloudkms.cryptoKeyEncrypterDecrypter",
		},
	})

	context := map[string]interface{}{
		"project_name":    envvar.GetTestProjectFromEnv(),
		"kms_key_name":    kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-east1", "tf-bootstrap-dataproc-session-template-key1").CryptoKey.Name,
		"prevent_destroy": false,
		"subnetwork_name": BootstrapSubnetWithFirewallForDataprocBatches(t, "jupyer-session-test-network", "jupyter-session-test-subnetwork"),
		"random_suffix":   acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataprocSessionTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataprocSessionTemplate_preupdate(context),
			},
			{
				ResourceName:            "google_dataproc_session_template.dataproc_session_templates_jupyter_update",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"display_name", "jupyter_session.0.display_name", "labels", "location", "runtime_config.0.properties", "terraform_labels"},
			},
			{
				Config: testAccDataprocSessionTemplate_updated(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dataproc_session_template.dataproc_session_templates_jupyter_update", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_dataproc_session_template.dataproc_session_templates_jupyter_update",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"display_name", "jupyter_session.0.display_name", "labels", "location", "runtime_config.0.properties", "terraform_labels"},
			},
		},
	})
}

func testAccDataprocSessionTemplate_preupdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "dataproc_session_templates_jupyter_update" {
    name     = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jupyter-session-template%{random_suffix}"
    location = "us-east1"
    labels   = {"session_template_test": "terraform"}

    runtime_config {
      properties    = { "spark.dynamicAllocation.enabled": "false", "spark.executor.instances": "2" }
    }

    environment_config {
      execution_config {
        subnetwork_uri = "%{subnetwork_name}"
        ttl            = "3600s"
        network_tags   = ["tag1"]
      }
    }

    jupyter_session {
      kernel       = "PYTHON"
      display_name = "tf python kernel"
    }
}
`, context)
}

func testAccDataprocSessionTemplate_updated(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {
}

data "google_storage_project_service_account" "gcs_account" {
}

resource "google_dataproc_session_template" "dataproc_session_templates_jupyter_update" {
    name     = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jupyter-session-template%{random_suffix}"
    location      = "us-east1"
    labels        = {"session_template_test": "terraform"}

    runtime_config {
      properties    = { "spark.dynamicAllocation.enabled": "false", "spark.executor.instances": "2" }
      version = "2.2"
    }

    environment_config {
      execution_config {
        ttl = "4800s"
        network_tags = ["tag2"]
        kms_key = "%{kms_key_name}"
  subnetwork_uri = "%{subnetwork_name}"
        service_account = "${data.google_project.project.number}-compute@developer.gserviceaccount.com"
        staging_bucket = google_storage_bucket.bucket.name
      }
      peripherals_config {
        metastore_service = google_dataproc_metastore_service.ms.name
        spark_history_server_config {
          dataproc_cluster = google_dataproc_cluster.basic.id
        }
      }
    }

    jupyter_session {
      kernel       = "SCALA"
      display_name = "tf scala kernel"
    }
}

resource "google_storage_bucket" "bucket" {
  uniform_bucket_level_access = true
  name                        = "tf-test-dataproc-bucket%{random_suffix}"
  location                    = "US"
  force_destroy               = true
}

resource "google_dataproc_cluster" "basic" {
  name   = "tf-test-jupyter-session-template%{random_suffix}"
  region = "us-east1"

  cluster_config {
    # Keep the costs down with smallest config we can get away with
    software_config {
      override_properties = {
        "dataproc:dataproc.allow.zero.workers" = "true"
        "spark:spark.history.fs.logDirectory"  = "gs://${google_storage_bucket.bucket.name}/*/spark-job-history"
      }
    }

    gce_cluster_config {
      subnetwork = "%{subnetwork_name}"
    }

    endpoint_config {
      enable_http_port_access = true
    }

    master_config {
      num_instances = 1
      machine_type  = "n4-standard-2"
      disk_config {
        boot_disk_type    = "hyperdisk-balanced"
        boot_disk_size_gb = 35
      }
    }

    metastore_config {
      dataproc_metastore_service = google_dataproc_metastore_service.ms.name
    }
  }
}

resource "google_dataproc_metastore_service" "ms" {
  service_id = "tf-test-jupyter-session-template%{random_suffix}"
  location   = "us-east1"
  port       = 9080
  tier       = "DEVELOPER"

  maintenance_window {
    hour_of_day = 2
    day_of_week = "SUNDAY"
  }

  hive_metastore_config {
    version = "3.1.2"
  }

  network_config {
    consumers {
      subnetwork = "projects/%{project_name}/regions/us-east1/subnetworks/%{subnetwork_name}"
    }
  }
}
`, context)
}

func TestAccDataprocSessionTemplate_displayNameSparkConnect(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataprocSessionTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataprocSessionTemplate_displayNameSparkConnect(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.spark_connect", "display_name", "Spark Connect Template"),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.spark_connect",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
			{
				Config: testAccDataprocSessionTemplate_displayNameSparkConnectUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dataproc_session_template.spark_connect", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.spark_connect", "display_name", "Updated Spark Connect Template"),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.spark_connect",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
			{
				Config: testAccDataprocSessionTemplate_displayNameSparkConnectUnset(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dataproc_session_template.spark_connect", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.spark_connect", "display_name", ""),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.spark_connect",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
		},
	})
}

func testAccDataprocSessionTemplate_displayNameSparkConnect(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "spark_connect" {
  name         = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-sc-dn-%{random_suffix}"
  location     = "us-east1"
  display_name = "Spark Connect Template"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  spark_connect_session {
  }
}
`, context)
}

func testAccDataprocSessionTemplate_displayNameSparkConnectUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "spark_connect" {
  name         = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-sc-dn-%{random_suffix}"
  location     = "us-east1"
  display_name = "Updated Spark Connect Template"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  spark_connect_session {
  }
}
`, context)
}

func testAccDataprocSessionTemplate_displayNameSparkConnectUnset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "spark_connect" {
  name     = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-sc-dn-%{random_suffix}"
  location = "us-east1"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  spark_connect_session {
  }
}
`, context)
}

func TestAccDataprocSessionTemplate_displayNameJupyter(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataprocSessionTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataprocSessionTemplate_displayNameJupyter(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter", "display_name", "Top Level Jupyter Template"),
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter", "jupyter_session.0.display_name", ""),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.jupyter",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
			{
				Config:      testAccDataprocSessionTemplate_displayNameJupyterConflict(context),
				ExpectError: regexp.MustCompile("conflicts with"),
			},
			{
				Config: testAccDataprocSessionTemplate_displayNameJupyterUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dataproc_session_template.jupyter", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter", "display_name", "Updated Top Level Jupyter Template"),
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter", "jupyter_session.0.display_name", ""),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.jupyter",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
		},
	})
}

func testAccDataprocSessionTemplate_displayNameJupyter(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "jupyter" {
  name         = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jup-dn-%{random_suffix}"
  location     = "us-east1"
  display_name = "Top Level Jupyter Template"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  jupyter_session {
    kernel = "PYTHON"
  }
}
`, context)
}

func testAccDataprocSessionTemplate_displayNameJupyterUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "jupyter" {
  name         = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jup-dn-%{random_suffix}"
  location     = "us-east1"
  display_name = "Updated Top Level Jupyter Template"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  jupyter_session {
    kernel = "PYTHON"
  }
}
`, context)
}

func testAccDataprocSessionTemplate_displayNameJupyterConflict(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "jupyter" {
  name         = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jup-dn-%{random_suffix}"
  location     = "us-east1"
  display_name = "Top Level Name"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  jupyter_session {
    kernel       = "PYTHON"
    display_name = "Conflicting Nested Name"
  }
}
`, context)
}

func TestAccDataprocSessionTemplate_displayNameJupyterMigration(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataprocSessionTemplateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataprocSessionTemplate_displayNameJupyterLegacy(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter_migration", "display_name", ""),
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter_migration", "jupyter_session.0.display_name", "Legacy Jupyter Template"),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.jupyter_migration",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"display_name", "jupyter_session.0.display_name", "location"},
			},
			{
				Config: testAccDataprocSessionTemplate_displayNameJupyterLegacyUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dataproc_session_template.jupyter_migration", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter_migration", "display_name", ""),
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter_migration", "jupyter_session.0.display_name", "Legacy Jupyter Template Updated"),
				),
			},
			{
				Config: testAccDataprocSessionTemplate_displayNameJupyterMigrated(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dataproc_session_template.jupyter_migration", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter_migration", "display_name", "Legacy Jupyter Template Updated"),
					resource.TestCheckResourceAttr("google_dataproc_session_template.jupyter_migration", "jupyter_session.0.display_name", ""),
				),
			},
			{
				ResourceName:            "google_dataproc_session_template.jupyter_migration",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
		},
	})
}

func testAccDataprocSessionTemplate_displayNameJupyterLegacy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "jupyter_migration" {
  name     = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jup-mig-%{random_suffix}"
  location = "us-east1"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  jupyter_session {
    kernel       = "PYTHON"
    display_name = "Legacy Jupyter Template"
  }
}
`, context)
}

func testAccDataprocSessionTemplate_displayNameJupyterLegacyUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "jupyter_migration" {
  name     = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jup-mig-%{random_suffix}"
  location = "us-east1"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  jupyter_session {
    kernel       = "PYTHON"
    display_name = "Legacy Jupyter Template Updated"
  }
}
`, context)
}

func testAccDataprocSessionTemplate_displayNameJupyterMigrated(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataproc_session_template" "jupyter_migration" {
  name         = "projects/%{project_name}/locations/us-east1/sessionTemplates/tf-test-jup-mig-%{random_suffix}"
  location     = "us-east1"
  display_name = "Legacy Jupyter Template Updated"

  runtime_config {
    version = "2.2"
  }

  environment_config {
    execution_config {
      ttl = "3600s"
    }
  }

  jupyter_session {
    kernel = "PYTHON"
  }
}
`, context)
}
