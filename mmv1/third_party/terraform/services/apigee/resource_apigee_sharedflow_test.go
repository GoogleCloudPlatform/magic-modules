package apigee_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/apigee"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/servicenetworking"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccApigeeSharedFlow_apigeeSharedflowTestExample(t *testing.T) {
	acctest.SkipIfVcr(t)
	t.Parallel()

	context := map[string]interface{}{
		"org_id":          envvar.GetTestOrgFromEnv(t),
		"billing_account": envvar.GetTestBillingAccountFromEnv(t),
		"random_suffix":   acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {},
		},
		CheckDestroy: testAccCheckApigeeSharedFlowDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApigeeSharedFlow_apigeeSharedflowTestExample(context),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"config_bundle", "detect_md5hash", "md5hash"},
			},
			{
				Config: testAccApigeeSharedFlow_apigeeSharedflowTestExampleUpdate(context),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"config_bundle", "detect_md5hash", "md5hash"},
			},
		},
	})
}

func testAccApigeeSharedFlow_apigeeSharedflowTestExample(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "google_project_service" "apigee" {
  project = google_project.project.project_id
  service = "apigee.googleapis.com"
}

resource "google_project_service" "servicenetworking" {
  project = google_project.project.project_id
  service = "servicenetworking.googleapis.com"
  depends_on = [google_project_service.apigee]
}

resource "google_project_service" "compute" {
  project = google_project.project.project_id
  service = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

resource "time_sleep" "wait_300_seconds" {
  create_duration = "300s"
  depends_on = [google_project_service.compute]
}

resource "google_compute_network" "apigee_network" {
  name       = "apigee-network"
  project    = google_project.project.project_id
  depends_on = [time_sleep.wait_300_seconds]
}

resource "google_compute_global_address" "apigee_range" {
  name          = "tf-test-apigee-range%{random_suffix}"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.apigee_network.id
  project       = google_project.project.project_id
}

resource "google_service_networking_connection" "apigee_vpc_connection" {
  network                 = google_compute_network.apigee_network.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.apigee_range.name]
  depends_on              = [google_project_service.servicenetworking]
}

resource "google_apigee_organization" "apigee_org" {
  analytics_region   = "us-central1"
  project_id         = google_project.project.project_id
  authorized_network = google_compute_network.apigee_network.id
  depends_on         = [
    google_service_networking_connection.apigee_vpc_connection,
    google_project_service.apigee,
  ]
}

resource "google_apigee_sharedflow" "test_apigee_sharedflow" {
  name            = "tf-test-apigee-sharedflow"
  org_id          = google_project.project.project_id
  config_bundle   = "./test-fixtures/apigee_sharedflow_bundle.zip"
  depends_on      = [google_apigee_organization.apigee_org]
}
`, context)
}

func testAccCheckApigeeSharedFlowDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_apigee_sharedflow" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)

			url, err := tpgresource.ReplaceVarsForTest(config, rs, transport_tpg.BaseUrl(apigee.Product, config)+"organizations/{{org_id}}/sharedflows/{{name}}")
			if err != nil {
				return err
			}

			billingProject := ""

			if config.BillingProject != "" {
				billingProject = config.BillingProject
			}
			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   billingProject,
				RawURL:    url,
				UserAgent: config.UserAgent,
			})
			if err == nil {
				return fmt.Errorf("ApigeeSharedFlow still exists at %s", url)
			}
		}

		return nil
	}
}

func testAccApigeeSharedFlow_apigeeSharedflowTestExampleUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "google_project_service" "apigee" {
  project = google_project.project.project_id
  service = "apigee.googleapis.com"
}

resource "google_project_service" "servicenetworking" {
  project = google_project.project.project_id
  service = "servicenetworking.googleapis.com"
  depends_on = [google_project_service.apigee]
}

resource "google_project_service" "compute" {
  project = google_project.project.project_id
  service = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

resource "time_sleep" "wait_300_seconds" {
  create_duration = "300s"
  depends_on = [google_project_service.compute]
}

resource "google_compute_network" "apigee_network" {
  name       = "apigee-network"
  project    = google_project.project.project_id
  depends_on = [time_sleep.wait_300_seconds]
}

resource "google_compute_global_address" "apigee_range" {
  name          = "tf-test-apigee-range%{random_suffix}"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.apigee_network.id
  project       = google_project.project.project_id
}

resource "google_service_networking_connection" "apigee_vpc_connection" {
  network                 = google_compute_network.apigee_network.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.apigee_range.name]
  depends_on              = [google_project_service.servicenetworking]
}

resource "google_apigee_organization" "apigee_org" {
  analytics_region   = "us-central1"
  project_id         = google_project.project.project_id
  authorized_network = google_compute_network.apigee_network.id
  depends_on         = [
    google_service_networking_connection.apigee_vpc_connection,
    google_project_service.apigee,
  ]
}

resource "google_apigee_sharedflow" "test_apigee_sharedflow" {
  name            = "tf-test-apigee-sharedflow"
  org_id          = google_project.project.project_id
  config_bundle   = "./test-fixtures/apigee_sharedflow_bundle2.zip"
  depends_on      = [google_apigee_organization.apigee_org]
}
`, context)
}

