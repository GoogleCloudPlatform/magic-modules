package faulttesting_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/faulttesting"
)

func TestAccDataSourceFaultTestingValidation_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultTestingValidationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceFaultTestingValidation_basic(context),
				Check: resource.ComposeTestCheckFunc(
					// tags is write-only on the API and excluded from the data source schema.
					acctest.CheckDataSourceStateMatchesResourceStateWithIgnores(
						"data.google_fault_testing_validation.default",
						"google_fault_testing_validation.default",
						[]string{"tags.%"},
					),
				),
			},
		},
	})
}

func testAccDataSourceFaultTestingValidation_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_instance" "target" {
  name         = "tf-test-ds-val-vm-%{random_suffix}"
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

resource "google_fault_testing_validation" "default" {
  location      = "us-central1"
  validation_id = "tf-test-ds-val-%{random_suffix}"
  display_name  = "Data Source Validation"
  description   = "Validation for data source test"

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

data "google_fault_testing_validation" "default" {
  project       = data.google_project.project.project_id
  location      = google_fault_testing_validation.default.location
  validation_id = google_fault_testing_validation.default.validation_id
}
`, context)
}
