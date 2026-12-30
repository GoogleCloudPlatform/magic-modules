package ces_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/ces"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccCESToolset_cesToolsetOpenapiServiceAccountAuthConfigExample_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCESToolsetDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCESToolset_cesToolsetOpenapiServiceAccountAuthConfigExample_full(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_openapi_service_account_auth_config", "open_api_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.#", "1"),
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_openapi_service_account_auth_config", "open_api_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.0", "https://www.googleapis.com/auth/cloud-platform"),
				),
			},
			{
				ResourceName:            "google_ces_toolset.ces_toolset_openapi_service_account_auth_config",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"app_id"},
			},
			{
				Config: testAccCESToolset_cesToolsetOpenapiServiceAccountAuthConfigExample_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_ces_toolset.ces_toolset_openapi_service_account_auth_config", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_openapi_service_account_auth_config", "open_api_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.#", "2"),
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_openapi_service_account_auth_config", "open_api_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.0", "https://www.googleapis.com/auth/cloud-platform"),
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_openapi_service_account_auth_config", "open_api_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.1", "https://www.googleapis.com/auth/userinfo.email"),
				),
			},
			{
				ResourceName:            "google_ces_toolset.ces_toolset_openapi_service_account_auth_config",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"app_id"},
			},
		},
	})
}

func testAccCESToolset_cesToolsetOpenapiServiceAccountAuthConfigExample_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "ces_test_service_account" {
  account_id = "tf-test-sa-ces-%{random_suffix}"
}

resource "google_ces_app" "ces_app_for_toolset" {
  app_id = "tf-test-app-id%{random_suffix}"
  location = "us"
  description = "App used as parent for CES Toolset example"
  display_name = "tf-test-my-app%{random_suffix}"

  language_settings {
    default_language_code    = "en-US"
    supported_language_codes = ["es-ES", "fr-FR"]
    enable_multilingual_support = true
    fallback_action          = "escalate"
  }
  time_zone_settings {
    time_zone = "America/Los_Angeles"
  }
}

resource "google_ces_toolset" "ces_toolset_openapi_service_account_auth_config" {
  toolset_id = "tf-test-toolset1%{random_suffix}"
  location = "us"
  app      = google_ces_app.ces_app_for_toolset.app_id
  display_name = "Basic toolset display name"
  timeout      = "30s"

  open_api_toolset {
    open_api_schema = <<-EOT
      openapi: 3.0.0
      info:
        title: My Sample API
        version: 1.0.0
        description: A simple API example
      servers:
        - url: https://api.example.com/v1
      paths: {}
    EOT
    ignore_unknown_fields = false
    tls_config {
        ca_certs {
          display_name="example"
          cert="ZXhhbXBsZQ=="
        }
    }
    service_directory_config {
      service = "projects/example/locations/us/namespaces/namespace/services/service"
    }
    api_authentication {
        service_account_auth_config {
            service_account = "${google_service_account.ces_test_service_account.email}"
            scopes = ["https://www.googleapis.com/auth/cloud-platform"]
        }
    }
  }
}
`, context)
}

func testAccCESToolset_cesToolsetOpenapiServiceAccountAuthConfigExample_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "ces_test_service_account" {
  account_id = "tf-test-sa-ces-%{random_suffix}"
}

resource "google_ces_app" "ces_app_for_toolset" {
  app_id = "tf-test-app-id%{random_suffix}"
  location = "us"
  description = "App used as parent for CES Toolset example"
  display_name = "tf-test-my-app%{random_suffix}"

  language_settings {
    default_language_code    = "en-US"
    supported_language_codes = ["es-ES", "fr-FR"]
    enable_multilingual_support = true
    fallback_action          = "escalate"
  }
  time_zone_settings {
    time_zone = "America/Los_Angeles"
  }
}

resource "google_ces_toolset" "ces_toolset_openapi_service_account_auth_config" {
  toolset_id = "tf-test-toolset1%{random_suffix}"
  location = "us"
  app      = google_ces_app.ces_app_for_toolset.app_id
  display_name = "Updated toolset display name"
  timeout      = "60s"

  open_api_toolset {
    open_api_schema = <<-EOT
      openapi: 3.0.0
      info:
        title: My Sample API
        version: 1.0.0
        description: Updated simple API example
      servers:
        - url: https://api.example.com/v1
      paths: {}
    EOT
    ignore_unknown_fields = false
    tls_config {
        ca_certs {
          display_name="updated_example"
          cert="ZXhhbXBsZQ=="
        }
    }
    service_directory_config {
      service = "projects/example/locations/us/namespaces/namespace/services/service-updated"
    }
    api_authentication {
        service_account_auth_config {
            service_account = "${google_service_account.ces_test_service_account.email}"
            scopes = ["https://www.googleapis.com/auth/cloud-platform", "https://www.googleapis.com/auth/userinfo.email"]
        }
    }
  }
}
`, context)
}

