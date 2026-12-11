package faultinjectiontesting

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceFaultInjectionTestingValidation() *schema.Resource {
	dsSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceFaultInjectionTestingValidation().Schema)
	tpgresource.DeleteFieldsFromSchema(dsSchema, "tags")
	tpgresource.AddRequiredFieldsToSchema(dsSchema, "location", "validation_id")
	tpgresource.AddOptionalFieldsToSchema(dsSchema, "project")

	return &schema.Resource{
		Read:   dataSourceFaultInjectionTestingValidationRead,
		Schema: dsSchema,
	}
}

func dataSourceFaultInjectionTestingValidationRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)

	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/locations/{{location}}/validations/{{validation_id}}")
	if err != nil {
		return fmt.Errorf("error constructing id: %w", err)
	}
	d.SetId(id)
	err = resourceFaultInjectionTestingValidationRead(d, meta)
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
		Name:        "google_fault_injection_testing_validation",
		ProductName: "faultinjectiontesting",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceFaultInjectionTestingValidation(),
	}.Register()
}
