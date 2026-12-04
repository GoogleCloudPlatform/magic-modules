package contactcenterinsights_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/contactcenterinsights"
)

func TestAccContactCenterInsightsPhraseMatcher_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckContactCenterInsightsPhraseMatcherDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccContactCenterInsightsPhraseMatcher_basic(context),
			},
			{
				ResourceName:      "google_contact_center_insights_phrase_matcher.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsPhraseMatcher_full(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_phrase_matcher.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_phrase_matcher.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsPhraseMatcher_versionTagOnlyUpdate(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_phrase_matcher.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_phrase_matcher.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsPhraseMatcher_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_phrase_matcher.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_phrase_matcher.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccContactCenterInsightsPhraseMatcher_unset(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_contact_center_insights_phrase_matcher.default", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_contact_center_insights_phrase_matcher.default",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccContactCenterInsightsPhraseMatcher_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_phrase_matcher" "default" {
  location = "us-central1"
  type     = "ALL_OF"

  phrase_match_rule_groups {
    type = "ALL_OF"

    phrase_match_rules {
      query = "hello-%{random_suffix}"
      config {
        exact_match_config {}
      }
    }
  }
}
`, context)
}

func testAccContactCenterInsightsPhraseMatcher_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_phrase_matcher" "default" {
  location     = "us-central1"
  display_name = "tf-test-phrase-matcher-%{random_suffix}"
  version_tag  = "v1"
  type         = "ANY_OF"
  active       = true
  role_match   = "HUMAN_AGENT"

  phrase_match_rule_groups {
    type = "ALL_OF"

    phrase_match_rules {
      query   = "hello-%{random_suffix}"
      negated = true
      config {
        exact_match_config {
          case_sensitive = true
        }
      }
    }

    phrase_match_rules {
      query   = "order.*cancel-%{random_suffix}"
      negated = false
      config {
        regex_match_config {}
      }
    }
  }

  phrase_match_rule_groups {
    type = "ANY_OF"

    phrase_match_rules {
      query = "refund-%{random_suffix}"
      config {
        regex_match_config {}
      }
    }
  }
}
`, context)
}

func testAccContactCenterInsightsPhraseMatcher_versionTagOnlyUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_phrase_matcher" "default" {
  location     = "us-central1"
  display_name = "tf-test-phrase-matcher-%{random_suffix}"
  version_tag  = "v2"
  type         = "ANY_OF"
  active       = true
  role_match   = "HUMAN_AGENT"

  phrase_match_rule_groups {
    type = "ALL_OF"

    phrase_match_rules {
      query   = "hello-%{random_suffix}"
      negated = true
      config {
        exact_match_config {
          case_sensitive = true
        }
      }
    }

    phrase_match_rules {
      query   = "order.*cancel-%{random_suffix}"
      negated = false
      config {
        regex_match_config {}
      }
    }
  }

  phrase_match_rule_groups {
    type = "ANY_OF"

    phrase_match_rules {
      query = "refund-%{random_suffix}"
      config {
        regex_match_config {}
      }
    }
  }
}
`, context)
}

func testAccContactCenterInsightsPhraseMatcher_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_phrase_matcher" "default" {
  location     = "us-central1"
  display_name = "tf-test-phrase-matcher-%{random_suffix}-updated"
  version_tag  = "v3"
  type         = "ALL_OF"
  active       = false
  role_match   = "END_USER"

  phrase_match_rule_groups {
    type = "ANY_OF"

    phrase_match_rules {
      query   = "goodbye-%{random_suffix}"
      negated = false
      config {
        exact_match_config {
          case_sensitive = false
        }
      }
    }
  }
}
`, context)
}

func testAccContactCenterInsightsPhraseMatcher_unset(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_contact_center_insights_phrase_matcher" "default" {
  location     = "us-central1"
  display_name = "tf-test-phrase-matcher-%{random_suffix}-updated"
  type         = "ALL_OF"

  phrase_match_rule_groups {
    type = "ANY_OF"

    phrase_match_rules {
      query = "goodbye-%{random_suffix}"
      config {
        regex_match_config {}
      }
    }
  }
}
`, context)
}
