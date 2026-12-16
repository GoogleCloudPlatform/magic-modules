package integrations_test

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/integrations"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

type BootstrapVersion struct {
	ProjectID   string
	Region      string
	Integration string
	Version     string
}

var (
	bootstrapVersionMu    sync.Mutex
	bootstrapVersionCache = map[string]BootstrapVersion{}
)

// BootstrapIntegrationsVersion ensures an Application Integration client and a
// shared DRAFT integration version exist in the test project and location so
// TestCase acceptance tests can create, update, and delete test cases without
// depending on an integration version Terraform resource.
func BootstrapIntegrationsVersion(t *testing.T, locationID string) BootstrapVersion {
	t.Helper()

	projectID := envvar.GetTestProjectFromEnv()
	sum := sha256.Sum256([]byte(t.Name()))
	integrationName := fmt.Sprintf("tf-bootstrap-tc-%x", sum[:4])

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return BootstrapVersion{}
	}

	cacheKey := fmt.Sprintf("%s/%s/%s", projectID, locationID, integrationName)
	bootstrapVersionMu.Lock()
	defer bootstrapVersionMu.Unlock()
	if cached, ok := bootstrapVersionCache[cacheKey]; ok {
		return cached
	}

	versionsURL := fmt.Sprintf(
		"%sprojects/%s/locations/%s/integrations/%s/versions",
		transport_tpg.BaseUrl(integrations.Product, config),
		projectID,
		locationID,
		integrationName,
	)

	// Check for an existing DRAFT version first so steady-state runs (and VCR
	// replays) only perform a read-only GET and avoid burning the 20/day/project
	// clients:provision quota in BootstrapIntegrationsClient.
	versionID, err := findBootstrapIntegrationsVersion(config, projectID, versionsURL)
	if err == nil && versionID != "" {
		result := BootstrapVersion{
			ProjectID:   projectID,
			Region:      locationID,
			Integration: integrationName,
			Version:     versionID,
		}
		bootstrapVersionCache[cacheKey] = result
		return result
	}

	// Either the shared version does not exist yet or the list call failed
	// because the regional Integrations client has not been provisioned yet.
	BootstrapIntegrationsClient(t, locationID)

	if err != nil {
		versionID, err = findBootstrapIntegrationsVersion(config, projectID, versionsURL)
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Error listing integration versions after provisioning Integrations client: %s", err)
		}
		if err == nil && versionID != "" {
			result := BootstrapVersion{
				ProjectID:   projectID,
				Region:      locationID,
				Integration: integrationName,
				Version:     versionID,
			}
			bootstrapVersionCache[cacheKey] = result
			return result
		}
	}

	// Create a shared DRAFT integration version with two API triggers and two tasks.
	body := map[string]interface{}{
		"description": "Shared DRAFT integration version bootstrapped for Terraform TestCase acceptance tests",
		"triggerConfigs": []interface{}{
			map[string]interface{}{
				"label":         "API Trigger 1",
				"triggerType":   "API",
				"triggerNumber": "1",
				"properties": map[string]interface{}{
					"Trigger name": "trigger1",
				},
				"startTasks": []interface{}{
					map[string]interface{}{
						"taskId": "1",
					},
				},
			},
			map[string]interface{}{
				"label":         "API Trigger 2",
				"triggerType":   "API",
				"triggerNumber": "2",
				"properties": map[string]interface{}{
					"Trigger name": "trigger2",
				},
				"startTasks": []interface{}{
					map[string]interface{}{
						"taskId": "2",
					},
				},
			},
		},
		"taskConfigs": []interface{}{
			map[string]interface{}{
				"task":        "FieldMappingTask",
				"taskId":      "1",
				"displayName": "Data Mapping 1",
				"nextTasks": []interface{}{
					map[string]interface{}{
						"taskId": "2",
					},
				},
			},
			map[string]interface{}{
				"task":        "SuspensionTask",
				"taskId":      "2",
				"displayName": "Suspension Task 2",
			},
		},
		"integrationParameters": []interface{}{
			map[string]interface{}{
				"key":             "str_param",
				"dataType":        "STRING_VALUE",
				"inputOutputType": "IN",
			},
		},
	}

	createResp, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    versionsURL + "?createSampleIntegrations=false",
		UserAgent: config.UserAgent,
		Body:      body,
		Timeout:   2 * time.Minute,
	})
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			if existingID, listErr := findBootstrapIntegrationsVersion(config, projectID, versionsURL); listErr == nil && existingID != "" {
				result := BootstrapVersion{
					ProjectID:   projectID,
					Region:      locationID,
					Integration: integrationName,
					Version:     existingID,
				}
				bootstrapVersionCache[cacheKey] = result
				return result
			}
		}
		t.Fatalf("Unable to create bootstrap integration version: %s", err)
	}

	name, _ := createResp["name"].(string)
	versionID = tpgresource.GetResourceNameFromSelfLink(name)
	if versionID == "" {
		t.Fatalf("Bootstrap integration version response missing name: %v", createResp)
	}

	result := BootstrapVersion{
		ProjectID:   projectID,
		Region:      locationID,
		Integration: integrationName,
		Version:     versionID,
	}
	bootstrapVersionCache[cacheKey] = result
	return result
}

func findBootstrapIntegrationsVersion(config *transport_tpg.Config, projectID, versionsURL string) (string, error) {
	pageToken := ""
	for {
		params := map[string]string{"filter": "state=DRAFT"}
		if pageToken != "" {
			params["pageToken"] = pageToken
		}
		listURL, err := transport_tpg.AddQueryParams(versionsURL, params)
		if err != nil {
			return "", fmt.Errorf("unable to build integration versions list URL %s: %w", versionsURL, err)
		}

		listResp, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   projectID,
			RawURL:    listURL,
			UserAgent: config.UserAgent,
			Timeout:   2 * time.Minute,
		})
		if err != nil {
			return "", fmt.Errorf("error listing integration versions: %w", err)
		}

		if versions, ok := listResp["integrationVersions"].([]interface{}); ok {
			for _, raw := range versions {
				ver, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				if hasExpectedBootstrapTriggers(ver) {
					if name, _ := ver["name"].(string); name != "" {
						return tpgresource.GetResourceNameFromSelfLink(name), nil
					}
				}
			}
		}

		nextToken, _ := listResp["nextPageToken"].(string)
		if nextToken == "" {
			return "", nil
		}
		pageToken = nextToken
	}
}

func hasExpectedBootstrapTriggers(ver map[string]interface{}) bool {
	triggers, ok := ver["triggerConfigs"].([]interface{})
	if !ok {
		return false
	}
	hasT1, hasT2 := false, false
	for _, raw := range triggers {
		tc, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		switch tc["triggerId"] {
		case "api_trigger/trigger1":
			hasT1 = true
		case "api_trigger/trigger2":
			hasT2 = true
		}
	}
	return hasT1 && hasT2
}
