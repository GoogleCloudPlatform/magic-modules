package memcache_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/memcache"
	"github.com/hashicorp/terraform-provider-google/google/services/servicenetworking"
)

func TestAccMemcacheInstance_update(t *testing.T) {
	t.Parallel()

	prefix := fmt.Sprintf("%d", acctest.RandInt(t))
	name := fmt.Sprintf("tf-test-%s", prefix)
	network := servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "memcache-instance-update-1")

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMemcacheInstanceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMemcacheInstance_update(prefix, name, network),
			},
			{
				ResourceName:            "google_memcache_instance.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"reserved_ip_range_id"},
			},
			{
				Config: testAccMemcacheInstance_update2(prefix, name, network),
			},
			{
				ResourceName:      "google_memcache_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccMemcacheInstance_update(prefix, name, network string) string {
	return fmt.Sprintf(`
resource "google_memcache_instance" "test" {
  name = "%s"
  region = "us-central1"
  authorized_network = data.google_compute_network.memcache_network.id

  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
  node_count = 1

  memcache_parameters {
    params = {
      "listen-backlog" = "2048"
      "max-item-size" = "8388608"
    }
  }
  reserved_ip_range_id = ["tf-bootstrap-addr-memcache-instance-update-1"]
}

data "google_compute_network" "memcache_network" {
  name = "%s"
}
`, name, network)
}

func testAccMemcacheInstance_update2(prefix, name, network string) string {
	return fmt.Sprintf(`
resource "google_memcache_instance" "test" {
  name = "%s"
  region = "us-central1"
  authorized_network = data.google_compute_network.memcache_network.id

  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
  node_count = 2

  memcache_parameters {
    params = {
      "listen-backlog" = "2048"
      "max-item-size" = "8388608"
    }
  }

  memcache_version = "MEMCACHE_1_6_15"
}

data "google_compute_network" "memcache_network" {
  name = "%s"
}
`, name, network)
}

func TestAccMemcacheInstance_deletionprotection(t *testing.T) {
	t.Parallel()

	prefix := fmt.Sprintf("%d", acctest.RandInt(t))
	name := fmt.Sprintf("tf-test-%s", prefix)
	network := servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "memcache-instance-update-1")

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMemcacheInstanceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMemcacheInstanceConfig(prefix, name, network, "us-central1", true), // deletion_protection = true
			},
			{
				ResourceName:            "google_memcache_instance.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"reserved_ip_range_id", "deletion_protection"},
			},
			{
				Config:      testAccMemcacheInstanceConfig(prefix, name, network, "us-west2", true), // deletion_protection = true
				ExpectError: regexp.MustCompile("deletion_protection"),
			},
			{
				Config: testAccMemcacheInstanceConfig(prefix, name, network, "us-central1", false), // deletion_protection = false
			},
			{
				ResourceName:            "google_memcache_instance.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"reserved_ip_range_id", "deletion_protection"},
			},
		},
	})
}

func testAccMemcacheInstanceConfig(prefix, name, network, region string, deletionProtection bool) string {
	return fmt.Sprintf(`
resource "google_memcache_instance" "test" {
  name = "%s"
  region = "%s"
  authorized_network = data.google_compute_network.memcache_network.id
  deletion_protection = %t
  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
  node_count = 1
  memcache_parameters {
    params = {
      "listen-backlog" = "2048"
      "max-item-size" = "8388608"
    }
  }
  reserved_ip_range_id = ["tf-bootstrap-addr-memcache-instance-update-1"]
}
data "google_compute_network" "memcache_network" {
  name = "%s"
}
`, name, region, deletionProtection, network)
}

func TestAccMemcacheInstance_outputFields(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"network_name":  servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "memcache-instance-update-1"),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMemcacheInstanceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMemcacheInstance_outputFields(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_memcache_instance.test", "state", "READY"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "update_time"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "effective_maintenance_version"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.memcache_version", "MEMCACHE_1_5"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "memcache_nodes.0.memcache_full_version"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "memcache_nodes.0.parameters.0.id"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.parameters.0.params.listen-backlog", "2048"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.parameters.0.params.max-item-size", "8388608"),
				),
			},
			{
				ResourceName:      "google_memcache_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccMemcacheInstance_outputFieldsUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_memcache_instance.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_memcache_instance.test", "state", "READY"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "update_time"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "effective_maintenance_version"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.memcache_version", "MEMCACHE_1_6_15"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "memcache_nodes.0.memcache_full_version"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.1.memcache_version", "MEMCACHE_1_6_15"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "memcache_nodes.1.memcache_full_version"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "memcache_nodes.0.parameters.0.id"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.parameters.0.params.listen-backlog", "2048"),
				),
			},
			{
				ResourceName:      "google_memcache_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccMemcacheInstance_outputFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_memcache_instance" "test" {
  name               = "tf-test-out-%{random_suffix}"
  region             = "us-central1"
  authorized_network = data.google_compute_network.memcache_network.id

  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
  node_count = 1

  memcache_parameters {
    params = {
      "listen-backlog" = "2048"
      "max-item-size"  = "8388608"
    }
  }
}

data "google_compute_network" "memcache_network" {
  name = "%{network_name}"
}
`, context)
}

func testAccMemcacheInstance_outputFieldsUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_memcache_instance" "test" {
  name               = "tf-test-out-%{random_suffix}"
  region             = "us-central1"
  authorized_network = data.google_compute_network.memcache_network.id

  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
  node_count = 2

  memcache_parameters {
    params = {
      "listen-backlog" = "2048"
      "max-item-size"  = "8388608"
    }
  }

  memcache_version = "MEMCACHE_1_6_15"
}

data "google_compute_network" "memcache_network" {
  name = "%{network_name}"
}
`, context)
}

func TestAccMemcacheInstance_basicOutputFields(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"network_name":  servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "vpc-network-1"),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMemcacheInstanceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMemcacheInstance_basicOutputFields(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_memcache_instance.test", "state", "READY"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "update_time"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "effective_maintenance_version"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.memcache_version", "MEMCACHE_1_5"),
					resource.TestCheckResourceAttrSet("google_memcache_instance.test", "memcache_nodes.0.memcache_full_version"),
					resource.TestCheckResourceAttr("google_memcache_instance.test", "memcache_nodes.0.parameters.#", "0"),
					resource.TestCheckResourceAttr("data.google_memcache_instance.test", "state", "READY"),
					resource.TestCheckResourceAttrSet("data.google_memcache_instance.test", "update_time"),
					resource.TestCheckResourceAttrSet("data.google_memcache_instance.test", "effective_maintenance_version"),
					resource.TestCheckResourceAttr("data.google_memcache_instance.test", "memcache_nodes.0.memcache_version", "MEMCACHE_1_5"),
					resource.TestCheckResourceAttrSet("data.google_memcache_instance.test", "memcache_nodes.0.memcache_full_version"),
				),
			},
			{
				ResourceName:      "google_memcache_instance.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccMemcacheInstance_basicOutputFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_memcache_instance" "test" {
  name               = "tf-test-bas-%{random_suffix}"
  region             = "us-central1"
  authorized_network = data.google_compute_network.memcache_network.id

  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
  node_count = 1
}

data "google_memcache_instance" "test" {
  name   = google_memcache_instance.test.name
  region = google_memcache_instance.test.region
}

data "google_compute_network" "memcache_network" {
  name = "%{network_name}"
}
`, context)
}
