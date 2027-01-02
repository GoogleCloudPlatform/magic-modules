package faulttesting

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceFaultTestingExperiment() *schema.Resource {
	dsSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceFaultTestingExperiment().Schema)
	tpgresource.DeleteFieldsFromSchema(dsSchema, "tags")
	tpgresource.AddRequiredFieldsToSchema(dsSchema, "location", "experiment_id")
	tpgresource.AddOptionalFieldsToSchema(dsSchema, "project")

	return &schema.Resource{
		Read:   dataSourceFaultTestingExperimentRead,
		Schema: dsSchema,
	}
}

func dataSourceFaultTestingExperimentRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)

	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/locations/{{location}}/experiments/{{experiment_id}}")
	if err != nil {
		return fmt.Errorf("error constructing id: %w", err)
	}
	d.SetId(id)
	err = resourceFaultTestingExperimentRead(d, meta)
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
		Name:        "google_fault_testing_experiment",
		ProductName: "faulttesting",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceFaultTestingExperiment(),
	}.Register()
}
