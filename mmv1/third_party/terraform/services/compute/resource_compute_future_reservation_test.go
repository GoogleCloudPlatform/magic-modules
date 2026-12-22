package compute_test

import (
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
)

func TestAccComputeFutureReservation_update(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	project := envvar.GetTestProjectFromEnv()
	endTime := time.Date(time.Now().Year(), 12, 31, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 10).Format(time.RFC3339)
	startTime := time.Date(time.Now().Year(), 12, 31, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1).Format(time.RFC3339)

	contextCreate := map[string]interface{}{
		"random_suffix":                         randomSuffix,
		"project":                               project,
		"end_time":                              endTime,
		"start_time":                            startTime,
		"name_prefix":                           "fr-" + randomSuffix,
		"planning_status":                       "DRAFT",
		"auto_delete_auto_created_reservations": true,
		"description":                           "test future reservation",
	}
	contextDisable := map[string]interface{}{
		"random_suffix":                         randomSuffix,
		"project":                               project,
		"end_time":                              endTime,
		"start_time":                            startTime,
		"name_prefix":                           "fru-" + randomSuffix,
		"planning_status":                       "DRAFT",
		"auto_delete_auto_created_reservations": false,
		"description":                           "test updated future reservation",
	}
	contextEnable := map[string]interface{}{
		"random_suffix":                         randomSuffix,
		"project":                               project,
		"end_time":                              endTime,
		"start_time":                            startTime,
		"name_prefix":                           "fru-" + randomSuffix,
		"planning_status":                       "DRAFT",
		"auto_delete_auto_created_reservations": true,
		"description":                           "test updated future reservation",
	}
	contextSubmitUnset := map[string]interface{}{
		"random_suffix":                         randomSuffix,
		"project":                               project,
		"end_time":                              endTime,
		"start_time":                            startTime,
		"name_prefix":                           "fru-" + randomSuffix,
		"planning_status":                       "SUBMITTED",
		"auto_delete_auto_created_reservations": nil,
		"description":                           "test updated future reservation",
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeFutureReservationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeFutureReservation_updateConfig(contextCreate),
			},
			{
				ResourceName:      "google_compute_future_reservation.gce_future_reservation",
				ImportState:       true,
				ImportStateVerify: true,
				// auto_delete_auto_created_reservations is ignore_read: the API does not return it.
				ImportStateVerifyIgnore: []string{"auto_delete_auto_created_reservations"},
			},
			{
				Config: testAccComputeFutureReservation_updateConfig(contextDisable),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_compute_future_reservation.gce_future_reservation", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_compute_future_reservation.gce_future_reservation",
				ImportState:       true,
				ImportStateVerify: true,
				// auto_delete_auto_created_reservations is ignore_read: the API does not return it.
				ImportStateVerifyIgnore: []string{"auto_delete_auto_created_reservations"},
			},
			{
				Config: testAccComputeFutureReservation_updateConfig(contextEnable),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_compute_future_reservation.gce_future_reservation", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_compute_future_reservation.gce_future_reservation",
				ImportState:       true,
				ImportStateVerify: true,
				// auto_delete_auto_created_reservations is ignore_read: the API does not return it.
				ImportStateVerifyIgnore: []string{"auto_delete_auto_created_reservations"},
			},
			{
				Config: testAccComputeFutureReservation_updateConfig(contextSubmitUnset),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_compute_future_reservation.gce_future_reservation", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_compute_future_reservation.gce_future_reservation",
				ImportState:       true,
				ImportStateVerify: true,
				// auto_delete_auto_created_reservations is ignore_read: the API does not return it.
				ImportStateVerifyIgnore: []string{"auto_delete_auto_created_reservations"},
			},
		},
	})
}

func testAccComputeFutureReservation_updateConfig(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_future_reservation" "gce_future_reservation" {
  name     = "tf-test-fr%{random_suffix}"
  name_prefix = "%{name_prefix}"
  project  = "%{project}"
  zone     = "us-central1-a"
  planning_status = "%{planning_status}"
  auto_delete_auto_created_reservations = %{auto_delete_auto_created_reservations}
  description      = "%{description}"
  time_window {
    start_time = "%{start_time}"
    end_time   = "%{end_time}"
  }

  specific_sku_properties {
    total_count = "1"
    instance_properties {
      machine_type = "e2-standard-2"
    }
  }
}
`, context)
}

func TestAccComputeFutureReservation_resourceManagerTags(t *testing.T) {
	t.Parallel()

	org := envvar.GetTestOrgFromEnv(t)

	tagKeyResult := tags.BootstrapSharedTestTagKeyDetails(t, "crm-future-reservations-tagkey", "organizations/"+org, make(map[string]interface{}))
	sharedTagkey, _ := tagKeyResult["shared_tag_key"]
	tagValueResult := tags.BootstrapSharedTestTagValueDetails(t, "crm-future-reservations-tagvalue", sharedTagkey, org)

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"project":       envvar.GetTestProjectFromEnv(),
		"start_time":    time.Date(time.Now().Year(), 12, 31, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1).Format(time.RFC3339),
		"end_time":      time.Date(time.Now().Year(), 12, 31, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 10).Format(time.RFC3339),
		"tag_key_id":    tagKeyResult["name"],
		"tag_value_id":  tagValueResult["name"],
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeFutureReservationDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeFutureReservation_resourceManagerTags(context),
			},
			{
				ResourceName:            "google_compute_future_reservation.gce_future_reservation",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"params", "auto_delete_auto_created_reservations"},
			},
		},
	})
}

func testAccComputeFutureReservation_resourceManagerTags(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_future_reservation" "gce_future_reservation" {
  name        = "tf-test-fr%{random_suffix}"
  name_prefix = "fr-%{random_suffix}"
  project     = "%{project}"
  planning_status                       = "DRAFT"
  auto_delete_auto_created_reservations = true
  description                           = "test future reservation with resource manager tags"
  time_window {
    start_time = "%{start_time}"
    end_time   = "%{end_time}"
  }

  specific_sku_properties {
    total_count = "1"
    instance_properties {
      machine_type = "e2-standard-2"
    }
  }

  params {
    resource_manager_tags = {
      "%{tag_key_id}" = "%{tag_value_id}"
    }
  }
}
`, context)
}
