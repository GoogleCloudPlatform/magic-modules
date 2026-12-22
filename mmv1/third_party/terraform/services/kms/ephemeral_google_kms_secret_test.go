package kms_test

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	_ "github.com/hashicorp/terraform-provider-google/google/services/secretmanager"
)

func TestAccEphemeralKmsSecret_basic(t *testing.T) {
	t.Parallel()

	bootstrapped := kms.BootstrapKMSKey(t)
	project := envvar.GetTestProjectFromEnv()
	plaintext := fmt.Sprintf("secret-%s", acctest.RandString(t, 10))

	fullKeyName := bootstrapped.CryptoKey.Name
	terraformKeyId := fmt.Sprintf("%s/global/%s/%s", project, kms.SharedKeyRing, kms.SharedCryptoKey["ENCRYPT_DECRYPT"])
	shortKeyId := fmt.Sprintf("global/%s/%s", kms.SharedKeyRing, kms.SharedCryptoKey["ENCRYPT_DECRYPT"])

	context := map[string]interface{}{
		"crypto_key":       fullKeyName,
		"terraform_key_id": terraformKeyId,
		"short_key_id":     shortKeyId,
		"plaintext":        plaintext,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralKmsSecret_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.full.plaintext", plaintext),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.full.crypto_key", fullKeyName),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.terraform_id.plaintext", plaintext),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.terraform_id.crypto_key", terraformKeyId),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.short_id.plaintext", plaintext),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.short_id.crypto_key", shortKeyId),
				),
			},
		},
	})
}

func TestAccEphemeralKmsSecret_withAAD(t *testing.T) {
	t.Parallel()

	bootstrapped := kms.BootstrapKMSKey(t)
	plaintext := fmt.Sprintf("secret-%s", acctest.RandString(t, 10))
	aad := "plainaad"
	aadBase64 := base64.StdEncoding.EncodeToString([]byte(aad))
	wrongAadBase64 := base64.StdEncoding.EncodeToString([]byte("wrongaad"))

	contextValid := map[string]interface{}{
		"crypto_key":  bootstrapped.CryptoKey.Name,
		"plaintext":   plaintext,
		"aad":         aad,
		"decrypt_aad": aadBase64,
	}

	contextWrongAAD := map[string]interface{}{
		"crypto_key":  bootstrapped.CryptoKey.Name,
		"plaintext":   plaintext,
		"aad":         aad,
		"decrypt_aad": wrongAadBase64,
	}

	contextMissingAAD := map[string]interface{}{
		"crypto_key":  bootstrapped.CryptoKey.Name,
		"plaintext":   plaintext,
		"aad":         aad,
		"decrypt_aad": nil,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralKmsSecret_withAAD(contextValid),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.plaintext", plaintext),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.additional_authenticated_data", aadBase64),
				),
			},
			{
				Config:      testAccEphemeralKmsSecret_withAAD(contextWrongAAD),
				ExpectError: regexp.MustCompile("Error decrypting ciphertext"),
			},
			{
				Config:      testAccEphemeralKmsSecret_withAAD(contextMissingAAD),
				ExpectError: regexp.MustCompile("Error decrypting ciphertext"),
			},
			{
				// Restore valid AAD so post-test destroy cleanly evaluates the echo provider config.
				Config: testAccEphemeralKmsSecret_withAAD(contextValid),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.plaintext", plaintext),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.additional_authenticated_data", aadBase64),
				),
			},
		},
	})
}

func TestAccEphemeralKmsSecret_writeOnly(t *testing.T) {
	t.Parallel()

	bootstrapped := kms.BootstrapKMSKey(t)
	randomSuffix := acctest.RandString(t, 10)
	plaintext := fmt.Sprintf("secret-%s", randomSuffix)

	context := map[string]interface{}{
		"crypto_key":    bootstrapped.CryptoKey.Name,
		"plaintext":     plaintext,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralKmsSecret_writeOnly(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.acceptance", "secret_data", plaintext),
					resource.TestCheckNoResourceAttr("google_secret_manager_secret_version.acceptance", "secret_data_wo"),
					resource.TestCheckNoResourceAttr("google_secret_manager_secret_version.acceptance", "secret_data"),
				),
			},
		},
	})
}

func TestAccEphemeralKmsSecret_invalidCryptoKey(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"crypto_key": "invalid-crypto-key-format",
		"ciphertext": base64.StdEncoding.EncodeToString([]byte("not-a-ciphertext")),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccEphemeralKmsSecret_invalidCryptoKey(context),
				ExpectError: regexp.MustCompile("Error parsing crypto_key"),
			},
		},
	})
}

func testAccEphemeralKmsSecret_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
provider "echo" {
  data = {
    full         = ephemeral.google_kms_secret.acceptance
    terraform_id = ephemeral.google_kms_secret.terraform_id
    short_id     = ephemeral.google_kms_secret.short_id
  }
}
resource "echo" "test" {}

resource "google_kms_secret_ciphertext" "acceptance" {
  crypto_key = "%{crypto_key}"
  plaintext  = "%{plaintext}"
}

ephemeral "google_kms_secret" "acceptance" {
  crypto_key = "%{crypto_key}"
  ciphertext = google_kms_secret_ciphertext.acceptance.ciphertext
}

ephemeral "google_kms_secret" "terraform_id" {
  crypto_key = "%{terraform_key_id}"
  ciphertext = google_kms_secret_ciphertext.acceptance.ciphertext
}

ephemeral "google_kms_secret" "short_id" {
  crypto_key = "%{short_key_id}"
  ciphertext = google_kms_secret_ciphertext.acceptance.ciphertext
}
`, context)
}

func testAccEphemeralKmsSecret_withAAD(context map[string]interface{}) string {
	return acctest.Nprintf(`
provider "echo" {
  data = ephemeral.google_kms_secret.acceptance
}
resource "echo" "test" {}

resource "google_kms_secret_ciphertext" "acceptance" {
  crypto_key                    = "%{crypto_key}"
  plaintext                     = "%{plaintext}"
  additional_authenticated_data = "%{aad}"
}

ephemeral "google_kms_secret" "acceptance" {
  crypto_key                    = "%{crypto_key}"
  ciphertext                    = google_kms_secret_ciphertext.acceptance.ciphertext
  additional_authenticated_data = "%{decrypt_aad}"
}
`, context)
}

func testAccEphemeralKmsSecret_writeOnly(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_kms_secret_ciphertext" "acceptance" {
  crypto_key = "%{crypto_key}"
  plaintext  = "%{plaintext}"
}

ephemeral "google_kms_secret" "acceptance" {
  crypto_key = "%{crypto_key}"
  ciphertext = google_kms_secret_ciphertext.acceptance.ciphertext
}

resource "google_secret_manager_secret" "acceptance" {
  secret_id = "tf-test-kms-secret-%{random_suffix}"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "acceptance" {
  secret                 = google_secret_manager_secret.acceptance.id
  secret_data_wo         = ephemeral.google_kms_secret.acceptance.plaintext
  secret_data_wo_version = 1
}

data "google_secret_manager_secret_version" "acceptance" {
  secret  = google_secret_manager_secret_version.acceptance.secret
  version = google_secret_manager_secret_version.acceptance.version
}
`, context)
}

func testAccEphemeralKmsSecret_invalidCryptoKey(context map[string]interface{}) string {
	return acctest.Nprintf(`
ephemeral "google_kms_secret" "acceptance" {
  crypto_key = "%{crypto_key}"
  ciphertext = "%{ciphertext}"
}
`, context)
}
