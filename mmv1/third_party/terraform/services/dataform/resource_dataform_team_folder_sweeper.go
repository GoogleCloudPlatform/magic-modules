package dataform

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/sweeper"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func init() {
	sweeper.AddTestSweepers(&sweeper.Sweeper{
		Name:           "google_dataform_team_folder",
		ListAndAction:  listAndActionDataformTeamFolder,
		DeleteFunction: testSweepDataformTeamFolder,
	})
}

func testSweepDataformTeamFolder(_ string) error {
	return listAndActionDataformTeamFolder(deleteResourceDataformTeamFolder)
}

func listAndActionDataformTeamFolder(action sweeper.ResourceAction) error {
	var lastError error
	resourceName := "DataformTeamFolder"
	log.Printf("[INFO][SWEEPER_LOG] Starting sweeper for %s", resourceName)

	region := "us-central1"
	mockConfig := &tpgresource.ResourceDataMock{
		FieldsInSchema: map[string]interface{}{
			"project":  envvar.GetTestProjectFromEnv(),
			"region":   region,
			"location": region,
		},
	}

	config, err := sweeper.SharedConfigForRegion(region)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error getting shared config for region: %s", err)
		return err
	}

	if err := config.LoadAndValidate(context.Background()); err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error loading: %s", err)
		return err
	}

	listTemplate := transport_tpg.BaseUrl(Product, config) + "projects/{{project}}/locations/{{region}}/teamFolders:search"
	listUrl, err := tpgresource.ReplaceVars(mockConfig, config, listTemplate)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error preparing sweeper list url: %s", err)
		return err
	}

	log.Printf("[INFO][SWEEPER_LOG] Listing %s resources at %s", resourceName, listUrl)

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
			lastError = err
			break
		}

		results, ok := res["results"].([]interface{})
		if !ok {
			log.Printf("[INFO][SWEEPER_LOG] no resources found")
		} else {
			log.Printf("[INFO][SWEEPER_LOG] Found %d results in %s list response.", len(results), resourceName)
			for _, ri := range results {
				result, ok := ri.(map[string]interface{})
				if !ok {
					continue
				}
				teamFolderObj, ok := result["teamFolder"].(map[string]interface{})
				if !ok {
					continue
				}

				if err := action(config, mockConfig, teamFolderObj); err != nil {
					log.Printf("[INFO][SWEEPER_LOG] Error in action: %s", err)
					lastError = err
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
			lastError = err
			break
		}
	}

	return lastError
}

func deleteResourceDataformTeamFolder(config *transport_tpg.Config, _ *tpgresource.ResourceDataMock, obj map[string]interface{}) error {
	resourceName := "DataformTeamFolder"
	fullName, _ := obj["name"].(string)
	if fullName == "" {
		log.Printf("[INFO][SWEEPER_LOG] %s resource name was empty", resourceName)
		return fmt.Errorf("%s resource name was empty", resourceName)
	}

	displayName, _ := obj["displayName"].(string)
	shortName := tpgresource.GetResourceNameFromSelfLink(fullName)
	if !sweeper.IsSweepableTestResource(displayName) && !sweeper.IsSweepableTestResource(shortName) {
		return nil
	}

	deleteUrl := transport_tpg.BaseUrl(Product, config) + strings.TrimPrefix(fullName, "/") + ":deleteTree"

	// Don't wait on operations as we may have a lot to delete
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   config.Project,
		RawURL:    deleteUrl,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"force": true,
		},
	})
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] Error deleting for url %s : %s", deleteUrl, err)
		return err
	}

	log.Printf("[INFO][SWEEPER_LOG] Sent deleteTree request for %s resource: %s (%s)", resourceName, displayName, shortName)
	return nil
}
