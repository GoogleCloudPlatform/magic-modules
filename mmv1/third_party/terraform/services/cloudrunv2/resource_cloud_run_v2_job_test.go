package cloudrunv2_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/cloudrunv2"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
	_ "github.com/hashicorp/terraform-provider-google/google/services/vpcaccess"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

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
