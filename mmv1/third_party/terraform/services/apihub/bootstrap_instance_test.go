// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package apihub_test

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	// Dedicated project prefix isolates ApiHubInstance update tests (which put
	// the instance into UPDATING state) from other apihub tests. The derived
	// project ID is reused as api_hub_instance_id (4-40 chars) because API Hub
	// enforces global uniqueness across projects while keeping the ID
	// deterministic for VCR replay.
	bootstrapApihubInstanceProjectPrefix = "tf-boot-ah-inst-"
)

var (
	bootstrapApihubInstanceMu      sync.Mutex
	bootstrapApihubInstanceCache   = make(map[string]string)
	bootstrapApihubInstanceIDCache = make(map[string]string)
)

func bootstrapApihubInstanceProjectID() string {
	suffix := strings.Replace(envvar.GetTestProjectFromEnv(), "ci-test-project-", "", 1)
	return bootstrapApihubInstanceProjectPrefix + suffix
}

// BootstrapApihubInstance returns a project ID and instance ID for a dedicated,
// ACTIVE API Hub instance in bootstrapApihubLocation matching the bootstrapped
// configuration (disable_search = true, GMEK, no description or labels).
func BootstrapApihubInstance(t *testing.T) (string, string) {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		project := bootstrapApihubInstanceProjectID()
		return project, project
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return "", ""
	}

	bootstrapApihubInstanceMu.Lock()
	defer bootstrapApihubInstanceMu.Unlock()

	if project, ok := bootstrapApihubInstanceCache[bootstrapApihubInstanceProjectPrefix]; ok {
		return project, bootstrapApihubInstanceIDCache[bootstrapApihubInstanceProjectPrefix]
	}

	p := resourcemanager.BootstrapProject(t, bootstrapApihubInstanceProjectPrefix, envvar.GetTestBillingAccountFromEnv(t), []string{"apihub.googleapis.com"})
	if p == nil {
		t.Fatal("Bootstrapping failed. Could not bootstrap the isolated API Hub instance update test project.")
	}

	instanceID := ensureApihubInstanceWithID(t, config, p.ProjectId, p.ProjectId)
	bootstrapApihubInstanceCache[bootstrapApihubInstanceProjectPrefix] = p.ProjectId
	bootstrapApihubInstanceIDCache[bootstrapApihubInstanceProjectPrefix] = instanceID
	return p.ProjectId, instanceID
}

func ensureApihubInstanceWithID(t *testing.T, config *transport_tpg.Config, project, desiredID string) string {
	t.Helper()

	inst, err := lookupApihubInstance(config, project)
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error looking up API Hub instance in %s: %s", project, err)
	}
	state, instanceID := extractApihubInstanceStateAndID(inst)
	switch state {
	case "ACTIVE":
		if instanceID != "" {
			return instanceID
		}
		t.Fatalf("Bootstrapping failed. ACTIVE API Hub instance in %s has empty ID.", project)
	case "CREATING", "UPDATING":
		waitForApihubInstanceActive(t, config, project)
		return lookupActiveApihubInstanceID(t, config, project)
	case "":
		// No instance exists (or any previous instance is INACTIVE).
	default:
		t.Fatalf("Bootstrapping failed. API Hub instance in %s is in unexpected state %q (id %q).", project, state, instanceID)
	}

	ensureApihubHostProjectRegistration(t, config, project)

	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/apiHubInstances?apiHubInstanceId=%s", transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation, desiredID)
	log.Printf("[DEBUG] Creating bootstrapped API Hub instance %s in %s", desiredID, project)
	op, err := apihubBootstrapRequest(config, project, "POST", createURL, map[string]interface{}{
		"config": map[string]interface{}{
			"disableSearch": true,
		},
	})
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			waitForApihubInstanceActive(t, config, project)
			return lookupActiveApihubInstanceID(t, config, project)
		}
		t.Fatalf("Bootstrapping failed. Error creating API Hub instance %s in %s: %s", desiredID, project, err)
	}

	if err := apihub.ApihubOperationWaitTime(config, op, project, bootstrapApihubLocation, "Creating bootstrapped ApiHubInstance", config.UserAgent, bootstrapApihubInstanceWait); err != nil {
		t.Fatalf("Bootstrapping failed. Error waiting for API Hub instance creation in %s: %s", project, err)
	}
	waitForApihubInstanceActive(t, config, project)
	return lookupActiveApihubInstanceID(t, config, project)
}

func lookupActiveApihubInstanceID(t *testing.T, config *transport_tpg.Config, project string) string {
	t.Helper()

	inst, err := lookupApihubInstance(config, project)
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error looking up API Hub instance in %s: %s", project, err)
	}
	state, instanceID := extractApihubInstanceStateAndID(inst)
	if state != "ACTIVE" || instanceID == "" {
		t.Fatalf("Bootstrapping failed. API Hub instance in %s is in unexpected state %q (id %q).", project, state, instanceID)
	}
	return instanceID
}

func lookupApihubInstance(config *transport_tpg.Config, project string) (map[string]interface{}, error) {
	lookupURL := fmt.Sprintf("%sprojects/%s/locations/%s/apiHubInstances:lookup", transport_tpg.BaseUrl(apihub.Product, config), project, bootstrapApihubLocation)
	res, err := apihubBootstrapRequest(config, project, "GET", lookupURL, nil)
	if err != nil {
		return nil, err
	}
	inst, ok := res["apiHubInstance"].(map[string]interface{})
	if !ok || inst == nil {
		return nil, nil
	}
	return inst, nil
}

func extractApihubInstanceStateAndID(inst map[string]interface{}) (string, string) {
	if inst == nil {
		return "", ""
	}
	state, _ := inst["state"].(string)
	name, _ := inst["name"].(string)
	instanceID := ""
	if parts := strings.Split(name, "/"); len(parts) > 0 {
		instanceID = parts[len(parts)-1]
	}
	return state, instanceID
}
