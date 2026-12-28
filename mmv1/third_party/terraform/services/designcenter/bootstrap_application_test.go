package designcenter_test

import (
	"fmt"
	"log"
	"strings"
	"testing"
	"time"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

const (
	bootstrapDesignCenterIAMBaseURL               = "https://iam.googleapis.com/v1/"
	bootstrapDesignCenterCRMBaseURL               = "https://cloudresourcemanager.googleapis.com/v1/"
	bootstrapDesignCenterDeployerAccountID        = "tf-bootstrap-dc-deployer"
	bootstrapDesignCenterConnectedAppTemplateID   = "tf-bootstrap-connected-app-template"
	bootstrapDesignCenterConnectedAppConnectionID = "tf-bootstrap-connection"
	bootstrapDesignCenterSharedAppTemplateID      = "tf-bootstrap-shared-app-template"
	bootstrapDesignCenterAppCompositeTemplateID   = "tf-bootstrap-app-composite-template"
	bootstrapDesignCenterServiceAccountUserRole   = "roles/iam.serviceAccountUser"
	// There is no operation to wait on for an IAM grant, so wait this long
	// after granting the Design Center service agent a role.
	bootstrapDesignCenterIAMPropagationWait = 2 * time.Minute
)

// BootstrapDesignCenterApplicationServiceAccount ensures a service account
// that Application Design Center can deploy applications with exists in the
// bootstrapped project, and returns its resource name
// (projects/{project}/serviceAccounts/{email}).
//
// The API checks that both the caller and the Design Center service agent can
// act as an application's service account, so the service agent is granted
// roles/iam.serviceAccountUser on it. The API rejects default Compute Engine
// and App Engine service accounts, so a dedicated one is created.
func BootstrapDesignCenterApplicationServiceAccount(t *testing.T) string {
	t.Helper()

	project := BootstrapDesignCenterProject(t)
	// The Design Center service agent is provisioned when the bootstrap Space
	// is first created, and must exist before it can be granted a role.
	BootstrapDesignCenterSpace(t)
	email := fmt.Sprintf("%s@%s.iam.gserviceaccount.com", bootstrapDesignCenterDeployerAccountID, project)
	name := fmt.Sprintf("projects/%s/serviceAccounts/%s", project, email)
	return bootstrapDesignCenterOnce(t, name, name, func(config *transport_tpg.Config) string {
		_, err := designCenterBootstrapRequest(config, project, "GET", bootstrapDesignCenterIAMBaseURL+name, nil)
		if err != nil {
			if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
				t.Fatalf("Bootstrapping failed. Error getting service account %s: %s", name, err)
			}
			_, err = designCenterBootstrapRequest(config, project, "POST", fmt.Sprintf("%sprojects/%s/serviceAccounts", bootstrapDesignCenterIAMBaseURL, project), map[string]interface{}{
				"accountId": bootstrapDesignCenterDeployerAccountID,
				"serviceAccount": map[string]interface{}{
					"displayName": "Bootstrap Design Center deployer",
				},
			})
			if err != nil && !transport_tpg.IsGoogleApiErrorWithCode(err, 409) {
				t.Fatalf("Bootstrapping failed. Error creating service account %s: %s", name, err)
			}
		}

		res, err := designCenterBootstrapRequest(config, project, "GET", bootstrapDesignCenterCRMBaseURL+"projects/"+project, nil)
		if err != nil {
			t.Fatalf("Bootstrapping failed. Error getting project %s: %s", project, err)
		}
		projectNumber, _ := res["projectNumber"].(string)
		if projectNumber == "" {
			t.Fatalf("Bootstrapping failed. Project %s has no projectNumber: %v", project, res)
		}
		member := fmt.Sprintf("serviceAccount:service-%s@gcp-sa-designcenter.iam.gserviceaccount.com", projectNumber)
		if ensureDesignCenterServiceAccountIAMMember(t, config, project, name, bootstrapDesignCenterServiceAccountUserRole, member) {
			log.Printf("[DEBUG] Waiting %s for the %s grant to %s on %s to propagate", bootstrapDesignCenterIAMPropagationWait, bootstrapDesignCenterServiceAccountUserRole, member, name)
			time.Sleep(bootstrapDesignCenterIAMPropagationWait)
		}
		return name
	})
}

