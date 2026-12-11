package apigateway_test

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apigateway"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccApiGatewayApi_apigatewayApiBasicExampleUpdated(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"api_id":        "tf-test-my-api" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApiGatewayApiDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccApiGatewayApi_apigatewayApiBasicExample(context),
			},
			{
				Config: testAccApiGatewayApi_apigatewayApiBasicExampleUpdated(context),
			},
		},
	})
}

func testAccApiGatewayApi_apigatewayApiBasicExampleUpdated(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_api_gateway_api" "api" {
  api_id = "%{api_id}"
  display_name = "Magical API"
  labels = {
	environment = "dev"
  }
}
`, context)
}
