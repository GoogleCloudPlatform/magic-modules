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

func TestAccDataSourceFaultInjectionTestingExperimentAffectedResources_basic(t *testing.T) {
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
			return fmt.Errorf("expected at least 1 affected resource, got %q", value)
		}
		return nil
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingExperimentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultInjectionTestingExperimentAffectedResources_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_experiment_affected_resources.default", "id"),
					resource.TestCheckResourceAttrWith("data.google_fault_injection_testing_experiment_affected_resources.default", "affected_resources.#", checkNonEmpty),
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_experiment_affected_resources.default", "affected_resources.0.name"),
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_experiment_affected_resources.default", "affected_resources.0.affected_resource_uri"),
					resource.TestCheckResourceAttr("data.google_fault_injection_testing_experiment_affected_resources.default", "affected_resources.0.state", "PREPARED"),
					resource.TestCheckResourceAttrSet("data.google_fault_injection_testing_experiment_affected_resources.filtered", "id"),
					resource.TestCheckResourceAttrWith("data.google_fault_injection_testing_experiment_affected_resources.filtered", "affected_resources.#", checkNonEmpty),
					resource.TestCheckResourceAttr("data.google_fault_injection_testing_experiment_affected_resources.filtered", "affected_resources.0.state", "PREPARED"),
				),
			},
		},
	})
}

func testAccDataSourceFaultInjectionTestingExperimentAffectedResources_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_instance" "target" {
  name         = "tf-test-ds-ar-vm-%{random_suffix}"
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

resource "google_fault_injection_testing_experiment_template" "template" {
  location               = "us-central1"
  experiment_template_id = "tf-test-ds-artmpl-%{random_suffix}"
  duration               = "3600s"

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

resource "google_fault_injection_testing_experiment" "default" {
  location            = "us-central1"
  experiment_id       = "tf-test-ds-arexp-%{random_suffix}"
  experiment_template = google_fault_injection_testing_experiment_template.template.name
  deletion_policy     = "FORCE"
}

data "google_fault_injection_testing_experiment_affected_resources" "default" {
  location      = google_fault_injection_testing_experiment.default.location
  experiment_id = google_fault_injection_testing_experiment.default.experiment_id
}

data "google_fault_injection_testing_experiment_affected_resources" "filtered" {
  project       = data.google_project.project.project_id
  location      = google_fault_injection_testing_experiment.default.location
  experiment_id = google_fault_injection_testing_experiment.default.experiment_id
  filter        = "state=\"PREPARED\""
}
`, context)
}
