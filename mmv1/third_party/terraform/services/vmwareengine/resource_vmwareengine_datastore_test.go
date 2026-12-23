package vmwareengine_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/filestore"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/servicenetworking"
)

func TestAccVmwareengineDatastore_vmwareEngineDatastoreFilestore_update(t *testing.T) {
	t.Parallel()
	resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
		{
			Member: "serviceAccount:service-{project_number}@gcp-sa-vmwareengine.iam.gserviceaccount.com",
			Role:   "roles/file.viewer",
		},
	})

	context := map[string]interface{}{
		"region":        envvar.GetTestRegionFromEnv(),
		"zone":          envvar.GetTestZoneFromEnv(),
		"network_name":  servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "datastore-test"),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVmwareengineDatastoreDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccVmwareengineDatastore_vmwareEngineDatastoreFilestore(context, true, "example google_file_service.filestore datastore."),
			},
			{
				ResourceName:            "google_vmwareengine_datastore.example_filestore",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "name"},
			},
			{
				Config: testAccVmwareengineDatastore_vmwareEngineDatastoreFilestore(context, true, "updated example google_file_service.filestore datastore."),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vmwareengine_datastore.example_filestore", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config: testAccVmwareengineDatastore_vmwareEngineDatastoreFilestore(context, false, "updated example google_file_service.filestore datastore."),
			},
		},
	})
}

func testAccVmwareengineDatastore_vmwareEngineDatastoreFilestore(context map[string]interface{}, delete_protection bool, description string) string {
	context["delete_protection"] = delete_protection
	context["description"] = description
	return acctest.Nprintf(`
# Use existing network with address created and PSA enabled.
data "google_compute_network" "test_network" {
  name = "%{network_name}"
}

# Create a filestore instance with delete protection enabled
resource "google_filestore_instance" "test_instance" {
  name                        = "tf-test-datastore-fs-instance%{random_suffix}"
  location                    = "%{zone}"
  tier                        = "ZONAL"
  deletion_protection_enabled = "%{delete_protection}"

  file_shares {
    capacity_gb = 1024
    name        = "share1"
  }

  networks {
    network       = data.google_compute_network.test_network.id
    modes         = ["MODE_IPV4"]
    connect_mode  = "PRIVATE_SERVICE_ACCESS"
  }
}

# Create a VmwareEngine Datastore, referencing the filestore instance
resource "google_vmwareengine_datastore" "example_filestore" {
  name        = "tf-test-filestore-datastore%{random_suffix}"
  location    = "%{zone}"
  description = "%{description}"

  nfs_datastore {
    google_file_service {
      filestore_instance = google_filestore_instance.test_instance.id
    }
  }
}
`, context)
}
