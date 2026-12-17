package colab_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/colab"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	_ "github.com/hashicorp/terraform-provider-google/google/services/storage"
)

func TestAccColabNotebookExecution_customEnvFull(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":         envvar.GetTestProjectFromEnv(),
		"service_account": envvar.GetTestServiceAccountFromEnv(t),
		"key_name":        kms.BootstrapKMSKeyInLocation(t, "europe-west4").CryptoKey.Name,
		"network_name":    "tf-test-colab-exec-" + randomSuffix,
		"bucket":          "tf_test_colab_exec_" + randomSuffix,
		"random_suffix":   randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckColabNotebookExecutionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccColabNotebookExecution_customEnvFull(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "create_time"),
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "update_time"),
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "job_state"),
				),
			},
			{
				ResourceName:            "google_colab_notebook_execution.notebook-execution",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"custom_environment_spec.0.shielded_instance_config", "labels", "location", "notebook_execution_job_id", "terraform_labels", "workbench_runtime"},
			},
			{
				Config: testAccColabNotebookExecution_customEnvNoReservation(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "create_time"),
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "update_time"),
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "job_state"),
				),
			},
			{
				ResourceName:            "google_colab_notebook_execution.notebook-execution",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"custom_environment_spec.0.shielded_instance_config", "labels", "location", "notebook_execution_job_id", "terraform_labels", "workbench_runtime"},
			},
		},
	})
}

func TestAccColabNotebookExecution_gpuPartitionSize(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"service_account": envvar.GetTestServiceAccountFromEnv(t),
		"bucket":          "tf_test_colab_gpu_" + randomSuffix,
		"random_suffix":   randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckColabNotebookExecutionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccColabNotebookExecution_gpuPartitionSize(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "create_time"),
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "update_time"),
					resource.TestCheckResourceAttrSet("google_colab_notebook_execution.notebook-execution", "job_state"),
				),
			},
			{
				ResourceName:            "google_colab_notebook_execution.notebook-execution",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"custom_environment_spec.0.shielded_instance_config", "labels", "location", "notebook_execution_job_id", "terraform_labels", "workbench_runtime"},
			},
		},
	})
}

