package identityplatform_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/identityplatform"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccIdentityPlatformDefaultSupportedIdpConfig_defaultSupportedIdpConfigUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckIdentityPlatformDefaultSupportedIdpConfigDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_defaultSupportedIdpConfigBasic(context),
			},
			{
				ResourceName:      "google_identity_platform_default_supported_idp_config.idp_config",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_defaultSupportedIdpConfigUpdate(context),
			},
			{
				ResourceName:      "google_identity_platform_default_supported_idp_config.idp_config",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckIdentityPlatformDefaultSupportedIdpConfigDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_identity_platform_default_supported_idp_config" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)

			url, err := tpgresource.ReplaceVarsForTest(config, rs, transport_tpg.BaseUrl(identityplatform.Product, config)+"projects/{{project}}/defaultSupportedIdpConfigs/{{client_id}}")
			if err != nil {
				return err
			}

			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				RawURL:    url,
				UserAgent: config.UserAgent,
			})
			if err == nil {
				return fmt.Errorf("IdentityPlatformDefaultSupportedIdpConfig still exists at %s", url)
			}
		}

		return nil
	}
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_defaultSupportedIdpConfigBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled = true
  idp_id  = "playgames.google.com"
  client_id = "client-id"
  client_secret = "secret"
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_defaultSupportedIdpConfigUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled = false
  idp_id  = "playgames.google.com"
  client_id = "client-id"
  client_secret = "anothersecret"
}
`, context)
}

func TestAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUpdate(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	context := map[string]interface{}{
		"random_suffix": randomSuffix,
	}
	resourceName := "google_identity_platform_default_supported_idp_config.idp_config"
	ignoreFields := []string{
		"apple_sign_in_config.0.code_flow_config.0.private_key",
		"apple_sign_in_config.0.code_flow_config.0.private_key_wo",
		"apple_sign_in_config.0.code_flow_config.0.private_key_wo_version",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckIdentityPlatformDefaultSupportedIdpConfigAppleDestroyProducer(t),
		Steps: []resource.TestStep{
			// Step 1: Create apple.com config with bundle_ids and code_flow_config.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigBasic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.0", "com.example.tf-test-b-"+randomSuffix),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.1", "com.example.tf-test-a-"+randomSuffix),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.key_id", "KEY1234567"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.team_id", "TEAM123456"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 2: Update bundle_ids and code_flow_config fields in-place.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.0", "com.example.tf-test-updated-"+randomSuffix),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.key_id", "KEY7654321"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.team_id", "TEAM654321"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 3: Switch from private_key to write-only private_key_wo in-place.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigWriteOnly1(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.private_key", ""),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.private_key_wo_version", "1"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 4: Rotate private_key_wo and update bundle_ids in-place.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigWriteOnly2(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.0", "com.example.tf-test-wo-"+randomSuffix),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.private_key", ""),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.private_key_wo_version", "2"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 5: Switch back from private_key_wo to private_key in-place.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.private_key_wo_version", ""),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 6: Unset code_flow_config in-place while retaining bundle_ids.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUnsetCodeFlow(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.0", "com.example.tf-test-updated-"+randomSuffix),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.#", "0"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 7: Unset bundle_ids in-place while restoring code_flow_config.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUnsetBundleIds(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.key_id", "KEY1112223"),
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.code_flow_config.0.team_id", "TEAM111222"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			// Step 8: Unset apple_sign_in_config completely in-place.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUnsetAll(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.#", "0"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
		},
	})
}

// testAccCheckIdentityPlatformDefaultSupportedIdpConfigAppleDestroyProducer verifies
// deletion via {{idp_id}} without altering the existing destroy helper used by
// TestAccIdentityPlatformDefaultSupportedIdpConfig_defaultSupportedIdpConfigUpdate.
func testAccCheckIdentityPlatformDefaultSupportedIdpConfigAppleDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_identity_platform_default_supported_idp_config" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)

			url, err := tpgresource.ReplaceVarsForTest(config, rs, transport_tpg.BaseUrl(identityplatform.Product, config)+"projects/{{project}}/defaultSupportedIdpConfigs/{{idp_id}}")
			if err != nil {
				return err
			}

			billingProject := ""
			if config.BillingProject != "" {
				billingProject = config.BillingProject
			}

			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   billingProject,
				RawURL:    url,
				UserAgent: config.UserAgent,
			})
			if err == nil {
				return fmt.Errorf("IdentityPlatformDefaultSupportedIdpConfig still exists at %s", url)
			}
		}

		return nil
	}
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"

  apple_sign_in_config {
    bundle_ids = [
      "com.example.tf-test-b-%{random_suffix}",
      "com.example.tf-test-a-%{random_suffix}",
    ]
    code_flow_config {
      key_id      = "KEY1234567"
      private_key = join("", ["-----BEGIN ", "PRIVATE KEY-----\ntf-test-apple-placeholder-1\n-----END ", "PRIVATE KEY-----"])
      team_id     = "TEAM123456"
    }
  }
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"

  apple_sign_in_config {
    bundle_ids = [
      "com.example.tf-test-updated-%{random_suffix}",
    ]
    code_flow_config {
      key_id      = "KEY7654321"
      private_key = join("", ["-----BEGIN ", "PRIVATE KEY-----\ntf-test-apple-placeholder-2\n-----END ", "PRIVATE KEY-----"])
      team_id     = "TEAM654321"
    }
  }
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigWriteOnly1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"

  apple_sign_in_config {
    bundle_ids = [
      "com.example.tf-test-updated-%{random_suffix}",
    ]
    code_flow_config {
      key_id                 = "KEY7654321"
      private_key_wo         = join("", ["-----BEGIN ", "PRIVATE KEY-----\ntf-test-apple-wo-placeholder-1\n-----END ", "PRIVATE KEY-----"])
      private_key_wo_version = "1"
      team_id                = "TEAM654321"
    }
  }
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigWriteOnly2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"

  apple_sign_in_config {
    bundle_ids = [
      "com.example.tf-test-wo-%{random_suffix}",
    ]
    code_flow_config {
      key_id                 = "KEY7654321"
      private_key_wo         = join("", ["-----BEGIN ", "PRIVATE KEY-----\ntf-test-apple-wo-placeholder-2\n-----END ", "PRIVATE KEY-----"])
      private_key_wo_version = "2"
      team_id                = "TEAM654321"
    }
  }
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUnsetCodeFlow(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"

  apple_sign_in_config {
    bundle_ids = [
      "com.example.tf-test-updated-%{random_suffix}",
    ]
  }
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUnsetBundleIds(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"

  apple_sign_in_config {
    code_flow_config {
      key_id      = "KEY1112223"
      private_key = join("", ["-----BEGIN ", "PRIVATE KEY-----\ntf-test-apple-placeholder-3\n-----END ", "PRIVATE KEY-----"])
      team_id     = "TEAM111222"
    }
  }
}
`, context)
}

func testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUnsetAll(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_default_supported_idp_config" "idp_config" {
  enabled       = true
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "tf-test-apple-secret"
}
`, context)
}
