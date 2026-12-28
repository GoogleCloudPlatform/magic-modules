package observability_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/observability"
)

func TestAccObservabilityOrganizationSettings_datasource(t *testing.T) {
	t.Parallel()

	orgId := envvar.GetTestOrgTargetFromEnv(t)

	context := map[string]interface{}{
		"org_id": orgId,
	}
	dataResourceName := "data.google_observability_organization_settings.settings"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccObservabilityOrganizationSettings_datasource(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataResourceName, "organization", orgId),
					resource.TestCheckResourceAttr(dataResourceName, "location", "global"),
					resource.TestCheckResourceAttr(dataResourceName, "name", fmt.Sprintf("organizations/%s/locations/global/settings", orgId)),
					resource.TestCheckResourceAttrSet(dataResourceName, "service_account_id"),
				),
			},
		},
	})
}

func testAccObservabilityOrganizationSettings_datasource(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_observability_organization_settings" "settings" {
  organization = "%{org_id}"
  location     = "global"
}
`, context)
}
