package monitoring_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/monitoring"
)

func TestAccMonitoringMetricDescriptor_update(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMonitoringMetricDescriptorDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMonitoringMetricDescriptor_update(map[string]interface{}{
					"random_suffix":                        randomSuffix,
					"description":                          "initial description",
					"display_name":                         "initial display name",
					"sample_period":                        "30s",
					"ingest_delay":                         "30s",
					"time_series_resource_hierarchy_level": `["PROJECT"]`,
				}),
			},
			{
				ResourceName:      "google_monitoring_metric_descriptor.basic",
				ImportState:       true,
				ImportStateVerify: true,
				// metadata and launch_stage are not returned by GET on custom metric descriptors (ignore_read: true).
				ImportStateVerifyIgnore: []string{"metadata", "launch_stage"},
			},
			{
				Config: testAccMonitoringMetricDescriptor_update(map[string]interface{}{
					"random_suffix":                        randomSuffix,
					"description":                          "updated description",
					"display_name":                         "updated display name",
					"sample_period":                        "60s",
					"ingest_delay":                         "60s",
					"time_series_resource_hierarchy_level": `["PROJECT", "ORGANIZATION", "FOLDER"]`,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_monitoring_metric_descriptor.basic", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_monitoring_metric_descriptor.basic",
				ImportState:       true,
				ImportStateVerify: true,
				// metadata and launch_stage are not returned by GET on custom metric descriptors (ignore_read: true).
				ImportStateVerifyIgnore: []string{"metadata", "launch_stage"},
			},
			{
				Config: testAccMonitoringMetricDescriptor_update(map[string]interface{}{
					"random_suffix":                        randomSuffix,
					"description":                          nil,
					"display_name":                         nil,
					"sample_period":                        "30s",
					"ingest_delay":                         "30s",
					"time_series_resource_hierarchy_level": nil,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_monitoring_metric_descriptor.basic", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_monitoring_metric_descriptor.basic",
				ImportState:       true,
				ImportStateVerify: true,
				// metadata and launch_stage are not returned by GET (ignore_read: true);
				// description and display_name are omitted in config after previously being set.
				ImportStateVerifyIgnore: []string{"metadata", "launch_stage", "description", "display_name"},
			},
			{
				Config: testAccMonitoringMetricDescriptor_update(map[string]interface{}{
					"random_suffix":                        randomSuffix,
					"description":                          "updated description",
					"display_name":                         "updated display name",
					"sample_period":                        nil,
					"ingest_delay":                         nil,
					"time_series_resource_hierarchy_level": `["PROJECT", "FOLDER"]`,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_monitoring_metric_descriptor.basic", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_monitoring_metric_descriptor.basic",
				ImportState:       true,
				ImportStateVerify: true,
				// metadata and launch_stage are not returned by GET on custom metric descriptors (ignore_read: true).
				ImportStateVerifyIgnore: []string{"metadata", "launch_stage"},
			},
		},
	})
}

func testAccMonitoringMetricDescriptor_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_monitoring_metric_descriptor" "basic" {
	description  = "%{description}"
	display_name = "%{display_name}"
	type         = "custom.googleapis.com/stores/tf_test_daily_sales_%{random_suffix}"
	metric_kind  = "GAUGE"
	value_type   = "DOUBLE"
	unit         = "{USD}"
	labels {
		key         = "key"
		value_type  = "STRING"
		description = "description"
	}
	launch_stage = "BETA"
	metadata {
		sample_period                        = "%{sample_period}"
		ingest_delay                         = "%{ingest_delay}"
		time_series_resource_hierarchy_level = %{time_series_resource_hierarchy_level}
	}
}
`, context)
}
