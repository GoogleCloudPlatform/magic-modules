package logging_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/logging"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

// Logging exclusions don't always work when making parallel requests, so run tests serially
func TestAccLoggingProjectExclusion(t *testing.T) {
	t.Parallel()

	testCases := map[string]func(t *testing.T){
		"basic":                  testAccLoggingProjectExclusion_basic,
		"disablePreservesFilter": testAccLoggingProjectExclusion_disablePreservesFilter,
		"update":                 testAccLoggingProjectExclusion_update,
		"multiple":               testAccLoggingProjectExclusion_multiple,
	}

	for name, tc := range testCases {
		// shadow the tc variable into scope so that when
		// the loop continues, if t.Run hasn't executed tc(t)
		// yet, we don't have a race condition
		// see https://github.com/golang/go/wiki/CommonMistakes#using-goroutines-on-loop-iterator-variables
		tc := tc
		acctest.RunVcrSubtest(t, name, func(t *testing.T) {
			tc(t)
		})
	}
}

func testAccLoggingProjectExclusion_basic(t *testing.T) {
	projectId := "tf-test-" + acctest.RandString(t, 10)
	orgId := envvar.GetTestOrgFromEnv(t)
	billingAccount := envvar.GetTestBillingAccountFromEnv(t)
	exclusionName := "tf-test-exclusion-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLoggingProjectExclusionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLoggingProjectExclusion_basicCfg(projectId, orgId, billingAccount, exclusionName),
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccLoggingProjectExclusion_disablePreservesFilter(t *testing.T) {
	projectId := "tf-test-" + acctest.RandString(t, 10)
	orgId := envvar.GetTestOrgFromEnv(t)
	billingAccount := envvar.GetTestBillingAccountFromEnv(t)
	exclusionName := "tf-test-exclusion-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLoggingProjectExclusionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLoggingProjectExclusion_basicCfg(projectId, orgId, billingAccount, exclusionName),
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccLoggingProjectExclusion_basicDisabled(projectId, orgId, billingAccount, exclusionName),
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccLoggingProjectExclusion_update(t *testing.T) {
	projectId := "tf-test-" + acctest.RandString(t, 10)
	orgId := envvar.GetTestOrgFromEnv(t)
	billingAccount := envvar.GetTestBillingAccountFromEnv(t)
	exclusionName := "tf-test-exclusion-" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLoggingProjectExclusionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLoggingProjectExclusion_basicCfg(projectId, orgId, billingAccount, exclusionName),
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccLoggingProjectExclusion_basicUpdated(projectId, orgId, billingAccount, exclusionName),
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccLoggingProjectExclusion_multiple(t *testing.T) {
	projectId := "tf-test-" + acctest.RandString(t, 10)
	orgId := envvar.GetTestOrgFromEnv(t)
	billingAccount := envvar.GetTestBillingAccountFromEnv(t)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckLoggingProjectExclusionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccLoggingProjectExclusion_multipleCfg(projectId, orgId, billingAccount, "tf-test-exclusion-"+acctest.RandString(t, 10)),
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic0",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic1",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "google_logging_project_exclusion.basic2",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckLoggingProjectExclusionDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)

		for _, rs := range s.RootModule().Resources {
			if rs.Type != "google_logging_project_exclusion" {
				continue
			}

			attributes := rs.Primary.Attributes

			_, err := logging.NewClient(config, config.UserAgent).Projects.Exclusions.Get(attributes["id"]).Do()
			if err == nil {
				return fmt.Errorf("project exclusion %s still exists", attributes["id"])
			}
		}

		return nil
	}
}

func testAccLoggingProjectExclusion_projectPrefix(projectId, orgId, billingAccount string) string {
	return fmt.Sprintf(`
resource "google_project" "project" {
  project_id      = "%s"
  name            = "%s"
  org_id          = "%s"
  billing_account = "%s"
  deletion_policy = "DELETE"
}

resource "google_project_service" "logging_service" {
  project = google_project.project.project_id
  service = "logging.googleapis.com"
}
`, projectId, projectId, orgId, billingAccount)
}

func testAccLoggingProjectExclusion_basicCfg(projectId, orgId, billingAccount, name string) string {
	return testAccLoggingProjectExclusion_projectPrefix(projectId, orgId, billingAccount) + fmt.Sprintf(`
resource "google_logging_project_exclusion" "basic" {
  name        = "%s"
  project     = google_project_service.logging_service.project
  description = "Basic Project Logging Exclusion"
  filter      = "logName=\"projects/${google_project.project.project_id}/logs/compute.googleapis.com%%2Factivity_log\" AND severity>=ERROR"
}
`, name)
}

func testAccLoggingProjectExclusion_basicUpdated(projectId, orgId, billingAccount, name string) string {
	return testAccLoggingProjectExclusion_projectPrefix(projectId, orgId, billingAccount) + fmt.Sprintf(`
resource "google_logging_project_exclusion" "basic" {
  name        = "%s"
  project     = google_project_service.logging_service.project
  description = "Basic Project Logging Exclusion"
  filter      = "logName=\"projects/${google_project.project.project_id}/logs/compute.googleapis.com%%2Factivity_log\" AND severity>=INFO"
}
`, name)
}

func testAccLoggingProjectExclusion_basicDisabled(projectId, orgId, billingAccount, name string) string {
	return testAccLoggingProjectExclusion_projectPrefix(projectId, orgId, billingAccount) + fmt.Sprintf(`
resource "google_logging_project_exclusion" "basic" {
  name        = "%s"
  project     = google_project_service.logging_service.project
  description = ""
  filter      = "logName=\"projects/${google_project.project.project_id}/logs/compute.googleapis.com%%2Factivity_log\" AND severity>=ERROR"
  disabled    = true
}
`, name)
}

func testAccLoggingProjectExclusion_multipleCfg(projectId, orgId, billingAccount, exclusionName string) string {
	return testAccLoggingProjectExclusion_projectPrefix(projectId, orgId, billingAccount) + fmt.Sprintf(`
resource "google_logging_project_exclusion" "basic0" {
	name        = "%s0"
	project     = google_project_service.logging_service.project
	description = "Basic Project Logging Exclusion"
	filter      = "logName=\"projects/${google_project.project.project_id}/logs/compute.googleapis.com%%2Factivity_log\" AND severity>=ERROR"
}

resource "google_logging_project_exclusion" "basic1" {
	name        = "%s1"
	project     = google_project_service.logging_service.project
	description = "Basic Project Logging Exclusion"
	filter      = "logName=\"projects/${google_project.project.project_id}/logs/compute.googleapis.com%%2Factivity_log\" AND severity>=ERROR"
}

resource "google_logging_project_exclusion" "basic2" {
	name        = "%s2"
	project     = google_project_service.logging_service.project
	description = "Basic Project Logging Exclusion"
	filter      = "logName=\"projects/${google_project.project.project_id}/logs/compute.googleapis.com%%2Factivity_log\" AND severity>=ERROR"
}
`, exclusionName, exclusionName, exclusionName)
}
