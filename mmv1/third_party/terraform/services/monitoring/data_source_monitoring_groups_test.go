package monitoring_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/monitoring"
)

func TestAccDataSourceGoogleMonitoringGroups_basic(t *testing.T) {
	t.Parallel()

	displayName := fmt.Sprintf("tf-test-%s", acctest.RandString(t, 10))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMonitoringGroupDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceGoogleMonitoringGroups_basicConfig(displayName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_monitoring_groups.all", "id", fmt.Sprintf("projects/%s/groups", envvar.GetTestProjectFromEnv())),
					resource.TestCheckResourceAttrPair("data.google_monitoring_groups.all", "project", "google_monitoring_group.parent", "project"),
					// The shared test project holds other groups, so there is no count check and the list must hold these two.
					resource.TestCheckTypeSetElemNestedAttrs("data.google_monitoring_groups.all", "groups.*", map[string]string{
						"display_name": displayName + "-parent",
						"filter":       `resource.metadata.region="europe-west2"`,
						"is_cluster":   "false",
					}),
					resource.TestCheckTypeSetElemAttrPair("data.google_monitoring_groups.all", "groups.*.name", "google_monitoring_group.parent", "name"),
					resource.TestCheckTypeSetElemAttrPair("data.google_monitoring_groups.all", "groups.*.id", "google_monitoring_group.parent", "id"),
					resource.TestCheckTypeSetElemNestedAttrs("data.google_monitoring_groups.all", "groups.*", map[string]string{
						"display_name": displayName + "-subgroup",
						"filter":       `resource.metadata.region="europe-west2"`,
						"is_cluster":   "false",
					}),
					resource.TestCheckTypeSetElemAttrPair("data.google_monitoring_groups.all", "groups.*.name", "google_monitoring_group.subgroup", "name"),
					resource.TestCheckTypeSetElemAttrPair("data.google_monitoring_groups.all", "groups.*.parent_name", "google_monitoring_group.subgroup", "parent_name"),
				),
			},
		},
	})
}

// testAccDataSourceGoogleMonitoringGroups_basicConfig creates a group and a subgroup of it, and lists the project once both exist.
func testAccDataSourceGoogleMonitoringGroups_basicConfig(displayName string) string {
	return fmt.Sprintf(`
resource "google_monitoring_group" "parent" {
  display_name = "%s-parent"
  filter       = "resource.metadata.region=\"europe-west2\""
}

resource "google_monitoring_group" "subgroup" {
  display_name = "%s-subgroup"
  filter       = "resource.metadata.region=\"europe-west2\""
  parent_name  = google_monitoring_group.parent.name
}

data "google_monitoring_groups" "all" {
  project    = google_monitoring_group.parent.project
  depends_on = [google_monitoring_group.subgroup]
}
`, displayName, displayName)
}
