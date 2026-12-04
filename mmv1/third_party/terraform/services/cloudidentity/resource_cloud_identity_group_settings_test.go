package cloudidentity_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/provider"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const testAccGroupSettingsResource = "google_cloud_identity_group_settings.group_settings"

func testAccCloudIdentityGroupSettingsContext(t *testing.T) map[string]interface{} {
	return map[string]interface{}{
		"org_domain":    envvar.GetTestOrgDomainFromEnv(t),
		"cust_id":       envvar.GetTestCustIdFromEnv(t),
		"random_suffix": acctest.RandString(t, 10),
	}
}

func testAccGroupSettingsImportStep(ignore ...string) resource.TestStep {
	return resource.TestStep{
		ResourceName:            testAccGroupSettingsResource,
		ImportState:             true,
		ImportStateVerify:       true,
		ImportStateVerifyIgnore: ignore,
	}
}

func testAccGroupSettingsExpectUpdate() resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(testAccGroupSettingsResource, plancheck.ResourceActionUpdate),
		},
	}
}

// Runs from TestAccCloudIdentityGroup, which runs every test that creates a
// Cloud Identity group serially. Covers the behaviour around unset fields:
// a configured false or empty string reaches the API, unset settings are left
// alone, text kept by ignore_changes survives, and drift is corrected.
func testAccCloudIdentityGroupSettings_updateTest(t *testing.T) {
	context := testAccCloudIdentityGroupSettingsContext(t)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudIdentityGroupDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudIdentityGroupSettings_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "who_can_post_message", "ALL_IN_DOMAIN_CAN_POST"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "spam_moderation_level", "MODERATE"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "allow_external_members", "false"),
					// Settings left out of the configuration are read from the API.
					resource.TestCheckResourceAttrSet(testAccGroupSettingsResource, "who_can_view_group"),
				),
			},
			testAccGroupSettingsImportStep(),
			{
				Config:           testAccCloudIdentityGroupSettings_footer(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "allow_external_members", "true"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "include_custom_footer", "true"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "custom_footer_text", "Sent by Terraform"),
				),
			},
			testAccGroupSettingsImportStep(),
			{
				// Removing a text setting from the configuration leaves it alone.
				Config: testAccCloudIdentityGroupSettings_footerUnset(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "custom_footer_text", "Sent by Terraform"),
				),
			},
			{
				// Text kept by ignore_changes must survive an unrelated update,
				// even when the configuration sets it to "".
				Config:           testAccCloudIdentityGroupSettings_footerIgnored(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "spam_moderation_level", "ALLOW"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "who_can_add_external_members", "ONLY_ADMINS_CAN_ADD_EXTERNAL_MEMBERS"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "custom_footer_text", "Sent by Terraform"),
				),
			},
			testAccGroupSettingsImportStep(),
			{
				// A configured false and a configured empty string must reach the API.
				Config:           testAccCloudIdentityGroupSettings_clear(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "allow_external_members", "false"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "include_custom_footer", "false"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "custom_footer_text", ""),
				),
			},
			testAccGroupSettingsImportStep(),
			{
				// A change made outside Terraform shows as a diff and is put back.
				PreConfig:        testAccCloudIdentityGroupSettings_setSpamLevel(t, context, "REJECT"),
				Config:           testAccCloudIdentityGroupSettings_clear(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "spam_moderation_level", "MODERATE"),
				),
			},
			testAccGroupSettingsImportStep(),
		},
	})
}

// Runs from TestAccCloudIdentityGroup. Turns archiving on and off on its own.
func testAccCloudIdentityGroupSettings_archiveTest(t *testing.T) {
	context := testAccCloudIdentityGroupSettingsContext(t)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudIdentityGroupDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudIdentityGroupSettings_basic(context),
			},
			testAccGroupSettingsImportStep(),
			{
				// Archiving keeps the group open for posting; it isn't archive-only.
				Config:           testAccCloudIdentityGroupSettings_archived(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "is_archived", "true"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "archive_only", "false"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "who_can_post_message", "ALL_IN_DOMAIN_CAN_POST"),
				),
			},
			testAccGroupSettingsImportStep(),
			{
				Config:           testAccCloudIdentityGroupSettings_unarchived(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "is_archived", "false"),
				),
			},
			testAccGroupSettingsImportStep(),
		},
	})
}

