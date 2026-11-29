package vpcaccess_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/vpcaccess"
)

func TestAccVPCAccessConnectorsDatasource_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}
	name := "tf-test-vpc-con" + context["random_suffix"].(string)
	// The shared test project holds other connectors, so there is no count check and each list must hold this one.
	connector := map[string]string{
		"name":          name,
		"region":        "us-east1",
		"machine_type":  "e2-micro",
		"min_instances": "2",
		"max_instances": "3",
		"subnet.0.name": name,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVPCAccessConnectorDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccVPCAccessConnectorsDatasourceConfig(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_vpc_access_connectors.region", "id", "projects/"+envvar.GetTestProjectFromEnv()+"/locations/us-east1/connectors"),
					resource.TestCheckTypeSetElemNestedAttrs("data.google_vpc_access_connectors.region", "connectors.*", connector),
					resource.TestCheckTypeSetElemAttrPair("data.google_vpc_access_connectors.region", "connectors.*.id", "google_vpc_access_connector.connector", "id"),
					// The connector is outside the provider region of the tests, so finding it here shows that every region is listed.
					resource.TestCheckResourceAttr("data.google_vpc_access_connectors.all", "id", "projects/"+envvar.GetTestProjectFromEnv()+"/locations/-/connectors"),
					resource.TestCheckTypeSetElemNestedAttrs("data.google_vpc_access_connectors.all", "connectors.*", connector),
					resource.TestCheckTypeSetElemAttrPair("data.google_vpc_access_connectors.all", "connectors.*.id", "google_vpc_access_connector.connector", "id"),
				),
			},
		},
	})
}

func testAccVPCAccessConnectorsDatasourceConfig(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_network" "network" {
  name                    = "tf-test-vpc-con%{random_suffix}"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "subnetwork" {
  name          = "tf-test-vpc-con%{random_suffix}"
  ip_cidr_range = "10.2.0.0/28"
  region        = "us-east1"
  network       = google_compute_network.network.id
}

resource "google_vpc_access_connector" "connector" {
  name          = "tf-test-vpc-con%{random_suffix}"
  region        = "us-east1"
  min_instances = 2
  max_instances = 3
  subnet {
    name = google_compute_subnetwork.subnetwork.name
  }
}

data "google_vpc_access_connectors" "region" {
  project = google_vpc_access_connector.connector.project
  region  = google_vpc_access_connector.connector.region
}

data "google_vpc_access_connectors" "all" {
  project = google_vpc_access_connector.connector.project
}
`, context)
}
