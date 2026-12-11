package faultinjectiontesting_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/faultinjectiontesting"
)

func TestAccDataSourceFaultInjectionTestingExperiment_basic(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingExperimentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultInjectionTestingExperiment_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only and excluded from the data source schema; experiment lifecycle timestamps/state can advance between reads.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_injection_testing_experiment.default",
						"google_fault_injection_testing_experiment.default",
						[]string{"tags.%", "state", "state_update_time", "start_time", "stop_time", "end_reason"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultInjectionTestingExperiment_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_instance" "target" {
  name         = "tf-test-ds-exp-vm-%{random_suffix}"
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
  experiment_template_id = "tf-test-ds-exptmpl-%{random_suffix}"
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
  experiment_id       = "tf-test-ds-exp-%{random_suffix}"
  display_name        = "Data Source Experiment"
  description         = "Experiment for data source test"
  experiment_template = google_fault_injection_testing_experiment_template.template.name
  deletion_policy     = "FORCE"
}

data "google_fault_injection_testing_experiment" "default" {
  project       = data.google_project.project.project_id
  location      = google_fault_injection_testing_experiment.default.location
  experiment_id = google_fault_injection_testing_experiment.default.experiment_id
}
`, context)
}
