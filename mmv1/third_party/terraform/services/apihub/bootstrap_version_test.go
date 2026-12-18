// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package apihub_test

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapApihubVersionApiID = "tf-boot-version-api"
)

var (
	bootstrapApihubVersionMu       sync.Mutex
	bootstrapApihubApiCache        = make(map[string]string)
	bootstrapApihubDeploymentCache = make(map[string]string)
	bootstrapApihubSysAttrValCache = make(map[string]string)
)

// BootstrapApihubApi ensures a persistent parent API resource exists in the
// bootstrapped API Hub test project and returns its short API ID.
func BootstrapApihubApi(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubVersionApiID
	}

	project := BootstrapApihubInstanceProject(t)
	if project == "" {
		return ""
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapApihubVersionMu.Lock()
	defer bootstrapApihubVersionMu.Unlock()

	cacheKey := project + "/" + bootstrapApihubVersionApiID
	if id, ok := bootstrapApihubApiCache[cacheKey]; ok {
		return id
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubVersionApiID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub API %s in %s: %s", bootstrapApihubVersionApiID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis?apiId=%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubVersionApiID)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": "Terraform Bootstrapped Version Test API",
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub API %s in %s: %s", bootstrapApihubVersionApiID, project, err)
		}
	}

	bootstrapApihubApiCache[cacheKey] = bootstrapApihubVersionApiID
	return bootstrapApihubVersionApiID
}

// BootstrapApihubDeployment ensures a persistent API Hub Deployment exists in
// the bootstrapped API Hub test project and returns its full resource name.
func BootstrapApihubDeployment(t *testing.T, deploymentID string) string {
	t.Helper()

	project := BootstrapApihubInstanceProject(t)
	if project == "" {
		return ""
	}

	fullName := fmt.Sprintf("projects/%s/locations/%s/deployments/%s", project, bootstrapApihubLocation, deploymentID)
	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return fullName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapApihubVersionMu.Lock()
	defer bootstrapApihubVersionMu.Unlock()

	if cached, ok := bootstrapApihubDeploymentCache[fullName]; ok {
		return cached
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%s%s", baseURL, fullName)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub Deployment %s in %s: %s", deploymentID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/deployments?deploymentId=%s", baseURL, project, bootstrapApihubLocation, deploymentID)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": fmt.Sprintf("Terraform Bootstrapped Deployment %s", deploymentID),
			"deploymentType": map[string]interface{}{
				"enumValues": map[string]interface{}{
					"values": []map[string]interface{}{
						{"id": "apigee"},
					},
				},
			},
			"resourceUri": fmt.Sprintf("https://example.com/deployments/%s", deploymentID),
			"endpoints":   []string{fmt.Sprintf("https://example.com/endpoints/%s", deploymentID)},
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub Deployment %s in %s: %s", deploymentID, project, err)
		}
	}

	bootstrapApihubDeploymentCache[fullName] = fullName
	return fullName
}

// BootstrapApihubSystemAttributeAllowedValue ensures that the specified allowed
// value ID exists on a system-defined ENUM attribute (such as system-compliance
// or system-accreditation) in the bootstrapped API Hub test project, preserving
// any existing allowed values, and returns valueID.
func BootstrapApihubSystemAttributeAllowedValue(t *testing.T, attributeID, valueID, displayName string) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return valueID
	}

	project := BootstrapApihubInstanceProject(t)
	if project == "" {
		return ""
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapApihubVersionMu.Lock()
	defer bootstrapApihubVersionMu.Unlock()

	cacheKey := fmt.Sprintf("%s/%s/%s", project, attributeID, valueID)
	if cached, ok := bootstrapApihubSysAttrValCache[cacheKey]; ok {
		return cached
	}

	ensureApihubSystemAttributeAllowedValues(t, config, project, attributeID, []map[string]interface{}{
		{"id": valueID, "displayName": displayName, "description": displayName},
	})

	bootstrapApihubSysAttrValCache[cacheKey] = valueID
	return valueID
}

// BootstrapApihubVersionFixtures ensures the API Hub instance project and the
// persistent fixtures needed by Version acceptance tests (parent API,
// deployments, and system compliance/accreditation allowed values) exist, and
// returns the bootstrapped project ID.
func BootstrapApihubVersionFixtures(t *testing.T) string {
	t.Helper()

	project := BootstrapApihubInstanceProject(t)
	BootstrapApihubApi(t)
	BootstrapApihubDeployment(t, "tf-boot-ver-dep-1")
	BootstrapApihubDeployment(t, "tf-boot-ver-dep-2")
	BootstrapApihubSystemAttributeAllowedValue(t, "system-compliance", "tf-comp-1", "TF Compliance 1")
	BootstrapApihubSystemAttributeAllowedValue(t, "system-compliance", "tf-comp-2", "TF Compliance 2")
	BootstrapApihubSystemAttributeAllowedValue(t, "system-accreditation", "tf-accr-1", "TF Accreditation 1")
	BootstrapApihubSystemAttributeAllowedValue(t, "system-accreditation", "tf-accr-2", "TF Accreditation 2")
	return project
}