func TestAccApigeeSharedFlow_apigeeSharedflowSpaceUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"org_id":          envvar.GetTestOrgFromEnv(t),
		"billing_account": envvar.GetTestBillingAccountFromEnv(t),
		"random_suffix":   acctest.RandString(t, 10),
	}
	importIgnore := []string{"config_bundle", "detect_md5hash", "md5hash"}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {},
		},
		CheckDestroy: testAccCheckApigeeSharedFlowDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApigeeSharedFlow_apigeeSharedflowSpace1(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "latest_revision_id", "1"),
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "space", fmt.Sprintf("tf-test-space-1-%s", context["random_suffix"])),
				),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnore,
			},
			{
				// Space-only change must move the shared flow without importing a new revision.
				Config: testAccApigeeSharedFlow_apigeeSharedflowSpace2(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apigee_sharedflow.test_apigee_sharedflow", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "latest_revision_id", "1"),
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "space", fmt.Sprintf("tf-test-space-2-%s", context["random_suffix"])),
				),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnore,
			},
			{
				// Bundle update while in a space must preserve the space and create revision 2.
				Config: testAccApigeeSharedFlow_apigeeSharedflowSpace2BundleUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apigee_sharedflow.test_apigee_sharedflow", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "latest_revision_id", "2"),
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "space", fmt.Sprintf("tf-test-space-2-%s", context["random_suffix"])),
				),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnore,
			},
			{
				// Combined space and bundle update must move spaces and import revision 3 in one apply.
				Config: testAccApigeeSharedFlow_apigeeSharedflowSpace1(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apigee_sharedflow.test_apigee_sharedflow", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "latest_revision_id", "3"),
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "space", fmt.Sprintf("tf-test-space-1-%s", context["random_suffix"])),
				),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnore,
			},
			{
				// Clearing space moves the shared flow back to the organization level without importing a new revision.
				Config: testAccApigeeSharedFlow_apigeeSharedflowSpaceUnset(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apigee_sharedflow.test_apigee_sharedflow", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "latest_revision_id", "3"),
					resource.TestCheckResourceAttr("google_apigee_sharedflow.test_apigee_sharedflow", "space", ""),
				),
			},
			{
				ResourceName:            "google_apigee_sharedflow.test_apigee_sharedflow",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnore,
			},
		},
	})
}

func testAccApigeeSharedFlow_apigeeSharedflowSpace1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "google_project_service" "apigee" {
  project = google_project.project.project_id
  service = "apigee.googleapis.com"
}

resource "google_project_service" "servicenetworking" {
  project    = google_project.project.project_id
  service    = "servicenetworking.googleapis.com"
  depends_on = [google_project_service.apigee]
}

