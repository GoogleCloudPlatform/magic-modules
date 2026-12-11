package logging

import (
	"context"
	"fmt"
	"log"
	neturl "net/url"
	"time"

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
	sweeper.AddTestSweepers(&sweeper.Sweeper{
		Name:           "google_logging_project_bucket_config",
		DeleteFunction: testSweepLoggingProjectBucketConfig,
	})
	sweeper.AddTestSweepers(&sweeper.Sweeper{
		Name:           "google_logging_organization_exclusion",
		DeleteFunction: testSweepLoggingOrganizationExclusion,
	})
}

func testSweepLoggingProjectSink(region string) error {
	config, err := loadSweeperConfig(region)
	if err != nil {
		return err
	}

	return sweepLoggingSinks(config, "LoggingProjectSink", fmt.Sprintf("projects/%s", config.Project), config.Project)
}

func testSweepLoggingOrganizationSink(region string) error {
	// Sweep only the per-environment target org (GOOGLE_ORG_2) so per-env
	// Service Sweepers never race with live tests running under shared GOOGLE_ORG.
	org := envvar.MultiEnvSearch(envvar.OrgTargetEnvVars)
	if org == "" {
		log.Printf("[INFO][SWEEPER_LOG] no target test org configured, skipping LoggingOrganizationSink sweeper")
		return nil
	}

	config, err := loadSweeperConfig(region)
	if err != nil {
		return err
	}

	return sweepLoggingSinks(config, "LoggingOrganizationSink", fmt.Sprintf("organizations/%s", org), "")
}

func testSweepLoggingOrganizationExclusion(region string) error {
	org := envvar.MultiEnvSearch(envvar.OrgTargetEnvVars)
	if org == "" {
		log.Printf("[INFO][SWEEPER_LOG] no target test org configured, skipping LoggingOrganizationExclusion sweeper")
		return nil
	}

	config, err := loadSweeperConfig(region)
	if err != nil {
		return err
	}

	parent := fmt.Sprintf("organizations/%s", org)
	resourceName := "LoggingOrganizationExclusion"
	log.Printf("[INFO][SWEEPER_LOG] Starting sweeper for %s (%s)", resourceName, parent)

	listUrl := fmt.Sprintf("%s%s/exclusions", transport_tpg.BaseUrl(Product, config), parent)
	pageUrl := listUrl
	nonPrefixCount := 0
	var lastErr error

	for {
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			RawURL:    pageUrl,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] Error in response from request %s: %s", pageUrl, err)
			return err
		}

		if resourceList, ok := res["exclusions"]; ok {
			if rl, ok := resourceList.([]interface{}); ok {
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
					if !isSweepableLoggingExclusion(name) {
						nonPrefixCount++
						continue
					}

					deleteUrl := fmt.Sprintf("%s%s/exclusions/%s", transport_tpg.BaseUrl(Product, config), parent, neturl.PathEscape(name))
					_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "DELETE",
						RawURL:    deleteUrl,
						UserAgent: config.UserAgent,
					})
					if err != nil {
						if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
							log.Printf("[INFO][SWEEPER_LOG] %s resource already deleted: %s", resourceName, name)
						} else {
							log.Printf("[INFO][SWEEPER_LOG] Error deleting for url %s: %s", deleteUrl, err)
							lastErr = err
						}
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

