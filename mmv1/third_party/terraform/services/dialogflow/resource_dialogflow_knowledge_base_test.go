// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package dialogflow_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/dialogflow"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccDialogflowKnowledgeBase_update(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	displayName := "tf-test-kb-" + randomSuffix
	updatedDisplayName := displayName + "-updated"

	contextStep1 := map[string]interface{}{
		"display_name":  displayName,
		"random_suffix": randomSuffix,
	}
	contextStep2 := map[string]interface{}{
		"display_name":  updatedDisplayName,
		"language_code": "es",
		"random_suffix": randomSuffix,
	}
	contextStep3 := map[string]interface{}{
		"display_name":  updatedDisplayName,
		"language_code": "fr-FR",
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDialogflowKnowledgeBaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Step 1: Create with optional language_code omitted (API defaults to en-US).
				Config: testAccDialogflowKnowledgeBase_updateStep1(contextStep1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "location", "global"),
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "display_name", displayName),
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "language_code", "en-US"),
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "deletion_policy", "DELETE"),
					resource.TestCheckResourceAttrSet("google_dialogflow_knowledge_base.default", "name"),
				),
			},
			{
				ResourceName:            "google_dialogflow_knowledge_base.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
			{
				// Step 2: Update display_name and set language_code in-place.
				Config: testAccDialogflowKnowledgeBase_updateStep2(contextStep2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dialogflow_knowledge_base.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "display_name", updatedDisplayName),
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "language_code", "es"),
				),
			},
			{
				ResourceName:            "google_dialogflow_knowledge_base.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
			{
				// Step 3: Mutate language_code to another value in-place.
				Config: testAccDialogflowKnowledgeBase_updateStep2(contextStep3),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dialogflow_knowledge_base.default", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.default", "language_code", "fr-FR"),
				),
			},
			{
				ResourceName:            "google_dialogflow_knowledge_base.default",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"location"},
			},
		},
	})
}

func TestAccDialogflowKnowledgeBase_deletionPolicy(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	displayName := "tf-test-kb-policy-" + randomSuffix

	contextPrevent := map[string]interface{}{
		"display_name":    displayName,
		"deletion_policy": "PREVENT",
		"random_suffix":   randomSuffix,
	}
	contextAbandon := map[string]interface{}{
		"display_name":    displayName,
		"deletion_policy": "ABANDON",
		"random_suffix":   randomSuffix,
	}
	contextForce := map[string]interface{}{
		"display_name":    displayName,
		"deletion_policy": "FORCE",
		"random_suffix":   randomSuffix,
	}

	var abandonedKBName string

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDialogflowKnowledgeBaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Step 1: Create with deletion_policy = "PREVENT".
				Config: testAccDialogflowKnowledgeBase_deletionPolicy(contextPrevent),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.policy", "deletion_policy", "PREVENT"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["google_dialogflow_knowledge_base.policy"]
						if !ok {
							return fmt.Errorf("resource google_dialogflow_knowledge_base.policy not found")
						}
						abandonedKBName = rs.Primary.ID
						return nil
					},
				),
			},
			{
				ResourceName:            "google_dialogflow_knowledge_base.policy",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_policy", "location"},
			},
			{
				// Step 2: Attempting to destroy with deletion_policy = "PREVENT" must fail.
				Config:      testAccDialogflowKnowledgeBase_deletionPolicy(contextPrevent),
				Destroy:     true,
				ExpectError: regexp.MustCompile(`cannot destroy`),
			},
			{
				// Step 3: Switch deletion_policy to "ABANDON" in-place.
				Config: testAccDialogflowKnowledgeBase_deletionPolicy(contextAbandon),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dialogflow_knowledge_base.policy", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.policy", "deletion_policy", "ABANDON"),
			},
			{
				ResourceName:            "google_dialogflow_knowledge_base.policy",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_policy", "location"},
			},
			{
				// Step 4: Destroy removes from state while leaving the resource in the API; verify and clean up.
				Config:  testAccDialogflowKnowledgeBase_deletionPolicy(contextAbandon),
				Destroy: true,
				Check: func(s *terraform.State) error {
					config := acctest.GoogleProviderConfig(t)
					url := transport_tpg.BaseUrl(dialogflow.Product, config) + abandonedKBName
					billingProject := config.BillingProject
					_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "GET",
						Project:   billingProject,
						RawURL:    url,
						UserAgent: config.UserAgent,
					})
					if err != nil {
						return fmt.Errorf("expected abandoned knowledge base %q to still exist, got err: %w", abandonedKBName, err)
					}
					// Clean up the abandoned knowledge base so no resource leaks.
					_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "DELETE",
						Project:   billingProject,
						RawURL:    url + "?force=true",
						UserAgent: config.UserAgent,
					})
					if err != nil {
						return fmt.Errorf("failed to clean up abandoned knowledge base %q: %w", abandonedKBName, err)
					}
					return nil
				},
			},
			{
				// Step 5: Re-create with deletion_policy = "FORCE" and verify clean destroy via CheckDestroy.
				Config: testAccDialogflowKnowledgeBase_deletionPolicy(contextForce),
				Check:  resource.TestCheckResourceAttr("google_dialogflow_knowledge_base.policy", "deletion_policy", "FORCE"),
			},
			{
				ResourceName:            "google_dialogflow_knowledge_base.policy",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_policy", "location"},
			},
		},
	})
}

func testAccDialogflowKnowledgeBase_updateStep1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dialogflow_knowledge_base" "default" {
  location     = "global"
  display_name = "%{display_name}"
}
`, context)
}

func testAccDialogflowKnowledgeBase_updateStep2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dialogflow_knowledge_base" "default" {
  location      = "global"
  display_name  = "%{display_name}"
  language_code = "%{language_code}"
}
`, context)
}

func testAccDialogflowKnowledgeBase_deletionPolicy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dialogflow_knowledge_base" "policy" {
  location        = "global"
  display_name    = "%{display_name}"
  deletion_policy = "%{deletion_policy}"
}
`, context)
}