// ensureDesignCenterServiceAccountIAMMember grants role to member on the
// service account called name unless it already has it, and reports whether
// it changed the policy.
func ensureDesignCenterServiceAccountIAMMember(t *testing.T, config *transport_tpg.Config, project, name, role, member string) bool {
	t.Helper()

	// A new service account can briefly be missing from IAM reads.
	policy, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    bootstrapDesignCenterIAMBaseURL + name + ":getIamPolicy",
		UserAgent: config.UserAgent,
		Body:      map[string]interface{}{},
		Timeout:   5 * time.Minute,
		ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{
			isDesignCenterBootstrapRetryableError,
			func(err error) (bool, string) {
				if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
					return true, "Waiting for the new service account to propagate"
				}
				return false, ""
			},
		},
	})
	if err != nil {
		t.Fatalf("Bootstrapping failed. Error getting the IAM policy of %s: %s", name, err)
	}
	bindings, _ := policy["bindings"].([]interface{})
	for _, b := range bindings {
		binding, _ := b.(map[string]interface{})
		if binding["role"] != role {
			continue
		}
		members, _ := binding["members"].([]interface{})
		for _, m := range members {
			if m == member {
				return false
			}
		}
	}
	policy["bindings"] = append(bindings, map[string]interface{}{
		"role":    role,
		"members": []interface{}{member},
	})
	if _, err := designCenterBootstrapRequest(config, project, "POST", bootstrapDesignCenterIAMBaseURL+name+":setIamPolicy", map[string]interface{}{"policy": policy}); err != nil {
		t.Fatalf("Bootstrapping failed. Error granting %s to %s on %s: %s", role, member, name, err)
	}
	return true
}

// BootstrapDesignCenterConnectedApplicationTemplateRevisionURI ensures an
// ApplicationTemplate with a source Component, a destination Component and a
// Connection between them exists inside the bootstrapped Space, commits it,
// and returns the full revision URI. Applications created from it have
// connection_configs.
//
// It uses its own ApplicationTemplate, because the shared one may already
// have a revision that was committed without a Connection.
func BootstrapDesignCenterConnectedApplicationTemplateRevisionURI(t *testing.T) string {
	t.Helper()

	project, space := bootstrapDesignCenterSpaceName(t)
	appTemplate := space + "/applicationTemplates/" + bootstrapDesignCenterConnectedAppTemplateID
	revision := appTemplate + "/revisions/r-1"
	return bootstrapDesignCenterOnce(t, revision, revision, func(config *transport_tpg.Config) string {
		_, err := designCenterBootstrapRequest(config, project, "GET", bootstrapDesignCenterBaseURL+revision, nil)
		if err == nil {
			return revision
		}
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting Design Center application template revision %s: %s", revision, err)
		}

		ensureDesignCenterResource(t, config, project, appTemplate, "applicationTemplateId", false, map[string]interface{}{
			"displayName": "Bootstrap Connected Application Template",
			"description": "Bootstrapped for Terraform acceptance tests",
		})
		source := appTemplate + "/components/" + bootstrapDesignCenterComponentID
		destination := appTemplate + "/components/" + bootstrapDesignCenterDestComponentID
		ensureDesignCenterResource(t, config, project, source, "componentId", false, map[string]interface{}{
			"displayName":               "Bootstrap Source Component",
			"sharedTemplateRevisionUri": bootstrapDesignCenterCloudRunTemplateURI,
		})
		ensureDesignCenterResource(t, config, project, destination, "componentId", false, map[string]interface{}{
			"displayName":               "Bootstrap Destination Component",
			"sharedTemplateRevisionUri": bootstrapDesignCenterCloudSQLTemplateURI,
		})
		ensureDesignCenterResource(t, config, project, source+"/connections/"+bootstrapDesignCenterConnectedAppConnectionID, "connectionId", false, map[string]interface{}{
			"destinationComponentUri": destination,
		})

		res, err := designCenterBootstrapRequest(config, project, "POST", bootstrapDesignCenterBaseURL+appTemplate+":commit", map[string]interface{}{})
		if err != nil {
			t.Fatalf("Bootstrapping failed. Error committing Design Center application template %s: %s", appTemplate, err)
		}
		waitForDesignCenterBootstrapOperation(t, config, project, bootstrapDesignCenterBaseURL, res)
		if name, _ := res["name"].(string); strings.Contains(name, "/revisions/") {
			return name
		}
		return revision
	})
}

// BootstrapDesignCenterConnectedSourceComponentURI returns the full URI of the
// source Component of the connected ApplicationTemplate.
func BootstrapDesignCenterConnectedSourceComponentURI(t *testing.T) string {
	t.Helper()

	return bootstrapDesignCenterConnectedAppTemplateName(t) + "/components/" + bootstrapDesignCenterComponentID
}

