package identityplatform_test

import (
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/identityplatform"
)

func TestAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigUpdate(t *testing.T) {
	t.Parallel()

	fixturesDir, err := filepath.Abs("../certificatemanager/test-fixtures")
	if err != nil {
		t.Fatalf("error resolving test-fixtures path: %s", err)
	}
	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"fixtures_dir":  filepath.ToSlash(fixturesDir),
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
		CheckDestroy:             testAccCheckIdentityPlatformDefaultSupportedIdpConfigDestroyProducer(t),
		Steps: []resource.TestStep{
			// Step 1: Create apple.com config with bundle_ids and code_flow_config.
			{
				Config: testAccIdentityPlatformDefaultSupportedIdpConfig_appleSignInConfigBasic(context),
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
      private_key = trimspace(file("%{fixtures_dir}/private-key.pem"))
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
      private_key = trimspace(file("%{fixtures_dir}/private-key-updated.pem"))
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
      private_key_wo         = trimspace(file("%{fixtures_dir}/private-key.pem"))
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
      private_key_wo         = trimspace(file("%{fixtures_dir}/private-key-updated.pem"))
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
      private_key = trimspace(file("%{fixtures_dir}/private-key.pem"))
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
