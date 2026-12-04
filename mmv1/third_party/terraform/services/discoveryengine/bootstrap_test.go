package discoveryengine_test

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/discoveryengine"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	rmClient "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager/client"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	cloudkms "google.golang.org/api/cloudkms/v1"
)

var bootstrapDiscoveryEngineCmekMu sync.Mutex

// BootstrapDiscoveryEngineCmekKey ensures that a shared KMS key exists in `location`,
// grants the Discovery Engine service agent Encrypter/Decrypter access on that key,
// and ensures an ACTIVE non-default Discovery Engine CmekConfig is registered for it.
//
// A persistent CmekConfig is required because DataStore deletion is asynchronous in the
// backend and prevents deleting a connected CmekConfig immediately during test teardown.
func BootstrapDiscoveryEngineCmekKey(t *testing.T, location, keyShortName, cmekConfigID string) string {
	t.Helper()
	kmsKeyName, _ := bootstrapDiscoveryEngineCmek(t, location, keyShortName, cmekConfigID)
	return kmsKeyName
}

// BootstrapDiscoveryEngineCmekConfig ensures a shared KMS key and ACTIVE non-default
// Discovery Engine CmekConfig exist in `location`, and returns the CmekConfig resource name
// normalized to use the test project ID so VCR recording and replay match.
func BootstrapDiscoveryEngineCmekConfig(t *testing.T, location, keyShortName, cmekConfigID string) string {
	t.Helper()
	_, cmekConfigName := bootstrapDiscoveryEngineCmek(t, location, keyShortName, cmekConfigID)
	return cmekConfigName
}

func normalizeDiscoveryEngineCmekConfigName(name, projectID, fallback string) string {
	if name == "" {
		return fallback
	}
	parts := strings.Split(name, "/")
	if len(parts) >= 2 && parts[0] == "projects" {
		parts[1] = projectID
		return strings.Join(parts, "/")
	}
	return name
}

