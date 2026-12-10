// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0

package dialogflow_test

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/dialogflow"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

var (
	bootstrapDialogflowKBMu    sync.Mutex
	bootstrapDialogflowKBCache = make(map[string]string)
)

func dialogflowEndpointURL(config *transport_tpg.Config, location, path string) string {
	url := fmt.Sprintf("%s%s", transport_tpg.BaseUrl(dialogflow.Product, config), path)
	universeDomain := config.UniverseDomain
	if universeDomain != "" && universeDomain != "googleapis.com" {
		url = strings.Replace(url, "googleapis.com", universeDomain, 1)
	}
	if strings.HasPrefix(url, "https://dialogflow") && location != "" && location != "global" {
		url = strings.Replace(url, "https://dialogflow", fmt.Sprintf("https://%s-dialogflow", location), 1)
	}
	return url
}

// BootstrapDialogflowKnowledgeBase creates a Dialogflow KnowledgeBase for the
// duration of test t in the given location and returns its short ID.
//
// Bootstrapping via the Dialogflow API is necessary because a parent
// KnowledgeBase must exist before creating a google_dialogflow_document, and
// no google_dialogflow_knowledge_base Terraform resource exists in the provider
// yet. The result is cached per (t.Name(), location) so multi-step acceptance
// tests reuse the same KnowledgeBase across steps, and deleted via t.Cleanup
// when the test ends.
func BootstrapDialogflowKnowledgeBase(t *testing.T, location string) string {
	t.Helper()

	if os.Getenv("TF_ACC") == "" || (os.Getenv("VCR_PATH") != "" && os.Getenv("VCR_MODE") == "REPLAYING") {
		return "example-knowledge-base-id"
	}

	config := transport_tpg.BootstrapConfig(t)
	if config == nil {
		return ""
	}

	cacheKey := t.Name() + "|" + location

	bootstrapDialogflowKBMu.Lock()
	defer bootstrapDialogflowKBMu.Unlock()

	if kbID, ok := bootstrapDialogflowKBCache[cacheKey]; ok {
		return kbID
	}

	project := envvar.GetTestProjectFromEnv()
	billingProject := project
	if config.BillingProject != "" {
		billingProject = config.BillingProject
	}

	bootstrapConfig := *config
	if override := os.Getenv("USER_PROJECT_OVERRIDE"); override != "" {
		if b, err := strconv.ParseBool(override); err == nil {
			bootstrapConfig.UserProjectOverride = b
		}
	}

	createURL := dialogflowEndpointURL(&bootstrapConfig, location, fmt.Sprintf("projects/%s/locations/%s/knowledgeBases", project, location))
	displayName := fmt.Sprintf("tf-test-kb-%d", time.Now().UnixNano())
	log.Printf("[DEBUG] Creating bootstrapped Dialogflow KnowledgeBase %q in %s/%s", displayName, project, location)

	res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    &bootstrapConfig,
		Method:    "POST",
		Project:   billingProject,
		RawURL:    createURL,
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"displayName": displayName,
		},
	})
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error creating Dialogflow KnowledgeBase in %s/%s: %s", project, location, err)
	}

	kbName, ok := res["name"].(string)
	if !ok || kbName == "" {
		t.Fatalf("Bootstrapping failed. Dialogflow KnowledgeBase response missing name: %#v", res)
	}

	kbID := tpgresource.GetResourceNameFromSelfLink(kbName)
	bootstrapDialogflowKBCache[cacheKey] = kbID

	t.Cleanup(func() {
		bootstrapDialogflowKBMu.Lock()
		delete(bootstrapDialogflowKBCache, cacheKey)
		bootstrapDialogflowKBMu.Unlock()

		deleteURL := dialogflowEndpointURL(&bootstrapConfig, location, fmt.Sprintf("%s?force=true", kbName))
		log.Printf("[DEBUG] Deleting bootstrapped Dialogflow KnowledgeBase %s", kbName)
		if _, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    &bootstrapConfig,
			Method:    "DELETE",
			Project:   billingProject,
			RawURL:    deleteURL,
			UserAgent: config.UserAgent,
		}); err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			log.Printf("[WARN] Failed to clean up bootstrapped Dialogflow KnowledgeBase %s: %s", kbName, err)
		}
	})

	return kbID
}
