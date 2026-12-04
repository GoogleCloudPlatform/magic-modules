package saasruntime_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/saasruntime"
)

func TestAccSaasRuntimeUnitOperation_basic(t *testing.T) {
	t.Parallel()
	resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
		{
			Member: "serviceAccount:service-{project_number}@gcp-sa-saasservicemgmt.iam.gserviceaccount.com",
			Role:   "roles/saasservicemgmt.serviceAgent",
		},
	})

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"location":      "us-central1",
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSaasRuntimeUnitOperationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSaasRuntimeUnitOperation_basic(context),
			},
			{
				ResourceName:            "google_saas_runtime_unit_operation.provision_unit_operation",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "conditions", "error_category", "etag", "labels", "location", "state", "terraform_labels", "unit_operation_id", "update_time"},
			},
			{
				ResourceName:            "google_saas_runtime_unit_operation.upgrade_unit_operation",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "conditions", "error_category", "etag", "labels", "location", "state", "terraform_labels", "unit_operation_id", "update_time"},
			},
			{
				ResourceName:            "google_saas_runtime_unit_operation.deprovision_operation",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "conditions", "error_category", "etag", "labels", "location", "state", "terraform_labels", "unit_operation_id", "update_time"},
			},
		},
	})
}

func testAccSaasRuntimeUnitOperation_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_saas_runtime_saas" "example_saas" {
  saas_id  = "tf-test-saas%{random_suffix}"
  location = "%{location}"

  locations {
    name = "%{location}"
  }
}

resource "google_saas_runtime_unit_kind" "example_unit_kind" {
  location     = "%{location}"
  unit_kind_id = "tf-test-unitkind%{random_suffix}"
  saas         = google_saas_runtime_saas.example_saas.id
}

resource "google_saas_runtime_release" "example_release" {
  location   = "%{location}"
  release_id = "tf-test-release%{random_suffix}"
  unit_kind  = google_saas_runtime_unit_kind.example_unit_kind.id
  blueprint {
    package = "fake-docker.pkg.dev/fake-repo/fake-blueprint"
  }
}

resource "google_saas_runtime_unit" "example_unit" {
  location  = "%{location}"
  unit_id   = "tf-test-unit%{random_suffix}"
  unit_kind = google_saas_runtime_unit_kind.example_unit_kind.id
}

resource "google_saas_runtime_unit_operation" "provision_unit_operation" {
  location            = "%{location}"
  unit_operation_id   = "tf-test-provision-op%{random_suffix}"
  unit                = google_saas_runtime_unit.example_unit.id
  wait_for_completion = true

  provision {
    release = google_saas_runtime_release.example_release.id
    input_variables {
      variable = "tenant_project_id"
      value    = "%{project}"
      type     = "STRING"
    }
    input_variables {
      variable = "tenant_project_number"
      value    = "123456789"
      type     = "INT"
    }
  }

  duration_limits {
    unit_operation_timeout = "3600s"
  }

  cancel = false

  schedule {
    start_time = "2026-01-01T00:00:00Z"
  }

  rollout = "projects/%{project}/locations/%{location}/rollouts/tf-test-rollout%{random_suffix}"

  labels = {
    "label-one" = "foo"
  }
  annotations = {
    "annotation-one" = "bar"
  }
}

resource "google_saas_runtime_unit_operation" "upgrade_unit_operation" {
  depends_on            = [google_saas_runtime_unit_operation.provision_unit_operation]
  location              = "%{location}"
  unit_operation_id     = "tf-test-upgrade-op%{random_suffix}"
  unit                  = google_saas_runtime_unit.example_unit.id
  parent_unit_operation = google_saas_runtime_unit_operation.provision_unit_operation.id
  wait_for_completion   = true

  upgrade {
    release = google_saas_runtime_release.example_release.id
    input_variables {
      variable = "tenant_project_id"
      value    = "%{project}"
      type     = "STRING"
    }
    input_variables {
      variable = "tenant_project_number"
      value    = "123456789"
      type     = "INT"
    }
  }
}

resource "google_saas_runtime_unit_operation" "deprovision_operation" {
  depends_on          = [google_saas_runtime_unit_operation.upgrade_unit_operation]
  location            = "%{location}"
  unit_operation_id   = "tf-test-deprovision-op%{random_suffix}"
  unit                = google_saas_runtime_unit.example_unit.id
  wait_for_completion = true
  deprovision {}
}
`, context)
}
