package gkeonprem_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/gkeonprem"
)

func TestAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	updatePlanChecks := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("google_gkeonprem_bare_metal_node_pool.nodepool", plancheck.ResourceActionUpdate),
		},
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckGkeonpremBareMetalNodePoolDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateStart(context),
			},
			{
				ResourceName:            "google_gkeonprem_bare_metal_node_pool.nodepool",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations"},
			},
			{
				Config:           testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdate(context),
				ConfigPlanChecks: updatePlanChecks,
			},
			{
				ResourceName:            "google_gkeonprem_bare_metal_node_pool.nodepool",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations"},
			},
			{
				Config:           testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateZeroValues(context),
				ConfigPlanChecks: updatePlanChecks,
			},
			{
				ResourceName:            "google_gkeonprem_bare_metal_node_pool.nodepool",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations"},
			},
			{
				Config:           testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateMinAvailableZeroOnly(context),
				ConfigPlanChecks: updatePlanChecks,
			},
			{
				ResourceName:            "google_gkeonprem_bare_metal_node_pool.nodepool",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations"},
			},
			{
				Config:           testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateConcurrentOnly(context),
				ConfigPlanChecks: updatePlanChecks,
			},
			{
				ResourceName:            "google_gkeonprem_bare_metal_node_pool.nodepool",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations"},
			},
			{
				Config:           testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateStart(context),
				ConfigPlanChecks: updatePlanChecks,
			},
			{
				ResourceName:            "google_gkeonprem_bare_metal_node_pool.nodepool",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations"},
			},
		},
	})
}

func testAccGkeonpremBareMetalNodePool_clusterConfig(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_gkeonprem_bare_metal_cluster" "cluster" {
    name = "tf-test-cluster-%{random_suffix}"
    location = "us-west1"
    admin_cluster_membership = "projects/870316890899/locations/global/memberships/gkeonprem-terraform-test"
    bare_metal_version = "1.12.3"
    network_config {
      island_mode_cidr {
        service_address_cidr_blocks = ["172.26.0.0/16"]
        pod_address_cidr_blocks = ["10.240.0.0/13"]
      }
    }
    control_plane {
      control_plane_node_pool_config {
        node_pool_config {
          labels = {}
          operating_system = "LINUX"
          node_configs {
            labels = {}
            node_ip = "10.200.0.9"
          }
        }
      }
    }
    load_balancer {
      port_config {
        control_plane_load_balancer_port = 443
      }
      vip_config {
        control_plane_vip = "10.200.0.13"
        ingress_vip = "10.200.0.14"
      }
      metal_lb_config {
        address_pools {
          pool = "pool1"
          addresses = [
            "10.200.0.14/32",
            "10.200.0.15/32",
            "10.200.0.16/32",
            "10.200.0.17/32",
            "10.200.0.18/32",
            "fd00:1::f/128",
            "fd00:1::10/128",
            "fd00:1::11/128",
            "fd00:1::12/128"
          ]
        }
      }
    }
    storage {
      lvp_share_config {
        lvp_config {
          path = "/mnt/localpv-share"
          storage_class = "local-shared"
        }
        shared_path_pv_count = 5
      }
      lvp_node_mounts_config {
        path = "/mnt/localpv-disk"
        storage_class = "local-disks"
      }
    }
    security_config {
      authorization {
        admin_users {
          username = "admin@hashicorptest.com"
        }
      }
    }
  }
`, context)
}

func testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateStart(context map[string]interface{}) string {
	return testAccGkeonpremBareMetalNodePool_clusterConfig(context) + acctest.Nprintf(`
  resource "google_gkeonprem_bare_metal_node_pool" "nodepool" {
    name = "tf-test-nodepool-%{random_suffix}"
    location = "us-west1"
    bare_metal_cluster = google_gkeonprem_bare_metal_cluster.cluster.name
    annotations = {
      env = "test"
    }
    node_pool_config {
      operating_system = "LINUX"
      labels = {}
      node_configs {
        node_ip = "10.200.0.11"
        labels = {}
      }
    }
  }
`, context)
}

func testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdate(context map[string]interface{}) string {
	return testAccGkeonpremBareMetalNodePool_clusterConfig(context) + acctest.Nprintf(`
  resource "google_gkeonprem_bare_metal_node_pool" "nodepool" {
    name = "tf-test-nodepool-%{random_suffix}"
    location = "us-west1"
    bare_metal_cluster = google_gkeonprem_bare_metal_cluster.cluster.name
    annotations = {
      env = "test-update"
    }
    node_pool_config {
      operating_system = "LINUX"
      labels = {}
      node_configs {
        node_ip = "10.200.0.12"
        labels = {}
      }
      kubelet_config {
        registry_pull_qps = 10
        registry_burst = 12
        serialize_image_pulls_disabled = true
      }
    }
    upgrade_policy {
      parallel_upgrade_config {
        concurrent_nodes = 2
        minimum_available_nodes = 1
      }
    }
  }
`, context)
}

func testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateZeroValues(context map[string]interface{}) string {
	return testAccGkeonpremBareMetalNodePool_clusterConfig(context) + acctest.Nprintf(`
  resource "google_gkeonprem_bare_metal_node_pool" "nodepool" {
    name = "tf-test-nodepool-%{random_suffix}"
    location = "us-west1"
    bare_metal_cluster = google_gkeonprem_bare_metal_cluster.cluster.name
    annotations = {
      env = "test-update-zero"
    }
    node_pool_config {
      operating_system = "LINUX"
      labels = {}
      node_configs {
        node_ip = "10.200.0.12"
        labels = {}
      }
      kubelet_config {
        registry_pull_qps = 0
        registry_burst = 0
        serialize_image_pulls_disabled = false
      }
    }
    upgrade_policy {
      parallel_upgrade_config {
        concurrent_nodes = 3
        minimum_available_nodes = 0
      }
    }
  }
`, context)
}

func testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateMinAvailableZeroOnly(context map[string]interface{}) string {
	return testAccGkeonpremBareMetalNodePool_clusterConfig(context) + acctest.Nprintf(`
  resource "google_gkeonprem_bare_metal_node_pool" "nodepool" {
    name = "tf-test-nodepool-%{random_suffix}"
    location = "us-west1"
    bare_metal_cluster = google_gkeonprem_bare_metal_cluster.cluster.name
    annotations = {
      env = "test-update-min-zero-only"
    }
    node_pool_config {
      operating_system = "LINUX"
      labels = {}
      node_configs {
        node_ip = "10.200.0.12"
        labels = {}
      }
      kubelet_config {}
    }
    upgrade_policy {
      parallel_upgrade_config {
        minimum_available_nodes = 0
      }
    }
  }
`, context)
}

func testAccGkeonpremBareMetalNodePool_bareMetalNodePoolUpdateConcurrentOnly(context map[string]interface{}) string {
	return testAccGkeonpremBareMetalNodePool_clusterConfig(context) + acctest.Nprintf(`
  resource "google_gkeonprem_bare_metal_node_pool" "nodepool" {
    name = "tf-test-nodepool-%{random_suffix}"
    location = "us-west1"
    bare_metal_cluster = google_gkeonprem_bare_metal_cluster.cluster.name
    annotations = {
      env = "test-update-concurrent-only"
    }
    node_pool_config {
      operating_system = "LINUX"
      labels = {}
      node_configs {
        node_ip = "10.200.0.12"
        labels = {}
      }
    }
    upgrade_policy {
      parallel_upgrade_config {
        concurrent_nodes = 2
      }
    }
  }
`, context)
}
