package faulttesting

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceFaultTestingExclusionWindow() *schema.Resource {
	dsSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceFaultTestingExclusionWindow().Schema)
	tpgresource.DeleteFieldsFromSchema(dsSchema, "tags")
	tpgresource.AddRequiredFieldsToSchema(dsSchema, "location", "exclusion_window_id")
	tpgresource.AddOptionalFieldsToSchema(dsSchema, "project")

	return &schema.Resource{
		Read:   dataSourceFaultTestingExclusionWindowRead,
		Schema: dsSchema,
	}
}

func dataSourceFaultTestingExclusionWindowRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)

	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/locations/{{location}}/exclusionWindows/{{exclusion_window_id}}")
	if err != nil {
		return fmt.Errorf("error constructing id: %w", err)
	}
	d.SetId(id)
	err = resourceFaultTestingExclusionWindowRead(d, meta)
	if err != nil {
		return err
	}

	if d.Id() == "" {
		return fmt.Errorf("%s not found", id)
	}
	return nil
}

func init() {
	registry.Schema{
		Name:        "google_fault_testing_exclusion_window",
		ProductName: "faulttesting",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceFaultTestingExclusionWindow(),
	}.Register()
}
