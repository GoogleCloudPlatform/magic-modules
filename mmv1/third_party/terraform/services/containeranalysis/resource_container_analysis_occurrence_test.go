package containeranalysis_test

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io/ioutil"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/binaryauthorization"
	"github.com/hashicorp/terraform-provider-google/google/services/containeranalysis"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"google.golang.org/api/cloudkms/v1"
)

const testAttestationOccurrenceImageUrl = "gcr.io/cloud-marketplace/google/ubuntu1804"
const testAttestationOccurrenceImageDigest = "sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
const testAttestationOccurrencePayloadTemplate = "test-fixtures/generated_payload.json"

var testAttestationOccurrenceFullImagePath = fmt.Sprintf("%s@%s", testAttestationOccurrenceImageUrl, testAttestationOccurrenceImageDigest)

func getTestOccurrenceAttestationPayload(t *testing.T) string {
	payloadTmpl, err := ioutil.ReadFile(testAttestationOccurrencePayloadTemplate)
	if err != nil {
		t.Fatal(err.Error())
	}
	return fmt.Sprintf(string(payloadTmpl),
		testAttestationOccurrenceImageUrl,
		testAttestationOccurrenceImageDigest)
}

func getSignedTestOccurrenceAttestationPayload(
	t *testing.T, config *transport_tpg.Config,
	signingKey kms.BootstrappedKMS, rawPayload string) string {
	pbytes := []byte(rawPayload)
	ssum := sha512.Sum512(pbytes)
	hashed := base64.StdEncoding.EncodeToString(ssum[:])
	signed, err := kms.NewClient(config, config.UserAgent).Projects.Locations.KeyRings.CryptoKeys.
		CryptoKeyVersions.AsymmetricSign(
		fmt.Sprintf("%s/cryptoKeyVersions/1", signingKey.CryptoKey.Name),
		&cloudkms.AsymmetricSignRequest{
			Digest: &cloudkms.Digest{
				Sha512: hashed,
			},
		}).Do()
	if err != nil {
		t.Fatalf("Unable to sign attestation payload with KMS key: %s", err)
	}

	return signed.Signature
}

func TestAccContainerAnalysisOccurrence_basic(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return
	}

	signKey := kms.BootstrapKMSKeyWithPurpose(t, "ASYMMETRIC_SIGN")
	payload := getTestOccurrenceAttestationPayload(t)
	signed := getSignedTestOccurrenceAttestationPayload(t, config, signKey, payload)
	params := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"key_ring":      tpgresource.GetResourceNameFromSelfLink(signKey.KeyRing.Name),
		"crypto_key":    tpgresource.GetResourceNameFromSelfLink(signKey.CryptoKey.Name),
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     base64.StdEncoding.EncodeToString([]byte(signed)),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisNoteDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurence_basic(params),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerAnalysisOccurrence_multipleSignatures(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return
	}

	payload := getTestOccurrenceAttestationPayload(t)
	key1 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ASYMMETRIC_SIGN", "global", "tf-bootstrap-binauthz-key1")
	signature1 := getSignedTestOccurrenceAttestationPayload(t, config, key1, payload)

	key2 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ASYMMETRIC_SIGN", "global", "tf-bootstrap-binauthz-key2")
	signature2 := getSignedTestOccurrenceAttestationPayload(t, config, key2, payload)

	paramsMultipleSignatures := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"key_ring":      tpgresource.GetResourceNameFromSelfLink(key1.KeyRing.Name),
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"key1":          tpgresource.GetResourceNameFromSelfLink(key1.CryptoKey.Name),
		"signature1":    base64.StdEncoding.EncodeToString([]byte(signature1)),
		"key2":          tpgresource.GetResourceNameFromSelfLink(key2.CryptoKey.Name),
		"signature2":    base64.StdEncoding.EncodeToString([]byte(signature2)),
	}
	paramsSingle := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"key_ring":      tpgresource.GetResourceNameFromSelfLink(key1.KeyRing.Name),
		"crypto_key":    tpgresource.GetResourceNameFromSelfLink(key1.CryptoKey.Name),
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     base64.StdEncoding.EncodeToString([]byte(signature1)),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisNoteDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurence_multipleSignatures(paramsMultipleSignatures),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurence_basic(paramsSingle),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisOccurence_basic(params map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_binary_authorization_attestor" "attestor" {
  name = "test-attestor%{random_suffix}"
  attestation_authority_note {
    note_reference = google_container_analysis_note.note.name
    public_keys {
      id = data.google_kms_crypto_key_version.version.id
      pkix_public_key {
        public_key_pem      = data.google_kms_crypto_key_version.version.public_key[0].pem
        signature_algorithm = data.google_kms_crypto_key_version.version.public_key[0].algorithm
      }
    }
  }
}

