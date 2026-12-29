package compute_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
)

func TestAccComputeRouter_addAndUpdateIdentifierRangeBgp(t *testing.T) {
	t.Parallel()

	testId := acctest.RandString(t, 10)
	routerName := fmt.Sprintf("tf-test-router-%s", testId)
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeRouterDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRouter_addIdentifierRangeBgp(routerName),
			},
			{
				ResourceName:      "google_compute_router.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRouter_updateIdentifierRangeBgp(routerName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_compute_router.foobar", "bgp.0.identifier_range", "169.254.8.8/30"),
					resource.TestCheckResourceAttrSet("google_compute_router.foobar", "router_id"),
				),
			},
			{
				ResourceName:      "google_compute_router.foobar",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccComputeRouter_resourceManagerTags(t *testing.T) {
	t.Parallel()
	org := envvar.GetTestOrgFromEnv(t)

	suffixName := acctest.RandString(t, 10)
	tagKeyResult := tags.BootstrapSharedTestTagKeyDetails(t, "crm-routers-tagkey", "organizations/"+org, make(map[string]interface{}))
	sharedTagkey, _ := tagKeyResult["shared_tag_key"]
	tagValueResult := tags.BootstrapSharedTestTagValueDetails(t, "crm-routers-tagvalue", sharedTagkey, org)
	routerName := fmt.Sprintf("tf-test-router-resource-manager-tags-%s", suffixName)
	networkName := fmt.Sprintf("tf-test-network-resource-manager-tags-%s-net", suffixName)
	subnetName := fmt.Sprintf("tf-test-subnet-resource-manager-tags-%s-subnet", suffixName)
	context := map[string]interface{}{
		"network_name": networkName,
		"subnet_name":  subnetName,
		"router_name":  routerName,
		"tag_key_id":   tagKeyResult["name"],
		"tag_value_id": tagValueResult["name"],
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeRouterDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRouter_resourceManagerTags(context),
			},
			{
				ResourceName:            "google_compute_router.foobar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"params"},
			},
		},
	})
}

func testAccComputeRouter_addIdentifierRangeBgp(routerName string) string {
	return fmt.Sprintf(`
resource "google_compute_network" "foobar" {
  name                    = "%s-net"
  auto_create_subnetworks = false
}

resource "google_compute_router" "foobar" {
  name    = "%s"
  network = google_compute_network.foobar.name
  bgp {
    asn               = 64514
    advertise_mode    = "CUSTOM"
    advertised_groups = ["ALL_SUBNETS"]
    advertised_ip_ranges {
      range = "1.2.3.4"
    }
    advertised_ip_ranges {
      range = "6.7.0.0/16"
    }
	identifier_range = "169.254.8.8/29"
    keepalive_interval = 25
  }
}
`, routerName, routerName)
}

func testAccComputeRouter_updateIdentifierRangeBgp(routerName string) string {
	return fmt.Sprintf(`
resource "google_compute_network" "foobar" {
  name                    = "%s-net"
  auto_create_subnetworks = false
}

resource "google_compute_router" "foobar" {
  name    = "%s"
  network = google_compute_network.foobar.name
  bgp {
    asn               = 64514
    advertise_mode    = "CUSTOM"
    advertised_groups = ["ALL_SUBNETS"]
    advertised_ip_ranges {
      range = "1.2.3.4"
    }
    advertised_ip_ranges {
      range = "6.7.0.0/16"
    }
	identifier_range = "169.254.8.8/30"
    keepalive_interval = 25
  }
}
`, routerName, routerName)
}

func testAccComputeRouter_resourceManagerTags(context map[string]interface{}) string {
	return acctest.Nprintf(`
		resource "google_compute_network" "foobar" {
		name                    = "%{network_name}"
		auto_create_subnetworks = false
		}

		resource "google_compute_subnetwork" "foobar" {
		name          = "%{subnet_name}"
		network       = google_compute_network.foobar.self_link
		ip_cidr_range = "10.0.0.0/16"
		}

		resource "google_compute_router" "foobar" {
		name    = "%{router_name}"
		region  = google_compute_subnetwork.foobar.region
		network = google_compute_network.foobar.name
		bgp {
			asn = 4294967294
			}
		params {
			resource_manager_tags = {
				"%{tag_key_id}" = "%{tag_value_id}"
				}
			}
		}
		`, context)
}
