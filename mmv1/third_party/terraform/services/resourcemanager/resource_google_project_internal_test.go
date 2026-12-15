package resourcemanager

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"google.golang.org/api/cloudresourcemanager/v1"
)

func TestPopulateGoogleProjectResourceData_DoesNotCopyAllLabelsToTerraformLabelsWhenUnset(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceGoogleProject().Schema, map[string]interface{}{
		"project_id": "example-project",
		"name":       "Example Project",
	})

	project := &cloudresourcemanager.Project{
		ProjectNumber: 123456789,
		Name:          "Example Project",
		Labels: map[string]string{
			"firebase":     "enabled",
			"earth-engine": "",
		},
	}

	if err := populateGoogleProjectResourceData(d, project, "example-project", &transport_tpg.Config{}); err != nil {
		t.Fatalf("populateGoogleProjectResourceData() returned error: %v", err)
	}

	if got := d.Get("labels").(map[string]interface{}); len(got) != 0 {
		t.Fatalf("expected labels to remain empty when unset in config, got %#v", got)
	}

	if got := d.Get("terraform_labels").(map[string]interface{}); len(got) != 0 {
		t.Fatalf("expected terraform_labels to remain empty when unset in config, got %#v", got)
	}

	if got := d.Get("effective_labels").(map[string]interface{}); !reflect.DeepEqual(got, map[string]interface{}{
		"firebase":     "enabled",
		"earth-engine": "",
	}) {
		t.Fatalf("expected effective_labels to contain all project labels, got %#v", got)
	}
}

func TestPopulateGoogleProjectResourceData_ComputedFields(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceGoogleProject().Schema, map[string]interface{}{
		"project_id": "example-project",
		"name":       "Example Project",
	})

	project := &cloudresourcemanager.Project{
		ProjectNumber:          123456789,
		Name:                   "Example Project",
		CreateTime:             "2026-01-02T03:04:05.678Z",
		LifecycleState:         "ACTIVE",
		ConfiguredCapabilities: []string{"folders/123/capabilities/app-management"},
		IsManagementProject:    true,
		ManagementType:         "HUB",
	}

	if err := populateGoogleProjectResourceData(d, project, "example-project", &transport_tpg.Config{}); err != nil {
		t.Fatalf("populateGoogleProjectResourceData() returned error: %v", err)
	}

	if got := d.Get("create_time").(string); got != "2026-01-02T03:04:05.678Z" {
		t.Fatalf("expected create_time %q, got %q", "2026-01-02T03:04:05.678Z", got)
	}
	if got := d.Get("lifecycle_state").(string); got != "ACTIVE" {
		t.Fatalf("expected lifecycle_state %q, got %q", "ACTIVE", got)
	}
	if got := d.Get("configured_capabilities").([]interface{}); !reflect.DeepEqual(got, []interface{}{"folders/123/capabilities/app-management"}) {
		t.Fatalf("expected configured_capabilities [folders/123/capabilities/app-management], got %#v", got)
	}
	if got := d.Get("is_management_project").(bool); !got {
		t.Fatalf("expected is_management_project to be true, got false")
	}
	if got := d.Get("management_type").(string); got != "HUB" {
		t.Fatalf("expected management_type %q, got %q", "HUB", got)
	}
}

func TestPopulateGoogleProjectResourceData_ComputedFieldsUnset(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceGoogleProject().Schema, map[string]interface{}{
		"project_id": "example-project",
		"name":       "Example Project",
	})

	project := &cloudresourcemanager.Project{
		ProjectNumber:  987654321,
		Name:           "Example Project",
		CreateTime:     "2026-01-02T03:04:05.678Z",
		LifecycleState: "ACTIVE",
	}

	if err := populateGoogleProjectResourceData(d, project, "example-project", &transport_tpg.Config{}); err != nil {
		t.Fatalf("populateGoogleProjectResourceData() returned error: %v", err)
	}

	if got := d.Get("number").(string); got != "987654321" {
		t.Fatalf("expected number %q, got %q", "987654321", got)
	}
	if got := d.Get("configured_capabilities").([]interface{}); len(got) != 0 {
		t.Fatalf("expected configured_capabilities to be empty, got %#v", got)
	}
	if got := d.Get("is_management_project").(bool); got {
		t.Fatalf("expected is_management_project to be false, got true")
	}
	if got := d.Get("management_type").(string); got != "" {
		t.Fatalf("expected management_type to be empty, got %q", got)
	}
}
