package identityplatform_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/identityplatform"
)

func TestAccIdentityPlatformTenantDefaultSupportedIdpConfig_identityPlatformTenantDefaultSupportedIdpConfigUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckIdentityPlatformTenantDefaultSupportedIdpConfigDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_identityPlatformTenantDefaultSupportedIdpConfigBasic(context),
			},
			{
				ResourceName:            "google_identity_platform_tenant_default_supported_idp_config.idp_config",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"tenant"},
			},
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_identityPlatformTenantDefaultSupportedIdpConfigUpdate(context),
			},
			{
				ResourceName:            "google_identity_platform_tenant_default_supported_idp_config.idp_config",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"tenant"},
			},
		},
	})
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_identityPlatformTenantDefaultSupportedIdpConfigBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name  = "tf-test-tenant"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = true
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "playgames.google.com"
  client_id     = "client-id"
  client_secret = "secret"
}
`, context)
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_identityPlatformTenantDefaultSupportedIdpConfigUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name  = "tf-test-tenant"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = false
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "playgames.google.com"
  client_id     = "client-id2"
  client_secret = "differentsecret"
}
`, context)
}

func TestAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigWriteOnly(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}
	resourceName := "google_identity_platform_tenant_default_supported_idp_config.idp_config"
	ignoreFields := []string{
		"idp_id",
		"tenant",
		"apple_sign_in_config.0.code_flow_config.0.private_key",
		"apple_sign_in_config.0.code_flow_config.0.private_key_wo",
		"apple_sign_in_config.0.code_flow_config.0.private_key_wo_version",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckIdentityPlatformTenantDefaultSupportedIdpConfigDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKey1(context),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: ignoreFields,
			},
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKey2(context),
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
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKeyWo1(context),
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
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKeyWo1BundleUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "apple_sign_in_config.0.bundle_ids.0", "com.example.tf-test-updated-"+context["random_suffix"].(string)),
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
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKeyWo2(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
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
			{
				Config: testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKey2(context),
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
		},
	})
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKey1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name = "tf-test-apple-wo"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = true
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "secret"

  apple_sign_in_config {
    bundle_ids = ["com.example.tf-test-initial-%{random_suffix}"]

    code_flow_config {
      key_id      = "KEY1234567"
      private_key = join("", ["-----BEGIN ", "PRIVATE KEY-----\nexample-key-1\n-----END ", "PRIVATE KEY-----"])
      team_id     = "TEAM123456"
    }
  }
}
`, context)
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKey2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name = "tf-test-apple-wo"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = true
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "secret"

  apple_sign_in_config {
    bundle_ids = ["com.example.tf-test-initial-%{random_suffix}"]

    code_flow_config {
      key_id      = "KEY1234567"
      private_key = join("", ["-----BEGIN ", "PRIVATE KEY-----\nexample-key-2\n-----END ", "PRIVATE KEY-----"])
      team_id     = "TEAM123456"
    }
  }
}
`, context)
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKeyWo1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name = "tf-test-apple-wo"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = true
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "secret"

  apple_sign_in_config {
    bundle_ids = ["com.example.tf-test-initial-%{random_suffix}"]

    code_flow_config {
      key_id                 = "KEY1234567"
      private_key_wo         = join("", ["-----BEGIN ", "PRIVATE KEY-----\nexample-wo-key-1\n-----END ", "PRIVATE KEY-----"])
      private_key_wo_version = "1"
      team_id                = "TEAM123456"
    }
  }
}
`, context)
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKeyWo1BundleUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name = "tf-test-apple-wo"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = true
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "secret"

  apple_sign_in_config {
    bundle_ids = ["com.example.tf-test-updated-%{random_suffix}"]

    code_flow_config {
      key_id                 = "KEY1234567"
      private_key_wo         = join("", ["-----BEGIN ", "PRIVATE KEY-----\nexample-wo-key-1\n-----END ", "PRIVATE KEY-----"])
      private_key_wo_version = "1"
      team_id                = "TEAM123456"
    }
  }
}
`, context)
}

func testAccIdentityPlatformTenantDefaultSupportedIdpConfig_appleSignInConfigPrivateKeyWo2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_identity_platform_tenant" "tenant" {
  display_name = "tf-test-apple-wo"
}

resource "google_identity_platform_tenant_default_supported_idp_config" "idp_config" {
  enabled       = true
  tenant        = google_identity_platform_tenant.tenant.name
  idp_id        = "apple.com"
  client_id     = "tf-test-apple-client-%{random_suffix}"
  client_secret = "secret"

  apple_sign_in_config {
    bundle_ids = ["com.example.tf-test-updated-%{random_suffix}"]

    code_flow_config {
      key_id                 = "KEY1234567"
      private_key_wo         = join("", ["-----BEGIN ", "PRIVATE KEY-----\nexample-wo-key-2\n-----END ", "PRIVATE KEY-----"])
      private_key_wo_version = "2"
      team_id                = "TEAM123456"
    }
  }
}
`, context)
}
