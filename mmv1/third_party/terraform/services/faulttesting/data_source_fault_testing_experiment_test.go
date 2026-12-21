package faulttesting_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/faulttesting"
)

func TestAccDataSourceFaultTestingExperiment_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultTestingExperimentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultTestingExperiment_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only and excluded from the data source schema; experiment lifecycle timestamps/state can advance between reads.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_testing_experiment.default",
						"google_fault_testing_experiment.default",
						[]string{"tags.%", "state", "state_update_time", "start_time", "stop_time", "end_reason"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultTestingExperiment_basic(context map[string]interface{}) string {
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

resource "google_fault_testing_experiment_template" "template" {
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

resource "google_fault_testing_experiment" "default" {
  location            = "us-central1"
  experiment_id       = "tf-test-ds-exp-%{random_suffix}"
  display_name        = "Data Source Experiment"
  description         = "Experiment for data source test"
  experiment_template = google_fault_testing_experiment_template.template.name
  deletion_policy     = "FORCE"
}

data "google_fault_testing_experiment" "default" {
  project       = data.google_project.project.project_id
  location      = google_fault_testing_experiment.default.location
  experiment_id = google_fault_testing_experiment.default.experiment_id
}
`, context)
}