// Runs from TestAccCloudIdentityGroup. Sets every settable field, then
// updates every one in place, with each boolean going from true to false
// except favorite_replies_on_top, which the API won't set back to false.
// The API doesn't return custom_reply_to, so imports can't verify it.
func testAccCloudIdentityGroupSettings_fullTest(t *testing.T) {
	context := testAccCloudIdentityGroupSettingsContext(t)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckCloudIdentityGroupDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccCloudIdentityGroupSettings_full(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "default_sender", "GROUP"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "reply_to", "REPLY_TO_CUSTOM"),
				),
			},
			// The API never returns custom_reply_to, so an import can't read it back.
			testAccGroupSettingsImportStep("custom_reply_to"),
			{
				Config:           testAccCloudIdentityGroupSettings_fullUpdate(context),
				ConfigPlanChecks: testAccGroupSettingsExpectUpdate(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "default_sender", "DEFAULT_SELF"),
					resource.TestCheckResourceAttr(testAccGroupSettingsResource, "allow_web_posting", "false"),
				),
			},
			// The API never returns custom_reply_to, so an import can't read it back.
			testAccGroupSettingsImportStep("custom_reply_to"),
		},
	})
}

// Returns a config whose credentials carry the Groups Settings scope. With VCR,
// the cached config comes from the test's provider block, which sets it.
// Without VCR, acctest.GoogleProviderConfig would use the default scopes, so
// build one with them added.
func testAccGroupSettingsAdminConfig(t *testing.T) *transport_tpg.Config {
	if acctest.IsVcrEnabled() {
		return acctest.GoogleProviderConfig(t)
	}
	p := provider.Provider()
	rc := terraform.NewResourceConfigRaw(map[string]interface{}{
		"scopes": []interface{}{
			"https://www.googleapis.com/auth/cloud-platform",
			"https://www.googleapis.com/auth/userinfo.email",
			"https://www.googleapis.com/auth/apps.groups.settings",
		},
	})
	if diags := p.Configure(context.Background(), rc); diags.HasError() {
		t.Fatalf("Error configuring a provider with the Groups Settings scope: %v", diags)
	}
	return p.Meta().(*transport_tpg.Config)
}

// Changes a setting directly through the Groups Settings API, as an admin
// editing it in the Admin console would.
func testAccCloudIdentityGroupSettings_setSpamLevel(t *testing.T, context map[string]interface{}, level string) func() {
	return func() {
		config := testAccGroupSettingsAdminConfig(t)
		email := fmt.Sprintf("tf-test-group-settings%s@%s", context["random_suffix"], context["org_domain"])
		_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "PATCH",
			RawURL:    "https://www.googleapis.com/groups/v1/groups/" + email + "?alt=json",
			UserAgent: config.UserAgent,
			Body:      map[string]interface{}{"spamModerationLevel": level},
		})
		if err != nil {
			t.Fatalf("Error changing the settings of %s outside Terraform: %s", email, err)
		}
	}
}

func testAccCloudIdentityGroupSettings_group(context map[string]interface{}) string {
	return acctest.Nprintf(`
provider "google" {
  scopes = [
    "https://www.googleapis.com/auth/cloud-platform",
    "https://www.googleapis.com/auth/userinfo.email",
    "https://www.googleapis.com/auth/apps.groups.settings",
  ]
}

resource "google_cloud_identity_group" "group" {
  display_name         = "tf-test-group-settings%{random_suffix}"
  initial_group_config = "WITH_INITIAL_OWNER"

  parent = "customers/%{cust_id}"

  group_key {
    id = "tf-test-group-settings%{random_suffix}@%{org_domain}"
  }

  labels = {
    "cloudidentity.googleapis.com/groups.discussion_forum" = ""
  }
}
`, context)
}

func testAccCloudIdentityGroupSettings_basic(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message   = "ALL_IN_DOMAIN_CAN_POST"
  spam_moderation_level  = "MODERATE"
  allow_external_members = false
}
`, context)
}

func testAccCloudIdentityGroupSettings_footer(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message         = "ALL_IN_DOMAIN_CAN_POST"
  spam_moderation_level        = "MODERATE"
  allow_external_members       = true
  who_can_add_external_members = "END_USERS_CAN_ADD_EXTERNAL_MEMBERS"
  include_custom_footer        = true
  custom_footer_text           = "Sent by Terraform"
}
`, context)
}

// The footer configuration without custom_footer_text.
func testAccCloudIdentityGroupSettings_footerUnset(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message         = "ALL_IN_DOMAIN_CAN_POST"
  spam_moderation_level        = "MODERATE"
  allow_external_members       = true
  who_can_add_external_members = "END_USERS_CAN_ADD_EXTERNAL_MEMBERS"
  include_custom_footer        = true
}
`, context)
}

func testAccCloudIdentityGroupSettings_footerIgnored(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message         = "ALL_IN_DOMAIN_CAN_POST"
  spam_moderation_level        = "ALLOW"
  allow_external_members       = true
  who_can_add_external_members = "ONLY_ADMINS_CAN_ADD_EXTERNAL_MEMBERS"
  include_custom_footer        = true
  custom_footer_text           = ""

  lifecycle {
    ignore_changes = [custom_footer_text]
  }
}
`, context)
}

