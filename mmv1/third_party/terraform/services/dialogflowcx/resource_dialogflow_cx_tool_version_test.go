package dialogflowcx_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/dialogflowcx"
)

func TestAccDialogflowCXToolVersion_serviceAccountAuth(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDialogflowCXToolVersionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDialogflowCXToolVersion_serviceAccountAuth(context),
			},
			{
				ResourceName:            "google_dialogflow_cx_tool_version.open_api_tool_version",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parent"},
			},
		},
	})
}

func testAccDialogflowCXToolVersion_serviceAccountAuth(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dialogflow_cx_agent" "agent" {
  display_name          = "tf-test-dfcx-agent-sa-%{random_suffix}"
  location              = "global"
  default_language_code = "en"
  time_zone             = "America/New_York"
  description           = "Example description."
}

resource "google_service_account" "service_account" {
  account_id   = "tf-test-dfcx-%{random_suffix}"
  display_name = "Dialogflow CX Tool Version Service Account"
}

resource "google_dialogflow_cx_tool" "tool" {
  parent       = google_dialogflow_cx_agent.agent.id
  display_name = "tf-test-dfcx-tool-sa-%{random_suffix}"
  description  = "Example Description"
  open_api_spec {
    authentication {
      service_account_auth_config {
        service_account = google_service_account.service_account.email
      }
    }
    text_schema = <<EOF
      {
        "openapi": "3.0.0",
        "info": {
          "title": "Time API",
          "version": "1.0.0",
          "description": "A simple API to get the current time."
        },
        "servers": [
          {
            "url": "https://example.googleapis.com"
          }
        ],
        "paths": {
          "/time": {
            "get": {
              "operationId": "getCurrentTime",
              "summary": "Gets the current server time.",
              "responses": {
                "200": {
                  "description": "Successful response with the current time.",
                  "content": {
                    "application/json": {
                      "schema": {
                        "type": "object",
                        "properties": {
                          "currentTime": {
                            "type": "string",
                            "format": "date-time",
                            "description": "The current time in ISO 8601 format."
                          }
                        }
                      }
                    }
                  }
                }
              }
            }
          }
        }
      }
      EOF
  }
}

resource "google_dialogflow_cx_tool_version" "open_api_tool_version" {
  parent       = google_dialogflow_cx_tool.tool.id
  display_name = "Example Open API Tool Version with Service Account Auth"
  tool {
    display_name = "tf-test-dfcx-tool-sa-%{random_suffix}"
    description  = "Example Description"
    open_api_spec {
      authentication {
        service_account_auth_config {
          service_account = google_service_account.service_account.email
        }
      }
      text_schema = <<EOF
      {
        "openapi": "3.0.0",
        "info": {
          "title": "Time API",
          "version": "1.0.0",
          "description": "A simple API to get the current time."
        },
        "servers": [
          {
            "url": "https://example.googleapis.com"
          }
        ],
        "paths": {
          "/time": {
            "get": {
              "operationId": "getCurrentTime",
              "summary": "Gets the current server time.",
              "responses": {
                "200": {
                  "description": "Successful response with the current time.",
                  "content": {
                    "application/json": {
                      "schema": {
                        "type": "object",
                        "properties": {
                          "currentTime": {
                            "type": "string",
                            "format": "date-time",
                            "description": "The current time in ISO 8601 format."
                          }
                        }
                      }
                    }
                  }
                }
              }
            }
          }
        }
      }
      EOF
    }
  }
}
`, context)
}
