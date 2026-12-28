package cloudrun

import (
	"context"
	"fmt"
	"log"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/sweeper"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func init() {
	s := &sweeper.Sweeper{
		Name:           "google_cloud_run_domain_mapping",
		ListAndAction:  listAndActionCloudRunDomainMapping,
		DeleteFunction: testSweepCloudRunDomainMapping,
	}

	sweeper.AddTestSweepers(s)
}

func testSweepCloudRunDomainMapping(_ string) error {
	return listAndActionCloudRunDomainMapping(deleteResourceCloudRunDomainMapping)
}

func listAndActionCloudRunDomainMapping(action sweeper.ResourceAction) error {
	var lastError error
	resourceName := "CloudRunDomainMapping"
	log.Printf("[INFO][SWEEPER_LOG] Starting sweeper for %s", resourceName)

	var configs []*tpgresource.ResourceDataMock
	intermediateValues := []map[string]string{
		{"region": "us-central1"},
	}

	for _, values := range intermediateValues {
		mockConfig := &tpgresource.ResourceDataMock{
			FieldsInSchema: map[string]interface{}{
				"project": envvar.GetTestProjectFromEnv(),
			},
		}

		for key, value := range values {
			mockConfig.FieldsInSchema[key] = value
		}

		region, hasRegion := mockConfig.FieldsInSchema["region"].(string)
		if !hasRegion {
			region = "us-central1"
			mockConfig.FieldsInSchema["region"] = region
		}

		if _, hasLocation := mockConfig.FieldsInSchema["location"]; !hasLocation {
			mockConfig.FieldsInSchema["location"] = region
		}

		if _, hasZone := mockConfig.FieldsInSchema["zone"]; !hasZone {
			mockConfig.FieldsInSchema["zone"] = region + "-a"
		}

		configs = append(configs, mockConfig)
	}

	for _, mockConfig := range configs {
		region := sweeper.GetFieldOrDefault(mockConfig, "region", "us-central1")

		config, err := sweeper.SharedConfigForRegion(region)
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] error getting shared config for region: %s", err)
			lastError = err
			continue
		}

		err = config.LoadAndValidate(context.Background())
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] error loading: %s", err)
			lastError = err
			continue
		}

		listTemplate := transport_tpg.BaseUrl(Product, config) + "apis/domains.cloudrun.com/v1/namespaces/{{project}}/domainmappings"
		listUrl, err := tpgresource.ReplaceVars(mockConfig, config, listTemplate)
		if err != nil {
			log.Printf("[INFO][SWEEPER_LOG] error preparing sweeper list url: %s", err)
			lastError = err
			continue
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

			resourceList, ok := res["items"]
			if ok {
				log.Printf("[INFO][SWEEPER_LOG] Found resources under standard 'items' key")
			} else {
				log.Printf("[INFO][SWEEPER_LOG] no resources found")
			}

			if ok {
				rl := resourceList.([]interface{})

				log.Printf("[INFO][SWEEPER_LOG] Found %d items in %s list response.", len(rl), resourceName)
				for _, ri := range rl {
					obj, ok := ri.(map[string]interface{})
					if !ok {
						log.Printf("[INFO][SWEEPER_LOG] Item was not a map: %T", ri)
						continue
					}

					if err := action(config, mockConfig, obj); err != nil {
						log.Printf("[INFO][SWEEPER_LOG] Error in action: %s", err)
						lastError = err
					}
				}
			}

			listMeta, _ := res["metadata"].(map[string]interface{})
			continueToken, ok := listMeta["continue"].(string)
			if !ok || continueToken == "" {
				break
			}
			pageUrl, err = transport_tpg.AddQueryParams(listUrl, map[string]string{"continue": continueToken})
			if err != nil {
				log.Printf("[INFO][SWEEPER_LOG] error preparing paginated list url: %s", err)
				lastError = err
				break
			}
		}
	}

	return lastError
}

func deleteResourceCloudRunDomainMapping(config *transport_tpg.Config, d *tpgresource.ResourceDataMock, obj map[string]interface{}) error {
	resourceName := "CloudRunDomainMapping"
	// Knative v1 API returns the resource name nested under metadata.name.
	metadata, ok := obj["metadata"].(map[string]interface{})
	if !ok || metadata["name"] == nil {
		log.Printf("[INFO][SWEEPER_LOG] %s resource metadata.name was nil", resourceName)
		return fmt.Errorf("%s resource metadata.name was nil", resourceName)
	}
	nameStr, ok := metadata["name"].(string)
	if !ok || nameStr == "" {
		log.Printf("[INFO][SWEEPER_LOG] %s resource metadata.name was empty", resourceName)
		return fmt.Errorf("%s resource metadata.name was empty", resourceName)
	}

	name := tpgresource.GetResourceNameFromSelfLink(nameStr)

	// Skip resources that shouldn't be swept
	if !sweeper.IsSweepableTestResource(name) {
		return nil
	}

	deleteTemplate := transport_tpg.BaseUrl(Product, config) + "apis/domains.cloudrun.com/v1/namespaces/{{project}}/domainmappings/{{name}}"

	url, err := tpgresource.ReplaceVars(d, config, deleteTemplate)
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] error preparing delete url: %s", err)
		return err
	}
	url = url + name

	// Don't wait on operations as we may have a lot to delete
	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "DELETE",
		Project:   config.Project,
		RawURL:    url,
		UserAgent: config.UserAgent,
	})
	if err != nil {
		log.Printf("[INFO][SWEEPER_LOG] Error deleting for url %s : %s", url, err)
		return err
	}

	log.Printf("[INFO][SWEEPER_LOG] Sent delete request for %s resource: %s", resourceName, name)
	return nil
}
