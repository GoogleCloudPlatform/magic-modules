package networkservices_test

import (
	"fmt"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/networkservices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccNetworkServicesMesh_update(t *testing.T) {
	t.Parallel()

	meshName := fmt.Sprintf("tf-test-mesh-%s", acctest.RandString(t, 10))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckNetworkServicesMeshDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccNetworkServicesMesh_basic(meshName),
			},
			{
				ResourceName:            "google_network_services_mesh.foobar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				Config: testAccNetworkServicesMesh_update(meshName),
			},
			{
				ResourceName:            "google_network_services_mesh.foobar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
		},
	})
}

func testAccNetworkServicesMesh_basic(meshName string) string {
	return fmt.Sprintf(`
resource "google_network_services_mesh" "foobar" {
  name          = "%s"
  description   = "my description"
  envoy_headers = "DEBUG_HEADERS"
}
`, meshName)
}

func testAccNetworkServicesMesh_update(meshName string) string {
	return fmt.Sprintf(`
resource "google_network_services_mesh" "foobar" {
  name          = "%s"
  description   = "update description"
  envoy_headers = "NONE"
  labels        = {
    foo = "bar"
  }
}
`, meshName)
}
