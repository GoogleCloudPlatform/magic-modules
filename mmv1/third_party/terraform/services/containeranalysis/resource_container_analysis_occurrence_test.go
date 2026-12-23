package containeranalysis_test

import (
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io/ioutil"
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

func bootstrapContainerAnalysisBuildNote(t *testing.T) string {
	projectID := envvar.GetTestProjectFromEnv()
	// Intentionally persistent shared BUILD note fixture (matching tf-bootstrap-binauthz-key1).
	noteID := "tf-bootstrap-build-note"
	noteName := fmt.Sprintf("projects/%s/notes/%s", projectID, noteID)

	if acctest.IsVcrReplaying() {
		return noteName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return noteName
	}

	baseURL := strings.Replace(transport_tpg.BaseUrl(containeranalysis.Product, config), "/v1beta1/", "/v1/", 1)
	getURL := baseURL + noteName
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    getURL,
		UserAgent: config.UserAgent,
	})
	if err == nil {
		return noteName
	}

	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Reading build note %s: %v", noteName, err)
	}

	createURL := fmt.Sprintf("%sprojects/%s/notes?noteId=%s", baseURL, projectID, noteID)
	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"build": map[string]interface{}{
				"builderVersion": "builder-v1",
			},
		},
	})
	if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
		t.Fatalf("Error creating bootstrapped build note %s: %v", noteName, err)
	}

	return noteName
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
			url, err := tpgresource.ReplaceVarsForTest(config, rs, transport_tpg.BaseUrl(containeranalysis.Product, config)+"projects/{{project}}/occurrences/{{name}}")
			if err != nil {
				return err
			}

			url = strings.Replace(url, "/v1beta1/", "/v1/", 1)

			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "GET",
				Project:   config.BillingProject,
				RawURL:    url,
				UserAgent: config.UserAgent,
			})
			if err == nil {
				return fmt.Errorf("ContainerAnalysisOccurrence still exists at %s", url)
			}
			if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
				return fmt.Errorf("checking occurrence deletion at %s: %w", url, err)
			}
		}

		return nil
	}
}

