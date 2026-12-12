package apigateway_test

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apigateway"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccApiGatewayApiConfig_generatedPrefix(t *testing.T) {
	// Random generated id within resource
	acctest.SkipIfVcr(t)
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApiGatewayApiConfigDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApiGatewayApiConfig_generatedPrefix(context),
			},
		},
	})
}

func testAccApiGatewayApiConfig_generatedPrefix(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_api_gateway_api" "api_cfg" {
  api_id = "tf-test-api-cfg%{random_suffix}"
}

resource "google_api_gateway_api_config" "api_cfg" {
  api = google_api_gateway_api.api_cfg.api_id
  api_config_id_prefix = "tf-test-"
  display_name = "MM Dev API Config"
  labels = {
    environment = "dev"
  }

  openapi_documents {
    document {
      path = "spec.yaml"
      contents = filebase64("../../test-fixtures/openapi.yaml")
    }
  }
}
`, context)
}
