package compute

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// DataSourceGoogleComputeInterconnects returns the schema of the google_compute_interconnects data source.
func DataSourceGoogleComputeInterconnects() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceGoogleComputeInterconnectsRead,

		Schema: map[string]*schema.Schema{
			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The ID of the project whose interconnects are listed. If it is not provided, the provider project is used.`,
			},
			"interconnects": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The interconnects of the project.`,
				Elem:        &schema.Resource{Schema: dataSourceGoogleComputeInterconnectsItemSchema()},
			},
		},
	}
}

// dataSourceGoogleComputeInterconnectsItemSchema returns the schema of one interconnect of the list, built from google_compute_interconnect.
func dataSourceGoogleComputeInterconnectsItemSchema() map[string]*schema.Schema {
	interconnectSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceComputeInterconnect().Schema)
	// These fields are left out: project repeats the argument, and the API returns neither deletion_policy nor params.
	tpgresource.DeleteFieldsFromSchema(interconnectSchema, "project", "deletion_policy", "params")
	// A nested block gets no id from the SDK, so the id of the resource is added by hand, as in google_kms_crypto_keys.
	interconnectSchema["id"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Description: `An identifier for the interconnect with format projects/{{project}}/global/interconnects/{{name}}.`,
	}
	return interconnectSchema
}

// dataSourceGoogleComputeInterconnectsRead lists every interconnect of the project and maps each one the way the google_compute_interconnect resource reads it.
func dataSourceGoogleComputeInterconnectsRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	billingProject := project
	// err == nil indicates that the billing_project value was found
	if bp, err := tpgresource.GetBillingProject(d, config); err == nil {
		billingProject = bp
	}

	id := fmt.Sprintf("projects/%s/global/interconnects", project)
	url := transport_tpg.BaseUrl(Product, config) + id

	interconnectSchema := dataSourceGoogleComputeInterconnectsItemSchema()
	interconnects := make([]map[string]interface{}, 0)
	// ListPages follows the pages and hands over each interconnect as the data of a google_compute_interconnect resource.
	err = transport_tpg.ListPages(transport_tpg.ListPagesOptions{
		Config:         config,
		TempData:       ResourceComputeInterconnect().Data(&terraform.InstanceState{}),
		Resource:       ResourceComputeInterconnect(),
		ListURL:        url,
		BillingProject: billingProject,
		UserAgent:      userAgent,
		ItemName:       "items",
		Flattener: func(res map[string]interface{}, rd *schema.ResourceData, config *transport_tpg.Config) error {
			if err := ResourceComputeInterconnectFlatten(rd, config, res, config, project, userAgent, billingProject, url, nil); err != nil {
				return err
			}
			// A data source has no configuration, so labels and terraform_labels hold every label, as in the other data sources.
			return tpgresource.SetDataSourceLabels(rd)
		},
		Callback: func(rd *schema.ResourceData) error {
			interconnect := make(map[string]interface{}, len(interconnectSchema))
			for key := range interconnectSchema {
				if key == "id" {
					// This is the id format of a google_compute_interconnect resource.
					interconnect[key] = fmt.Sprintf("%s/%s", id, rd.Get("name"))
				} else {
					interconnect[key] = rd.Get(key)
				}
			}
			interconnects = append(interconnects, interconnect)
			return nil
		},
	})
	if err != nil {
		return fmt.Errorf("Error retrieving list of interconnects: %w", err)
	}

	if err := d.Set("interconnects", interconnects); err != nil {
		return fmt.Errorf("Error setting interconnects: %w", err)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %w", err)
	}

	d.SetId(id)

	return nil
}

func init() {
	registry.Schema{
		Name:        "google_compute_interconnects",
		ProductName: "compute",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceGoogleComputeInterconnects(),
	}.Register()
}
