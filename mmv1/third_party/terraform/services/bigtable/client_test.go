package bigtable_test

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/services/bigtable"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestClientFactoryPropagatesConfig(t *testing.T) {
	cfg := &transport_tpg.Config{
		UniverseDomain: "apis-tpczero.goog",
		CustomEndpoints: map[string]string{
			"bigtable_custom_endpoint": "https://bigtableadmin.apis-tpczero.goog/v2/",
		},
		RequestReason: "test-request-reason",
	}

	factory := bigtable.NewClientFactory(cfg, "test-agent")

	if factory.UniverseDomain != "apis-tpczero.goog" {
		t.Errorf("Expected UniverseDomain 'apis-tpczero.goog', got '%s'", factory.UniverseDomain)
	}

	expectedPath := "https://bigtableadmin.apis-tpczero.goog/"
	if factory.AdminBasePath != expectedPath {
		t.Errorf("Expected AdminBasePath '%s', got '%s'", expectedPath, factory.AdminBasePath)
	}
	if factory.BasePath != expectedPath {
		t.Errorf("Expected BasePath '%s', got '%s'", expectedPath, factory.BasePath)
	}
	if factory.RequestReason != "test-request-reason" {
		t.Errorf("Expected RequestReason 'test-request-reason', got '%s'", factory.RequestReason)
	}
}