resource "google_container_analysis_note" "note" {
  name = "test-attestor-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Attestor Note"
    }
  }
}

data "google_kms_key_ring" "keyring" {
  name = "%{key_ring}"
  location = "global"
}

data "google_kms_crypto_key" "crypto-key" {
  name     = "%{crypto_key}"
  key_ring = data.google_kms_key_ring.keyring.id
}

data "google_kms_crypto_key_version" "version" {
  crypto_key = data.google_kms_crypto_key.crypto-key.id
}

resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name = google_container_analysis_note.note.id

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = data.google_kms_crypto_key_version.version.id
      signature = "%{signature}"
    }
  }
}
`, params)
}

func testAccContainerAnalysisOccurence_multipleSignatures(params map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_binary_authorization_attestor" "attestor" {
  name = "test-attestor%{random_suffix}"
  attestation_authority_note {
    note_reference = google_container_analysis_note.note.name
    public_keys {
      id = data.google_kms_crypto_key_version.version-key1.id
      pkix_public_key {
        public_key_pem      = data.google_kms_crypto_key_version.version-key1.public_key[0].pem
        signature_algorithm = data.google_kms_crypto_key_version.version-key1.public_key[0].algorithm
      }
    }

		public_keys {
      id = data.google_kms_crypto_key_version.version-key2.id
      pkix_public_key {
        public_key_pem      = data.google_kms_crypto_key_version.version-key2.public_key[0].pem
        signature_algorithm = data.google_kms_crypto_key_version.version-key2.public_key[0].algorithm
      }
    }
  }
}

resource "google_container_analysis_note" "note" {
  name = "test-attestor-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Attestor Note"
    }
  }
}

data "google_kms_key_ring" "keyring" {
  name = "%{key_ring}"
  location = "global"
}

data "google_kms_crypto_key" "crypto-key1" {
  name     = "%{key1}"
  key_ring = data.google_kms_key_ring.keyring.id
}

data "google_kms_crypto_key" "crypto-key2" {
  name     = "%{key2}"
  key_ring = data.google_kms_key_ring.keyring.id
}

data "google_kms_crypto_key_version" "version-key1" {
  crypto_key = data.google_kms_crypto_key.crypto-key1.id
}

data "google_kms_crypto_key_version" "version-key2" {
  crypto_key = data.google_kms_crypto_key.crypto-key2.id
}

resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name = google_container_analysis_note.note.id

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = data.google_kms_crypto_key_version.version-key1.id
      signature = "%{signature1}"
    }

		signatures {
      public_key_id = data.google_kms_crypto_key_version.version-key2.id
      signature = "%{signature2}"
    }
  }
}
`, params)
}

