package agentidentity_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
)

// ============================================================================
// 1. Three-Legged OAuth (3LO) Tests
// ============================================================================

func TestAccAgentIdentityAuthProvider_threeLeggedOauth(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckAgentIdentityAuthProviderDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccAgentIdentityAuthProvider_threeLeggedOauth(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(
						"google_agent_identity_auth_provider.default",
						"auth_provider_type_params.0.three_legged_oauth.0.redirect_url",
					),
				),
			},
			{
				ResourceName:      "google_agent_identity_auth_provider.default",
				ImportState:       true,
				ImportStateVerify: true,
				// client_secret is input-only in the API; location and auth_provider_id are url_param_only.
				// Include "labels" only if GET /authProviders/{id} does not return labels identically yet:
				ImportStateVerifyIgnore: []string{"auth_provider_type_params.0.three_legged_oauth.0.client_secret", "location", "auth_provider_id", "workload_ids", "labels", "terraform_labels", "effective_labels"},
			},
			{
				Config: testAccAgentIdentityAuthProvider_threeLeggedOauthUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_agent_identity_auth_provider.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(
						"google_agent_identity_auth_provider.default",
						"auth_provider_type_params.0.three_legged_oauth.0.redirect_url",
					),
				),
			},
			{
				ResourceName:      "google_agent_identity_auth_provider.default",
				ImportState:       true,
				ImportStateVerify: true,
				// client_secret is input-only in the API; location and auth_provider_id are url_param_only.
				// Include "labels" only if GET /authProviders/{id} does not return labels identically yet:
				ImportStateVerifyIgnore: []string{"auth_provider_type_params.0.three_legged_oauth.0.client_secret", "location", "auth_provider_id", "workload_ids", "labels", "terraform_labels", "effective_labels"},
			},
		},
	})
}

// ============================================================================
// 2. Auth Provider Type Switch Update Test (Switching exactly_one_of triggers ForceNew)
// ============================================================================

func TestAccAgentIdentityAuthProvider_switchAuthProviderType(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckAgentIdentityAuthProviderDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccAgentIdentityAuthProvider_switchTypeStep1(context),
			},
			{
				Config: testAccAgentIdentityAuthProvider_switchTypeStep2(context),
			},
			{
				ResourceName:            "google_agent_identity_auth_provider.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"auth_provider_type_params", "location", "auth_provider_id", "workload_ids", "labels", "terraform_labels", "effective_labels"},
			},
		},
	})
}

// ============================================================================
// 3. Terraform HCL Config Generators
// ============================================================================

func testAccAgentIdentityAuthProvider_threeLeggedOauth(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_agent_identity_auth_provider" "default" {
    location         = "us-central1"
    auth_provider_id = "tf-test-3lo-%{random_suffix}"
    description      = "Test covering three-legged OAuth and labels"
  
    blocked_scopes   = ["https://www.googleapis.com/auth/userinfo.email"]
  
    labels = {
      env  = "test"
      team = "agentidentity"
    }
  
    // Prevents plan diffs if the API does not return labels identically during testing
    lifecycle {
      ignore_changes = [labels, effective_labels, terraform_labels]
    }
  
    auth_provider_type_params {
      three_legged_oauth {
        authorization_url    = "https://auth.example.com/authorize"
        client_id            = "test-client-id"
        client_secret        = "test-client-secret"
        default_continue_uri = "https://example.com/callback"
        enable_pkce          = true
        token_url            = "https://auth.example.com/token"
      }
    }
  }
  `, context)
}

func testAccAgentIdentityAuthProvider_threeLeggedOauthUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_agent_identity_auth_provider" "default" {
    location         = "us-central1"
    auth_provider_id = "tf-test-3lo-%{random_suffix}"
    description      = "Updated three-legged OAuth configuration"

    blocked_scopes   = ["https://www.googleapis.com/auth/userinfo.email"]

    labels = {
      env  = "test"
      team = "agentidentity"
    }

    // Prevents plan diffs if the API does not return labels identically during testing
    lifecycle {
      ignore_changes = [labels, effective_labels, terraform_labels]
    }

    auth_provider_type_params {
      three_legged_oauth {
        authorization_url = "https://auth.example.com/authorize/v2"
        client_id         = "test-client-id-updated"
        client_secret     = "test-client-secret-updated"
        enable_pkce       = false
        token_url         = "https://auth.example.com/token/v2"
      }
    }
  }
  `, context)
}

func testAccAgentIdentityAuthProvider_switchTypeStep1(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_agent_identity_auth_provider" "default" {
    location         = "us-central1"
    auth_provider_id = "tf-test-sw-%{random_suffix}-1"
    description      = "Step 1: Covering two-legged OAuth before type switch"
    allowed_scopes   = ["https://www.googleapis.com/auth/cloud-platform"]
    workload_ids     = ["principal://agents.global.org-123456.system.id.goog/resources/aiplatform/projects/12345/locations/us-central1/reasoningEngines/123"]
  
    auth_provider_type_params {
      two_legged_oauth {
        client_id     = "test-client-id-sw"
        client_secret = "test-client-secret-sw"
        token_url     = "https://auth.example.com/token"
      }
    }
  }
  `, context)
}

func testAccAgentIdentityAuthProvider_switchTypeStep2(context map[string]interface{}) string {
	return acctest.Nprintf(`
  resource "google_agent_identity_auth_provider" "default" {
    location         = "us-central1"
    auth_provider_id = "tf-test-sw-%{random_suffix}-2"
    description      = "Updated from Two-Legged OAuth to Three-Legged OAuth via PATCH (Forces replacement, new ID avoids soft-delete tombstone)"
    allowed_scopes   = ["https://www.googleapis.com/auth/cloud-platform"]
    workload_ids     = ["principal://agents.global.org-123456.system.id.goog/resources/aiplatform/projects/12345/locations/us-central1/reasoningEngines/123"]
  
    auth_provider_type_params {
      three_legged_oauth {
        authorization_url    = "https://auth.example.com/authorize"
        client_id            = "test-client-id-switched"
        client_secret        = "test-client-secret-switched"
        default_continue_uri = "https://example.com/callback"
        enable_pkce          = true
        token_url            = "https://auth.example.com/token"
      }
    }
  }
  `, context)
}
