// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package kms_test

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	_ "github.com/hashicorp/terraform-provider-google/google/services/secretmanager"
)

func TestAccEphemeralKmsSecret_basic(t *testing.T) {
	t.Parallel()
	// Matches the secretmanager ephemeral test: write-only round-trip is not VCR-recorded.
	acctest.SkipIfVcr(t)

	bootstrapped := kms.BootstrapKMSKey(t)
	secret := "tf-test-secret-" + acctest.RandString(t, 10)
	plaintext := "secret-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralKmsSecret_basic(bootstrapped.CryptoKey.Name, plaintext, secret),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.default", "secret_data", plaintext),
				),
			},
		},
	})
}

func TestAccEphemeralKmsSecret_withAAD(t *testing.T) {
	t.Parallel()
	// Matches the secretmanager ephemeral test: write-only round-trip is not VCR-recorded.
	acctest.SkipIfVcr(t)

	bootstrapped := kms.BootstrapKMSKey(t)
	secret := "tf-test-secret-" + acctest.RandString(t, 10)
	plaintext := "secret-" + acctest.RandString(t, 10)
	aad := "aad-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralKmsSecret_withAAD(
					bootstrapped.CryptoKey.Name,
					plaintext,
					aad,
					base64.StdEncoding.EncodeToString([]byte(aad)),
					secret,
				),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.default", "secret_data", plaintext),
				),
			},
		},
	})
}

func TestAccEphemeralKmsSecret_wrongAAD(t *testing.T) {
	t.Parallel()
	// Matches the secretmanager ephemeral test: write-only round-trip is not VCR-recorded.
	acctest.SkipIfVcr(t)

	bootstrapped := kms.BootstrapKMSKey(t)
	secret := "tf-test-secret-" + acctest.RandString(t, 10)
	plaintext := "secret-" + acctest.RandString(t, 10)
	aad := "aad-" + acctest.RandString(t, 10)
	wrongAAD := "wrong-aad-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralKmsSecret_withAAD(
					bootstrapped.CryptoKey.Name,
					plaintext,
					aad,
					base64.StdEncoding.EncodeToString([]byte(wrongAAD)),
					secret,
				),
				ExpectError: regexp.MustCompile("Error decrypting ciphertext"),
			},
		},
	})
}

func testAccEphemeralKmsSecret_basic(cryptoKeyId, plaintext, secret string) string {
	return fmt.Sprintf(`
resource "google_kms_secret_ciphertext" "default" {
  crypto_key = "%s"
  plaintext  = "%s"
}

ephemeral "google_kms_secret" "default" {
  crypto_key = google_kms_secret_ciphertext.default.crypto_key
  ciphertext = google_kms_secret_ciphertext.default.ciphertext
}

resource "google_secret_manager_secret" "default" {
  secret_id = "%s"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "default" {
  secret                 = google_secret_manager_secret.default.id
  secret_data_wo         = ephemeral.google_kms_secret.default.plaintext
  secret_data_wo_version = 1
}

data "google_secret_manager_secret_version" "default" {
  secret  = google_secret_manager_secret_version.default.secret
  version = google_secret_manager_secret_version.default.version
}
`, cryptoKeyId, plaintext, secret)
}

func testAccEphemeralKmsSecret_withAAD(cryptoKeyId, plaintext, aad, encodedAAD, secret string) string {
	return fmt.Sprintf(`
resource "google_kms_secret_ciphertext" "default" {
  crypto_key                    = "%s"
  plaintext                     = "%s"
  additional_authenticated_data = "%s"
}

ephemeral "google_kms_secret" "default" {
  crypto_key                    = google_kms_secret_ciphertext.default.crypto_key
  ciphertext                    = google_kms_secret_ciphertext.default.ciphertext
  additional_authenticated_data = "%s"
}

resource "google_secret_manager_secret" "default" {
  secret_id = "%s"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "default" {
  secret                 = google_secret_manager_secret.default.id
  secret_data_wo         = ephemeral.google_kms_secret.default.plaintext
  secret_data_wo_version = 1
}

data "google_secret_manager_secret_version" "default" {
  secret  = google_secret_manager_secret_version.default.secret
  version = google_secret_manager_secret_version.default.version
}
`, cryptoKeyId, plaintext, aad, encodedAAD, secret)
}