// BootstrapDesignCenterConnectedDestinationComponentURI returns the full URI of
// the destination Component of the connected ApplicationTemplate.
func BootstrapDesignCenterConnectedDestinationComponentURI(t *testing.T) string {
	t.Helper()

	return bootstrapDesignCenterConnectedAppTemplateName(t) + "/components/" + bootstrapDesignCenterDestComponentID
}

// BootstrapDesignCenterConnectedConnectionURI returns the full URI of the
// Connection of the connected ApplicationTemplate.
func BootstrapDesignCenterConnectedConnectionURI(t *testing.T) string {
	t.Helper()

	return BootstrapDesignCenterConnectedSourceComponentURI(t) + "/connections/" + bootstrapDesignCenterConnectedAppConnectionID
}

// bootstrapDesignCenterConnectedAppTemplateName ensures the connected
// ApplicationTemplate and its revision exist, and returns its full name.
func bootstrapDesignCenterConnectedAppTemplateName(t *testing.T) string {
	t.Helper()

	BootstrapDesignCenterConnectedApplicationTemplateRevisionURI(t)
	_, space := bootstrapDesignCenterSpaceName(t)
	return space + "/applicationTemplates/" + bootstrapDesignCenterConnectedAppTemplateID
}

// BootstrapDesignCenterApplicationCatalog ensures the shared Catalog exists in
// the bootstrapped Space, cleans up any leftover Share from interrupted test
// runs (only one Share is allowed per Catalog), and returns its catalog_id.
func BootstrapDesignCenterApplicationCatalog(t *testing.T) string {
	t.Helper()

	project, space := bootstrapDesignCenterSpaceName(t)
	catalogID := BootstrapDesignCenterCatalog(t)
	catalog := space + "/catalogs/" + catalogID
	return bootstrapDesignCenterOnce(t, catalog+"/application-shares-cleanup", catalogID, func(config *transport_tpg.Config) string {
		cleanupDesignCenterResources(t, config, project, catalog+"/shares", false)
		return catalogID
	})
}

// BootstrapDesignCenterSharedSourceAppTemplateRevision1URI ensures a dedicated
// ApplicationTemplate has committed revisions r-1 and r-2 and returns the full
// URI of r-1.
func BootstrapDesignCenterSharedSourceAppTemplateRevision1URI(t *testing.T) string {
	t.Helper()

	return bootstrapDesignCenterSharedSourceAppTemplate(t) + "/revisions/r-1"
}

// BootstrapDesignCenterSharedSourceAppTemplateRevision2URI ensures a dedicated
// ApplicationTemplate has committed revisions r-1 and r-2 and returns the full
// URI of r-2.
func BootstrapDesignCenterSharedSourceAppTemplateRevision2URI(t *testing.T) string {
	t.Helper()

	return bootstrapDesignCenterSharedSourceAppTemplate(t) + "/revisions/r-2"
}

