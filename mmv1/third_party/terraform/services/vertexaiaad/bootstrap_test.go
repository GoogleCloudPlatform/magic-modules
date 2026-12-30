package vertexaiaad_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	cloudkms "google.golang.org/api/cloudkms/v1"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	"github.com/hashicorp/terraform-provider-google/google/services/observability"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/serviceusage"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const bootstrapVertexAiAadProjectPrefix = "tf-boot-aad-"

var (
	bootstrapVertexAiAadMu    sync.Mutex
	bootstrapVertexAiAadCache = make(map[string]string)
)

func bootstrapVertexAiAadProjectID() string {
	suffix := strings.Replace(envvar.GetTestProjectFromEnv(), "ci-test-project-", "", 1)
	return bootstrapVertexAiAadProjectPrefix + suffix
}

// BootstrapVertexAiAadProject returns a persistent project for the AAD tests,
// creating and setting it up on first use.
//
// The shared CI test projects cannot be used because creating an AAD scope
// links its log bucket via Cloud Logging CreateLink, which fails with an
// internal error in the shared test projects and leaves the scope FAILED
// (same issue as #19991 for google_logging_linked_dataset).
//
// Inline google_project resources are avoided because a fresh project requires
// enabling 3 APIs, generating the aiplatform and observability service agents
// (with IAM propagation waits), and creating a CMEK-backed _Trace bucket
// (other tests rotate the test org's default Observability CMEK key), plus an
// 8-12 minute first-time tenant claim per fresh project. Doing that inline
// would either pollute the user-facing docs samples or force dropping
// sample-based tests.
func BootstrapVertexAiAadProject(t *testing.T) string {
	t.Helper()

	projectID := bootstrapVertexAiAadProjectID()
	if acctest.IsVcrReplaying() {
		return projectID
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	bootstrapVertexAiAadMu.Lock()
	defer bootstrapVertexAiAadMu.Unlock()

	if cached, ok := bootstrapVertexAiAadCache[projectID]; ok {
		return cached
	}

	project := resourcemanager.BootstrapProject(t, bootstrapVertexAiAadProjectPrefix, envvar.GetTestBillingAccountFromEnv(t), []string{
		"aiplatform.googleapis.com",
		"logging.googleapis.com",
		"observability.googleapis.com",
	})
	if project == nil {
		return ""
	}
	key := kms.BootstrapKMSKeyInLocation(t, "us").CryptoKey.Name

	// The Vertex AI service agent needs access to the scope test's CMEK key,
	// and the Cloud Observability service agent to the key of the Cloud Trace
	// bucket below. Both service agents are created on first use, so create
	// them now.
	granted := false
	for _, service := range []string{"aiplatform", "observability"} {
		op, err := bootstrapVertexAiAadRequest(config, project.ProjectId, "POST", fmt.Sprintf("https://serviceusage.googleapis.com/v1beta1/projects/%d/services/%s.googleapis.com:generateServiceIdentity", project.ProjectNumber, service), map[string]interface{}{})
		if err == nil {
			err = serviceusage.ServiceUsageOperationWaitTime(config, op, project.ProjectId, "Creating a service agent", config.UserAgent, 5*time.Minute)
		}
		if err != nil {
			t.Fatalf("Error creating the %s service agent in %s: %s", service, project.ProjectId, err)
		}
		member := fmt.Sprintf("serviceAccount:service-%d@gcp-sa-%s.iam.gserviceaccount.com", project.ProjectNumber, service)
		if bootstrapVertexAiAadKeyAccess(t, config, key, member) {
			granted = true
		}
	}
	if granted {
		acctest.Sleep(3 * time.Minute)
	}

	// A scope's observability_buckets points at the project's Cloud Trace
	// bucket, which a new project doesn't have until it writes a trace. Set
	// its key explicitly, because other tests change the organization's
	// default Cloud Observability key.
	buckets := fmt.Sprintf("%sprojects/%s/locations/us/buckets", transport_tpg.BaseUrl(observability.Product, config), project.ProjectId)
	_, err := bootstrapVertexAiAadRequest(config, project.ProjectId, "GET", buckets+"/_Trace", nil)
	if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
		var op map[string]interface{}
		op, err = bootstrapVertexAiAadRequest(config, project.ProjectId, "POST", buckets+"?bucketId=_Trace", map[string]interface{}{
			"cmekSettings": map[string]interface{}{"kmsKey": key},
		})
		if err == nil {
			err = observability.ObservabilityOperationWaitTime(config, op, project.ProjectId, "Creating the Cloud Trace bucket", config.UserAgent, 10*time.Minute)
		}
	}
	if err != nil {
		t.Fatalf("Error setting up the Cloud Trace bucket in %s: %s", project.ProjectId, err)
	}

	bootstrapVertexAiAadCache[projectID] = project.ProjectId
	return project.ProjectId
}

// bootstrapVertexAiAadKeyAccess grants member encrypt and decrypt
// access to key and reports whether it changed the key's IAM policy.
func bootstrapVertexAiAadKeyAccess(t *testing.T, config *transport_tpg.Config, key, member string) bool {
	t.Helper()

	const role = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
	keys := kms.NewClient(config, config.UserAgent).Projects.Locations.KeyRings.CryptoKeys
	changed := false
	err := transport_tpg.Retry(transport_tpg.RetryOptions{
		RetryFunc: func() error {
			policy, err := keys.GetIamPolicy(key).Do()
			if err != nil {
				return err
			}
			var binding *cloudkms.Binding
			for _, b := range policy.Bindings {
				if b.Role == role && b.Condition == nil {
					binding = b
				}
			}
			if binding == nil {
				binding = &cloudkms.Binding{Role: role}
				policy.Bindings = append(policy.Bindings, binding)
			}
			if slices.Contains(binding.Members, member) {
				return nil
			}
			binding.Members = append(binding.Members, member)
			if _, err := keys.SetIamPolicy(key, &cloudkms.SetIamPolicyRequest{Policy: policy}).Do(); err != nil {
				return err
			}
			changed = true
			return nil
		},
		Timeout: 5 * time.Minute,
		ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{
			func(err error) (bool, string) {
				// IAM rejects a service agent created a few seconds ago as
				// nonexistent.
				if transport_tpg.IsGoogleApiErrorWithCode(err, 400) && strings.Contains(err.Error(), "does not exist") {
					return true, "Waiting for the new service agent"
				}
				if tpgresource.IsConflictError(err) {
					return true, "Concurrent IAM policy change"
				}
				return false, ""
			},
		},
	})
	if err != nil {
		t.Fatalf("Error granting %s access to %s: %s", member, key, err)
	}
	return changed
}

func bootstrapVertexAiAadRequest(config *transport_tpg.Config, project, method, url string, body map[string]interface{}) (map[string]interface{}, error) {
	return transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    method,
		Project:   project,
		RawURL:    url,
		UserAgent: config.UserAgent,
		Body:      body,
		Timeout:   5 * time.Minute,
		ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{
			func(err error) (bool, string) {
				// APIs that were just enabled in a new project can return
				// 403 for a few minutes, and new access to a key can take
				// a while to apply.
				if transport_tpg.IsGoogleApiErrorWithCode(err, 403) {
					return true, "Waiting for the APIs enabled in the AAD test project"
				}
				if transport_tpg.IsGoogleApiErrorWithCode(err, 400) && strings.Contains(err.Error(), "encrypt and decrypt access") {
					return true, "Waiting for access to the CMEK key"
				}
				return false, ""
			},
		},
	})
}
