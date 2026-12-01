package compute_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccDataSourceGoogleComputeMachineTypes_basic(t *testing.T) {
	t.Parallel()

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeMachineTypes,
				Check: resource.ComposeTestCheckFunc(
					// We can't guarantee machine type availability in a given project and zone, so we'll check set-ness rather than correctness
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.name", regexp.MustCompile(`^[a-z0-9-]+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.architecture", regexp.MustCompile(`^(X86_64|ARM64)$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.guest_cpus", regexp.MustCompile(`^\d+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.memory_mb", regexp.MustCompile(`^\d+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.maximum_persistent_disks", regexp.MustCompile(`^\d+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.maximum_persistent_disks_size_gb", regexp.MustCompile(`^\d+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.description", regexp.MustCompile(`.+`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.is_shared_cpus", regexp.MustCompile(`^true|false$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.self_link", regexp.MustCompile(`.+`)),
				),
			},
		},
	})
}

const testAccComputeMachineTypes = `
data "google_compute_zones" "available" {}

data "google_compute_machine_types" "test" {
	filter = "architecture = \"X86_64\""
	zone   = data.google_compute_zones.available.names[0]
}
`

func TestAccDataSourceGoogleComputeMachineTypes_bundledLocalSsds(t *testing.T) {
	t.Parallel()

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeMachineTypesBundledLocalSsds,
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr("data.google_compute_machine_types.test", "machine_types.0.name", regexp.MustCompile(`^[a-z0-9-]+$`)),
					resource.TestCheckResourceAttr("data.google_compute_machine_types.test", "machine_types.0.bundled_local_ssds.#", "1"),
					testAccCheckComputeMachineTypesBundledLocalSsds("data.google_compute_machine_types.test"),
				),
			},
		},
	})
}

func testAccCheckComputeMachineTypesBundledLocalSsds(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}

		prefix := "machine_types.0.bundled_local_ssds."
		var defaultInterface, partitionCount string
		for k, v := range rs.Primary.Attributes {
			if !strings.HasPrefix(k, prefix) {
				continue
			}
			if strings.HasSuffix(k, ".default_interface") {
				defaultInterface = v
			}
			if strings.HasSuffix(k, ".partition_count") {
				partitionCount = v
			}
		}

		if !regexp.MustCompile(`^(NVME|SCSI)$`).MatchString(defaultInterface) {
			return fmt.Errorf("expected bundled_local_ssds default_interface to be NVME or SCSI, got %q", defaultInterface)
		}
		if !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(partitionCount) {
			return fmt.Errorf("expected bundled_local_ssds partition_count to be a positive integer, got %q", partitionCount)
		}
		return nil
	}
}

const testAccComputeMachineTypesBundledLocalSsds = `
data "google_compute_zones" "available" {}

data "google_compute_machine_types" "test" {
	filter = "bundledLocalSsds.partitionCount > 0"
	zone   = data.google_compute_zones.available.names[0]
}
`
