package networkservices_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/networkservices"
)

func TestAccNetworkServicesAgentGateway_networkServicesAgentGatewayUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"name":          "tf-test-my-full-agent-gateway" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckNetworkServicesAgentGatewayDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccNetworkServicesAgentGateway_networkServicesAgentGatewayUpdate(context),
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "location", "name", "terraform_labels"},
			},
			{
				Config: testAccNetworkServicesAgentGateway_networkServicesAgentGatewayUpdateStep3(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"google_network_services_agent_gateway.default",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "location", "name", "terraform_labels"},
			},
			{
				Config: testAccNetworkServicesAgentGateway_networkServicesAgentGatewayUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"google_network_services_agent_gateway.default",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "location", "name", "terraform_labels"},
			},
		},
	})
}

func testAccNetworkServicesAgentGateway_networkServicesAgentGatewayUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_network_services_agent_gateway" "default" {
  name     = "%{name}"
  location = "us-central1"
  description = "A very full configuration for Agent Gateway"
  labels = {
    env = "prod"
    tier = "silver"
  }

  protocols = ["MCP"]
  google_managed {
    governed_access_path = "AGENT_TO_ANYWHERE"
  }

  registries = [
    "//agentregistry.googleapis.com/projects/%{project}/locations/us-central1"
  ]

  network_config {
    egress {
      network_attachment = google_compute_network_attachment.default.id
    }
  }

  depends_on = [google_project_service.agent_registry]
}
`, context) + testAccNetworkServicesAgentGateway_sharedNetworkResources(context)
}

func testAccNetworkServicesAgentGateway_sharedNetworkResources(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project_service" "agent_registry" {
  service            = "agentregistry.googleapis.com"
  disable_on_destroy = false
}

resource "google_compute_network" "default" {
  name                    = "%{name}-net"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "default" {
  name          = "%{name}-subnet"
  region        = "us-central1"
  network       = google_compute_network.default.id
  ip_cidr_range = "10.0.0.0/16"
}

resource "google_compute_network_attachment" "default" {
  name                  = "%{name}-na"
  region                = "us-central1"
  connection_preference = "ACCEPT_AUTOMATIC"
  subnetworks           = [google_compute_subnetwork.default.self_link]
}
`, context)
}

func testAccNetworkServicesAgentGateway_networkServicesAgentGatewayUpdateStep3(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_network_services_agent_gateway" "default" {
  name     = "%{name}"
  location = "us-central1"
  description = "A full configuration for Agent Gateway"
  labels = {
    env = "prod"
    tier = "silver"
  }

  protocols = ["MCP"]
  google_managed {
    governed_access_path = "AGENT_TO_ANYWHERE"
  }

  registries = [
    "//agentregistry.googleapis.com/projects/%{project}/locations/us-central1"
  ]

  network_config {
    egress {
      network_attachment = google_compute_network_attachment.default.id
    }
  }

  depends_on = [google_project_service.agent_registry]
}
`, context) + testAccNetworkServicesAgentGateway_sharedNetworkResources(context)
}

func TestAccNetworkServicesAgentGateway_selfManagedResourceUrisUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"name":          "tf-test-ag-sm-gw-" + randomSuffix,
		"gateway_name1": "tf-test-swp-gw-a-" + randomSuffix,
		"gateway_name2": "tf-test-swp-gw-b-" + randomSuffix,
		"scope1":        "tf-test-scope-a-" + randomSuffix,
		"scope2":        "tf-test-scope-b-" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckNetworkServicesAgentGatewayDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccNetworkServicesAgentGateway_selfManagedResourceUrisStep1(context),
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "name", "self_managed.0.resource_uris"},
			},
			{
				Config: testAccNetworkServicesAgentGateway_selfManagedResourceUrisStep3(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"google_network_services_agent_gateway.default",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "name", "self_managed.0.resource_uris"},
			},
			{
				Config: testAccNetworkServicesAgentGateway_selfManagedResourceUrisStep5(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"google_network_services_agent_gateway.default",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "name", "self_managed.0.resource_uris"},
			},
		},
	})
}

func testAccNetworkServicesAgentGateway_selfManagedGateways(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project_service" "agent_registry" {
  service            = "agentregistry.googleapis.com"
  disable_on_destroy = false
}

resource "google_network_services_gateway" "gw1" {
  name     = "%{gateway_name1}"
  location = "us-central1"
  type     = "OPEN_MESH"
  ports    = [443]
  scope    = "%{scope1}"
}

resource "google_network_services_gateway" "gw2" {
  name     = "%{gateway_name2}"
  location = "us-central1"
  type     = "OPEN_MESH"
  ports    = [443]
  scope    = "%{scope2}"
}
`, context)
}

