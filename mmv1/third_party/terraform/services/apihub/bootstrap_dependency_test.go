package apihub_test

import (
	"fmt"
	"log"
	"os"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

var (
	bootstrapApihubEntityMu sync.Mutex
	bootstrapApihubEntities = make(map[string]string)
)

// BootstrapApihubExternalApi ensures a persistent External API exists in the
// bootstrapped API Hub project and returns its full resource name.
func BootstrapApihubExternalApi(t *testing.T, externalApiID string) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return fmt.Sprintf("projects/%s/locations/%s/externalApis/%s", bootstrapApihubProjectID(), bootstrapApihubLocation, externalApiID)
	}

	project := BootstrapApihubInstanceProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	name := fmt.Sprintf("projects/%s/locations/%s/externalApis/%s", project, bootstrapApihubLocation, externalApiID)

	bootstrapApihubEntityMu.Lock()
	defer bootstrapApihubEntityMu.Unlock()

	if cached, ok := bootstrapApihubEntities[name]; ok {
		return cached
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%s%s", baseURL, name)
	if _, err := apihubBootstrapRequest(config, project, "GET", getURL, nil); err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub external API %s: %s", name, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/externalApis?externalApiId=%s", baseURL, project, bootstrapApihubLocation, externalApiID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub external API %s", name)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": "Bootstrap External API " + externalApiID,
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub external API %s: %s", name, err)
		}
	}

	bootstrapApihubEntities[name] = name
	return name
}

// BootstrapApihubApiOperation ensures a persistent API, Version, and HTTP
// ApiOperation exist in the bootstrapped API Hub project and returns the
// operation's full resource name.
func BootstrapApihubApiOperation(t *testing.T, apiID, versionID, operationID string) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return fmt.Sprintf("projects/%s/locations/%s/apis/%s/versions/%s/operations/%s", bootstrapApihubProjectID(), bootstrapApihubLocation, apiID, versionID, operationID)
	}

	project := BootstrapApihubInstanceProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	apiName := fmt.Sprintf("projects/%s/locations/%s/apis/%s", project, bootstrapApihubLocation, apiID)
	versionName := fmt.Sprintf("%s/versions/%s", apiName, versionID)
	opName := fmt.Sprintf("%s/operations/%s", versionName, operationID)

	bootstrapApihubEntityMu.Lock()
	defer bootstrapApihubEntityMu.Unlock()

	if cached, ok := bootstrapApihubEntities[opName]; ok {
		return cached
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)

	if _, err := apihubBootstrapRequest(config, project, "GET", baseURL+apiName, nil); err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub API %s: %s", apiName, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis?apiId=%s", baseURL, project, bootstrapApihubLocation, apiID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub API %s", apiName)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": "Bootstrap API " + apiID,
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub API %s: %s", apiName, err)
		}
	}

	if _, err := apihubBootstrapRequest(config, project, "GET", baseURL+versionName, nil); err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub version %s: %s", versionName, err)
		}
		createURL := fmt.Sprintf("%s%s/versions?versionId=%s", baseURL, apiName, versionID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub version %s", versionName)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": "Bootstrap Version " + versionID,
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub version %s: %s", versionName, err)
		}
	}

	if _, err := apihubBootstrapRequest(config, project, "GET", baseURL+opName, nil); err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub operation %s: %s", opName, err)
		}
		createURL := fmt.Sprintf("%s%s/operations?apiOperationId=%s", baseURL, versionName, operationID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub operation %s", opName)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"details": map[string]interface{}{
				"httpOperation": map[string]interface{}{
					"path": map[string]interface{}{
						"path": "/items",
					},
					"method": "GET",
				},
			},
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub operation %s: %s", opName, err)
		}
	}

	bootstrapApihubEntities[opName] = opName
	return opName
}