// bootstrapDesignCenterSharedSourceAppTemplate ensures a dedicated
// ApplicationTemplate with two distinct committed revisions (r-1 and r-2,
// differing in component parameters) exists in the bootstrapped Space and
// returns the template's full resource name.
func bootstrapDesignCenterSharedSourceAppTemplate(t *testing.T) string {
	t.Helper()

	project, space := bootstrapDesignCenterSpaceName(t)
	appTemplate := space + "/applicationTemplates/" + bootstrapDesignCenterSharedAppTemplateID
	rev1 := appTemplate + "/revisions/r-1"
	rev2 := appTemplate + "/revisions/r-2"
	return bootstrapDesignCenterOnce(t, rev2, appTemplate, func(config *transport_tpg.Config) string {
		if _, err := designCenterBootstrapRequest(config, project, "GET", bootstrapDesignCenterBaseURL+rev2, nil); err == nil {
			return appTemplate
		} else if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting Design Center application template revision %s: %s", rev2, err)
		}

		ensureDesignCenterResource(t, config, project, appTemplate, "applicationTemplateId", false, map[string]interface{}{
			"displayName": "Bootstrap Shared Source Application Template",
			"description": "Bootstrapped for Terraform acceptance tests",
		})
		component := appTemplate + "/components/" + bootstrapDesignCenterComponentID
		ensureDesignCenterResource(t, config, project, component, "componentId", false, map[string]interface{}{
			"displayName":               "Bootstrap Shared Source Component",
			"sharedTemplateRevisionUri": bootstrapDesignCenterCloudRunTemplateURI,
			"parameters": []map[string]interface{}{
				{
					"key":   "service_name",
					"value": "rev1-service",
				},
			},
		})

		if _, err := designCenterBootstrapRequest(config, project, "GET", bootstrapDesignCenterBaseURL+rev1, nil); err != nil {
			if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
				t.Fatalf("Bootstrapping failed. Error getting Design Center application template revision %s: %s", rev1, err)
			}
			res, err := designCenterBootstrapRequest(config, project, "POST", bootstrapDesignCenterBaseURL+appTemplate+":commit", map[string]interface{}{})
			if err != nil {
				t.Fatalf("Bootstrapping failed. Error committing Design Center application template %s for r-1: %s", appTemplate, err)
			}
			waitForDesignCenterBootstrapOperation(t, config, project, bootstrapDesignCenterBaseURL, res)
		}

		_, err := designCenterBootstrapRequest(config, project, "PATCH", bootstrapDesignCenterBaseURL+component+"?updateMask=parameters", map[string]interface{}{
			"parameters": []map[string]interface{}{
				{
					"key":   "service_name",
					"value": "rev2-service",
				},
			},
		})
		if err != nil {
			t.Fatalf("Bootstrapping failed. Error updating Design Center component %s before r-2 commit: %s", component, err)
		}

		res, err := designCenterBootstrapRequest(config, project, "POST", bootstrapDesignCenterBaseURL+appTemplate+":commit", map[string]interface{}{})
		if err != nil {
			t.Fatalf("Bootstrapping failed. Error committing Design Center application template %s for r-2: %s", appTemplate, err)
		}
		waitForDesignCenterBootstrapOperation(t, config, project, bootstrapDesignCenterBaseURL, res)
		return appTemplate
	})
}

// BootstrapDesignCenterCompositeApplicationTemplateRevisionURI ensures a
// COMPOSITE ApplicationTemplate with a native Component exists inside the
// bootstrapped Space, commits it, and returns the full revision URI.
// Applications created from it support component_parameters.application_info.
func BootstrapDesignCenterCompositeApplicationTemplateRevisionURI(t *testing.T) string {
	t.Helper()

	project, space := bootstrapDesignCenterSpaceName(t)
	appTemplate := space + "/applicationTemplates/" + bootstrapDesignCenterAppCompositeTemplateID
	revision := appTemplate + "/revisions/r-1"
	return bootstrapDesignCenterOnce(t, revision, revision, func(config *transport_tpg.Config) string {
		_, err := designCenterBootstrapRequest(config, project, "GET", bootstrapDesignCenterBaseURL+revision, nil)
		if err == nil {
			return revision
		}
		if !transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			t.Fatalf("Bootstrapping failed. Error getting Design Center composite application template revision %s: %s", revision, err)
		}

		ensureDesignCenterResource(t, config, project, appTemplate, "applicationTemplateId", false, map[string]interface{}{
			"displayName":     "Bootstrap Composite Application Template",
			"description":     "Bootstrapped for Terraform acceptance tests",
			"compositionType": "COMPOSITE",
		})
		ensureDesignCenterResource(t, config, project, appTemplate+"/components/"+bootstrapDesignCenterComponentID, "componentId", false, map[string]interface{}{
			"displayName":               "Bootstrap Composite Component",
			"sharedTemplateRevisionUri": bootstrapDesignCenterCloudRunTemplateURI,
		})

		res, err := designCenterBootstrapRequest(config, project, "POST", bootstrapDesignCenterBaseURL+appTemplate+":commit", map[string]interface{}{})
		if err != nil {
			t.Fatalf("Bootstrapping failed. Error committing Design Center composite application template %s: %s", appTemplate, err)
		}
		waitForDesignCenterBootstrapOperation(t, config, project, bootstrapDesignCenterBaseURL, res)
		if name, _ := res["name"].(string); strings.Contains(name, "/revisions/") {
			return name
		}
		return revision
	})
}

// BootstrapDesignCenterCompositeComponentURI returns the full URI of the
// Component inside the bootstrapped COMPOSITE ApplicationTemplate.
func BootstrapDesignCenterCompositeComponentURI(t *testing.T) string {
	t.Helper()

	BootstrapDesignCenterCompositeApplicationTemplateRevisionURI(t)
	_, space := bootstrapDesignCenterSpaceName(t)
	return space + "/applicationTemplates/" + bootstrapDesignCenterAppCompositeTemplateID + "/components/" + bootstrapDesignCenterComponentID
}
