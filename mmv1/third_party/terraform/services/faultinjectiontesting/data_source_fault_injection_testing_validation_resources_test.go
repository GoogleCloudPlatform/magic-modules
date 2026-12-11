package faultinjectiontesting_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/faultinjectiontesting"
)

func TestAccDataSourceFaultInjectionTestingValidationResources_basic(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	checkNonEmpty := func(value string) error {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return fmt.Errorf("expected at least 1 validation resource, got %q", value)
		}
		return nil
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingValidationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultInjectionTestingValidationResources_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_validation_resources.default", "id"),
					resource.TestCheckResourceAttrWith("data.google_fault_injection_testing_validation_resources.default", "validation_resources.#", checkNonEmpty),
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_validation_resources.default", "validation_resources.0.name"),
					resource.TestCheckResourceAttr("data.google_fault_injection_testing_validation_resources.default", "validation_resources.0.state", "PREPARED"),
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_validation_resources.filtered", "id"),
					resource.TestCheckResourceAttrWith("data.google_fault_injection_testing_validation_resources.filtered", "validation_resources.#", checkNonEmpty),
					resource.TestCheckResourceAttr("data.google_fault_injection_testing_validation_resources.filtered", "validation_resources.0.state", "PREPARED"),
				),
			},
		},
	})
}

func testAccDataSourceFaultInjectionTestingValidationResources_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_instance" "target" {
  name         = "tf-test-ds-vr-vm-%{random_suffix}"
  machine_type = "e2-micro"
  zone         = "us-central1-a"

  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
    }
  }

  network_interface {
    network = "default"
  }
}

resource "google_fault_injection_testing_validation" "default" {
  location      = "us-central1"
  validation_id = "tf-test-ds-vr-%{random_suffix}"

  action {
    gce_fail_compute {
      instances {
        instances = [
          "projects/${data.google_project.project.project_id}/zones/${google_compute_instance.target.zone}/instances/${google_compute_instance.target.name}",
        ]
      }
    }
  }
}

data "google_fault_injection_testing_validation_resources" "default" {
  location      = google_fault_injection_testing_validation.default.location
  validation_id = google_fault_injection_testing_validation.default.validation_id
}

data "google_fault_injection_testing_validation_resources" "filtered" {
  project       = data.google_project.project.project_id
  location      = google_fault_injection_testing_validation.default.location
  validation_id = google_fault_injection_testing_validation.default.validation_id
  filter        = "state=\"PREPARED\""
}
`, context)
}
