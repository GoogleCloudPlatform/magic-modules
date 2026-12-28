package lustre_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	tpgcompute "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/lustre"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccLustreInstance_withMaintenancePolicy(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"network_name":  tpgcompute.BootstrapSharedTestNetwork(t, "default-vpc"),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLustreInstanceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLustreInstance_withMaintenancePolicy(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.weekly_maintenance_windows.0.day_of_week", "SUNDAY"),
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.weekly_maintenance_windows.0.start_time.0.hours", "23"),
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.maintenance_exclusion_window.#", "1"),
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.maintenance_exclusion_window.0.start_date.0.year", "0"),
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.maintenance_exclusion_window.0.start_date.0.month", "12"),
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.maintenance_exclusion_window.0.end_date.0.year", "0"),
					resource.TestCheckResourceAttr("google_lustre_instance.instance", "maintenance_policy.0.maintenance_exclusion_window.0.end_date.0.month", "1"),
				),
			},
			{
				ResourceName:            "google_lustre_instance.instance",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"instance_id", "labels", "gke_support_enabled", "location", "terraform_labels"},
			},
		},
	})
}

func testAccLustreInstance_withMaintenancePolicy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_lustre_instance" "instance" {
  instance_id                 = "tf-test-my-instance%{random_suffix}"
  location                    = "us-east4-b"
  filesystem                  = "testfs"
  network                     = data.google_compute_network.lustre-network.id
  gke_support_enabled         = false
  capacity_gib                = 9000
  per_unit_storage_throughput = 1000

  maintenance_policy {
    weekly_maintenance_windows {
      day_of_week = "SUNDAY"
      start_time {
        hours = 23
      }
    }
    maintenance_exclusion_window {
      start_date {
        year  = 0
        month = 12
        day   = 20
      }
      end_date {
        year  = 0
        month = 1
        day   = 5
      }
      time {
        nanos = 1
      }
    }
  }

  timeouts {
    create = "120m"
  }
}

data "google_compute_network" "lustre-network" {
  name = "%{network_name}"
}
`, context)
}