func TestAccCESToolset_cesToolsetMcpServiceAccountAuthConfigExample_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCESToolsetDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCESToolset_cesToolsetMcpServiceAccountAuthConfigExample_full(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_mcp_service_account_auth_config", "mcp_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.#", "1"),
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_mcp_service_account_auth_config", "mcp_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.0", "https://www.googleapis.com/auth/cloud-platform"),
				),
			},
			{
				ResourceName:            "google_ces_toolset.ces_toolset_mcp_service_account_auth_config",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"app_id"},
			},
			{
				Config: testAccCESToolset_cesToolsetMcpServiceAccountAuthConfigExample_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_ces_toolset.ces_toolset_mcp_service_account_auth_config", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_mcp_service_account_auth_config", "mcp_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.#", "2"),
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_mcp_service_account_auth_config", "mcp_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.0", "https://www.googleapis.com/auth/cloud-platform"),
					resource.TestCheckResourceAttr("google_ces_toolset.ces_toolset_mcp_service_account_auth_config", "mcp_toolset.0.api_authentication.0.service_account_auth_config.0.scopes.1", "https://www.googleapis.com/auth/userinfo.email"),
				),
			},
			{
				ResourceName:            "google_ces_toolset.ces_toolset_mcp_service_account_auth_config",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"app_id"},
			},
		},
	})
}

func testAccCESToolset_cesToolsetMcpServiceAccountAuthConfigExample_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "ces_test_service_account" {
  account_id = "tf-test-sa-ces-%{random_suffix}"
}

resource "google_ces_app" "ces_app_for_toolset" {
  app_id = "tf-test-app-id%{random_suffix}"
  location = "us"
  description = "App used as parent for CES Toolset example"
  display_name = "tf-test-my-app%{random_suffix}"
  language_settings {
    default_language_code    = "en-US"
    supported_language_codes = ["es-ES", "fr-FR"]
    enable_multilingual_support = true
    fallback_action          = "escalate"
  }
  time_zone_settings {
    time_zone = "America/Los_Angeles"
  }
}
resource "google_ces_toolset" "ces_toolset_mcp_service_account_auth_config" {
  toolset_id = "tf-test-toolset1%{random_suffix}"
  location = "us"
  app      = google_ces_app.ces_app_for_toolset.app_id
  display_name = "Basic toolset display name"
  mcp_toolset {
    server_address = "https://api.example.com/mcp/"
    tls_config {
        ca_certs {
          display_name="example"
          cert="ZXhhbXBsZQ=="
        }
    }
    service_directory_config {
      service = "projects/example/locations/us/namespaces/namespace/services/service"
    }
    api_authentication {
        service_account_auth_config {
            service_account = "${google_service_account.ces_test_service_account.email}"
            scopes = ["https://www.googleapis.com/auth/cloud-platform"]
        }
    }
  }
}
`, context)
}

func testAccCESToolset_cesToolsetMcpServiceAccountAuthConfigExample_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_service_account" "ces_test_service_account" {
  account_id = "tf-test-sa-ces-%{random_suffix}"
}

resource "google_ces_app" "ces_app_for_toolset" {
  app_id = "tf-test-app-id%{random_suffix}"
  location = "us"
  description = "App used as parent for CES Toolset example"
  display_name = "tf-test-my-app%{random_suffix}"
  language_settings {
    default_language_code    = "en-US"
    supported_language_codes = ["es-ES", "fr-FR"]
    enable_multilingual_support = true
    fallback_action          = "escalate"
  }
  time_zone_settings {
    time_zone = "America/Los_Angeles"
  }
}
resource "google_ces_toolset" "ces_toolset_mcp_service_account_auth_config" {
  toolset_id = "tf-test-toolset1%{random_suffix}"
  location = "us"
  app      = google_ces_app.ces_app_for_toolset.app_id
  display_name = "Basic toolset display name"
  mcp_toolset {
    server_address = "https://api.example.com/mcp/"
    tls_config {
        ca_certs {
          display_name="updated_example"
          cert="ZXhhbXBsZQ=="
        }
    }
    service_directory_config {
      service = "projects/example/locations/us/namespaces/namespace/services/service-updated"
    }
    api_authentication {
        service_account_auth_config {
            service_account = "${google_service_account.ces_test_service_account.email}"
            scopes = ["https://www.googleapis.com/auth/cloud-platform", "https://www.googleapis.com/auth/userinfo.email"]
        }
    }
  }
}
`, context)
}
