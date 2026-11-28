package monitoring_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/monitoring"
)

func TestAccDataSourceGoogleMonitoringDashboards_basic(t *testing.T) {
	t.Parallel()

	displayName := fmt.Sprintf("tf-test-%s", acctest.RandString(t, 10))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMonitoringDashboardDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceGoogleMonitoringDashboards_basicConfig(displayName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_monitoring_dashboards.all", "id", fmt.Sprintf("projects/%s/dashboards", envvar.GetTestProjectFromEnv())),
					resource.TestCheckResourceAttrPair("data.google_monitoring_dashboards.all", "project", "google_monitoring_dashboard.dashboard", "project"),
					// The shared test project holds other dashboards, so there is no count check and the list must hold this one.
					resource.TestCheckTypeSetElemNestedAttrs("data.google_monitoring_dashboards.all", "dashboards.*", map[string]string{
						"display_name": displayName,
					}),
					resource.TestCheckTypeSetElemAttrPair("data.google_monitoring_dashboards.all", "dashboards.*.id", "google_monitoring_dashboard.dashboard", "id"),
					resource.TestCheckTypeSetElemAttrPair("data.google_monitoring_dashboards.all", "dashboards.*.name", "google_monitoring_dashboard.dashboard", "id"),
				),
			},
		},
	})
}

// testAccDataSourceGoogleMonitoringDashboards_basicConfig creates a dashboard and lists the project once it exists.
func testAccDataSourceGoogleMonitoringDashboards_basicConfig(displayName string) string {
	return fmt.Sprintf(`
resource "google_monitoring_dashboard" "dashboard" {
  dashboard_json = <<EOF
{
  "displayName": "%s",
  "gridLayout": {
    "widgets": [
      {
        "blank": {}
      }
    ]
  }
}

EOF
}

data "google_monitoring_dashboards" "all" {
  project = google_monitoring_dashboard.dashboard.project
}
`, displayName)
}