func testSweepLoggingProjectBucketConfig(region string) error {
	config, err := loadSweeperConfig(region)
	if err != nil {
		return err
	}

	resourceName := "LoggingProjectBucketConfig"
	parent := fmt.Sprintf("projects/%s/locations/-", config.Project)
	log.Printf("[INFO][SWEEPER_LOG] Starting sweeper for %s (%s)", resourceName, parent)

	listUrl := fmt.Sprintf("%s%s/buckets", transport_tpg.BaseUrl(Product, config), parent)
	pageUrl := listUrl
	skippedCount := 0
	var lastErr error

	for {
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   config.Project,
			RawURL:    pageUrl,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] Error in response from request %s: %s", pageUrl, err)
			return err
		}

		if resourceList, ok := res["buckets"]; ok {
			if rl, ok := resourceList.([]interface{}); ok {
				log.Printf("[INFO][SWEEPER_LOG] Found %d items in %s list response.", len(rl), resourceName)
				for _, ri := range rl {
					obj, ok := ri.(map[string]interface{})
					if !ok || obj["name"] == nil {
						continue
					}
					fullName, ok := obj["name"].(string)
					if !ok {
						continue
					}
					shortName := tpgresource.GetResourceNameFromSelfLink(fullName)
					lifecycleState, _ := obj["lifecycleState"].(string)
					locked, _ := obj["locked"].(bool)
					if !isSweepableLoggingBucket(shortName, lifecycleState, locked) {
						skippedCount++
						continue
					}

					if analyticsEnabled, _ := obj["analyticsEnabled"].(bool); analyticsEnabled {
						if err := deleteLoggingBucketLinks(config, fullName); err != nil {
							log.Printf("[INFO][SWEEPER_LOG] Error deleting links for bucket %s: %s", fullName, err)
							lastErr = err
							continue
						}
					}

					deleteUrl := fmt.Sprintf("%s%s", transport_tpg.BaseUrl(Product, config), fullName)
					_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "DELETE",
						Project:   config.Project,
						RawURL:    deleteUrl,
						UserAgent: config.UserAgent,
					})
					if err != nil {
						if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
							log.Printf("[INFO][SWEEPER_LOG] %s resource already deleted: %s", resourceName, fullName)
						} else {
							log.Printf("[INFO][SWEEPER_LOG] Error deleting for url %s: %s", deleteUrl, err)
							lastErr = err
						}
					} else {
						log.Printf("[INFO][SWEEPER_LOG] Sent delete request for %s resource: %s", resourceName, fullName)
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

	if skippedCount > 0 {
		log.Printf("[INFO][SWEEPER_LOG] %d non-sweepable buckets remain under %s.", skippedCount, parent)
	}

	return lastErr
}

func deleteLoggingBucketLinks(config *transport_tpg.Config, bucketFullName string) error {
	listUrl := fmt.Sprintf("%s%s/links", transport_tpg.BaseUrl(Product, config), bucketFullName)
	pageUrl := listUrl
	var lastErr error

	for {
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   config.Project,
			RawURL:    pageUrl,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
				return nil
			}
			return err
		}

		if linkList, ok := res["links"]; ok {
			if ll, ok := linkList.([]interface{}); ok {
				for _, li := range ll {
					linkObj, ok := li.(map[string]interface{})
					if !ok || linkObj["name"] == nil {
						continue
					}
					linkName, ok := linkObj["name"].(string)
					if !ok {
						continue
					}
					deleteUrl := fmt.Sprintf("%s%s", transport_tpg.BaseUrl(Product, config), linkName)
					opRes, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "DELETE",
						Project:   config.Project,
						RawURL:    deleteUrl,
						UserAgent: config.UserAgent,
					})
					if err != nil {
						if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
							lastErr = err
						}
						continue
					}
					if _, hasOpName := opRes["name"]; hasOpName {
						if err := LoggingOperationWaitTime(config, opRes, "Deleting Logging LinkedDataset", config.UserAgent, 5*time.Minute); err != nil {
							lastErr = err
						}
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
			return err
		}
	}

	return lastErr
}

func loadSweeperConfig(region string) (*transport_tpg.Config, error) {
	config, err := sweeper.SharedConfigForRegion(region)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error getting shared config for region: %s", err)
		return nil, err
	}

	if err := config.LoadAndValidate(context.Background()); err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error loading: %s", err)
		return nil, err
	}

	return config, nil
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
			if rl, ok := resourceList.([]interface{}); ok {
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
					if err != nil {
						if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
							log.Printf("[INFO][SWEEPER_LOG] %s resource already deleted: %s", resourceName, name)
						} else {
							log.Printf("[INFO][SWEEPER_LOG] Error deleting for url %s: %s", deleteUrl, err)
							lastErr = err
						}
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

func isSweepableLoggingExclusion(name string) bool {
	return sweeper.IsSweepableTestResource(name)
}

func isSweepableLoggingBucket(name, lifecycleState string, locked bool) bool {
	if name == "_Default" || name == "_Required" || locked {
		return false
	}
	if lifecycleState != "ACTIVE" && lifecycleState != "FAILED" {
		return false
	}
	return sweeper.IsSweepableTestResource(name)
}
