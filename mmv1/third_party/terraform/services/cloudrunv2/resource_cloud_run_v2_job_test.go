package cloudrunv2_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/cloudrunv2"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
	_ "github.com/hashicorp/terraform-provider-google/google/services/vpcaccess"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccCloudRunV2Job_cloudrunv2JobFullUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix":     acctest.RandString(t, 10),
		"base_image_uri":    "us-central1-docker.pkg.dev/serverless-runtimes/google-22/runtimes/nodejs22",
		"startup_cpu_boost": false,
	}
	contextUnsetBaseImageUri := map[string]interface{}{
		"random_suffix":     context["random_suffix"],
		"base_image_uri":    nil,
		"startup_cpu_boost": true,
	}
	contextUnsetStartupCpuBoost := map[string]interface{}{
		"random_suffix":     context["random_suffix"],
		"base_image_uri":    nil,
		"startup_cpu_boost": nil,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobFull(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobFullUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_cloud_run_v2_job.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "labels", "terraform_labels", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobFullUpdate(contextUnsetBaseImageUri),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_cloud_run_v2_job.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "labels", "terraform_labels", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobFullUpdate(contextUnsetStartupCpuBoost),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_cloud_run_v2_job.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "labels", "terraform_labels", "annotations", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobFull(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "tf-test-cloudrun-job%{random_suffix}"
    location = "us-central1"
    launch_stage = "BETA"
    labels = {
      label-1 = "value-1"
    }
    annotations = {
      job-annotation-1 = "job-value-1"
    }
    client = "client-1"
    client_version = "client-version-1"
    
    template {
      labels = {
        label-1 = "value-1"
      }
      annotations = {
        temp-annotation-1 = "temp-value-1"
      }
      parallelism = 4
      task_count = 4
      delay_execution = false
      template {
        timeout = "300s"
        service_account = google_service_account.service_account.email
        execution_environment = "EXECUTION_ENVIRONMENT_GEN2"
        containers {
          name = "container-1"
          image = "us-docker.pkg.dev/cloudrun/container/hello"
          base_image_uri = "us-central1-docker.pkg.dev/serverless-runtimes/google-22-full/runtimes/nodejs22"
          args = ["https://cloud.google.com/run", "www.google.com"]
          command = ["/bin/echo"]
          env {
            name = "SOURCE"
            value = "remote"
          }
          env {
            name = "TARGET"
            value = "home"
          }
          ports {
            name = "h2c"
            container_port = 8080
          }
          resources {
            limits = {
              cpu = "4"
              memory = "2Gi"
            }
            startup_cpu_boost = true
          }
        }
        max_retries = 5
      }
    }

    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
  resource "google_service_account" "service_account" {
    account_id   = "tf-test-my-account%{random_suffix}"
    display_name = "Test Service Account"
  }
`, context)
}

func testAccCloudRunV2Job_cloudrunv2JobFullUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "tf-test-cloudrun-job%{random_suffix}"
  location = "us-central1"
  launch_stage = "BETA"
  deletion_protection = false
  binary_authorization {
    use_default = true
    breakglass_justification = "Some justification"
  }
  labels = {
    label-1 = "value-update"
  }
  annotations = {
    job-annotation-1 = "job-value-update"
  }
  client = "client-update"
  client_version = "client-version-update"
  
  template {
    labels = {
      label-1 = "value-update"
    }
    annotations = {
      temp-annotation-1 = "temp-value-update"
    }
    parallelism = 2
    task_count = 8
    delay_execution = true
    template {
      timeout = "500s"
      service_account = google_service_account.service_account.email
      execution_environment = "EXECUTION_ENVIRONMENT_GEN2"
      containers {
        name = "container-update"
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        base_image_uri = "%{base_image_uri}"
        args = ["https://cloud.google.com/run"]
        command = ["printenv"]
        env {
          name = "SOURCE_UPDATE"
          value = "remote-update"
        }
        env {
          name = "TARGET_UPDATE"
          value = "home-update"
        }
        ports {
          name = "h2c"
          container_port = 8080
        }
        resources {
          limits = {
            cpu = "2"
            memory = "8Gi"
          }
          startup_cpu_boost = %{startup_cpu_boost}
        }
      }
      vpc_access{
        connector = google_vpc_access_connector.connector.id
        egress = "ALL_TRAFFIC"
      }
      max_retries = 0
    }
  }
}
resource "google_service_account" "service_account" {
  account_id   = "tf-test-my-account%{random_suffix}"
  display_name = "Test Service Account"
}
resource "google_vpc_access_connector" "connector" {
  name          = "tf-test-run-vpc%{random_suffix}"
  subnet {
    name = google_compute_subnetwork.custom_test.name
  }
  machine_type = "e2-standard-4"
  min_instances = 2
  max_instances = 3
  region        = "us-central1"
}
resource "google_compute_subnetwork" "custom_test" {
  name          = "tf-test-run-subnetwork%{random_suffix}"
  ip_cidr_range = "10.2.0.0/28"
  region        = "us-central1"
  network       = google_compute_network.custom_test.id
}
resource "google_compute_network" "custom_test" {
  name                    = "tf-test-run-network%{random_suffix}"
  auto_create_subnetworks = false
}
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithDirectVPCUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
		"project":  envvar.GetTestProjectFromEnv(),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithDirectVPC(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithDirectVPCAndNamedBinAuthPolicyUpdate(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobWithDirectVPC(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    launch_stage = "BETA"
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
        }
        vpc_access {
          network_interfaces {
            network = "default"
          }
        }
      }
    }

    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
`, context)
}

func testAccCloudRunV2Job_cloudrunv2JobWithDirectVPCAndNamedBinAuthPolicyUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    launch_stage = "BETA"
    binary_authorization {
      policy = "projects/%{project}/platforms/cloudRun/policies/my-policy"
      breakglass_justification = "Some justification"
    }
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
        }
        vpc_access {
          network_interfaces {
            network = "my-network"
            subnetwork = "my-network"
            tags = ["tag1", "tag2", "tag3"]
          }
        }
      }
    }

    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithGcsUpdate(t *testing.T) {
	acctest.SkipIfVcr(t)
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2BasicJob(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithGcsVolume(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2BasicJob(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
        }
      }
    }

    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
`, context)
}

func testAccCloudRunV2Job_cloudrunv2JobWithGcsVolume(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
          volume_mounts {
            name = "gcs"
            mount_path = "/mnt/gcs"
            sub_path = "/LM01"
          }
        }
        volumes {
          name = "gcs"
          gcs {
            bucket = "gcp-public-data-landsat"
            read_only = true
            mount_options = ["log-severity=info"]
          }
        }
      }
    }
    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithNfsUpdate(t *testing.T) {
	acctest.SkipIfVcr(t)
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2BasicJob(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithNfsVolume(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobWithNfsVolume(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
          volume_mounts {
            name = "nfs"
            mount_path = "/mnt/nfs"
          }
        }
        volumes {
          name = "nfs"
          nfs {
            server = "10.0.10.10"
            path = "/"
            read_only = true
          }
        }
      }
    }
    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithTags(t *testing.T) {
	t.Parallel()

	org := envvar.GetTestOrgFromEnv(t)
	tagKeyResult := tags.BootstrapSharedTestTagKeyDetails(t, "cloud-run-tagkey", "organizations/"+org, make(map[string]interface{}))
	sharedTagkey := tagKeyResult["shared_tag_key"]
	tagValueResult := tags.BootstrapSharedTestTagValueDetails(t, "cloud-run-tagvalue", sharedTagkey, org)

	context := map[string]interface{}{}
	context["random_suffix"] = acctest.RandString(t, 10)
	context["tag_key_id"] = tagKeyResult["name"]
	context["tag_value_id"] = tagValueResult["name"]

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithTags(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection", "tags"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobWithTags(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "tf-test-cloudrun-tags-job%{random_suffix}"
  location = "us-central1"
  deletion_protection = false
  tags = {
    "%{tag_key_id}" = "%{tag_value_id}"
  }
  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/job"
      }
    }
  }
}
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobTCPProbesUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithEmptyTCPStartupProbe(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobUpdateWithTCPStartupProbe(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
		},
	})
}

func TestAccCloudRunV2Job_cloudrunv2JobHTTPProbesUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobUpdateWithEmptyHTTPStartupProbe(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobUpdateWithHTTPStartupProbe(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
		},
	})
}

func TestAccCloudRunV2Job_cloudrunv2JobGRPCProbesUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudRunJobUpdateWithEmptyGRPCStartupProbe(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudRunJobUpdateWithGRPCStartupProbe(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobWithEmptyTCPStartupProbe(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/job"
        ports {
          container_port = 8080
        }
        startup_probe {
          tcp_socket {}
        }
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudrunv2JobUpdateWithTCPStartupProbe(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        startup_probe {
          initial_delay_seconds = 2
          period_seconds = 1
          timeout_seconds = 5
          failure_threshold = 2
          tcp_socket {
            port = 8080
          }
        }
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudrunv2JobUpdateWithEmptyHTTPStartupProbe(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        startup_probe {
          http_get {}
        }
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudrunv2JobUpdateWithHTTPStartupProbe(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        startup_probe {
          initial_delay_seconds = 3
          period_seconds = 2
          timeout_seconds = 6
          failure_threshold = 3
          http_get {
            path = "/some-path"
            port = 8080
            http_headers {
              name = "User-Agent"
              value = "magic-modules"
            }
            http_headers {
              name = "Some-Name"
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudRunJobUpdateWithEmptyGRPCStartupProbe(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        startup_probe {
          grpc {}
        }
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudRunJobUpdateWithGRPCStartupProbe(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        startup_probe {
          grpc {
            port = 8080
            service = "grpc.health.v1.Health"
          }
        }
      }
    }
  }
}
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobDependsOnUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudRunJobWithoutDependsOn(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudRunJobWithDependsOn(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudRunJobWithDependsOnUpdate(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudRunJobWithoutDependsOn(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        name  = "foo"
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        startup_probe {
          grpc {}
        }
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudRunJobWithDependsOn(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        name  = "foo"
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        startup_probe {
          grpc {}
        }
      }
      containers {
        name  = "bar"
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        depends_on = [
          "foo"
        ]
      }
    }
  }
}
`, context)
}