func bootstrapDiscoveryEngineCmek(t *testing.T, location, keyShortName, cmekConfigID string) (string, string) {
	t.Helper()

	kmsKey := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", location, keyShortName)
	kmsKeyName := kmsKey.CryptoKey.Name
	projectID := envvar.GetTestProjectFromEnv()
	defaultCmekConfigName := fmt.Sprintf("projects/%s/locations/%s/cmekConfigs/%s", projectID, location, cmekConfigID)

	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return kmsKeyName, defaultCmekConfigName
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return "", ""
	}

	bootstrapDiscoveryEngineCmekMu.Lock()
	defer bootstrapDiscoveryEngineCmekMu.Unlock()

	baseURL := strings.ReplaceAll(transport_tpg.BaseUrl(discoveryengine.Product, config), "{{location}}", location)
	listURL := fmt.Sprintf("%sprojects/%s/locations/%s/cmekConfigs", baseURL, projectID, location)
	cmekURL := fmt.Sprintf("%s/%s", listURL, cmekConfigID)

	// Check the deterministic target cmekConfigID first so record and replay
	// consistently use defaultCmekConfigName (project-ID format) instead of a
	// project-number name or an unrelated CmekConfig ID returned by List.
	res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    cmekURL,
		UserAgent: config.UserAgent,
		Timeout:   5 * time.Minute,
	})
	if err == nil {
		state, _ := res["state"].(string)
		switch state {
		case "ACTIVE":
			return kmsKeyName, defaultCmekConfigName
		case "CREATING":
			waitForDiscoveryEngineCmekConfigActive(t, config, projectID, cmekURL)
			return kmsKeyName, defaultCmekConfigName
		case "UNUSABLE", "DELETED":
			log.Printf("[DEBUG] DiscoveryEngine CmekConfig %q is in state %q; re-provisioning", cmekURL, state)
		default:
			t.Fatalf("Bootstrapped DiscoveryEngine CmekConfig %q is in unexpected state %q", cmekURL, state)
		}
	} else if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		t.Fatalf("Error reading DiscoveryEngine CmekConfig %q: %s", cmekURL, err)
	}

	// Fall back to checking if any existing CmekConfig in this location already protects kmsKeyName.
	if listRes, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   projectID,
		RawURL:    listURL,
		UserAgent: config.UserAgent,
		Timeout:   5 * time.Minute,
	}); err == nil {
		if rawConfigs, ok := listRes["cmekConfigs"].([]interface{}); ok {
			for _, raw := range rawConfigs {
				cfg, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				if cfg["kmsKey"] == kmsKeyName {
					state, _ := cfg["state"].(string)
					rawName, _ := cfg["name"].(string)
					normalizedName := normalizeDiscoveryEngineCmekConfigName(rawName, projectID, defaultCmekConfigName)
					if state == "ACTIVE" {
						return kmsKeyName, normalizedName
					}
					if state == "CREATING" && rawName != "" {
						waitForDiscoveryEngineCmekConfigActive(t, config, projectID, fmt.Sprintf("%s%s", baseURL, rawName))
						return kmsKeyName, normalizedName
					}
				}
			}
		}
	}

	rmService := rmClient.NewClient(config, config.UserAgent)
	project, err := rmService.Projects.Get(projectID).Do()
	if err != nil {
		t.Fatalf("Error getting project %q: %s", projectID, err)
	}

	// Best-effort ensure the Discovery Engine service agent exists for the project.
	genIdentityURL := fmt.Sprintf("https://serviceusage.googleapis.com/v1beta1/projects/%d/services/discoveryengine.googleapis.com:generateServiceIdentity", project.ProjectNumber)
	if _, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    genIdentityURL,
		UserAgent: config.UserAgent,
		Timeout:   2 * time.Minute,
	}); err != nil {
		log.Printf("[DEBUG] generateServiceIdentity for discoveryengine returned: %v", err)
	}

	ensureCryptoKeyEncrypterDecrypter(t, config, kmsKeyName, fmt.Sprintf("serviceAccount:service-%d@gcp-sa-discoveryengine.iam.gserviceaccount.com", project.ProjectNumber))

	createURL := fmt.Sprintf("%s?setDefault=false", cmekURL)
	body := map[string]interface{}{
		"kmsKey": kmsKeyName,
	}

	var op map[string]interface{}
	deadline := time.Now().Add(3 * time.Minute)
	for {
		op, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "PATCH",
			Project:   projectID,
			RawURL:    createURL,
			UserAgent: config.UserAgent,
			Body:      body,
			Timeout:   60 * time.Minute,
		})
		if err == nil {
			break
		}
		if time.Now().Before(deadline) && (transport_tpg.IsGoogleApiErrorWithCode(err, 400) || transport_tpg.IsGoogleApiErrorWithCode(err, 403)) {
			log.Printf("[DEBUG] Retrying CmekConfig %q creation while KMS IAM propagates: %v", cmekConfigID, err)
			acctest.Sleep(15 * time.Second)
			continue
		}
		t.Fatalf("Error creating DiscoveryEngine CmekConfig %q: %s", cmekURL, err)
	}

	if err := discoveryengine.DiscoveryEngineOperationWaitTime(
		config, op, projectID, location, "Bootstrapping DiscoveryEngine CmekConfig",
		config.UserAgent, 60*time.Minute,
	); err != nil {
		t.Fatalf("Error waiting for DiscoveryEngine CmekConfig %q provisioning operation: %s", cmekURL, err)
	}

	waitForDiscoveryEngineCmekConfigActive(t, config, projectID, cmekURL)
	return kmsKeyName, defaultCmekConfigName
}

func waitForDiscoveryEngineCmekConfigActive(t *testing.T, config *transport_tpg.Config, projectID, cmekURL string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Minute)
	for {
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   projectID,
			RawURL:    cmekURL,
			UserAgent: config.UserAgent,
			Timeout:   5 * time.Minute,
		})
		if err != nil {
			t.Fatalf("Error polling DiscoveryEngine CmekConfig %q: %s", cmekURL, err)
		}
		state, _ := res["state"].(string)
		if state == "ACTIVE" {
			return
		}
		if state != "CREATING" {
			t.Fatalf("DiscoveryEngine CmekConfig %q entered unexpected state %q while waiting for ACTIVE", cmekURL, state)
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("Timed out waiting for DiscoveryEngine CmekConfig %q to become ACTIVE", cmekURL)
		}
		time.Sleep(15 * time.Second)
	}
}