func testAccCloudIdentityGroupSettings_clear(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message   = "ALL_IN_DOMAIN_CAN_POST"
  spam_moderation_level  = "MODERATE"
  allow_external_members = false
  include_custom_footer  = false
  custom_footer_text     = ""
}
`, context)
}

func testAccCloudIdentityGroupSettings_archived(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message = "ALL_IN_DOMAIN_CAN_POST"
  is_archived          = true
}
`, context)
}

func testAccCloudIdentityGroupSettings_unarchived(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_post_message = "ALL_IN_DOMAIN_CAN_POST"
  is_archived          = false
}
`, context)
}

func testAccCloudIdentityGroupSettings_full(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_join                 = "INVITED_CAN_JOIN"
  who_can_view_membership      = "ALL_MEMBERS_CAN_VIEW"
  who_can_view_group           = "ALL_MEMBERS_CAN_VIEW"
  allow_external_members       = true
  who_can_add_external_members = "ONLY_ADMINS_CAN_ADD_EXTERNAL_MEMBERS"
  who_can_post_message         = "ALL_MEMBERS_CAN_POST"
  message_moderation_level     = "MODERATE_ALL_MESSAGES"
  spam_moderation_level        = "SILENTLY_MODERATE"
  reply_to                     = "REPLY_TO_CUSTOM"
  custom_reply_to              = google_cloud_identity_group.group.group_key[0].id
  who_can_leave_group          = "ALL_MEMBERS_CAN_LEAVE"
  who_can_contact_owner        = "ALL_MEMBERS_CAN_CONTACT"
  who_can_moderate_members     = "OWNERS_AND_MANAGERS"
  who_can_moderate_content     = "OWNERS_AND_MANAGERS"
  who_can_assist_content       = "OWNERS_AND_MANAGERS"
  who_can_discover_group       = "ALL_MEMBERS_CAN_DISCOVER"
  members_can_post_as_the_group = true
  default_sender               = "GROUP"
  allow_web_posting            = true
  is_archived                  = true
  include_custom_footer        = true
  custom_footer_text           = "Sent by Terraform"
  send_message_deny_notification         = true
  default_message_deny_notification_text = "Your message was rejected."
  include_in_global_address_list = true
  favorite_replies_on_top      = true
  enable_collaborative_inbox   = true
  primary_language             = "en_US"
}
`, context)
}

func testAccCloudIdentityGroupSettings_fullUpdate(context map[string]interface{}) string {
	return testAccCloudIdentityGroupSettings_group(context) + acctest.Nprintf(`
resource "google_cloud_identity_group_settings" "group_settings" {
  group_email = google_cloud_identity_group.group.group_key[0].id

  who_can_join                 = "CAN_REQUEST_TO_JOIN"
  who_can_view_membership      = "ALL_MANAGERS_CAN_VIEW"
  who_can_view_group           = "ALL_MANAGERS_CAN_VIEW"
  allow_external_members       = false
  who_can_post_message         = "ALL_MANAGERS_CAN_POST"
  message_moderation_level     = "MODERATE_NONE"
  spam_moderation_level        = "REJECT"
  reply_to                     = "REPLY_TO_SENDER"
  custom_reply_to              = ""
  who_can_leave_group          = "ALL_MANAGERS_CAN_LEAVE"
  who_can_contact_owner        = "ALL_MANAGERS_CAN_CONTACT"
  who_can_moderate_members     = "OWNERS_ONLY"
  who_can_moderate_content     = "OWNERS_ONLY"
  who_can_assist_content       = "OWNERS_ONLY"
  who_can_discover_group       = "ALL_IN_DOMAIN_CAN_DISCOVER"
  members_can_post_as_the_group = false
  default_sender               = "DEFAULT_SELF"
  allow_web_posting            = false
  is_archived                  = false
  include_custom_footer        = false
  custom_footer_text           = "Footer updated by Terraform"
  send_message_deny_notification         = false
  default_message_deny_notification_text = "Rejected."
  include_in_global_address_list = false
  favorite_replies_on_top      = true
  enable_collaborative_inbox   = false
  primary_language             = "fr"
}
`, context)
}
