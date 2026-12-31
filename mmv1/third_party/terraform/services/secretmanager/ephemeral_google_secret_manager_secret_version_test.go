package secretmanager_test

import (
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/secretmanager"
)

func TestAccEphemeralSecretManagerSecretVersion_basic(t *testing.T) {
	t.Parallel()
	acctest.SkipIfVcr(t)

	secret := "tf-test-secret-" + acctest.RandString(t, 10)
	secretData := "secret-data"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralSecretManagerSecretVersion_basic(secret, secretData),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.default", "secret_data", secretData),
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.from_secret_id", "secret_data", secretData),
				),
			},
		},
	})
}

func TestAccEphemeralSecretManagerSecretVersion_base64(t *testing.T) {
	t.Parallel()
	acctest.SkipIfVcr(t)

	secret := "tf-test-secret-" + acctest.RandString(t, 10)
	secretData := "secret-data"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralSecretManagerSecretVersion_base64(secret, secretData),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.default", "is_secret_data_base64", "true"),
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.default", "secret_data", base64.StdEncoding.EncodeToString([]byte(secretData))),
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.from_secret_id", "is_secret_data_base64", "true"),
					resource.TestCheckResourceAttr("data.google_secret_manager_secret_version.from_secret_id", "secret_data", base64.StdEncoding.EncodeToString([]byte(secretData))),
				),
			},
		},
	})
}

func TestAccEphemeralSecretManagerSecretVersion_fetchSecretDataFalse(t *testing.T) {
	t.Parallel()
	// Skipped in VCR like the other tests in this file, whose replay fails even though recording passes:
	// https://github.com/hashicorp/terraform-provider-google/issues/15427
	acctest.SkipIfVcr(t)

	secret := "tf-test-secret-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEphemeralSecretManagerSecretVersion_fetchSecretDataFalse(secret, "secret-data"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(acctest.EchoResourceName, "data.name"),
					resource.TestCheckResourceAttrSet(acctest.EchoResourceName, "data.create_time"),
					resource.TestCheckResourceAttr(acctest.EchoResourceName, "data.enabled", "true"),
					resource.TestCheckNoResourceAttr(acctest.EchoResourceName, "data.secret_data"),
				),
			},
		},
	})
}

func testAccEphemeralSecretManagerSecretVersion_fetchSecretDataFalse(secret, secretData string) string {
	return fmt.Sprintf(`
resource "google_secret_manager_secret" "secret" {
  secret_id = "%s"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "version" {
  secret      = google_secret_manager_secret.secret.id
  secret_data = "%s"
}

ephemeral "google_secret_manager_secret_version" "ephemeral" {
  secret            = google_secret_manager_secret.secret.id
  version           = google_secret_manager_secret_version.version.version
  fetch_secret_data = false
}

provider "echo" {
  data = ephemeral.google_secret_manager_secret_version.ephemeral
}

resource "echo" "test" {}
`, secret, secretData)
}

func testAccEphemeralSecretManagerSecretVersion_basic(secret, secretData string) string {
	return fmt.Sprintf(`
resource "google_secret_manager_secret" "secret" {
  secret_id = "%s"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "version" {
  secret      = google_secret_manager_secret.secret.id
  secret_data = "%s"
}

ephemeral "google_secret_manager_secret_version" "ephemeral" {
  secret  = google_secret_manager_secret.secret.id
  version = google_secret_manager_secret_version.version.version
}

resource "google_secret_manager_secret_version" "version_two_based_on_ephemeral" {
  secret                 = google_secret_manager_secret_version.version.secret
  secret_data_wo         = ephemeral.google_secret_manager_secret_version.ephemeral.secret_data
  secret_data_wo_version = "1"
}

data "google_secret_manager_secret_version" "default" {
  secret  = google_secret_manager_secret_version.version_two_based_on_ephemeral.secret
  version = google_secret_manager_secret_version.version_two_based_on_ephemeral.version
}

ephemeral "google_secret_manager_secret_version" "ephemeral_from_secret_id" {
  secret  = google_secret_manager_secret.secret.secret_id
  version = google_secret_manager_secret_version.version.version
}

resource "google_secret_manager_secret_version" "version_from_secret_id_ephemeral" {
  secret                 = google_secret_manager_secret_version.version.secret
  secret_data_wo         = ephemeral.google_secret_manager_secret_version.ephemeral_from_secret_id.secret_data
  secret_data_wo_version = "2"
}

data "google_secret_manager_secret_version" "from_secret_id" {
  secret  = google_secret_manager_secret_version.version_from_secret_id_ephemeral.secret
  version = google_secret_manager_secret_version.version_from_secret_id_ephemeral.version
}
`, secret, secretData)
}

func testAccEphemeralSecretManagerSecretVersion_base64(secret, secretData string) string {
	return fmt.Sprintf(`
resource "google_secret_manager_secret" "secret" {
  secret_id = "%s"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "version" {
  secret                = google_secret_manager_secret.secret.id
  secret_data           = base64encode("%s")
  is_secret_data_base64 = true
}

ephemeral "google_secret_manager_secret_version" "ephemeral" {
  secret                = google_secret_manager_secret.secret.id
  version               = google_secret_manager_secret_version.version.version
  is_secret_data_base64 = true
}

resource "google_secret_manager_secret_version" "version_two_based_on_ephemeral" {
  secret                 = google_secret_manager_secret_version.version.secret
  secret_data_wo         = ephemeral.google_secret_manager_secret_version.ephemeral.secret_data
  secret_data_wo_version = "1"
  is_secret_data_base64  = true
}

data "google_secret_manager_secret_version" "default" {
  secret                = google_secret_manager_secret_version.version_two_based_on_ephemeral.secret
  version               = google_secret_manager_secret_version.version_two_based_on_ephemeral.version
  is_secret_data_base64 = true
}

ephemeral "google_secret_manager_secret_version" "ephemeral_from_secret_id" {
  secret                = google_secret_manager_secret.secret.secret_id
  version               = google_secret_manager_secret_version.version.version
  is_secret_data_base64 = true
}

resource "google_secret_manager_secret_version" "version_from_secret_id_ephemeral" {
  secret                 = google_secret_manager_secret_version.version.secret
  secret_data_wo         = ephemeral.google_secret_manager_secret_version.ephemeral_from_secret_id.secret_data
  secret_data_wo_version = "2"
  is_secret_data_base64  = true
}

data "google_secret_manager_secret_version" "from_secret_id" {
  secret                = google_secret_manager_secret_version.version_from_secret_id_ephemeral.secret
  version               = google_secret_manager_secret_version.version_from_secret_id_ephemeral.version
  is_secret_data_base64 = true
}
`, secret, secretData)
}