func ensureCryptoKeyEncrypterDecrypter(t *testing.T, config *transport_tpg.Config, kmsKeyName, member string) {
	t.Helper()
	const role = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
	kmsClient := kms.NewClient(config, config.UserAgent)

	backoff := time.Second
	for {
		policy, err := kmsClient.Projects.Locations.KeyRings.CryptoKeys.GetIamPolicy(kmsKeyName).Do()
		if err != nil {
			t.Fatalf("Error getting IAM policy for KMS key %q: %s", kmsKeyName, err)
		}

		alreadyGranted := false
		foundRole := false
		for _, binding := range policy.Bindings {
			if binding.Role == role {
				foundRole = true
				if slices.Contains(binding.Members, member) {
					alreadyGranted = true
				} else {
					binding.Members = append(binding.Members, member)
				}
				break
			}
		}
		if alreadyGranted {
			return
		}
		if !foundRole {
			policy.Bindings = append(policy.Bindings, &cloudkms.Binding{
				Role:    role,
				Members: []string{member},
			})
		}

		_, err = kmsClient.Projects.Locations.KeyRings.CryptoKeys.SetIamPolicy(kmsKeyName, &cloudkms.SetIamPolicyRequest{
			Policy: policy,
		}).Do()
		if err == nil {
			log.Printf("[DEBUG] Granted %s on %s to %s; waiting 15s for IAM propagation", role, kmsKeyName, member)
			time.Sleep(15 * time.Second)
			return
		}
		if tpgresource.IsConflictError(err) && backoff <= 30*time.Second {
			time.Sleep(backoff)
			backoff *= 2
			continue
		}
		t.Fatalf("Error setting IAM policy on KMS key %q: %s", kmsKeyName, err)
	}
}

func TestNormalizeDiscoveryEngineCmekConfigName(t *testing.T) {
	t.Parallel()
	const fallback = "projects/test-project/locations/us/cmekConfigs/default-id"
	for _, tc := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "project number rewritten to project ID",
			input: "projects/123456789012/locations/us/cmekConfigs/my-cmek",
			want:  "projects/test-project/locations/us/cmekConfigs/my-cmek",
		},
		{
			name:  "project ID unchanged",
			input: "projects/test-project/locations/us/cmekConfigs/my-cmek",
			want:  "projects/test-project/locations/us/cmekConfigs/my-cmek",
		},
		{
			name:  "singleton cmekConfig rewritten",
			input: "projects/123456789012/locations/us/cmekConfig",
			want:  "projects/test-project/locations/us/cmekConfig",
		},
		{
			name:  "empty uses fallback",
			input: "",
			want:  fallback,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeDiscoveryEngineCmekConfigName(tc.input, "test-project", fallback); got != tc.want {
				t.Errorf("normalizeDiscoveryEngineCmekConfigName(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestBootstrapDiscoveryEngineCmekConfigReplay(t *testing.T) {
	t.Setenv("VCR_PATH", t.TempDir())
	t.Setenv("VCR_MODE", "REPLAYING")
	t.Setenv("GOOGLE_PROJECT", "test-project")
	t.Setenv("TF_ACC", "1")
	t.Setenv("GOOGLE_CREDENTIALS", "invalid credentials")

	got := BootstrapDiscoveryEngineCmekConfig(t, "us", "tf-bootstrap-discoveryengine-datastore-key", "tf-bootstrap-discoveryengine-datastore-cmek")
	want := "projects/test-project/locations/us/cmekConfigs/tf-bootstrap-discoveryengine-datastore-cmek"
	if got != want {
		t.Errorf("BootstrapDiscoveryEngineCmekConfig() = %q, want %q", got, want)
	}
}
