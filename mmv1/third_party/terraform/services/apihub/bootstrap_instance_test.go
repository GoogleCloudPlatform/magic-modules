package apihub_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/services/apihub"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// BootstrapApihubInstance returns a project ID and instance ID for an ACTIVE
// API Hub instance in us-central1 matching the bootstrapped configuration
// (disable_search = true, GMEK, no description or labels).
func BootstrapApihubInstance(t *testing.T) (string, string) {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapApihubProjectID(), "default-apihub-instance"
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return "", ""
	}

	project := BootstrapApihubInstanceProject(t)
	inst, err := lookupApihubInstance(config, project)
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error looking up API Hub instance in %s: %s", project, err)
	}
	state, instanceID := extractApihubInstanceStateAndID(inst)
	if state != "ACTIVE" || instanceID == "" {
		t.Fatalf("Bootstrapping failed. API Hub instance in %s is in unexpected state %q (id %q).", project, state, instanceID)
	}
	return project, instanceID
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
