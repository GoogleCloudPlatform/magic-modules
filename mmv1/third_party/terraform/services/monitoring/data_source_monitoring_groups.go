package monitoring

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// DataSourceMonitoringGroups returns the schema of the google_monitoring_groups data source.
func DataSourceMonitoringGroups() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceMonitoringGroupsRead,

		Schema: map[string]*schema.Schema{
			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The ID of the project whose groups are listed. If it is not provided, the provider project is used.`,
			},
			"groups": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The groups of the project, subgroups included.`,
				Elem:        &schema.Resource{Schema: dataSourceMonitoringGroupsItemSchema()},
			},
		},
	}
}

// dataSourceMonitoringGroupsItemSchema returns the schema of one group of the list, built from google_monitoring_group.
func dataSourceMonitoringGroupsItemSchema() map[string]*schema.Schema {
	groupSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceMonitoringGroup().Schema)
	// These fields are left out: project repeats the argument, and deletion_policy is a setting of the resource that the API never returns.
	tpgresource.DeleteFieldsFromSchema(groupSchema, "project", "deletion_policy")
	// A nested block gets no id from the SDK, so the id of the resource is added by hand, as in google_kms_crypto_keys.
	groupSchema["id"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Description: `An identifier for the group with format projects/{{project}}/groups/{{group_id}}, the same value as name.`,
	}
	return groupSchema
}

// dataSourceMonitoringGroupsRead lists every group of the project and maps each one the way the google_monitoring_group resource reads it.
func dataSourceMonitoringGroupsRead(d *schema.ResourceData, meta interface{}) error {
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

	id := fmt.Sprintf("projects/%s/groups", project)
	url := transport_tpg.BaseUrl(Product, config) + "v3/" + id

	groupSchema := dataSourceMonitoringGroupsItemSchema()
	groups := make([]map[string]interface{}, 0)
	// ListPages follows the pages and hands over each group as the data of a google_monitoring_group resource.
	err = transport_tpg.ListPages(transport_tpg.ListPagesOptions{
		Config:         config,
		TempData:       ResourceMonitoringGroup().Data(&terraform.InstanceState{}),
		Resource:       ResourceMonitoringGroup(),
		ListURL:        url,
		BillingProject: billingProject,
		UserAgent:      userAgent,
		// The API returns the list under the singular key group, as collection_url_key in Group.yaml records.
		ItemName: "group",
		Flattener: func(res map[string]interface{}, rd *schema.ResourceData, config *transport_tpg.Config) error {
			return ResourceMonitoringGroupFlatten(rd, config, res, config, project, userAgent, billingProject, url, nil)
		},
		Callback: func(rd *schema.ResourceData) error {
			group := make(map[string]interface{}, len(groupSchema))
			for key := range groupSchema {
				if key == "id" {
					// The id of a google_monitoring_group is its name.
					group[key] = rd.Get("name")
				} else {
					group[key] = rd.Get(key)
				}
			}
			groups = append(groups, group)
			return nil
		},
	})
	if err != nil {
		return fmt.Errorf("Error retrieving list of groups: %w", err)
	}

	if err := d.Set("groups", groups); err != nil {
		return fmt.Errorf("Error setting groups: %w", err)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %w", err)
	}

	d.SetId(id)

	return nil
}

func init() {
	registry.Schema{
		Name:        "google_monitoring_groups",
		ProductName: "monitoring",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceMonitoringGroups(),
	}.Register()
}
