package containeranalysis_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/containeranalysis"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccContainerAnalysisRegionalOccurrence_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContainerAnalysisRegionalOccurrenceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContainerAnalysisRegionalOccurrence_initial(context),
			},
			{
				ResourceName:      "google_container_analysis_regional_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:       "google_container_analysis_regional_occurrence.occurrence",
				ImportState:        true,
				ExpectNonEmptyPlan: true,
				ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			},
			{
				Config: testAccContainerAnalysisRegionalOccurrence_multipleSignatures(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_regional_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_regional_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContainerAnalysisRegionalOccurrence_unsetRemediation(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_container_analysis_regional_occurrence.occurrence", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_container_analysis_regional_occurrence.occurrence",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContainerAnalysisRegionalOccurrence_initial(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_regional_note" "note" {
  location = "us-central1"
  note_id  = "tf-test-reg-note-%{random_suffix}"

  attestation {
    hint {
      human_readable_name = "Regional Test Attestor Note"
    }
  }
}

resource "google_container_analysis_regional_occurrence" "occurrence" {
  location     = "us-central1"
  resource_uri = "us-central1-docker.pkg.dev/my-project/my-repo/my-image@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = google_container_analysis_regional_note.note.name
  remediation  = "initial regional remediation"

  attestation {
    serialized_payload = base64encode("initial attestation payload")
    signatures {
      public_key_id = "openpgp4fpr:74FAF3B861BDA0870C7B6DEF607E48D2A663AEEA"
      signature     = base64encode("test-regional-attestation-signature-1")
    }
  }
}
`, context)
}

func testAccContainerAnalysisRegionalOccurrence_multipleSignatures(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_regional_note" "note" {
  location = "us-central1"
  note_id  = "tf-test-reg-note-%{random_suffix}"

  attestation {
    hint {
      human_readable_name = "Regional Test Attestor Note"
    }
  }
}

resource "google_container_analysis_regional_occurrence" "occurrence" {
  location     = "us-central1"
  resource_uri = "us-central1-docker.pkg.dev/my-project/my-repo/my-image@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = google_container_analysis_regional_note.note.name
  remediation  = "updated regional remediation"

  attestation {
    serialized_payload = base64encode("updated attestation payload")
    signatures {
      public_key_id = "openpgp4fpr:85FBF4C972CEB1981D8C7EF0718F59E3B774BFFB"
      signature     = base64encode("test-regional-attestation-signature-2")
    }
    signatures {
      public_key_id = "ni:///sha-256;cD9o9Cq6LG3jD0iKXqEi_vdjJGecm_iXkbqVoScViaU"
      signature     = base64encode("test-regional-attestation-signature-3")
    }
  }
}
`, context)
}

func testAccContainerAnalysisRegionalOccurrence_unsetRemediation(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_container_analysis_regional_note" "note" {
  location = "us-central1"
  note_id  = "tf-test-reg-note-%{random_suffix}"

  attestation {
    hint {
      human_readable_name = "Regional Test Attestor Note"
    }
  }
}

resource "google_container_analysis_regional_occurrence" "occurrence" {
  location     = "us-central1"
  resource_uri = "us-central1-docker.pkg.dev/my-project/my-repo/my-image@sha256:3593cd4ac7d782d460dc86ba9870a3beaf81c8f5cdbcc8880bf9a5ef6af10c5a"
  note_name    = google_container_analysis_regional_note.note.name

  attestation {
    serialized_payload = base64encode("updated attestation payload")
    signatures {
      public_key_id = "openpgp4fpr:85FBF4C972CEB1981D8C7EF0718F59E3B774BFFB"
      signature     = base64encode("test-regional-attestation-signature-2")
    }
  }
}
`, context)
}

func testAccCheckContainerAnalysisRegionalOccurrenceDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_container_analysis_regional_occurrence" {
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
				return fmt.Errorf("ContainerAnalysisRegionalOccurrence still exists at %s", url)
			}
		}

		return nil
	}
}
