// Copyright 2026 Google Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package identityplatform_test

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	rmClient "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager/client"
	"github.com/hashicorp/terraform-provider-google/google/services/serviceusage"
	"github.com/hashicorp/terraform-provider-google/google/tpgiamresource"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	cloudresourcemanager "google.golang.org/api/cloudresourcemanager/v1"
)

var (
	identityPlatformServiceAgentMu   sync.Mutex
	identityPlatformServiceAgentDone = map[string]bool{}
)

// BootstrapIdentityPlatformServiceAgent ensures the Identity Toolkit service
// identity exists in the test project and holds roles/identitytoolkit.serviceAgent
// (required for reCAPTCHA Enterprise BYOK key validation), then returns the
// project ID.
func BootstrapIdentityPlatformServiceAgent(t *testing.T) string {
	t.Helper()

	projectID := envvar.GetTestProjectFromEnv()
	if os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING" {
		return projectID
	}

	identityPlatformServiceAgentMu.Lock()
	defer identityPlatformServiceAgentMu.Unlock()
	if identityPlatformServiceAgentDone[projectID] {
		return projectID
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		t.Fatal("Could not bootstrap config for Identity Platform service agent.")
	}

	rmService := rmClient.NewClient(config, config.UserAgent)
	project, err := rmService.Projects.Get(projectID).Do()
	if err != nil {
		t.Fatalf("Error getting project %q: %s", projectID, err)
	}

	genURL := fmt.Sprintf(
		"https://serviceusage.googleapis.com/v1beta1/projects/%d/services/identitytoolkit.googleapis.com:generateServiceIdentity",
		project.ProjectNumber,
	)
	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   projectID,
		RawURL:    genURL,
		UserAgent: config.UserAgent,
		Timeout:   2 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Error generating identitytoolkit service identity in %q: %s", projectID, err)
	}
	if err := serviceusage.ServiceUsageOperationWaitTime(
		config, op, projectID, "Generating identitytoolkit service identity", config.UserAgent, 2*time.Minute,
	); err != nil {
		t.Fatalf("Error waiting for identitytoolkit service identity in %q: %s", projectID, err)
	}

	member := fmt.Sprintf("serviceAccount:service-%d@gcp-sa-identitytoolkit.iam.gserviceaccount.com", project.ProjectNumber)
	ensureIdentityPlatformProjectIamMember(t, rmService, projectID, member, "roles/identitytoolkit.serviceAgent")

	identityPlatformServiceAgentDone[projectID] = true
	return projectID
}

func ensureIdentityPlatformProjectIamMember(t *testing.T, client *cloudresourcemanager.Service, projectID, member, role string) {
	t.Helper()

	desired := []*cloudresourcemanager.Binding{
		{
			Role:    role,
			Members: []string{member},
		},
	}

	deadline := time.Now().Add(3 * time.Minute)
	backoff := 2 * time.Second
	for {
		policy, err := client.Projects.GetIamPolicy(projectID, &cloudresourcemanager.GetIamPolicyRequest{}).Do()
		if err != nil {
			if transport_tpg.IsGoogleApiErrorWithCode(err, 429) && time.Now().Before(deadline) {
				acctest.Sleep(backoff)
				if backoff < 30*time.Second {
					backoff *= 2
				}
				continue
			}
			t.Fatalf("Error reading IAM policy for project %q: %s", projectID, err)
		}

		merged := tpgiamresource.MergeBindings(append(policy.Bindings, desired...))
		if tpgiamresource.CompareBindings(policy.Bindings, merged) {
			return
		}

		policy.Bindings = merged
		_, err = client.Projects.SetIamPolicy(projectID, &cloudresourcemanager.SetIamPolicyRequest{Policy: policy}).Do()
		if err == nil {
			log.Printf("[DEBUG] Waiting for %s IAM binding to propagate on project %q", member, projectID)
			acctest.Sleep(3 * time.Minute)
			return
		}

		retryable := tpgresource.IsConflictError(err) ||
			transport_tpg.IsGoogleApiErrorWithCode(err, 429) ||
			(transport_tpg.IsGoogleApiErrorWithCode(err, 400) && strings.Contains(err.Error(), "does not exist"))
		if retryable && time.Now().Before(deadline) {
			log.Printf("[DEBUG] Retrying IAM binding for %s on project %q: %v", member, projectID, err)
			acctest.Sleep(backoff)
			if backoff < 15*time.Second {
				backoff *= 2
			}
			continue
		}
		t.Fatalf("Error setting IAM policy for project %q: %s", projectID, err)
	}
}
