package apihub_test

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapApihubProjectPrefix = "tf-boot-apihub-"
	bootstrapApihubLocation      = "us-central1"
	bootstrapApihubInstanceWait  = 90 * time.Minute
)

var (
	bootstrapApihubMu    sync.Mutex
	bootstrapApihubCache = make(map[string]string)
)

func bootstrapApihubProjectID() string {
	suffix := strings.Replace(envvar.GetTestProjectFromEnv(), "ci-test-project-", "", 1)
	return bootstrapApihubProjectPrefix + suffix
}

// BootstrapApihubInstanceProject returns a persistent isolated test project
// with an ACTIVE API Hub instance in us-central1, creating the project, host
// project registration, and instance on first use.
//
// Creating a new API Hub instance takes 25-60+ minutes and an instance cannot
// be deleted independently of its project, so reusing one persistent project
// per test environment avoids provisioning a new project and instance on every
// test run.
func BootstrapApihubInstanceProject(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubProjectID()
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapApihubMu.Lock()
	defer bootstrapApihubMu.Unlock()

	if project, ok := bootstrapApihubCache[bootstrapApihubProjectPrefix]; ok {
		return project
	}

	p := resourcemanager.BootstrapProject(t, bootstrapApihubProjectPrefix, envvar.GetTestBillingAccountFromEnv(t), []string{"apihub.googleapis.com"})
	if p == nil {
		t.Fatal("Bootstrapping failed. Could not bootstrap the isolated API Hub test project.")
	}

	ensureApihubInstance(t, config, p.ProjectId)
	ensureApihubSystemAttributeAllowedValues(t, config, p.ProjectId, "system-team", []map[string]interface{}{
		{"id": "example-team", "displayName": "Example Team", "description": "Example team allowed value"},
		{"id": "example-team-2", "displayName": "Example Team 2", "description": "Second team allowed value for Terraform tests"},
	})
	ensureApihubSystemAttributeAllowedValues(t, config, p.ProjectId, "system-business-unit", []map[string]interface{}{
		{"id": "example-business-unit", "displayName": "Example Business Unit", "description": "Example business unit allowed value"},
		{"id": "example-business-unit-2", "displayName": "Example Business Unit 2", "description": "Second business unit allowed value for Terraform tests"},
	})
	ensureApihubSystemAttributeAllowedValues(t, config, p.ProjectId, "system-compliance", []map[string]interface{}{
		{"id": "example-compliance", "displayName": "Example Compliance", "description": "Example compliance allowed value"},
		{"id": "example-compliance-2", "displayName": "Example Compliance 2", "description": "Second compliance allowed value for Terraform tests"},
	})
	ensureApihubSystemAttributeAllowedValues(t, config, p.ProjectId, "system-accreditation", []map[string]interface{}{
		{"id": "example-accreditation", "displayName": "Example Accreditation", "description": "Example accreditation allowed value"},
		{"id": "example-accreditation-2", "displayName": "Example Accreditation 2", "description": "Second accreditation allowed value for Terraform tests"},
	})

	bootstrapApihubCache[bootstrapApihubProjectPrefix] = p.ProjectId
	return p.ProjectId
}

func ensureApihubSystemAttributeAllowedValues(t *testing.T, config *transport_tpg.Config, project, attributeID string, requiredValues []map[string]interface{}) {
	t.Helper()

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	attrURL := fmt.Sprintf("%sprojects/%s/locations/%s/attributes/%s", baseURL, project, bootstrapApihubLocation, attributeID)
	res, err := apihubBootstrapRequest(config, project, "GET", attrURL, nil)
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error getting API Hub system attribute %s in %s: %s", attributeID, project, err)
	}

	existingIDs := make(map[string]bool)
	var updatedValues []interface{}
	if rawVals, ok := res["allowedValues"].([]interface{}); ok {
		for _, raw := range rawVals {
			updatedValues = append(updatedValues, raw)
			if m, ok := raw.(map[string]interface{}); ok {
				if id, ok := m["id"].(string); ok {
					existingIDs[id] = true
				}
			}
		}
	}

	changed := false
	for _, reqVal := range requiredValues {
		id := reqVal["id"].(string)
		if !existingIDs[id] {
			updatedValues = append(updatedValues, reqVal)
			existingIDs[id] = true
			changed = true
		}
	}
	if !changed {
		return
	}

	patchURL := attrURL + "?updateMask=allowedValues"
	log.Printf("[DEBUG] Updating API Hub system attribute %s in %s to ensure test allowed values", attributeID, project)
	_, err = apihubBootstrapRequest(config, project, "PATCH", patchURL, map[string]interface{}{
		"allowedValues": updatedValues,
	})
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error updating API Hub system attribute %s in %s: %s", attributeID, project, err)
	}
}