func testAccNetworkServicesAgentGateway_selfManagedResourceUrisStep1(context map[string]interface{}) string {
	return testAccNetworkServicesAgentGateway_selfManagedGateways(context) + acctest.Nprintf(`
resource "google_network_services_agent_gateway" "default" {
  name     = "%{name}"
  location = "us-central1"

  self_managed {
    resource_uris = [google_network_services_gateway.gw1.id]
  }

  registries = [
    "//agentregistry.googleapis.com/projects/%{project}/locations/us-central1"
  ]

  depends_on = [
    google_project_service.agent_registry,
    google_network_services_gateway.gw1,
    google_network_services_gateway.gw2,
  ]
}
`, context)
}

func testAccNetworkServicesAgentGateway_selfManagedResourceUrisStep3(context map[string]interface{}) string {
	return testAccNetworkServicesAgentGateway_selfManagedGateways(context) + acctest.Nprintf(`
resource "google_network_services_agent_gateway" "default" {
  name     = "%{name}"
  location = "us-central1"

  self_managed {
    resource_uris = [
      google_network_services_gateway.gw2.id,
      google_network_services_gateway.gw1.id,
    ]
  }

  registries = [
    "//agentregistry.googleapis.com/projects/%{project}/locations/us-central1"
  ]

  depends_on = [
    google_project_service.agent_registry,
    google_network_services_gateway.gw1,
    google_network_services_gateway.gw2,
  ]
}
`, context)
}

func testAccNetworkServicesAgentGateway_selfManagedResourceUrisStep5(context map[string]interface{}) string {
	return testAccNetworkServicesAgentGateway_selfManagedGateways(context) + acctest.Nprintf(`
resource "google_network_services_agent_gateway" "default" {
  name     = "%{name}"
  location = "us-central1"

  self_managed {
    resource_uris = [google_network_services_gateway.gw2.id]
  }

  registries = [
    "//agentregistry.googleapis.com/projects/%{project}/locations/us-central1"
  ]

  depends_on = [
    google_project_service.agent_registry,
    google_network_services_gateway.gw1,
    google_network_services_gateway.gw2,
  ]
}
`, context)
}

func TestAccNetworkServicesAgentGateway_selfManagedResourceUrisForwardingRule(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"name":          "tf-test-ag-sm-fr-" + randomSuffix,
		"fr_name":       "tf-test-fr-" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckNetworkServicesAgentGatewayDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccNetworkServicesAgentGateway_selfManagedResourceUrisForwardingRule(context),
			},
			{
				ResourceName:            "google_network_services_agent_gateway.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "name", "self_managed.0.resource_uris"},
			},
		},
	})
}

func testAccNetworkServicesAgentGateway_selfManagedResourceUrisForwardingRule(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_network" "default" {
  name                    = "net-%{fr_name}"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "default" {
  name          = "subnet-%{fr_name}"
  ip_cidr_range = "10.1.2.0/24"
  region        = "us-central1"
  network       = google_compute_network.default.id
}

resource "google_compute_subnetwork" "proxy" {
  name          = "proxy-%{fr_name}"
  ip_cidr_range = "10.129.0.0/23"
  region        = "us-central1"
  purpose       = "REGIONAL_MANAGED_PROXY"
  role          = "ACTIVE"
  network       = google_compute_network.default.id
}

resource "google_compute_region_health_check" "default" {
  name   = "hc-%{fr_name}"
  region = "us-central1"
  http_health_check {
    port_specification = "USE_SERVING_PORT"
  }
}

resource "google_compute_region_backend_service" "default" {
  name                  = "bs-%{fr_name}"
  region                = "us-central1"
  protocol              = "HTTP"
  load_balancing_scheme = "INTERNAL_MANAGED"
  health_checks         = [google_compute_region_health_check.default.id]
}

resource "google_compute_region_url_map" "default" {
  name            = "um-%{fr_name}"
  region          = "us-central1"
  default_service = google_compute_region_backend_service.default.id
}

resource "google_compute_region_target_http_proxy" "default" {
  name    = "tp-%{fr_name}"
  region  = "us-central1"
  url_map = google_compute_region_url_map.default.id
}

resource "google_compute_forwarding_rule" "default" {
  name                  = "%{fr_name}"
  region                = "us-central1"
  ip_protocol           = "TCP"
  load_balancing_scheme = "INTERNAL_MANAGED"
  port_range            = "80"
  target                = google_compute_region_target_http_proxy.default.id
  network               = google_compute_network.default.id
  subnetwork            = google_compute_subnetwork.default.id
  depends_on            = [google_compute_subnetwork.proxy]
}

resource "google_network_services_agent_gateway" "default" {
  name     = "%{name}"
  location = "us-central1"

  self_managed {
    resource_uris = [google_compute_forwarding_rule.default.id]
  }

  registries = [
    "//agentregistry.googleapis.com/projects/%{project}/locations/us-central1"
  ]

  depends_on = [google_project_service.agent_registry]
}

resource "google_project_service" "agent_registry" {
  service            = "agentregistry.googleapis.com"
  disable_on_destroy = false
}
`, context)
}
