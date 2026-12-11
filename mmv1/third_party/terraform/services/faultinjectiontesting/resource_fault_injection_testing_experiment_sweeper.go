package faultinjectiontesting

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/sweeper"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func init() {
	sweeper.AddTestSweepers(&sweeper.Sweeper{
		Name:           "google_fault_injection_testing_experiment",
		DeleteFunction: testSweepFaultInjectionTestingExperiment,
	})
}

// At the time of writing, the CI only passes us-central1 as the region
func testSweepFaultInjectionTestingExperiment(region string) error {
	resourceName := "FaultInjectionTestingExperiment"
	log.Printf("[INFO][SWEEPER_LOG] Starting sweeper for %s", resourceName)

	if region == "" {
		region = "us-central1"
	}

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

	return sweepFaultInjectionTestingExperimentsInRegion(config, region)
}

func sweepFaultInjectionTestingExperimentsInRegion(config *transport_tpg.Config, region string) error {
	resourceName := "FaultInjectionTestingExperiment"
	listUrl := fmt.Sprintf("%sprojects/%s/locations/%s/experiments", transport_tpg.BaseUrl(Product, config), config.Project, region)
	pageUrl := listUrl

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
			return nil
		}

		itemsRaw, ok := res["experiments"]
		if !ok {
			log.Printf("[INFO][SWEEPER_LOG] Nothing found in response.")
			return nil
		}

		items, ok := itemsRaw.([]interface{})
		if !ok {
			log.Printf("[INFO][SWEEPER_LOG] Unexpected experiments type %T in response.", itemsRaw)
			return nil
		}

		nonPrefixCount := 0
		for _, itemRaw := range items {
			obj, ok := itemRaw.(map[string]interface{})
			if !ok {
				continue
			}
			rawName, ok := obj["name"].(string)
			if !ok || rawName == "" {
				continue
			}
			name := tpgresource.GetResourceNameFromSelfLink(rawName)
			if !sweeper.IsSweepableTestResource(name) {
				nonPrefixCount++
				continue
			}

			resourceUrl := fmt.Sprintf("%sprojects/%s/locations/%s/experiments/%s", transport_tpg.BaseUrl(Product, config), config.Project, region, name)
			state, _ := obj["state"].(string)

			if state != "COMPLETED" && state != "REVERTING" {
				stopUrl := fmt.Sprintf("%s:stop", resourceUrl)
				log.Printf("[INFO][SWEEPER_LOG] Stopping %s resource %s (state: %s) before deletion", resourceName, name, state)
				_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
					Config:    config,
					Method:    "POST",
					Project:   config.Project,
					RawURL:    stopUrl,
					UserAgent: config.UserAgent,
					Body:      map[string]interface{}{},
				})
				if err != nil {
					if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
						continue
					}
					if !transport_tpg.IsGoogleApiErrorWithCode(err, 400) {
						log.Printf("[INFO][SWEEPER_LOG] Error stopping %s resource %s: %s", resourceName, name, err)
						continue
					}
					reGetRes, reErr := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "GET",
						Project:   config.Project,
						RawURL:    resourceUrl,
						UserAgent: config.UserAgent,
					})
					if reErr != nil {
						if transport_tpg.IsGoogleApiErrorWithCode(reErr, 404) {
							continue
						}
						log.Printf("[INFO][SWEEPER_LOG] Error stopping %s resource %s: %s", resourceName, name, err)
						continue
					}
					reState, _ := reGetRes["state"].(string)
					if reState != "REVERTING" && reState != "COMPLETED" {
						log.Printf("[INFO][SWEEPER_LOG] Error stopping %s resource %s: %s", resourceName, name, err)
						continue
					}
					state = reState
				}
			}

			if state != "COMPLETED" {
				waitFunc := func() (map[string]interface{}, error) {
					return transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
						Config:    config,
						Method:    "GET",
						Project:   config.Project,
						RawURL:    resourceUrl,
						UserAgent: config.UserAgent,
					})
				}
				err := transport_tpg.PollingWaitTime(waitFunc, func(pollRes map[string]interface{}, pollErr error) transport_tpg.PollResult {
					if pollErr != nil {
						if transport_tpg.IsGoogleApiErrorWithCode(pollErr, 404) {
							return transport_tpg.SuccessPollResult()
						}
						return transport_tpg.ErrorPollResult(pollErr)
					}
					currState, _ := pollRes["state"].(string)
					if currState == "COMPLETED" {
						return transport_tpg.SuccessPollResult()
					}
					return transport_tpg.PendingStatusPollResult(currState)
				}, fmt.Sprintf("Stopping %s %s before deletion", resourceName, name), 5*time.Minute, 1, config.SleepUnit)
				if err != nil {
					log.Printf("[INFO][SWEEPER_LOG] Error waiting for %s resource %s to reach COMPLETED state: %s", resourceName, name, err)
					continue
				}
			}

			deleteUrl := fmt.Sprintf("%s?force=true", resourceUrl)
			_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
				Config:    config,
				Method:    "DELETE",
				Project:   config.Project,
				RawURL:    deleteUrl,
				UserAgent: config.UserAgent,
			})
			if err != nil {
				log.Printf("[INFO][SWEEPER_LOG] Error deleting %s resource %s: %s", resourceName, name, err)
			} else {
				log.Printf("[INFO][SWEEPER_LOG] Sent delete request for %s resource: %s", resourceName, name)
			}
		}

		if nonPrefixCount > 0 {
			log.Printf("[INFO][SWEEPER_LOG] %d items without tf-test prefix remain for region %s.", nonPrefixCount, region)
		}

		pageToken, ok := res["nextPageToken"].(string)
		if !ok || pageToken == "" {
			break
		}
		pageUrl, err = transport_tpg.AddQueryParams(listUrl, map[string]string{"pageToken": pageToken})
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] Error preparing paginated list URL: %s", err)
			break
		}
	}

	return nil
}
