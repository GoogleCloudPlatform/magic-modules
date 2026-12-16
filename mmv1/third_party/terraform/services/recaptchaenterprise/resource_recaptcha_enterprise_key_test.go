package recaptchaenterprise_test

import (
	"context"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/recaptchaenterprise"
	dcl "github.com/hashicorp/terraform-provider-google/google/tpgdclresource"
)

func TestAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStore(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
		"private_key_1": testAccRecaptchaEnterpriseKeyDummyPrivateKey("tf-test-apple-dev-placeholder-1"),
		"private_key_2": testAccRecaptchaEnterpriseKeyDummyPrivateKey("tf-test-apple-dev-placeholder-2"),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckRecaptchaEnterpriseKeyResourceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStore(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "android_settings.0.support_non_google_app_store_distribution", "true"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				Config: testAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStoreUpdateMutable(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_recaptcha_enterprise_key.primary", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "android_settings.0.support_non_google_app_store_distribution", "true"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				Config: testAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStoreReplace(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_recaptcha_enterprise_key.primary", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "android_settings.0.support_non_google_app_store_distribution", "false"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
		},
	})
}

func TestAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperId(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
		"private_key_1": testAccRecaptchaEnterpriseKeyDummyPrivateKey("tf-test-apple-dev-placeholder-1"),
		"private_key_2": testAccRecaptchaEnterpriseKeyDummyPrivateKey("tf-test-apple-dev-placeholder-2"),
	}

	importIgnoreWithPrivateKey := []string{
		"labels",
		"terraform_labels",
		"ios_settings.0.apple_developer_id.0.private_key",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckRecaptchaEnterpriseKeyResourceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperId(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.#", "1"),
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.key_id", "KEYID12345"),
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.team_id", "TEAMID1234"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnoreWithPrivateKey,
			},
			{
				Config: testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdPartialUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_recaptcha_enterprise_key.primary", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.key_id", "KEYID67890"),
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.team_id", "TEAMID1234"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnoreWithPrivateKey,
			},
			{
				Config: testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdFullUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_recaptcha_enterprise_key.primary", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.key_id", "KEYID99999"),
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.team_id", "TEAMID5678"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnoreWithPrivateKey,
			},
			{
				Config: testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdUnset(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_recaptcha_enterprise_key.primary", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.#", "0"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				Config: testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdReAdd(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_recaptcha_enterprise_key.primary", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.#", "1"),
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.key_id", "KEYID11111"),
					resource.TestCheckResourceAttr("google_recaptcha_enterprise_key.primary", "ios_settings.0.apple_developer_id.0.team_id", "TEAMID9999"),
				),
			},
			{
				ResourceName:            "google_recaptcha_enterprise_key.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: importIgnoreWithPrivateKey,
			},
		},
	})
}

func testAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStore(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-android-non-google-%{random_suffix}"
  project      = "%{project_name}"

  android_settings {
    allow_all_package_names                   = true
    allowed_package_names                     = []
    support_non_google_app_store_distribution = true
  }

  labels = {
    label-one = "value-one"
  }
}
`, context)
}

func testAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStoreUpdateMutable(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-android-non-google-updated-%{random_suffix}"
  project      = "%{project_name}"

  android_settings {
    allow_all_package_names                   = false
    allowed_package_names                     = ["com.android.application"]
    support_non_google_app_store_distribution = true
  }

  labels = {
    label-two = "value-two"
  }
}
`, context)
}

func testAccRecaptchaEnterpriseKey_AndroidKeyNonGoogleAppStoreReplace(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-android-non-google-updated-%{random_suffix}"
  project      = "%{project_name}"

  android_settings {
    allow_all_package_names                   = false
    allowed_package_names                     = ["com.android.application"]
    support_non_google_app_store_distribution = false
  }

  labels = {
    label-two = "value-two"
  }
}
`, context)
}

// testAccRecaptchaEnterpriseKeyDummyPrivateKey constructs a deterministic
// non-key PEM placeholder string at test runtime so no static private key
// fixture files or literal PEM headers are committed to the repository.
func testAccRecaptchaEnterpriseKeyDummyPrivateKey(label string) string {
	encoded := strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: []byte(label),
	})))
	return strings.ReplaceAll(encoded, "\n", "\\n")
}

func testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperId(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-ios-apple-dev-%{random_suffix}"
  project      = "%{project_name}"

  ios_settings {
    allow_all_bundle_ids = false
    allowed_bundle_ids   = ["com.companyname.productname.appname"]

    apple_developer_id {
      key_id      = "KEYID12345"
      team_id     = "TEAMID1234"
      private_key = "%{private_key_1}"
    }
  }

  labels = {
    label-one = "value-one"
  }
}
`, context)
}

func testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdPartialUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-ios-apple-dev-%{random_suffix}"
  project      = "%{project_name}"

  ios_settings {
    allow_all_bundle_ids = false
    allowed_bundle_ids   = ["com.companyname.productname.appname"]

    apple_developer_id {
      key_id      = "KEYID67890"
      team_id     = "TEAMID1234"
      private_key = "%{private_key_1}"
    }
  }

  labels = {
    label-one = "value-one"
  }
}
`, context)
}

func testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdFullUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-ios-apple-dev-updated-%{random_suffix}"
  project      = "%{project_name}"

  ios_settings {
    allow_all_bundle_ids = false
    allowed_bundle_ids   = ["com.companyname.productname.appname"]

    apple_developer_id {
      key_id      = "KEYID99999"
      team_id     = "TEAMID5678"
      private_key = "%{private_key_2}"
    }
  }

  labels = {
    label-two = "value-two"
  }
}
`, context)
}

func testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdUnset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-ios-apple-dev-updated-%{random_suffix}"
  project      = "%{project_name}"

  ios_settings {
    allow_all_bundle_ids = false
    allowed_bundle_ids   = ["com.companyname.productname.appname"]
  }

  labels = {
    label-two = "value-two"
  }
}
`, context)
}

func testAccRecaptchaEnterpriseKey_IosKeyAppleDeveloperIdReAdd(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_recaptcha_enterprise_key" "primary" {
  display_name = "tf-test-ios-apple-dev-updated-%{random_suffix}"
  project      = "%{project_name}"

  ios_settings {
    allow_all_bundle_ids = false
    allowed_bundle_ids   = ["com.companyname.productname.appname"]

    apple_developer_id {
      key_id      = "KEYID11111"
      team_id     = "TEAMID9999"
      private_key = "%{private_key_1}"
    }
  }

  labels = {
    label-two = "value-two"
  }
}
`, context)
}

func testAccCheckRecaptchaEnterpriseKeyResourceDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_recaptcha_enterprise_key" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)

			billingProject := ""
			if config.BillingProject != "" {
				billingProject = config.BillingProject
			}

			obj := &recaptchaenterprise.Key{
				DisplayName: dcl.String(rs.Primary.Attributes["display_name"]),
				Project:     dcl.StringOrNil(rs.Primary.Attributes["project"]),
				CreateTime:  dcl.StringOrNil(rs.Primary.Attributes["create_time"]),
				Name:        dcl.StringOrNil(rs.Primary.Attributes["name"]),
			}

			client := recaptchaenterprise.NewDCLRecaptchaEnterpriseClient(config, config.UserAgent, billingProject, 0)
			_, err := client.GetKey(context.Background(), obj)
			if err == nil {
				return fmt.Errorf("google_recaptcha_enterprise_key still exists %v", obj)
			}
			if !dcl.IsNotFound(err) {
				return fmt.Errorf("error checking if google_recaptcha_enterprise_key %v was destroyed: %w", obj, err)
			}
		}
		return nil
	}
}
