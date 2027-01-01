package cloudrunv2_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/cloudrunv2"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolGcsVolume(t *testing.T) {
	acctest.SkipIfVcr(t)
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2WorkerPoolDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolGcsVolume(context),
			},
			{
				ResourceName:            "google_cloud_run_v2_worker_pool.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"name", "location", "annotations", "labels", "terraform_labels", "launch_stage", "deletion_protection"},
			},
		},
	})
}

func testAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolGcsVolume(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_worker_pool" "default" {
  name     = "tf-test-cloudrun-worker-pool%{random_suffix}"
  description = "description creating"
  location = "us-central1"
  deletion_protection = false
  

  annotations = {
    generated-by = "magic-modules"
  }
  
  labels = {
    label-1 = "value-1"
  }
  client = "client-1"
  client_version = "client-version-1"
  template {
    labels = {
      label-1 = "value-1"
    }
    service_account = google_service_account.service_account.email
    annotations = {
      generated-by = "magic-modules"
    }
    volumes {
      name = "gcs"
      gcs {
        bucket = "gcp-public-data-landsat"
        read_only = true
        mount_options = ["log-severity=info"]
      }
    }
    containers {
      name = "container-1"
      image = "us-docker.pkg.dev/cloudrun/container/worker-pool"
      env {
        name = "SOURCE"
        value = "remote"
      }
      env {
        name = "TARGET"
        value = "home"
      }
      volume_mounts {
        name = "gcs"
        mount_path = "/mnt/landsat"
        sub_path = "/LM01"
      }
      resources {
        limits = {
          cpu = "4"
          memory = "2Gi"
        }
      }
    }
  }
}

resource "google_service_account" "service_account" {
  account_id   = "tf-test-my-account%{random_suffix}"
  display_name = "Test Service Account"
}
`, context)
}

func TestAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolAttributionLabel(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix":        acctest.RandString(t, 10),
		"add_attribution":      "true",
		"attribution_strategy": "CREATION_ONLY",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudRunV2WorkerPoolDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolWithAttributionLabel(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "labels.%", "1"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "labels.user_label", "foo"),

					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "terraform_labels.%", "2"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "terraform_labels.user_label", "foo"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "terraform_labels.goog-terraform-provisioned", "true"),

					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "effective_labels.%", "2"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "effective_labels.user_label", "foo"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "effective_labels.goog-terraform-provisioned", "true"),
				),
			},
			{
				Config: testAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolWithAttributionLabelUpdate(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "labels.%", "1"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "labels.user_label", "bar"),

					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "terraform_labels.%", "2"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "terraform_labels.user_label", "bar"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "terraform_labels.goog-terraform-provisioned", "true"),

					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "effective_labels.%", "2"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "effective_labels.user_label", "bar"),
					resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "effective_labels.goog-terraform-provisioned", "true"),
				),
			},
		},
	})
}

func testAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolWithAttributionLabel(context map[string]interface{}) string {
	return acctest.Nprintf(`
provider "google" {
  add_terraform_attribution_label               = %{add_attribution}
  terraform_attribution_label_addition_strategy = "%{attribution_strategy}"
}

resource "google_cloud_run_v2_worker_pool" "default" {
  name     = "tf-test-cloudrun-worker-pool%{random_suffix}"
  location = "us-central1"
  deletion_protection = false
  

  labels = {
    user_label = "foo"
  }

  template {
    containers {
      image = "us-docker.pkg.dev/cloudrun/container/worker-pool"
    }
  }
}
`, context)
}

func testAccCloudRunV2WorkerPool_cloudrunv2WorkerPoolWithAttributionLabelUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
provider "google" {
  add_terraform_attribution_label               = %{add_attribution}
  terraform_attribution_label_addition_strategy = "%{attribution_strategy}"
}

resource "google_cloud_run_v2_worker_pool" "default" {
  name     = "tf-test-cloudrun-worker-pool%{random_suffix}"
  location = "us-central1"
  deletion_protection = false
  

  labels = {
    user_label = "bar"
  }

  template {
    containers {
      image = "us-docker.pkg.dev/cloudrun/container/worker-pool"
    }
  }
}
`, context)
}

func TestAccCloudRunV2WorkerPool_updateKeepsOutOfBandInstanceCount(t *testing.T) {
	t.Parallel()
	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"description":   "description creating",
	}
	updated := map[string]interface{}{
		"random_suffix": context["random_suffix"],
		"description":   "description updating",
	}
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		// Plans skip refresh, so step 2 plans from step 1's state like a plan saved before the
		// PreConfig write; the apply of that plan must not put the old value back.
		AdditionalCLIOptions: &resource.AdditionalCLIOptions{Plan: resource.PlanOptions{NoRefresh: true}},
		CheckDestroy:         testAccCheckCloudRunV2WorkerPoolDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudRunV2WorkerPool_ignoredInstanceCount(context),
			},
			{
				PreConfig: testAccCloudRunV2PatchOutOfBand(t, "workerPools", fmt.Sprintf("tf-test-cloudrun-worker-pool%s", context["random_suffix"]), "scaling.manualInstanceCount", map[string]interface{}{"scaling": map[string]interface{}{"manualInstanceCount": 1}}),
				Config:    testAccCloudRunV2WorkerPool_ignoredInstanceCount(updated),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("google_cloud_run_v2_worker_pool.default", plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr("google_cloud_run_v2_worker_pool.default", "scaling.0.manual_instance_count", "1"),
			},
		},
	})
}

func testAccCloudRunV2WorkerPool_ignoredInstanceCount(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_cloud_run_v2_worker_pool" "default" {
  name     = "tf-test-cloudrun-worker-pool%{random_suffix}"
  description = "%{description}"
  location = "us-central1"
  deletion_protection = false
  scaling {
    manual_instance_count = 0
  }
  template {
    containers {
      image = "us-docker.pkg.dev/cloudrun/container/worker-pool"
    }
  }
  lifecycle {
    ignore_changes = [scaling[0].manual_instance_count]
  }
}
`, context)
}