func testAccCloudRunV2Job_cloudRunJobWithDependsOnUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_job" "default" {
  name     = "%{job_name}"
  location = "us-central1"
  deletion_protection = false

  template {
    template {
      containers {
        name  = "baz"
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        startup_probe {
          grpc {}
        }
      }
      containers {
        name  = "bar"
        image = "us-docker.pkg.dev/cloudrun/container/hello"
        ports {
          container_port = 8080
        }
        depends_on = [
          "baz"
        ]
      }
    }
  }
}
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithStartExecutionTokenUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context1 := map[string]interface{}{
		"job_name": jobName,
		"token":    "token1",
	}
	context2 := map[string]interface{}{
		"job_name": jobName,
		"token":    "token2",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithStartExecutionToken(context1),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithStartExecutionToken(context2),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func TestAccCloudRunV2Job_cloudrunv2JobStartExecutionTokenAfterOutOfBandRun(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
		"token":    "token1",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithStartExecutionToken(context),
			},
			{
				PreConfig: testAccCloudRunV2JobRunOutOfBand(t, jobName),
				Config:    testAccCloudRunV2Job_cloudrunv2JobWithStartExecutionToken(context),
				PlanOnly:  true,
			},
		},
	})
}

func testAccCloudRunV2JobRunOutOfBand(t *testing.T, jobName string) func() {
	return func() {
		config := acctest.GoogleProviderConfig(t)
		project := envvar.GetTestProjectFromEnv()
		url := fmt.Sprintf("%sprojects/%s/locations/us-central1/jobs/%s", transport_tpg.BaseUrl(cloudrunv2.Product, config), project, jobName)

		op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "POST",
			Project:   project,
			RawURL:    url + ":run",
			UserAgent: config.UserAgent,
		})
		if err != nil {
			t.Errorf("Error running job %s out of band: %s", jobName, err)
			return
		}
		if err := cloudrunv2.CloudRunV2OperationWaitTime(config, op, project, "Running Job", config.UserAgent, 10*time.Minute); err != nil {
			t.Errorf("Error waiting for out of band run of job %s: %s", jobName, err)
			return
		}

		job, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   project,
			RawURL:    url,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			t.Errorf("Error reading job %s: %s", jobName, err)
			return
		}
		if token, ok := job["startExecutionToken"]; ok && token != "" {
			t.Errorf("Expected the API to clear startExecutionToken on job %s after an out of band run, got %q", jobName, token)
		}
	}
}

