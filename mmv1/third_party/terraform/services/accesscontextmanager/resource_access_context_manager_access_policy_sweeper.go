package accesscontextmanager

import (
	"context"
	"fmt"
	"log"
	neturl "net/url"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/sweeper"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func init() {
	sweeper.AddTestSweepersLegacy("gcp_access_context_manager_policy", testSweepAccessContextManagerPolicies)
}

func testSweepAccessContextManagerPolicies(region string) error {
	config, err := sweeper.SharedConfigForRegion(region)
	if err != nil {
		log.Fatalf("error getting shared config for region %q: %s", region, err)
	}

	err = config.LoadAndValidate(context.Background())
	if err != nil {
		log.Fatalf("error loading and validating shared config for region %q: %s", region, err)
	}

	var orgs []string
	if targetOrg := envvar.GetTestOrgTargetFromEnv(nil); targetOrg != "" {
		orgs = append(orgs, targetOrg)
	}
	if primaryOrg := envvar.GetTestOrgFromEnv(nil); primaryOrg != "" && (len(orgs) == 0 || orgs[0] != primaryOrg) {
		orgs = append(orgs, primaryOrg)
	}
	if len(orgs) == 0 {
		log.Printf("test org not set for test environment, skip sweep")
		return nil
	}

	for _, testOrg := range orgs {
		log.Printf("[DEBUG] Listing Access Policies for org %q", testOrg)

		parent := neturl.QueryEscape(fmt.Sprintf("organizations/%s", testOrg))
		listUrl := fmt.Sprintf("%saccessPolicies?parent=%s", transport_tpg.BaseUrl(Product, config), parent)

		resp, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			RawURL:    listUrl,
			UserAgent: config.UserAgent,
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			log.Printf("unable to list AccessPolicies for organization %q: %v", testOrg, err)
			continue
		}
		var policies []interface{}
		if resp != nil {
			if v, ok := resp["accessPolicies"]; ok {
				policies = v.([]interface{})
			}
		}

		if len(policies) == 0 {
			log.Printf("[DEBUG] no access policies found for org %q, skipping", testOrg)
			continue
		}
		if len(policies) > 1 {
			log.Printf("unexpected - more than one access policies found for org %q, change the tests", testOrg)
			continue
		}

		policy := policies[0].(map[string]interface{})
		log.Printf("[DEBUG] Deleting test Access Policies %q", policy["name"])

		policyUrl := transport_tpg.BaseUrl(Product, config) + policy["name"].(string)
		if _, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "DELETE",
			RawURL:    policyUrl,
			UserAgent: config.UserAgent,
		}); err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			log.Printf("unable to delete access policy %q", policy["name"].(string))
			continue
		}
	}

	return nil
}