resource "google_project_service" "compute" {
  project    = google_project.project.project_id
  service    = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

resource "time_sleep" "wait_300_seconds" {
  create_duration = "300s"
  depends_on      = [google_project_service.compute]
}

resource "google_compute_network" "apigee_network" {
  name       = "tf-test-apigee-network"
  project    = google_project.project.project_id
  depends_on = [time_sleep.wait_300_seconds]
}

resource "google_compute_global_address" "apigee_range" {
  name          = "tf-test-apigee-range%{random_suffix}"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.apigee_network.id
  project       = google_project.project.project_id
}

resource "google_service_networking_connection" "apigee_vpc_connection" {
  network                 = google_compute_network.apigee_network.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.apigee_range.name]
  depends_on              = [google_project_service.servicenetworking]
}

resource "google_apigee_organization" "apigee_org" {
  analytics_region   = "us-central1"
  project_id         = google_project.project.project_id
  authorized_network = google_compute_network.apigee_network.id
  depends_on = [
    google_service_networking_connection.apigee_vpc_connection,
    google_project_service.apigee,
  ]
}

resource "google_apigee_space" "space1" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-1-%{random_suffix}"
  display_name = "Test Space 1"
}

resource "google_apigee_space" "space2" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-2-%{random_suffix}"
  display_name = "Test Space 2"
}

resource "google_apigee_sharedflow" "test_apigee_sharedflow" {
  name          = "tf-test-apigee-sharedflow-%{random_suffix}"
  org_id        = google_project.project.project_id
  config_bundle = "./test-fixtures/apigee_sharedflow_bundle.zip"
  space         = google_apigee_space.space1.space_id
  depends_on    = [google_apigee_organization.apigee_org]
}
`, context)
}

func testAccApigeeSharedFlow_apigeeSharedflowSpace2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "google_project_service" "apigee" {
  project = google_project.project.project_id
  service = "apigee.googleapis.com"
}

resource "google_project_service" "servicenetworking" {
  project    = google_project.project.project_id
  service    = "servicenetworking.googleapis.com"
  depends_on = [google_project_service.apigee]
}

resource "google_project_service" "compute" {
  project    = google_project.project.project_id
  service    = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

resource "time_sleep" "wait_300_seconds" {
  create_duration = "300s"
  depends_on      = [google_project_service.compute]
}

resource "google_compute_network" "apigee_network" {
  name       = "tf-test-apigee-network"
  project    = google_project.project.project_id
  depends_on = [time_sleep.wait_300_seconds]
}

resource "google_compute_global_address" "apigee_range" {
  name          = "tf-test-apigee-range%{random_suffix}"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.apigee_network.id
  project       = google_project.project.project_id
}

resource "google_service_networking_connection" "apigee_vpc_connection" {
  network                 = google_compute_network.apigee_network.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.apigee_range.name]
  depends_on              = [google_project_service.servicenetworking]
}

resource "google_apigee_organization" "apigee_org" {
  analytics_region   = "us-central1"
  project_id         = google_project.project.project_id
  authorized_network = google_compute_network.apigee_network.id
  depends_on = [
    google_service_networking_connection.apigee_vpc_connection,
    google_project_service.apigee,
  ]
}

resource "google_apigee_space" "space1" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-1-%{random_suffix}"
  display_name = "Test Space 1"
}

resource "google_apigee_space" "space2" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-2-%{random_suffix}"
  display_name = "Test Space 2"
}

resource "google_apigee_sharedflow" "test_apigee_sharedflow" {
  name          = "tf-test-apigee-sharedflow-%{random_suffix}"
  org_id        = google_project.project.project_id
  config_bundle = "./test-fixtures/apigee_sharedflow_bundle.zip"
  space         = google_apigee_space.space2.space_id
  depends_on    = [google_apigee_organization.apigee_org]
}
`, context)
}

func testAccApigeeSharedFlow_apigeeSharedflowSpace2BundleUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "google_project_service" "apigee" {
  project = google_project.project.project_id
  service = "apigee.googleapis.com"
}

