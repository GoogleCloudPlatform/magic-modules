package dataplex_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/dataplex"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// createTestDataplexDataDomain creates a data domain to act as the parent of
// the data domain binding under test, schedules its deletion for when the test
// finishes, and returns its ID. The provider can't manage data domains yet, so
// the data domain is created directly through the API. VCR replays skip the API
// calls because the binding's own requests are replayed from the cassette.
func createTestDataplexDataDomain(t *testing.T, location, dataDomainID string) string {
	t.Helper()

	if acctest.IsVcrReplaying() {
		return dataDomainID
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return dataDomainID
	}

	project := envvar.GetTestProjectFromEnv()
	dataDomainsURL := fmt.Sprintf("%sprojects/%s/locations/%s/dataDomains", transport_tpg.BaseUrl(dataplex.Product, config), project, location)

	res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    fmt.Sprintf("%s?dataDomainId=%s", dataDomainsURL, dataDomainID),
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"displayName": dataDomainID,
			"contacts": map[string]interface{}{
				"identities": []interface{}{
					map[string]interface{}{
						"contactName": "Terraform Test",
						"contactRole": "owner",
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Error creating test data domain %s: %s", dataDomainID, err)
	}
	if err := dataplex.DataplexOperationWaitTime(config, res, project, "Creating test data domain", config.UserAgent, 5*time.Minute); err != nil {
		t.Fatalf("Error waiting for test data domain %s to be created: %s", dataDomainID, err)
	}

	t.Cleanup(func() {
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "DELETE",
			Project:   project,
			RawURL:    fmt.Sprintf("%s/%s", dataDomainsURL, dataDomainID),
			UserAgent: config.UserAgent,
		})
		if err != nil {
			t.Logf("Error deleting test data domain %s: %s", dataDomainID, err)
			return
		}
		if err := dataplex.DataplexOperationWaitTime(config, res, project, "Deleting test data domain", config.UserAgent, 5*time.Minute); err != nil {
			t.Logf("Error waiting for test data domain %s to be deleted: %s", dataDomainID, err)
		}
	})

	return dataDomainID
}
