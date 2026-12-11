package logging

import (
	"context"
	"fmt"
	"log"
	neturl "net/url"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/sweeper"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func init() {
	sweeper.AddTestSweepers(&sweeper.Sweeper{
		Name:           "google_logging_project_sink",
		DeleteFunction: testSweepLoggingProjectSink,
	})
	sweeper.AddTestSweepers(&sweeper.Sweeper{
		Name:           "google_logging_organization_sink",
		DeleteFunction: testSweepLoggingOrganizationSink,
	})
}

func testSweepLoggingProjectSink(region string) error {
	config, err := sweeper.SharedConfigForRegion(region)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error getting shared config for region: %s", err)
		return err
	}

	if err := config.LoadAndValidate(context.Background()); err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error loading: %s", err)
		return err
	}

	return sweepLoggingSinks(config, "LoggingProjectSink", fmt.Sprintf("projects/%s", config.Project), config.Project)
}

func testSweepLoggingOrganizationSink(region string) error {
	config, err := sweeper.SharedConfigForRegion(region)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error getting shared config for region: %s", err)
		return err
	}

	if err := config.LoadAndValidate(context.Background()); err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error loading: %s", err)
		return err
	}

	orgs := make(map[string]struct{})
	for _, org := range []string{
		envvar.MultiEnvSearch(envvar.OrgEnvVars),
		envvar.MultiEnvSearch(envvar.OrgTargetEnvVars),
	} {
		if org != "" {
			orgs[org] = struct{}{}
		}
	}

	if len(orgs) == 0 {
		log.Printf("[INFO][SWEEPER_LOG] no test org configured, skipping LoggingOrganizationSink sweeper")
		return nil
	}

	var lastErr error
	for org := range orgs {
		if err := sweepLoggingSinks(config, "LoggingOrganizationSink", fmt.Sprintf("organizations/%s", org), ""); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

func sweepLoggingSinks(config *transport_tpg.Config, resourceName, parent, billingProject string) error {
	log.Printf("[INFO][SWEEPER_LOG] Starting sweeper for %s (%s)", resourceName, parent)

	listUrl := fmt.Sprintf("%s%s/sinks", transport_tpg.BaseUrl(Product, config), parent)
	pageUrl := listUrl
	nonPrefixCount := 0
	var lastErr error

	for {
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   billingProject,
			RawURL:    pageUrl,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] Error in response from request %s: %s", pageUrl, err)
			return err
		}

		if resourceList, ok := res["sinks"]; ok {
			rl, ok := resourceList.([]interface{})
			if ok {
				log.Printf("[INFO][SWEEPER_LOG] Found %d items in %s list response.", len(rl), resourceName)
				for _, ri := range rl {
					obj, ok := ri.(map[string]interface{})
					if !ok || obj["name"] == nil {
						continue
					}
					rawName, ok := obj["name"].(string)
					if !ok {
						continue
					}
					name := tpgresource.GetResourceNameFromSelfLink(rawName)
					if !isSweepableLoggingSink(name) {
						nonPrefixCount++
						continue
					}

					deleteUrl := fmt.Sprintf("%s%s/sinks/%s", transport_tpg.BaseUrl(Product, config), parent, neturl.PathEscape(name))
					_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "DELETE",
						Project:   billingProject,
						RawURL:    deleteUrl,
						UserAgent: config.UserAgent,
					})
					if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
						log.Printf("[INFO][SWEEPER_LOG] Error deleting for url %s: %s", deleteUrl, err)
						lastErr = err
					} else {
						log.Printf("[INFO][SWEEPER_LOG] Sent delete request for %s resource: %s", resourceName, name)
					}
				}
			}
		}

		pageToken, ok := res["nextPageToken"].(string)
		if !ok || pageToken == "" {
			break
		}
		pageUrl, err = transport_tpg.AddQueryParams(listUrl, map[string]string{"pageToken": pageToken})
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] error preparing paginated list url: %s", err)
			return err
		}
	}

	if nonPrefixCount > 0 {
		log.Printf("[INFO][SWEEPER_LOG] %d non-test items remain under %s.", nonPrefixCount, parent)
	}

	return lastErr
}

func isSweepableLoggingSink(name string) bool {
	if name == "_Default" || name == "_Required" {
		return false
	}
	return sweeper.IsSweepableTestResource(name)
}