func ensureApihubInstance(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	state := lookupApihubInstanceState(t, config, project)
	switch state {
	case "ACTIVE":
		return
	case "CREATING", "UPDATING":
		waitForApihubInstanceActive(t, config, project)
		return
	case "":
		// No instance exists (or any previous instance is INACTIVE).
	default:
		t.Fatalf("Bootstrapping failed. API Hub instance in %s is in unexpected state %q.", project, state)
	}

	ensureApihubHostProjectRegistration(t, config, project)

	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apiHubInstances", transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation)
	log.Printf("[DEBUG] Creating bootstrapped API Hub instance in %s", project)
	op, err := apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
		"config": map[string]interface{}{
			"disableSearch": true,
		},
	})
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			waitForApihubInstanceActive(t, config, project)
			return
		}
		t.Fatalf("Bootstrapping failed. Error creating API Hub instance in %s: %s", project, err)
	}

	if err := apihub.ApihubOperationWaitTime(config, op, project, bootstrapApihubLocation, "Creating bootstrapped ApiHubInstance", config.UserAgent, bootstrapApihubInstanceWait); err != nil {
		t.Fatalf("Bootstrapping failed. Error waiting for API Hub instance creation in %s: %s", project, err)
	}
	waitForApihubInstanceActive(t, config, project)
}

func ensureApihubHostProjectRegistration(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/hostProjectRegistrations/%s", baseURL, project, bootstrapApihubLocation, project)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err == nil {
		return
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Bootstrapping failed. Error getting API Hub host project registration in %s: %s", project, err)
	}

	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/hostProjectRegistrations?hostProjectRegistrationId=%s", baseURL, project, bootstrapApihubLocation, project)
	log.Printf("[DEBUG] Creating bootstrapped API Hub host project registration in %s", project)
	_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
		"gcpProject": "projects/" + project,
	})
	if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
		t.Fatalf("Bootstrapping failed. Error creating API Hub host project registration in %s: %s", project, err)
	}
}

func lookupApihubInstanceState(t *testing.T, config *transport_tpg.Config, project string) string {
	t.Helper()

	lookupURL := fmt.Sprintf("%sprojects/%s/locations/%s/apiHubInstances:lookup", transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation)
	res, err := apihubBootstrapRequest(config, project, "GET", lookupURL, nil)
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error looking up API Hub instance in %s: %s", project, err)
	}
	inst, ok := res["apiHubInstance"].(map[string]interface{})
	if !ok || inst == nil {
		return ""
	}
	state, _ := inst["state"].(string)
	return state
}

func waitForApihubInstanceActive(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	deadline := time.Now().Add(bootstrapApihubInstanceWait)
	for {
		state := lookupApihubInstanceState(t, config, project)
		switch state {
		case "ACTIVE":
			return
		case "CREATING", "UPDATING":
			if time.Now().After(deadline) {
				t.Fatalf("Bootstrapping failed. Timed out waiting for API Hub instance in %s to become ACTIVE (last state: %q).", project, state)
			}
			time.Sleep(15 * time.Second)
		default:
			t.Fatalf("Bootstrapping failed. API Hub instance in %s entered unexpected state %q while waiting for ACTIVE.", project, state)
		}
	}
}

func apihubBootstrapRequest(config *transport_tpg.Config, project, method, url string, body map[string]interface{}) (map[string]interface{}, error) {
	return transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:               config,
		Method:               method,
		Project:              project,
		RawURL:               url,
		UserAgent:            config.UserAgent,
		Body:                 body,
		Timeout:              5 * time.Minute,
		ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{isApihubBootstrapRetryableError},
	})
}

func isApihubBootstrapRetryableError(err error) (bool, string) {
	if err == nil {
		return false, ""
	}
	if transport_tpg.IsGoogleApiErrorWithCode(err, 403) {
		return true, "Waiting for project IAM permissions and API Hub service activation to propagate"
	}
	if transport_tpg.IsGoogleApiErrorWithCode(err, 400) && strings.Contains(err.Error(), "Invalid project") {
		return true, "Waiting for newly created project to propagate to API Hub resource cache"
	}
	return false, ""
}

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