func createTestRegionalContainerAnalysisNote(t *testing.T, project, location, noteId string) string {
	t.Helper()

	noteName := fmt.Sprintf("projects/%s/locations/%s/notes/%s", project, location, noteId)
	if acctest.IsVcrReplaying() {
		return noteName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	baseUrl := transport_tpg.BaseUrl(containeranalysis.Product, config)
	createUrl := fmt.Sprintf("%sprojects/%s/locations/%s/notes?noteId=%s", baseUrl, project, location, noteId)
	attestationField := "attestation"
	if strings.Contains(baseUrl, "/v1beta1/") {
		attestationField = "attestationAuthority"
	}
	body := map[string]interface{}{
		attestationField: map[string]interface{}{
			"hint": map[string]interface{}{
				"humanReadableName": "Regional Test Attestor Note",
			},
		},
	}

	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    createUrl,
		UserAgent: config.UserAgent,
		Body:      body,
	})
	if err != nil {
		t.Fatalf("Unable to create regional container analysis note %s in %s: %s", noteId, location, err)
	}

	t.Cleanup(func() {
		deleteUrl := fmt.Sprintf("%s%s", baseUrl, noteName)
		_, delErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "DELETE",
			Project:   project,
			RawURL:    deleteUrl,
			UserAgent: config.UserAgent,
		})
		if delErr != nil && !transport_tpg.IsGoogleApiErrorWithCode(delErr, 404) {
			t.Logf("Failed to clean up regional container analysis note %s: %s", noteName, delErr)
		}
	})

	return noteName
}

const testAttestationOccurrencePublicKeyId = "openpgp4fpr:74FAF3B861BDA0870C7B6DEF607E48D2A663AEEA"

