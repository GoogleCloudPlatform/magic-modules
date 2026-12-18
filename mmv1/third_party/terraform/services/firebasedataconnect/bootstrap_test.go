package firebasedataconnect_test

import (
	"fmt"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/firebasedataconnect"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapFirebaseDataConnectLocation  = "us-central1"
	bootstrapFirebaseDataConnectServiceID = "tf-boot-fdc-connector-svc"
	bootstrapFirebaseDataConnectOpTimeout = 10 * time.Minute
)

var (
	bootstrapFirebaseDataConnectMu    sync.Mutex
	bootstrapFirebaseDataConnectCache = make(map[string]string)
)

// BootstrapFirebaseDataConnectServiceWithSchema ensures a persistent Firebase
// Data Connect service and active `main` schema exist in the test project and
// returns the service ID. Connectors require an active schema on their parent
// service, which is not yet managed by a Terraform resource.
func BootstrapFirebaseDataConnectServiceWithSchema(t *testing.T) string {
	t.Helper()

	if os.Getenv("VCR_MODE") == "REPLAYING" {
		return bootstrapFirebaseDataConnectServiceID
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	project := envvar.GetTestProjectFromEnv()

	bootstrapFirebaseDataConnectMu.Lock()
	defer bootstrapFirebaseDataConnectMu.Unlock()

	if serviceID, ok := bootstrapFirebaseDataConnectCache[project]; ok {
		return serviceID
	}

	ensureFirebaseDataConnectService(t, config, project, bootstrapFirebaseDataConnectServiceID)
	ensureFirebaseDataConnectMainSchema(t, config, project, bootstrapFirebaseDataConnectServiceID)

	bootstrapFirebaseDataConnectCache[project] = bootstrapFirebaseDataConnectServiceID
	return bootstrapFirebaseDataConnectServiceID
}

func ensureFirebaseDataConnectService(t *testing.T, config *transport_tpg.Config, project, serviceID string) {
	t.Helper()

	baseURL := transport_tpg.BaseUrl(firebasedataconnect.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/services/%s", baseURL, project, bootstrapFirebaseDataConnectLocation, serviceID)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    getURL,
		UserAgent: config.UserAgent,
	})
	if err == nil {
		return
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Bootstrapping failed. Error checking Firebase Data Connect service %s in %s: %s", serviceID, project, err)
	}

	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/services?serviceId=%s", baseURL, project, bootstrapFirebaseDataConnectLocation, serviceID)
	log.Printf("[DEBUG] Creating bootstrapped Firebase Data Connect service %s in %s", serviceID, project)
	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body:      map[string]interface{}{},
	})
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			return
		}
		t.Fatalf("Bootstrapping failed. Error creating Firebase Data Connect service %s in %s: %s", serviceID, project, err)
	}

	if err := firebasedataconnect.FirebaseDataConnectOperationWaitTime(config, op, project, "Creating bootstrapped Firebase Data Connect service", config.UserAgent, bootstrapFirebaseDataConnectOpTimeout); err != nil {
		t.Fatalf("Bootstrapping failed. Error waiting for Firebase Data Connect service creation in %s: %s", project, err)
	}
}

func ensureFirebaseDataConnectMainSchema(t *testing.T, config *transport_tpg.Config, project, serviceID string) {
	t.Helper()

	baseURL := transport_tpg.BaseUrl(firebasedataconnect.Product, config)
	getURL := fmt.Sprintf("%sprojects/%s/locations/%s/services/%s/schemas/main", baseURL, project, bootstrapFirebaseDataConnectLocation, serviceID)
	_, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    getURL,
		UserAgent: config.UserAgent,
	})
	if err == nil {
		return
	}
	if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Bootstrapping failed. Error checking Firebase Data Connect main schema on %s in %s: %s", serviceID, project, err)
	}

	createURL := fmt.Sprintf("%sprojects/%s/locations/%s/services/%s/schemas?schemaId=main", baseURL, project, bootstrapFirebaseDataConnectLocation, serviceID)
	log.Printf("[DEBUG] Creating bootstrapped Firebase Data Connect main schema on %s in %s", serviceID, project)
	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"datasources": []interface{}{
				map[string]interface{}{
					"postgresql": map[string]interface{}{
						"unlinked": true,
					},
				},
			},
			"source": map[string]interface{}{
				"files": []interface{}{
					map[string]interface{}{
						"path":    "schema.gql",
						"content": `type Item @table { id: UUID! @default(expr: "uuidV4()") title: String! }`,
					},
				},
			},
		},
	})
	if err != nil {
		if transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
			return
		}
		t.Fatalf("Bootstrapping failed. Error creating Firebase Data Connect main schema on %s in %s: %s", serviceID, project, err)
	}

	if err := firebasedataconnect.FirebaseDataConnectOperationWaitTime(config, op, project, "Creating bootstrapped Firebase Data Connect main schema", config.UserAgent, bootstrapFirebaseDataConnectOpTimeout); err != nil {
		t.Fatalf("Bootstrapping failed. Error waiting for Firebase Data Connect main schema creation in %s: %s", project, err)
	}
}
