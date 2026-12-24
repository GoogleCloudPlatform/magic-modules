package datastream

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The *_set flags in mysql_profile.ssl_config are output-only. Datastream
// fails an update with an internal error if they are sent back, so the
// expander must drop them even when state has them set to true.
func TestUnitDatastreamConnectionProfile_expandMysqlProfileSslConfigOmitsSetFlags(t *testing.T) {
	t.Parallel()

	d := schema.TestResourceDataRaw(t, ResourceDatastreamConnectionProfile().Schema, map[string]interface{}{})
	sslConfig := []interface{}{
		map[string]interface{}{
			"ca_certificate":         "ca-cert",
			"ca_certificate_set":     true,
			"client_certificate":     "client-cert",
			"client_certificate_set": true,
			"client_key":             "client-key",
			"client_key_set":         true,
		},
	}

	got, err := expandDatastreamConnectionProfileMysqlProfileSslConfig(sslConfig, d, nil)
	if err != nil {
		t.Fatalf("expandDatastreamConnectionProfileMysqlProfileSslConfig() error = %v", err)
	}
	expanded, ok := got.(map[string]interface{})
	if !ok {
		t.Fatalf("expandDatastreamConnectionProfileMysqlProfileSslConfig() = %#v, want a map", got)
	}

	for _, field := range []string{"caCertificateSet", "clientCertificateSet", "clientKeySet"} {
		if v, ok := expanded[field]; ok {
			t.Errorf("expanded sslConfig has output-only field %q = %v, want it omitted", field, v)
		}
	}
	for field, want := range map[string]string{
		"caCertificate":     "ca-cert",
		"clientCertificate": "client-cert",
		"clientKey":         "client-key",
	} {
		if got := expanded[field]; got != want {
			t.Errorf("expanded sslConfig[%q] = %v, want %q", field, got, want)
		}
	}
}