func TestAccContainerAnalysisOccurrence_regional(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	project := envvar.GetTestProjectFromEnv()
	location := "us-central1"
	noteName := createTestRegionalContainerAnalysisNote(t, project, location, "tf-test-reg-note-"+randSuffix)

	payload := getTestOccurrenceAttestationPayload(t)
	signature := base64.StdEncoding.EncodeToString([]byte("test-regional-attestation-signature"))

	context := map[string]interface{}{
		"location":      location,
		"note_name":     noteName,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"public_key_id": testAttestationOccurrencePublicKeyId,
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     signature,
		"remediation":   "initial regional remediation",
	}

	contextUpdated := maps.Clone(context)
	contextUpdated["remediation"] = "updated regional remediation"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_regional(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:       "google_container_analysis_occurrence.occurrence",
				ImportState:        true,
				ExpectNonEmptyPlan: true,
				ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			},
			{
				Config: testAccContainerAnalysisOccurrence_regional(contextUpdated),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisOccurrence_regionalNoRemediation(contextUpdated),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerAnalysisOccurrence_locationGlobal(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	payload := getTestOccurrenceAttestationPayload(t)
	signature := base64.StdEncoding.EncodeToString([]byte("test-global-attestation-signature"))

	context := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"public_key_id": testAttestationOccurrencePublicKeyId,
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     signature,
		"remediation":   "initial global remediation",
	}

	contextUpdated := maps.Clone(context)
	contextUpdated["remediation"] = "updated global remediation"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_locationGlobal(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName: "google_container_analysis_occurrence.occurrence",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources["google_container_analysis_occurrence.occurrence"]
					if !ok {
						return "", fmt.Errorf("resource not found in state")
					}
					return fmt.Sprintf("projects/%s/locations/global/occurrences/%s", rs.Primary.Attributes["project"], rs.Primary.Attributes["name"]), nil
				},
				ImportStateVerify: true,
			},
			{
				ResourceName:       "google_container_analysis_occurrence.occurrence",
				ImportState:        true,
				ExpectNonEmptyPlan: true,
				ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			},
			{
				Config: testAccContainerAnalysisOccurrence_locationGlobal(contextUpdated),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccContainerAnalysisOccurrence_defaultLocation(t *testing.T) {
	t.Parallel()
	randSuffix := acctest.RandString(t, 10)

	payload := getTestOccurrenceAttestationPayload(t)
	signature := base64.StdEncoding.EncodeToString([]byte("test-default-attestation-signature"))

	context := map[string]interface{}{
		"random_suffix": randSuffix,
		"image_url":     testAttestationOccurrenceFullImagePath,
		"public_key_id": testAttestationOccurrencePublicKeyId,
		"payload":       base64.StdEncoding.EncodeToString([]byte(payload)),
		"signature":     signature,
		"remediation":   "initial default remediation",
	}

	contextUpdated := maps.Clone(context)
	contextUpdated["remediation"] = "updated default remediation"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_defaultLocation(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:       "google_container_analysis_occurrence.occurrence",
				ImportState:        true,
				ExpectNonEmptyPlan: true,
				ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			},
			{
				// Adding explicit location = "global" to an existing occurrence
				// created without location must be a no-op (no ForceNew).
				Config: testAccContainerAnalysisOccurrence_defaultLocationWithExplicitGlobal(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: testAccContainerAnalysisOccurrence_defaultLocation(contextUpdated),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestContainerAnalysisOccurrenceStateUpgradeV0(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		rawState map[string]interface{}
		expected map[string]interface{}
	}{
		"sets default global location on v0 state": {
			rawState: map[string]interface{}{
				"id":              "projects/my-project/occurrences/12345",
				"name":            "12345",
				"project":         "my-project",
				"note_name":       "projects/my-project/notes/my-note",
				"resource_uri":    "https://gcr.io/my-project/image@sha256:123abc",
				"remediation":     "some remediation",
				"deletion_policy": "DELETE",
			},
			expected: map[string]interface{}{
				"id":              "projects/my-project/occurrences/12345",
				"name":            "12345",
				"project":         "my-project",
				"location":        "global",
				"note_name":       "projects/my-project/notes/my-note",
				"resource_uri":    "https://gcr.io/my-project/image@sha256:123abc",
				"remediation":     "some remediation",
				"deletion_policy": "DELETE",
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			actual, err := containeranalysis.ResourceContainerAnalysisOccurrenceUpgradeV0(context.Background(), tc.rawState, nil)
			if err != nil {
				t.Fatalf("unexpected error upgrading state: %v", err)
			}
			if !reflect.DeepEqual(actual, tc.expected) {
				t.Errorf("upgraded state mismatch:\ngot:  %#v\nwant: %#v", actual, tc.expected)
			}
		})
	}
}

func testAccContainerAnalysisOccurrence_regional(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  location     = "%{location}"
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"
  remediation  = "%{remediation}"

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = "%{public_key_id}"
      signature     = "%{signature}"
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_regionalNoRemediation(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  location     = "%{location}"
  resource_uri = "%{image_url}"
  note_name    = "%{note_name}"

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = "%{public_key_id}"
      signature     = "%{signature}"
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_locationGlobal(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_note" "note" {
  name = "tf-test-global-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Global Attestor Note"
    }
  }
}

resource "google_container_analysis_occurrence" "occurrence" {
  location     = "global"
  resource_uri = "%{image_url}"
  note_name    = google_container_analysis_note.note.id
  remediation  = "%{remediation}"

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = "%{public_key_id}"
      signature     = "%{signature}"
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_defaultLocation(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_note" "note" {
  name = "tf-test-default-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Default Attestor Note"
    }
  }
}

resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "%{image_url}"
  note_name    = google_container_analysis_note.note.id
  remediation  = "%{remediation}"

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = "%{public_key_id}"
      signature     = "%{signature}"
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_defaultLocationWithExplicitGlobal(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_note" "note" {
  name = "tf-test-default-note%{random_suffix}"
  attestation_authority {
    hint {
      human_readable_name = "Default Attestor Note"
    }
  }
}

resource "google_container_analysis_occurrence" "occurrence" {
  location     = "global"
  resource_uri = "%{image_url}"
  note_name    = google_container_analysis_note.note.id
  remediation  = "%{remediation}"

  attestation {
    serialized_payload = "%{payload}"
    signatures {
      public_key_id = "%{public_key_id}"
      signature     = "%{signature}"
    }
  }
}
`, context)
}

func testAccCheckContainerAnalysisOccurrenceDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_container_analysis_occurrence" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)
			url, err := tpgresource.ReplaceVarsForTest(config, rs, transport_tpg.BaseUrl(containeranalysis.Product, config)+"projects/{{project}}/locations/{{location}}/occurrences/{{name}}")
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
				return fmt.Errorf("ContainerAnalysisOccurrence still exists at %s", url)
			}
		}

		return nil
	}
}
