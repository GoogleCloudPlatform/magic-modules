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

const (
	bootstrapApihubSpecApiID     = "tf-boot-spec-api"
	bootstrapApihubSpecVersionID = "tf-boot-spec-ver"
)

var (
	bootstrapApihubSpecMu             sync.Mutex
	bootstrapApihubSpecLinterDisabled = make(map[string]bool)
	bootstrapApihubSpecApiReady       = make(map[string]bool)
	bootstrapApihubSpecVerReady       = make(map[string]bool)
)

// BootstrapApihubSpecProject returns the isolated bootstrapped API Hub project
// from BootstrapApihubInstanceProject and ensures the `standard-linter` system
// plugin is disabled on that isolated project so background linting does not
// race with OpenAPI spec update/import checks.
func BootstrapApihubSpecProject(t *testing.T) string {
	t.Helper()

	project := BootstrapApihubInstanceProject(t)
	if os.Getenv("VCR_MODE") == "REPLAYING" || project == "" {
		return project
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return project
	}

	ensureApihubStandardLinterDisabled(t, config, project)
	return project
}

// ensureApihubStandardLinterDisabled disables the default `standard-linter`
// system plugin on the isolated bootstrapped spec test project so async
// background linting does not race with `update_time` or `ImportStateVerify`
// checks after OpenAPI spec create/update calls.
func ensureApihubStandardLinterDisabled(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	if project == "" {
		return
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	if bootstrapApihubSpecLinterDisabled[project] {
		return
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	pluginURL := fmt.Sprintf("%sprojects/%s/locations/%s/plugins/standard-linter", baseURL, project, bootstrapApihubLocation)
	res, err := apihubBootstrapRequest(config, project, "GET", pluginURL, nil)
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			bootstrapApihubSpecLinterDisabled[project] = true
			return
		}
		t.Fatalf("Bootstrapping failed. Error getting API Hub standard-linter plugin in %s: %s", project, err)
	}
	if state, _ := res["state"].(string); state != "DISABLED" {
		log.Printf("[DEBUG] Disabling API Hub standard-linter plugin in %s for deterministic spec tests", project)
		if _, err := apihubBootstrapRequest(config, project, "POST", pluginURL+":disable", map[string]interface{}{}); err != nil {
			t.Fatalf("Bootstrapping failed. Error disabling API Hub standard-linter plugin in %s: %s", project, err)
		}
	}

	bootstrapApihubSpecLinterDisabled[project] = true
}

// BootstrapApihubSpecApi ensures a persistent API Hub API exists for spec
// acceptance tests and returns its API ID.
func BootstrapApihubSpecApi(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubSpecApiID
	}

	project := BootstrapApihubSpecProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil || project == "" {
		return ""
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	if bootstrapApihubSpecApiReady[project] {
		return bootstrapApihubSpecApiID
	}

	ensureApihubSpecApi(t, config, project)
	bootstrapApihubSpecApiReady[project] = true
	return bootstrapApihubSpecApiID
}

// BootstrapApihubSpecVersion ensures a persistent API Hub API version exists
// for spec acceptance tests and returns its version ID.
func BootstrapApihubSpecVersion(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubSpecVersionID
	}

	project := BootstrapApihubSpecProject(t)
	config := transport_tpg.BootstrapConfig(t)
	if config == nil || project == "" {
		return ""
	}

	bootstrapApihubSpecMu.Lock()
	defer bootstrapApihubSpecMu.Unlock()

	if !bootstrapApihubSpecApiReady[project] {
		ensureApihubSpecApi(t, config, project)
		bootstrapApihubSpecApiReady[project] = true
	}

	if bootstrapApihubSpecVerReady[project] {
		return bootstrapApihubSpecVersionID
	}

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions/%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID, bootstrapApihubSpecVersionID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err != nil {
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting API Hub version %s in %s: %s", bootstrapApihubSpecVersionID, project, err)
		}
		createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s/versions?versionId=%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID, bootstrapApihubSpecVersionID)
		log.Printf("[DEBUG] Creating bootstrapped API Hub version %s in %s", bootstrapApihubSpecVersionID, project)
		_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
			"displayName": "Terraform Bootstrapped Spec Test Version",
		})
		if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			t.Fatalf("Bootstrapping failed. Error creating API Hub version %s in %s: %s", bootstrapApihubSpecVersionID, project, err)
		}
	}

	bootstrapApihubSpecVerReady[project] = true
	return bootstrapApihubSpecVersionID
}

func ensureApihubSpecApi(t *testing.T, config *transport_tpg.Config, project string) {
	t.Helper()

	baseURL := transport_tpg.BaseUrl(apihub.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis/%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID)
	_, err := apihubBootstrapRequest(config, project, "GET", getURL, nil)
	if err == nil {
		return
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Bootstrapping failed. Error getting API Hub API %s in %s: %s", bootstrapApihubSpecApiID, project, err)
	}
	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apis?apiId=%s", baseURL, project, bootstrapApihubLocation, bootstrapApihubSpecApiID)
	log.Printf("[DEBUG] Creating bootstrapped API Hub API %s in %s", bootstrapApihubSpecApiID, project)
	_, err = apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
		"displayName": "Terraform Bootstrapped Spec Test API",
	})
	if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
		t.Fatalf("Bootstrapping failed. Error creating API Hub API %s in %s: %s", bootstrapApihubSpecApiID, project, err)
	}
}