func TestAccContainerAnalysisOccurrence_buildIntotoStatementUpdate(t *testing.T) {
	t.Parallel()

	noteName := bootstrapContainerAnalysisBuildNote(t)
	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"note_name":     noteName,
	}

	updateCheck := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("google_container_analysis_occurrence.occurrence", plancheck.ResourceActionUpdate),
		},
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisOccurrence_buildIntotoStatementFull(context),
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUpdate(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUpdateBoolsReverse(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetLeavesWave1(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetLeavesWave2(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetBlocksWave1(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementMetadataFalseOnly(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetBlocksWave2(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetSlsaProvenance(context),
				ConfigPlanChecks: updateCheck,
			},
			{
				ResourceName:      "google_container_analysis_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementFull(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type           = "https://in-toto.io/Statement/v0.1"
      predicate_type = "https://slsa.dev/provenance/v0.1"

      subject {
        name = "gcr.io/tf-test-project/subject-one-%{random_suffix}"
        digest = {
          sha256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        }
      }

      subject {
        name = "gcr.io/tf-test-project/subject-two-%{random_suffix}"
        digest = {
          sha256 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        }
      }

      slsa_provenance {
        builder {
          id = "https://cloudbuild.googleapis.com/GoogleHostedWorker"
        }

        recipe {
          type                = "https://cloudbuild.googleapis.com/CloudBuildYaml@v1"
          defined_in_material = -1
          entry_point         = "cloudbuild.yaml"
          arguments = jsonencode({
            "@type" = "type.googleapis.com/google.devtools.cloudbuild.v1.Build"
            id      = "build-1-%{random_suffix}"
          })
          environment = jsonencode({
            "@type" = "type.googleapis.com/google.protobuf.Struct"
            value = {
              envKey = "envVal1"
            }
          })
        }

        metadata {
          build_invocation_id = "inv-1-%{random_suffix}"
          build_started_on    = "2026-01-01T00:00:00Z"
          build_finished_on   = "2026-01-01T01:00:00Z"
          reproducible        = true

          completeness {
            arguments   = true
            environment = false
            materials   = true
          }
        }

        materials {
          uri = "git+https://github.com/example/repo-one-%{random_suffix}"
          digest = {
            sha1 = "1111111111111111111111111111111111111111"
          }
        }

        materials {
          uri = "git+https://github.com/example/repo-two-%{random_suffix}"
          digest = {
            sha256 = "2222222222222222222222222222222222222222222222222222222222222222"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type           = "https://in-toto.io/Statement/v0.1-updated"
      predicate_type = "https://slsa.dev/provenance/v0.1-updated"

      subject {
        name = "gcr.io/tf-test-project/subject-updated-%{random_suffix}"
        digest = {
          sha256 = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
        }
      }

      slsa_provenance {
        builder {
          id = "https://cloudbuild.googleapis.com/GoogleHostedWorker/v2"
        }

        recipe {
          type                = "https://cloudbuild.googleapis.com/CloudBuildYaml@v2"
          defined_in_material = 1
          entry_point         = "cloudbuild-v2.yaml"
          arguments = jsonencode({
            "@type" = "type.googleapis.com/google.protobuf.Struct"
            value = {
              argKey = "argVal2"
            }
          })
          environment = jsonencode({
            "@type" = "type.googleapis.com/google.devtools.cloudbuild.v1.Build"
            id      = "build-env-2-%{random_suffix}"
          })
        }

        metadata {
          build_invocation_id = "inv-2-%{random_suffix}"
          build_started_on    = "2026-02-01T00:00:00Z"
          build_finished_on   = "2026-02-01T02:00:00Z"
          reproducible        = false

          completeness {
            arguments   = false
            environment = true
            materials   = false
          }
        }

        materials {
          uri = "git+https://github.com/example/repo-updated-%{random_suffix}"
          digest = {
            sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUpdateBoolsReverse(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type           = "https://in-toto.io/Statement/v0.1-updated"
      predicate_type = "https://slsa.dev/provenance/v0.1-updated"

      subject {
        name = "gcr.io/tf-test-project/subject-updated-%{random_suffix}"
        digest = {
          sha256 = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
        }
      }

      slsa_provenance {
        builder {
          id = "https://cloudbuild.googleapis.com/GoogleHostedWorker/v2"
        }

        recipe {
          type                = "https://cloudbuild.googleapis.com/CloudBuildYaml@v2"
          defined_in_material = 1
          entry_point         = "cloudbuild-v2.yaml"
          arguments = jsonencode({
            "@type" = "type.googleapis.com/google.protobuf.Struct"
            value = {
              argKey = "argVal2"
            }
          })
          environment = jsonencode({
            "@type" = "type.googleapis.com/google.devtools.cloudbuild.v1.Build"
            id      = "build-env-2-%{random_suffix}"
          })
        }

        metadata {
          build_invocation_id = "inv-2-%{random_suffix}"
          build_started_on    = "2026-02-01T00:00:00Z"
          build_finished_on   = "2026-02-01T02:00:00Z"
          reproducible        = true

          completeness {
            arguments   = true
            environment = false
            materials   = true
          }
        }

        materials {
          uri = "git+https://github.com/example/repo-updated-%{random_suffix}"
          digest = {
            sha256 = "3333333333333333333333333333333333333333333333333333333333333333"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetLeavesWave1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type = "https://in-toto.io/Statement/v0.1-updated"

      subject {
        name = "gcr.io/tf-test-project/subject-updated-%{random_suffix}"
      }

      slsa_provenance {
        builder {
          id = "https://cloudbuild.googleapis.com/GoogleHostedWorker/v2"
        }

        recipe {
          type = "https://cloudbuild.googleapis.com/CloudBuildYaml@v2"
        }

        metadata {
          build_invocation_id = "inv-2-%{random_suffix}"

          completeness {
            environment = true
          }
        }

        materials {
          uri = "git+https://github.com/example/repo-updated-%{random_suffix}"
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetLeavesWave2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      predicate_type = "https://slsa.dev/provenance/v0.1"

      subject {
        digest = {
          sha256 = "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
        }
      }

      slsa_provenance {
        builder {
          id = "https://cloudbuild.googleapis.com/GoogleHostedWorker/v2"
        }

        recipe {
          entry_point = "cloudbuild.yaml"
        }

        metadata {
          build_started_on = "2026-01-01T00:00:00Z"

          completeness {
            arguments = false
          }
        }

        materials {
          digest = {
            sha256 = "4444444444444444444444444444444444444444444444444444444444444444"
          }
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetBlocksWave1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type = "https://in-toto.io/Statement/v0.1"

      slsa_provenance {
        metadata {
          build_invocation_id = "inv-1-%{random_suffix}"
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementMetadataFalseOnly(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type = "https://in-toto.io/Statement/v0.1"

      slsa_provenance {
        metadata {
          reproducible = false
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetBlocksWave2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type = "https://in-toto.io/Statement/v0.1"

      slsa_provenance {
        builder {
          id = "https://cloudbuild.googleapis.com/GoogleHostedWorker"
        }
      }
    }
  }
}
`, context)
}

func testAccContainerAnalysisOccurrence_buildIntotoStatementUnsetSlsaProvenance(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_occurrence" "occurrence" {
  resource_uri = "https://gcr.io/tf-test-project/image-%{random_suffix}@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = "%{note_name}"

  build {
    intoto_statement {
      type = "https://in-toto.io/Statement/v0.1"
    }
  }
}
`, context)
}