resource "google_project_service" "servicenetworking" {
  project    = google_project.project.project_id
  service    = "servicenetworking.googleapis.com"
  depends_on = [google_project_service.apigee]
}

resource "google_project_service" "compute" {
  project    = google_project.project.project_id
  service    = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

resource "time_sleep" "wait_300_seconds" {
  create_duration = "300s"
  depends_on      = [google_project_service.compute]
}

resource "google_compute_network" "apigee_network" {
  name       = "tf-test-apigee-network"
  project    = google_project.project.project_id
  depends_on = [time_sleep.wait_300_seconds]
}

resource "google_compute_global_address" "apigee_range" {
  name          = "tf-test-apigee-range%{random_suffix}"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.apigee_network.id
  project       = google_project.project.project_id
}

resource "google_service_networking_connection" "apigee_vpc_connection" {
  network                 = google_compute_network.apigee_network.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.apigee_range.name]
  depends_on              = [google_project_service.servicenetworking]
}

resource "google_apigee_organization" "apigee_org" {
  analytics_region   = "us-central1"
  project_id         = google_project.project.project_id
  authorized_network = google_compute_network.apigee_network.id
  depends_on = [
    google_service_networking_connection.apigee_vpc_connection,
    google_project_service.apigee,
  ]
}

resource "google_apigee_space" "space1" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-1-%{random_suffix}"
  display_name = "Test Space 1"
}

resource "google_apigee_space" "space2" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-2-%{random_suffix}"
  display_name = "Test Space 2"
}

resource "google_apigee_sharedflow" "test_apigee_sharedflow" {
  name          = "tf-test-apigee-sharedflow-%{random_suffix}"
  org_id        = google_project.project.project_id
  config_bundle = "./test-fixtures/apigee_sharedflow_bundle2.zip"
  space         = google_apigee_space.space2.space_id
  depends_on    = [google_apigee_organization.apigee_org]
}
`, context)
}

func testAccApigeeSharedFlow_apigeeSharedflowSpaceUnset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

resource "google_project_service" "apigee" {
  project = google_project.project.project_id
  service = "apigee.googleapis.com"
}

resource "google_project_service" "servicenetworking" {
  project    = google_project.project.project_id
  service    = "servicenetworking.googleapis.com"
  depends_on = [google_project_service.apigee]
}

resource "google_project_service" "compute" {
  project    = google_project.project.project_id
  service    = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

resource "time_sleep" "wait_300_seconds" {
  create_duration = "300s"
  depends_on      = [google_project_service.compute]
}

resource "google_compute_network" "apigee_network" {
  name       = "tf-test-apigee-network"
  project    = google_project.project.project_id
  depends_on = [time_sleep.wait_300_seconds]
}

resource "google_compute_global_address" "apigee_range" {
  name          = "tf-test-apigee-range%{random_suffix}"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.apigee_network.id
  project       = google_project.project.project_id
}

resource "google_service_networking_connection" "apigee_vpc_connection" {
  network                 = google_compute_network.apigee_network.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.apigee_range.name]
  depends_on              = [google_project_service.servicenetworking]
}

resource "google_apigee_organization" "apigee_org" {
  analytics_region   = "us-central1"
  project_id         = google_project.project.project_id
  authorized_network = google_compute_network.apigee_network.id
  depends_on = [
    google_service_networking_connection.apigee_vpc_connection,
    google_project_service.apigee,
  ]
}

resource "google_apigee_space" "space1" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-1-%{random_suffix}"
  display_name = "Test Space 1"
}

resource "google_apigee_space" "space2" {
  org_id       = google_apigee_organization.apigee_org.id
  space_id     = "tf-test-space-2-%{random_suffix}"
  display_name = "Test Space 2"
}

resource "google_apigee_sharedflow" "test_apigee_sharedflow" {
  name          = "tf-test-apigee-sharedflow-%{random_suffix}"
  org_id        = google_project.project.project_id
  config_bundle = "./test-fixtures/apigee_sharedflow_bundle.zip"
  depends_on    = [google_apigee_organization.apigee_org]
}
`, context)
}