func testAccColabNotebookExecution_customEnvFull(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_network" "my_network" {
  name                    = "%{network_name}"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "my_subnetwork" {
  name          = "%{network_name}"
  network       = google_compute_network.my_network.id
  region        = "europe-west4"
  ip_cidr_range = "10.0.1.0/24"
}

resource "google_storage_bucket" "output_bucket" {
  name                        = "%{bucket}"
  location                    = "EU"
  force_destroy               = true
  uniform_bucket_level_access = true
}

resource "google_colab_notebook_execution" "notebook-execution" {
  display_name = "tf-test-notebook-execution-full-%{random_suffix}"
  location     = "europe-west4"

  direct_notebook_source {
    content = base64encode(<<EOT
    {
      "cells": [
        {
          "cell_type": "code",
          "execution_count": null,
          "metadata": {},
          "outputs": [],
          "source": [
            "print(\"Hello, World!\")"
          ]
        }
      ],
      "metadata": {
        "kernelspec": {
          "display_name": "Python 3",
          "language": "python",
          "name": "python3"
        },
        "language_info": {
          "codemirror_mode": {
            "name": "ipython",
            "version": 3
          },
          "file_extension": ".py",
          "mimetype": "text/x-python",
          "name": "python",
          "nbconvert_exporter": "python",
          "pygments_lexer": "ipython3",
          "version": "3.8.5"
        }
      },
      "nbformat": 4,
      "nbformat_minor": 4
    }
    EOT
    )
  }

  custom_environment_spec {
    machine_spec {
      machine_type = "e2-standard-4"
      tpu_topology = "2x2x1"
      reservation_affinity {
        reservation_affinity_type = "SPECIFIC_RESERVATION"
        key                       = "compute.googleapis.com/reservation-name"
        values                    = ["projects/%{project}/zones/europe-west4-a/reservations/tf-test-reservation-%{random_suffix}"]
      }
    }

    persistent_disk_spec {
      disk_type    = "pd-standard"
      disk_size_gb = 200
    }

    network_spec {
      enable_internet_access = true
      network                = google_compute_network.my_network.id
      subnetwork             = google_compute_subnetwork.my_subnetwork.id
    }
  }

  encryption_spec {
    kms_key_name = "%{key_name}"
  }

  labels = {
    "aiplatform.googleapis.com/colab_enterprise_entry_service" = "vertex"
  }

  schedule_resource_name = "projects/%{project}/locations/europe-west4/schedules/12345"
  gcs_output_uri         = "gs://${google_storage_bucket.output_bucket.name}"
  service_account        = "%{service_account}"

  depends_on = [
    google_storage_bucket.output_bucket,
  ]
}
`, context)
}

func testAccColabNotebookExecution_customEnvNoReservation(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_network" "my_network" {
  name                    = "%{network_name}"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "my_subnetwork" {
  name          = "%{network_name}"
  network       = google_compute_network.my_network.id
  region        = "europe-west4"
  ip_cidr_range = "10.0.1.0/24"
}

resource "google_storage_bucket" "output_bucket" {
  name                        = "%{bucket}"
  location                    = "EU"
  force_destroy               = true
  uniform_bucket_level_access = true
}

resource "google_colab_notebook_execution" "notebook-execution" {
  display_name = "tf-test-notebook-execution-no-res-%{random_suffix}"
  location     = "europe-west4"

  direct_notebook_source {
    content = base64encode(<<EOT
    {
      "cells": [
        {
          "cell_type": "code",
          "execution_count": null,
          "metadata": {},
          "outputs": [],
          "source": [
            "print(\"Hello, World!\")"
          ]
        }
      ],
      "metadata": {
        "kernelspec": {
          "display_name": "Python 3",
          "language": "python",
          "name": "python3"
        },
        "language_info": {
          "codemirror_mode": {
            "name": "ipython",
            "version": 3
          },
          "file_extension": ".py",
          "mimetype": "text/x-python",
          "name": "python",
          "nbconvert_exporter": "python",
          "pygments_lexer": "ipython3",
          "version": "3.8.5"
        }
      },
      "nbformat": 4,
      "nbformat_minor": 4
    }
    EOT
    )
  }

  custom_environment_spec {
    machine_spec {
      machine_type = "e2-standard-4"
      reservation_affinity {
        reservation_affinity_type = "NO_RESERVATION"
      }
    }

    persistent_disk_spec {
      disk_type    = "pd-standard"
      disk_size_gb = 200
    }

    network_spec {
      enable_internet_access = true
      network                = google_compute_network.my_network.id
      subnetwork             = google_compute_subnetwork.my_subnetwork.id
    }
  }

  gcs_output_uri  = "gs://${google_storage_bucket.output_bucket.name}"
  service_account = "%{service_account}"

  depends_on = [
    google_storage_bucket.output_bucket,
  ]
}
`, context)
}

func testAccColabNotebookExecution_gpuPartitionSize(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_storage_bucket" "output_bucket" {
  name                        = "%{bucket}"
  location                    = "US"
  force_destroy               = true
  uniform_bucket_level_access = true
}

resource "google_colab_notebook_execution" "notebook-execution" {
  display_name = "tf-test-notebook-execution-gpu-%{random_suffix}"
  location     = "us-central1"

  direct_notebook_source {
    content = base64encode(<<EOT
    {
      "cells": [
        {
          "cell_type": "code",
          "execution_count": null,
          "metadata": {},
          "outputs": [],
          "source": [
            "print(\"Hello, World!\")"
          ]
        }
      ],
      "metadata": {
        "kernelspec": {
          "display_name": "Python 3",
          "language": "python",
          "name": "python3"
        },
        "language_info": {
          "codemirror_mode": {
            "name": "ipython",
            "version": 3
          },
          "file_extension": ".py",
          "mimetype": "text/x-python",
          "name": "python",
          "nbconvert_exporter": "python",
          "pygments_lexer": "ipython3",
          "version": "3.8.5"
        }
      },
      "nbformat": 4,
      "nbformat_minor": 4
    }
    EOT
    )
  }

  custom_environment_spec {
    machine_spec {
      machine_type       = "a2-highgpu-1g"
      accelerator_type   = "NVIDIA_TESLA_A100"
      accelerator_count  = 1
      gpu_partition_size = "1g.5gb"
    }

    persistent_disk_spec {
      disk_type    = "pd-standard"
      disk_size_gb = 200
    }

    network_spec {
      enable_internet_access = true
    }
  }

  gcs_output_uri  = "gs://${google_storage_bucket.output_bucket.name}"
  service_account = "%{service_account}"

  depends_on = [
    google_storage_bucket.output_bucket,
  ]
}
`, context)
}
