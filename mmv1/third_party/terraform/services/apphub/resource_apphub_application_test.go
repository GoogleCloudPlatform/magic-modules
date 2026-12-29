package apphub_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/apphub"
)

func TestAccApphubApplication_invalidConfigFails(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project":       envvar.GetTestProjectFromEnv(),
		"location":      "us-east1",
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckApphubApplicationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccApphubApplication_applicationInvalidConfig1(context),
				ExpectError: regexp.MustCompile("Error validating location global with REGIONAL scope type"),
			},
			{
				Config:      testAccApphubApplication_applicationInvalidConfig2(context),
				ExpectError: regexp.MustCompile("Error validating location us-east1 with GLOBAL scope type"),
			},
		},
	})
}

func testAccApphubApplication_applicationInvalidConfig1(context map[string]interface{}) string {
	return acctest.Nprintf(`

resource "google_apphub_application" "invalid_example" {
  location = "global"
  application_id = "tf-test-invalid-example-application%{random_suffix}"
  scope {
    type = "REGIONAL"
  }
}
`, context)
}

func testAccApphubApplication_applicationInvalidConfig2(context map[string]interface{}) string {
	return acctest.Nprintf(`

resource "google_apphub_application" "invalid_example" {
  location = "us-east1"
  application_id = "tf-test-invalid-example-application%{random_suffix}"
  scope {
    type = "GLOBAL"
  }
}
`, context)
}
