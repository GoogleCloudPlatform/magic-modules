package apihub_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apihub"
)

func TestAccApihubSpec_sourceSwitchForceNew(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project":       BootstrapApihubInstanceProject(t),
		"api":           BootstrapApihubSpecApi(t),
		"version":       BootstrapApihubSpecVersion(t),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApihubSpecDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApihubSpec_sourceSwitchContents(context),
			},
			{
				ResourceName:            "google_apihub_spec.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api", "lint_response", "location", "parsing_mode", "spec_id", "update_time", "version"},
			},
			{
				Config: testAccApihubSpec_sourceSwitchContentsUnknownBody(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_spec.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config: testAccApihubSpec_sourceSwitchSourceUri(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_spec.default", plancheck.ResourceActionReplace),
					},
				},
			},
			{
				ResourceName:            "google_apihub_spec.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api", "location", "parsing_mode", "spec_id", "update_time", "version"},
			},
			{
				Config: testAccApihubSpec_sourceSwitchSourceUriUnknown(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_spec.default", plancheck.ResourceActionReplace),
					},
				},
			},
			{
				Config: testAccApihubSpec_sourceSwitchContents(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_spec.default", plancheck.ResourceActionReplace),
					},
				},
			},
			{
				ResourceName:            "google_apihub_spec.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api", "lint_response", "location", "parsing_mode", "spec_id", "update_time", "version"},
			},
			{
				Config: testAccApihubSpec_sourceSwitchSourceUriUnknown(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_apihub_spec.default", plancheck.ResourceActionReplace),
					},
				},
			},
		},
	})
}

func testAccApihubSpec_sourceSwitchContents(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_spec" "default" {
  project      = "%{project}"
  location     = "us-central1"
  api          = "%{api}"
  version      = "%{version}"
  spec_id      = "tf-test-switch-spec%{random_suffix}"
  display_name = "Switch Source Spec"

  spec_type {
    enum_values {
      values {
        id = "openapi"
      }
    }
  }

  contents {
    mime_type = "application/json"
    contents = base64encode(jsonencode({
      openapi = "3.0.0"
      info = {
        title   = "Switch API"
        version = "1.0.0"
      }
      paths = {}
    }))
  }
}
`, context)
}

func testAccApihubSpec_sourceSwitchContentsUnknownBody(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "terraform_data" "spec_body" {
  input = base64encode(jsonencode({
    openapi = "3.0.0"
    info = {
      title   = "Switch API Unknown Body"
      version = "1.1.0"
    }
    paths = {}
  }))
}

resource "google_apihub_spec" "default" {
  project      = "%{project}"
  location     = "us-central1"
  api          = "%{api}"
  version      = "%{version}"
  spec_id      = "tf-test-switch-spec%{random_suffix}"
  display_name = "Switch Source Spec"

  spec_type {
    enum_values {
      values {
        id = "openapi"
      }
    }
  }

  contents {
    mime_type = "application/json"
    contents  = terraform_data.spec_body.output
  }
}
`, context)
}

func testAccApihubSpec_sourceSwitchSourceUri(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_apihub_spec" "default" {
  project      = "%{project}"
  location     = "us-central1"
  api          = "%{api}"
  version      = "%{version}"
  spec_id      = "tf-test-switch-spec%{random_suffix}"
  display_name = "Switch Source Spec"

  spec_type {
    enum_values {
      values {
        id = "openapi"
      }
    }
  }

  source_uri = "https://example.com/v1/switch-openapi.yaml"
}
`, context)
}

func testAccApihubSpec_sourceSwitchSourceUriUnknown(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "terraform_data" "source_uri" {
  input = "https://example.com/v2/switch-openapi.yaml"
}

resource "google_apihub_spec" "default" {
  project      = "%{project}"
  location     = "us-central1"
  api          = "%{api}"
  version      = "%{version}"
  spec_id      = "tf-test-switch-spec%{random_suffix}"
  display_name = "Switch Source Spec"

  spec_type {
    enum_values {
      values {
        id = "openapi"
      }
    }
  }

  source_uri = terraform_data.source_uri.output
}
`, context)
}
