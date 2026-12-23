package dialogflowcx_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/dialogflowcx"
)

func TestAccDialogflowCXIntent_defaultIntents(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDialogflowCXIntentDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Note: this isn't actually a "create" test; it creates resources in the TF state, but is actually importing the default objects GCP has created, then updating them.
				Config: testAccDialogflowCXIntent_defaultIntents_create(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dialogflow_cx_intent.default_negative_intent", "name", "00000000-0000-0000-0000-000000000001"),
					resource.TestCheckResourceAttr("google_dialogflow_cx_intent.default_welcome_intent", "name", "00000000-0000-0000-0000-000000000000"),
				),
			},
			{
				ResourceName:            "google_dialogflow_cx_intent.default_negative_intent",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				ResourceName:            "google_dialogflow_cx_intent.default_welcome_intent",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				// This is testing updating the default objects without having to create them in the TF state first.
				Config: testAccDialogflowCXIntent_defaultIntents_update(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_dialogflow_cx_intent.default_negative_intent", "name", "00000000-0000-0000-0000-000000000001"),
					resource.TestCheckResourceAttr("google_dialogflow_cx_intent.default_welcome_intent", "name", "00000000-0000-0000-0000-000000000000"),
				),
			},
			{
				ResourceName:            "google_dialogflow_cx_intent.default_negative_intent",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
			{
				ResourceName:            "google_dialogflow_cx_intent.default_welcome_intent",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels"},
			},
		},
	})
}

func testAccDialogflowCXIntent_defaultIntents_create(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dialogflow_cx_agent" "agent" {
  display_name          = "tf-test-dialogflowcx-agent%{random_suffix}"
  location              = "global"
  default_language_code = "en"
  time_zone             = "America/New_York"
}

resource "google_dialogflow_cx_intent" "default_negative_intent" {
  parent                     = google_dialogflow_cx_agent.agent.id
  is_default_negative_intent = true
  display_name               = "Default Negative Intent"
  priority                   = 1
  is_fallback                = true
  training_phrases {
     parts {
         text = "Never match this phrase"
     }
     repeat_count = 1
  }
}

resource "google_dialogflow_cx_intent" "default_welcome_intent" {
  parent                    = google_dialogflow_cx_agent.agent.id
  is_default_welcome_intent = true
  display_name              = "Default Welcome Intent"
  priority                  = 1
  training_phrases {
     parts {
         text = "Hello"
     }
     repeat_count = 1
  }
}
`, context)
}

func testAccDialogflowCXIntent_defaultIntents_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dialogflow_cx_agent" "agent" {
  display_name          = "tf-test-dialogflowcx-agent%{random_suffix}"
  location              = "global"
  default_language_code = "en"
  time_zone             = "America/New_York"
}

resource "google_dialogflow_cx_intent" "default_negative_intent" {
  parent                     = google_dialogflow_cx_agent.agent.id
  is_default_negative_intent = true
  display_name               = "Default Negative Intent"
  priority                   = 1
  is_fallback                = true
  training_phrases {
     parts {
         text = "An updated phrase to never match."
     }
     repeat_count = 2
  }
}

resource "google_dialogflow_cx_intent" "default_welcome_intent" {
  parent                    = google_dialogflow_cx_agent.agent.id
  is_default_welcome_intent = true
  display_name              = "Default Welcome Intent"
  priority                  = 1
  training_phrases {
     parts {
         text = "An updated hello."
     }
     repeat_count = 2
  }
}
`, context)
}
