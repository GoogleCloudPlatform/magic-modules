package compute_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccComputeRegionSslCertificate_migrateToSelfManaged(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)
	context := map[string]interface{}{
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeRegionSslCertificateDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRegionSslCertificate_migrateLegacy(context),
			},
			{
				ResourceName:      "google_compute_region_ssl_certificate.default",
				ImportState:       true,
				ImportStateVerify: true,
				// Write-only; the Compute API does not return privateKey on GET.
				ImportStateVerifyIgnore: []string{"private_key"},
			},
			{
				Config: testAccComputeRegionSslCertificate_migrateSelfManaged(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_compute_region_ssl_certificate.default", plancheck.ResourceActionNoop),
					},
				},
			},
			{
				ResourceName:      "google_compute_region_ssl_certificate.default",
				ImportState:       true,
				ImportStateVerify: true,
				// Write-only; the Compute API does not return privateKey on GET.
				ImportStateVerifyIgnore: []string{"private_key"},
			},
			{
				Config: testAccComputeRegionSslCertificate_migrateSelfManagedRotated(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_compute_region_ssl_certificate.default", plancheck.ResourceActionReplace),
					},
				},
			},
			{
				ResourceName:      "google_compute_region_ssl_certificate.default",
				ImportState:       true,
				ImportStateVerify: true,
				// Write-only; the Compute API does not return selfManaged.privateKey on GET.
				ImportStateVerifyIgnore: []string{"self_managed.0.private_key"},
			},
			{
				Config: testAccComputeRegionSslCertificate_migrateLegacyRotated(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_compute_region_ssl_certificate.default", plancheck.ResourceActionNoop),
					},
				},
			},
			{
				ResourceName:      "google_compute_region_ssl_certificate.default",
				ImportState:       true,
				ImportStateVerify: true,
				// Write-only; the Compute API does not return selfManaged.privateKey on GET.
				ImportStateVerifyIgnore: []string{"self_managed.0.private_key"},
			},
		},
	})
}

func testAccComputeRegionSslCertificate_migrateLegacy(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_ssl_certificate" "default" {
  region      = "us-central1"
  name        = "tf-test-cert-%{random_suffix}"
  description = "migration test"
  certificate = file("test-fixtures/test.crt")
  private_key = file("test-fixtures/test.key")
}
`, context)
}

func testAccComputeRegionSslCertificate_migrateSelfManaged(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_ssl_certificate" "default" {
  region      = "us-central1"
  name        = "tf-test-cert-%{random_suffix}"
  description = "migration test"
  self_managed {
    certificate = file("test-fixtures/test.crt")
    private_key = file("test-fixtures/test.key")
  }
}
`, context)
}

func testAccComputeRegionSslCertificate_migrateSelfManagedRotated(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_ssl_certificate" "default" {
  region      = "us-central1"
  name        = "tf-test-cert-%{random_suffix}"
  description = "migration test"
  self_managed {
    certificate = file("../../test-fixtures/cert.pem")
    private_key = file("../../test-fixtures/private-key.pem")
  }
}
`, context)
}

func testAccComputeRegionSslCertificate_migrateLegacyRotated(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_ssl_certificate" "default" {
  region      = "us-central1"
  name        = "tf-test-cert-%{random_suffix}"
  description = "migration test"
  certificate = file("../../test-fixtures/cert.pem")
  private_key = file("../../test-fixtures/private-key.pem")
}
`, context)
}

