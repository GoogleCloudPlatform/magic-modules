package apihub_test

import (
	"fmt"
	"log"
	"os"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapApihubApiOpHttpApiID      = "tf-boot-api-op-http-api"
	bootstrapApihubApiOpHttpVersionID  = "tf-boot-api-op-http-ver"
	bootstrapApihubApiOpMcpApiID       = "tf-boot-api-op-mcp-api"
	bootstrapApihubApiOpMcpVersionID   = "tf-boot-api-op-mcp-ver"
	bootstrapApihubApiOpDeploymentPref = "tf-boot-api-op-dep-"
)

// BootstrapApihubApiOperationHttpApi returns a persistent non-MCP API ID in
// the bootstrapped API Hub instance for testing HTTP ApiOperation resources.
func BootstrapApihubApiOperationHttpApi(t *testing.T) string {
	t.Helper()
	return bootstrapApihubApi(t, bootstrapApihubApiOpHttpApiID, false)
}

// BootstrapApihubApiOperationHttpVersion returns a persistent spec-free Version
// ID under the bootstrapped HTTP API for testing HTTP ApiOperation resources.
func BootstrapApihubApiOperationHttpVersion(t *testing.T) string {
	t.Helper()
	return bootstrapApihubVersion(t, bootstrapApihubApiOpHttpApiID, bootstrapApihubApiOpHttpVersionID, false)
}

// BootstrapApihubApiOperationMcpApi returns a persistent MCP-styled API ID in
// the bootstrapped API Hub instance for testing MCP Tool ApiOperation resources.
func BootstrapApihubApiOperationMcpApi(t *testing.T) string {
	t.Helper()
	return bootstrapApihubApi(t, bootstrapApihubApiOpMcpApiID, true)
}

// BootstrapApihubApiOperationMcpVersion returns a persistent spec-free Version
// ID under the bootstrapped MCP API for testing MCP Tool ApiOperation resources.
func BootstrapApihubApiOperationMcpVersion(t *testing.T) string {
	t.Helper()
	return bootstrapApihubVersion(t, bootstrapApihubApiOpMcpApiID, bootstrapApihubApiOpMcpVersionID, true)
}

// BootstrapApihubApiOperationDeployment returns the full resource name of a
// persistent Deployment in the bootstrapped API Hub instance for testing
// ApiOperation deployment linkage.
func BootstrapApihubApiOperationDeployment(t *testing.T, index int) string {
	t.Helper()

	deploymentID := fmt.Sprintf("%s%d", bootstrapApihubApiOpDeploymentPref, index)
	project := BootstrapApihubInstanceProject(t)
	fullName := fmt.Sprintf("projects/%s/locations/%s/deployments/%s", project, bootstrapApihubLocation, deploymentID)

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return fullName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	cacheKey := "deployment:" + fullName
	bootstrapApihubMu.Lock()
	defer bootstrapApihubMu.Unlock()

	if cached, ok := bootstrapApihubCache[cacheKey]; ok {
		return cached
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%s%s", baseURL, fullName)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub deployment %s: %s", fullName, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/deployments?deploymentId=%s", baseURL, project, bootstrapApihubLocation, deploymentID)
		body := map[string]interface{}{
			"displayName": fmt.Sprintf("Terraform Bootstrap Deployment %d", index),
			"deploymentType": map[string]interface{}{
				"enumValues": map[string]interface{}{
					"values": []map[string]interface{}{
						{"id": "apigee"},
					},
				},
			},
			"resourceUri": fmt.Sprintf("https://example.com/tf-boot-deployments/%s", deploymentID),
			"endpoints":   []string{fmt.Sprintf("https://example.com/tf-boot-endpoints/%s", deploymentID)},
		}
		log.Printf("[DEBUG] Creating bootstrapped API Hub deployment %s", fullName)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, body)
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub deployment %s: %s", fullName, err)
		}
	}

	bootstrapApihubCache[cacheKey] = fullName
	return fullName
}

func bootstrapApihubApi(t *testing.T, apiID string, isMCP bool) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return apiID
	}

	project := BootstrapApihubInstanceProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	cacheKey := fmt.Sprintf("api:%s:%s", project, apiID)
	bootstrapApihubMu.Lock()
	defer bootstrapApihubMu.Unlock()

	if cached, ok := bootstrapApihubCache[cacheKey]; ok {
		return cached
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s", baseURL, project, bootstrapApihubLocation, apiID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub API %s in %s: %s", apiID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis?apiId=%s", baseURL, project, bootstrapApihubLocation, apiID)
		body := map[string]interface{}{
			"displayName": fmt.Sprintf("Terraform Bootstrap API %s", apiID),
		}
		if isMCP {
			body["apiStyle"] = map[string]interface{}{
				"enumValues": map[string]interface{}{
					"values": []map[string]interface{}{
						{"id": "mcp-api"},
					},
				},
			}
		}
		log.Printf("[DEBUG] Creating bootstrapped API Hub API %s in %s", apiID, project)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, body)
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub API %s in %s: %s", apiID, project, err)
		}
	}

	bootstrapApihubCache[cacheKey] = apiID
	return apiID
}

func bootstrapApihubVersion(t *testing.T, apiID, versionID string, isMCP bool) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return versionID
	}

	project := BootstrapApihubInstanceProject(t)
	bootstrapApihubApi(t, apiID, isMCP)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	cacheKey := fmt.Sprintf("version:%s:%s:%s", project, apiID, versionID)
	bootstrapApihubMu.Lock()
	defer bootstrapApihubMu.Unlock()

	if cached, ok := bootstrapApihubCache[cacheKey]; ok {
		return cached
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions/%s", baseURL, project, bootstrapApihubLocation, apiID, versionID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub version %s/%s in %s: %s", apiID, versionID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions?versionId=%s", baseURL, project, bootstrapApihubLocation, apiID, versionID)
		body := map[string]interface{}{
			"displayName": fmt.Sprintf("Terraform Bootstrap Version %s", versionID),
		}
		log.Printf("[DEBUG] Creating bootstrapped API Hub version %s/%s in %s", apiID, versionID, project)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, body)
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub version %s/%s in %s: %s", apiID, versionID, project, err)
		}
	}

	bootstrapApihubCache[cacheKey] = versionID
	return versionID
}
