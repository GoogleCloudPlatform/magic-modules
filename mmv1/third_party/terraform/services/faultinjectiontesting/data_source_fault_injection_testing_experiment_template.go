package faultinjectiontesting

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceFaultInjectionTestingExperimentTemplate() *schema.Resource {
	dsSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceFaultInjectionTestingExperimentTemplate().Schema)
	tpgresource.DeleteFieldsFromSchema(dsSchema, "tags")
	tpgresource.AddRequiredFieldsToSchema(dsSchema, "location", "experiment_template_id")
	tpgresource.AddOptionalFieldsToSchema(dsSchema, "project")

	return &schema.Resource{
		Read:   dataSourceFaultInjectionTestingExperimentTemplateRead,
		Schema: dsSchema,
	}
}

func dataSourceFaultInjectionTestingExperimentTemplateRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)

	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/locations/{{location}}/experimentTemplates/{{experiment_template_id}}")
	if err != nil {
		return fmt.Errorf("error constructing id: %w", err)
	}
	d.SetId(id)
	err = resourceFaultInjectionTestingExperimentTemplateRead(d, meta)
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
		Name:        "google_fault_injection_testing_experiment_template",
		ProductName: "faultinjectiontesting",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceFaultInjectionTestingExperimentTemplate(),
	}.Register()
}