func TestUnitComputeRegionSslCertificate_PrivateKeyDiffSuppress(t *testing.T) {
	t.Parallel()

	// Direct checks without ResourceData (legacy sha256 behavior + nil guard).
	legacySum := hex.EncodeToString(sha256.New().Sum([]byte("key-a")))
	if !compute.SslCertificatePrivateKeyDiffSuppress("private_key", "key-a", legacySum, nil) {
		t.Fatalf("expected sha256 match to be suppressed")
	}
	if compute.SslCertificatePrivateKeyDiffSuppress("private_key", "key-a", "key-b", nil) {
		t.Fatalf("expected different keys with nil ResourceData not to be suppressed")
	}
	if compute.SslCertificatePrivateKeyDiffSuppress("other_field", "key-a", "", nil) {
		t.Fatalf("expected unrelated field not to be suppressed")
	}
	if compute.SslCertificateSelfManagedDiffSuppress("self_managed.#", "1", "0", nil) {
		t.Fatalf("expected nil ResourceData not to be suppressed")
	}

	res := compute.ResourceComputeRegionSslCertificate()
	cases := map[string]struct {
		state        map[string]string
		config       map[string]interface{}
		expectEmpty  bool
		expectNewRes bool
	}{
		"legacy config stays noop when self_managed populated in state": {
			state: map[string]string{
				"region":                     "us-central1",
				"name":                       "my-cert",
				"certificate":                "cert-a",
				"private_key":                "key-a",
				"self_managed.#":             "1",
				"self_managed.0.certificate": "cert-a",
				"self_managed.0.private_key": "",
			},
			config: map[string]interface{}{
				"region":      "us-central1",
				"name":        "my-cert",
				"certificate": "cert-a",
				"private_key": "key-a",
			},
			expectEmpty:  true,
			expectNewRes: false,
		},
		"legacy to self_managed same key is noop": {
			state: map[string]string{
				"region":                     "us-central1",
				"name":                       "my-cert",
				"certificate":                "cert-a",
				"private_key":                "key-a",
				"self_managed.#":             "1",
				"self_managed.0.certificate": "cert-a",
				"self_managed.0.private_key": "",
			},
			config: map[string]interface{}{
				"region": "us-central1",
				"name":   "my-cert",
				"self_managed": []interface{}{
					map[string]interface{}{
						"certificate": "cert-a",
						"private_key": "key-a",
					},
				},
			},
			expectEmpty:  true,
			expectNewRes: false,
		},
		"legacy to self_managed different key forces replace": {
			state: map[string]string{
				"region":                     "us-central1",
				"name":                       "my-cert",
				"certificate":                "cert-a",
				"private_key":                "key-a",
				"self_managed.#":             "1",
				"self_managed.0.certificate": "cert-a",
				"self_managed.0.private_key": "",
			},
			config: map[string]interface{}{
				"region": "us-central1",
				"name":   "my-cert",
				"self_managed": []interface{}{
					map[string]interface{}{
						"certificate": "cert-a",
						"private_key": "key-b",
					},
				},
			},
			expectEmpty:  false,
			expectNewRes: true,
		},
		"self_managed to legacy same key is noop": {
			state: map[string]string{
				"region":                     "us-central1",
				"name":                       "my-cert",
				"certificate":                "cert-a",
				"private_key":                "",
				"self_managed.#":             "1",
				"self_managed.0.certificate": "cert-a",
				"self_managed.0.private_key": "key-a",
			},
			config: map[string]interface{}{
				"region":      "us-central1",
				"name":        "my-cert",
				"certificate": "cert-a",
				"private_key": "key-a",
			},
			expectEmpty:  true,
			expectNewRes: false,
		},
		"self_managed to legacy different key forces replace": {
			state: map[string]string{
				"region":                     "us-central1",
				"name":                       "my-cert",
				"certificate":                "cert-a",
				"private_key":                "",
				"self_managed.#":             "1",
				"self_managed.0.certificate": "cert-a",
				"self_managed.0.private_key": "key-a",
			},
			config: map[string]interface{}{
				"region":      "us-central1",
				"name":        "my-cert",
				"certificate": "cert-a",
				"private_key": "key-b",
			},
			expectEmpty:  false,
			expectNewRes: true,
		},
		"new resource with self_managed is not suppressed": {
			state: nil,
			config: map[string]interface{}{
				"region": "us-central1",
				"name":   "my-cert",
				"self_managed": []interface{}{
					map[string]interface{}{
						"certificate": "cert-a",
						"private_key": "key-a",
					},
				},
			},
			expectEmpty:  false,
			expectNewRes: true,
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			var state *sdkterraform.InstanceState
			if tc.state != nil {
				attrs := map[string]string{
					"subject_alternative_names.#": "0",
				}
				for k, v := range tc.state {
					attrs[k] = v
				}
				state = &sdkterraform.InstanceState{
					ID:         "projects/p/regions/us-central1/sslCertificates/my-cert",
					Attributes: attrs,
				}
			}
			cfg := sdkterraform.NewResourceConfigRaw(tc.config)
			smVal := cty.ListValEmpty(cty.EmptyObject)
			if smRaw, ok := tc.config["self_managed"]; ok {
				if smList, ok := smRaw.([]interface{}); ok && len(smList) > 0 {
					smVal = cty.ListVal([]cty.Value{cty.EmptyObjectVal})
				}
			}
			cfg.CtyValue = cty.ObjectVal(map[string]cty.Value{
				"self_managed": smVal,
			})
			diff, err := schema.InternalMap(res.Schema).Diff(context.Background(), state, cfg, nil, nil, true)
			if err != nil {
				t.Fatalf("Diff() error = %v", err)
			}
			if got := diff.Empty(); got != tc.expectEmpty {
				t.Errorf("diff.Empty() = %v, want %v; diff = %#v", got, tc.expectEmpty, diff.Attributes)
			}
			if got := diff.RequiresNew(); got != tc.expectNewRes {
				t.Errorf("diff.RequiresNew() = %v, want %v; diff = %#v", got, tc.expectNewRes, diff.Attributes)
			}
		})
	}
}
