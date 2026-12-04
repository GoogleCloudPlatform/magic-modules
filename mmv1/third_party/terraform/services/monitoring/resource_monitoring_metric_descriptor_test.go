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

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckMonitoringMetricDescriptorDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccMonitoringMetricDescriptor_updateInitial(context),
			},
			{
				ResourceName:      "google_monitoring_metric_descriptor.basic",
				ImportState:       true,
				ImportStateVerify: true,
				// metadata and launch_stage are not returned by GET on custom metric descriptors (ignore_read: true).
				ImportStateVerifyIgnore: []string{"metadata", "launch_stage"},
			},
			{
				Config: testAccMonitoringMetricDescriptor_updateUpdated(context),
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
				Config: testAccMonitoringMetricDescriptor_omittedFields(context),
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
				Config: testAccMonitoringMetricDescriptor_hierarchyLevelOnly(context),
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

func testAccMonitoringMetricDescriptor_updateInitial(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_monitoring_metric_descriptor" "basic" {
	description = "initial description"
	display_name = "initial display name"
	type = "custom.googleapis.com/stores/tf_test_daily_sales_%{random_suffix}"
	metric_kind = "GAUGE"
	value_type = "DOUBLE"
	unit = "{USD}"
	labels {
		key = "key"
		value_type = "STRING"
		description = "description"
	}
	launch_stage = "BETA"
	metadata {
		sample_period = "30s"
		ingest_delay = "30s"
		time_series_resource_hierarchy_level = ["PROJECT"]
	}
}
`, context)
}

func testAccMonitoringMetricDescriptor_updateUpdated(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_monitoring_metric_descriptor" "basic" {
	description = "updated description"
	display_name = "updated display name"
	type = "custom.googleapis.com/stores/tf_test_daily_sales_%{random_suffix}"
	metric_kind = "GAUGE"
	value_type = "DOUBLE"
	unit = "{USD}"
	labels {
		key = "key"
		value_type = "STRING"
		description = "description"
	}
	launch_stage = "BETA"
	metadata {
		sample_period = "60s"
		ingest_delay = "60s"
		time_series_resource_hierarchy_level = ["PROJECT", "ORGANIZATION", "FOLDER"]
	}
}
`, context)
}

func testAccMonitoringMetricDescriptor_omittedFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_monitoring_metric_descriptor" "basic" {
	type = "custom.googleapis.com/stores/tf_test_daily_sales_%{random_suffix}"
	metric_kind = "GAUGE"
	value_type = "DOUBLE"
	unit = "{USD}"
	labels {
		key = "key"
		value_type = "STRING"
		description = "description"
	}
	launch_stage = "BETA"
	metadata {
		sample_period = "30s"
		ingest_delay = "30s"
	}
}
`, context)
}

func testAccMonitoringMetricDescriptor_hierarchyLevelOnly(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_monitoring_metric_descriptor" "basic" {
	description = "updated description"
	display_name = "updated display name"
	type = "custom.googleapis.com/stores/tf_test_daily_sales_%{random_suffix}"
	metric_kind = "GAUGE"
	value_type = "DOUBLE"
	unit = "{USD}"
	labels {
		key = "key"
		value_type = "STRING"
		description = "description"
	}
	launch_stage = "BETA"
	metadata {
		time_series_resource_hierarchy_level = ["PROJECT", "FOLDER"]
	}
}
`, context)
}