func testAccCloudRunV2Job_cloudrunv2JobWithStartExecutionToken(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    start_execution_token = "%{token}"
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
        }
      }
    }
  }
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithRunExecutionTokenUpdate(t *testing.T) {
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job%s", acctest.RandString(t, 10))
	context1 := map[string]interface{}{
		"job_name": jobName,
		"token":    "token1",
	}
	context2 := map[string]interface{}{
		"job_name": jobName,
		"token":    "token2",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithRunExecutionToken(context1),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithRunExecutionToken(context2),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobWithRunExecutionToken(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    run_execution_token = "%{token}"
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
        }
      }
    }
  }
`, context)
}

func TestAccCloudRunV2Job_cloudrunv2JobWithGpuUpdate(t *testing.T) {
	acctest.SkipIfVcr(t)
	t.Parallel()

	jobName := fmt.Sprintf("tf-test-cloudrun-job-gpu%s", acctest.RandString(t, 10))
	context := map[string]interface{}{
		"job_name": jobName,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2JobDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2Job_cloudrunv2BasicJob(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
			{
				Config: testAccCloudRunV2Job_cloudrunv2JobWithGpu(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_job.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2Job_cloudrunv2JobWithGpu(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_cloud_run_v2_job" "default" {
    name     = "%{job_name}"
    location = "us-central1"
    deletion_protection = false
    template {
      template {
        containers {
          image = "us-docker.pkg.dev/cloudrun/container/job"
          resources {
            limits = {
              "cpu" = "4"
              "memory" = "16Gi"
              "nvidia.com/gpu" = "1"
            }
          }
        }
        node_selector {
          accelerator = "nvidia-l4"
        }
        gpu_zonal_redundancy_disabled = true
      }
    }
    lifecycle {
      ignore_changes = [
        launch_stage,
      ]
    }
  }
`, context)
}
