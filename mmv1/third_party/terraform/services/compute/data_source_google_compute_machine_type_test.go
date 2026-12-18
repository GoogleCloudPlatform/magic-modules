package compute_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccDataSourceGoogleComputeMachineType_basic(t *testing.T) {
	t.Parallel()

	project := envvar.GetTestProjectFromEnv()

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceGoogleComputeMachineType_basic(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "id", fmt.Sprintf("projects/%s/zones/us-central1-a/machineTypes/c3-standard-4-lssd", project)),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "name", "c3-standard-4-lssd"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "zone", "us-central1-a"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "project", project),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "architecture", "X86_64"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "guest_cpus", "4"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "memory_mb", "16384"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "is_shared_cpu", "false"),
					resource.TestMatchResourceAttr("data.google_compute_machine_type.lssd", "maximum_persistent_disks", regexp.MustCompile(`^\d+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_type.lssd", "maximum_persistent_disks_size_gb", regexp.MustCompile(`^\d+$`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_type.lssd", "description", regexp.MustCompile(`.+`)),
					resource.TestMatchResourceAttr("data.google_compute_machine_type.lssd", "self_link", regexp.MustCompile(`/zones/us-central1-a/machineTypes/c3-standard-4-lssd$`)),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "bundled_local_ssds.#", "1"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "bundled_local_ssds.0.default_interface", "NVME"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "bundled_local_ssds.0.partition_count", "1"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "accelerators.#", "0"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.lssd", "deprecated.#", "0"),

					resource.TestCheckResourceAttr("data.google_compute_machine_type.gpu", "name", "g2-standard-4"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.gpu", "guest_cpus", "4"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.gpu", "memory_mb", "16384"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.gpu", "accelerators.#", "1"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.gpu", "accelerators.0.guest_accelerator_type", "nvidia-l4"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.gpu", "accelerators.0.guest_accelerator_count", "1"),

					resource.TestCheckResourceAttr("data.google_compute_machine_type.shared", "name", "e2-micro"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.shared", "is_shared_cpu", "true"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.shared", "guest_cpus", "2"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.shared", "memory_mb", "1024"),

					resource.TestCheckResourceAttr("data.google_compute_machine_type.custom", "name", "custom-2-4096"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.custom", "guest_cpus", "2"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.custom", "memory_mb", "4096"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.custom", "is_shared_cpu", "false"),

					resource.TestCheckResourceAttr("data.google_compute_machine_type.default_zone", "name", "e2-standard-2"),
					resource.TestCheckResourceAttrSet("data.google_compute_machine_type.default_zone", "zone"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.default_zone", "guest_cpus", "2"),
					resource.TestCheckResourceAttr("data.google_compute_machine_type.default_zone", "memory_mb", "8192"),
				),
			},
			{
				Config:      testAccDataSourceGoogleComputeMachineType_notFound(),
				ExpectError: regexp.MustCompile(`not found`),
			},
		},
	})
}

func testAccDataSourceGoogleComputeMachineType_basic() string {
	return `
data "google_compute_machine_type" "lssd" {
  name = "c3-standard-4-lssd"
  zone = "us-central1-a"
}

data "google_compute_machine_type" "gpu" {
  name = "g2-standard-4"
  zone = "us-central1-a"
}

data "google_compute_machine_type" "shared" {
  name = "e2-micro"
  zone = "us-central1-a"
}

data "google_compute_machine_type" "custom" {
  name = "custom-2-4096"
  zone = "us-central1-a"
}

data "google_compute_machine_type" "default_zone" {
  name = "e2-standard-2"
}
`
}

func testAccDataSourceGoogleComputeMachineType_notFound() string {
	return `
data "google_compute_machine_type" "missing" {
  name = "nonexistent-machine-type-tf-test"
  zone = "us-central1-a"
}
`
}
