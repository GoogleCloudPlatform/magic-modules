package resourcemanager

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	rmClient "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager/client"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanagerv3"
	"github.com/hashicorp/terraform-provider-google/google/sweeper"
)

var (
	TestPrefix = "tf-test"
)

func init() {
	// SKIP_PROJECT_SWEEPER can be set for a sweeper run to prevent it from
	// sweeping projects in the shared primary organization (GOOGLE_ORG). This
	// is used by per-environment Service Sweepers where acceptance tests in
	// another environment may already be in-progress under GOOGLE_ORG.
	// Example: SKIP_PROJECT_SWEEPER=1 go test ./google -v -sweep=us-central1 -sweep-run=
	if os.Getenv("SKIP_PROJECT_SWEEPER") == "" {
		// No logging here - see https://github.com/GoogleCloudPlatform/magic-modules/pull/7439
		sweeper.AddTestSweepersLegacy("GoogleProject", testSweepProject)
	}

	// Always register the target-org project sweeper: GOOGLE_ORG_2 is dedicated
	// per test environment, so per-env Service Sweepers can safely sweep it
	// without racing against live tests running under shared GOOGLE_ORG.
	sweeper.AddTestSweepersLegacy("GoogleProjectTargetOrg", testSweepProjectTargetOrg)
}

func testSweepProject(region string) error {
	org := envvar.UnsafeGetTestOrgFromEnv()
	if org == "" {
		log.Printf("[INFO][SWEEPER_LOG] no organization set, failing project sweeper")
		return fmt.Errorf("no organization set")
	}

	return sweepProjectsInOrg(region, org)
}

func testSweepProjectTargetOrg(region string) error {
	org := envvar.MultiEnvSearch(envvar.OrgTargetEnvVars)
	if org == "" {
		log.Printf("[INFO][SWEEPER_LOG] no target test org configured, skipping GoogleProjectTargetOrg sweeper")
		return nil
	}

	return sweepProjectsInOrg(region, org)
}

func sweepProjectsInOrg(region, org string) error {
	config, err := sweeper.SharedConfigForRegion(region)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error getting shared config for region: %s", err)
		return err
	}

	err = config.LoadAndValidate(context.Background())
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error loading: %s", err)
		return err
	}

	log.Printf("[INFO][SWEEPER_LOG] Starting project sweeper for organizations/%s", org)

	token := ""
	for paginate := true; paginate; {
		// Filter for projects where either the ID or the Display Name starts with the test prefix.
		// Some tests (e.g. TestAccCloudSecurityComplianceFrameworkDeployment_cloudsecuritycomplianceFrameworkDeploymentProjectCreationExample)
		// create resources (e.g. google_cloud_security_compliance_framework_deployment) that generate non-standard project IDs but use standard display names.
		filter := fmt.Sprintf("(id:\"%s*\" OR name:\"%s*\") -lifecycleState:DELETE_REQUESTED parent.id:%v", TestPrefix, TestPrefix, org)
		found, err := rmClient.NewClient(config, config.UserAgent).Projects.List().Filter(filter).PageToken(token).Do()
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] error listing projects: %s", err)
			return nil
		}

		fSvc := resourcemanagerv3.NewClient(config, config.UserAgent)
		for _, project := range found.Projects {
			log.Printf("[INFO][SWEEPER_LOG] Sweeping Project id: %s", project.ProjectId)
			cleanupLiens(fSvc, "projects/"+project.ProjectId, config)

			_, err := rmClient.NewClient(config, config.UserAgent).Projects.Delete(project.ProjectId).Do()
			if err != nil {
				log.Printf("[INFO][SWEEPER_LOG] Error, failed to delete project %s: %s", project.Name, err)
				continue
			}
		}
		token = found.NextPageToken
		paginate = token != ""
	}

	return nil
}
