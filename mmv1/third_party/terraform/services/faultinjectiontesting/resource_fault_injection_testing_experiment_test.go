package faultinjectiontesting_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/faultinjectiontesting"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
)

func TestAccFaultInjectionTestingExperiment_tags(t *testing.T) {
	if strings.Contains(faultinjectiontesting.Product.BaseUrl, "/v1beta/") {
		t.Skip("Fault Testing v1beta API endpoint is not yet available")
	}
	t.Parallel()

	tagKey := tags.BootstrapSharedTestProjectTagKey(t, "fit_experiment-tagkey", map[string]interface{}{})

	context := map[string]interface{}{
		"pid":           envvar.GetTestProjectFromEnv(),
		"tagKey":        tagKey,
		"tagValue":      tags.BootstrapSharedTestProjectTagValue(t, "fit_experiment-tagvalue", tagKey),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckFaultInjectionTestingExperimentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccFaultInjectionTestingExperiment_tags(context),
			},
			{
				ResourceName:            "google_fault_injection_testing_experiment.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location", "experiment_id", "deletion_policy", "tags", "state", "state_update_time", "start_time", "stop_time", "end_reason"},
			},
		},
	})
}

func testAccFaultInjectionTestingExperiment_tags(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_instance" "target" {
  name         = "tf-test-fit-exp-tags-%{random_suffix}"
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
  experiment_template_id = "tf-test-exp-tmpl-%{random_suffix}"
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
  experiment_id       = "tf-test-exp-tags-%{random_suffix}"
  experiment_template = google_fault_injection_testing_experiment_template.template.name
  deletion_policy     = "FORCE"

  tags = {
    "%{pid}/%{tagKey}" = "%{tagValue}"
  }
}
`, context)
}
