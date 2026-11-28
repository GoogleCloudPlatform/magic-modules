package monitoring

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// DataSourceMonitoringDashboards returns the schema of the google_monitoring_dashboards data source.
func DataSourceMonitoringDashboards() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceMonitoringDashboardsRead,

		Schema: map[string]*schema.Schema{
			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The ID of the project whose dashboards are listed. If it is not provided, the provider project is used.`,
			},
			"dashboards": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The custom dashboards of the project.`,
				Elem:        dataSourceMonitoringDashboardsItem(),
			},
		},
	}
}

// dataSourceMonitoringDashboardsItem returns the schema of one dashboard of the list, which leaves out the content of the dashboard.
func dataSourceMonitoringDashboardsItem() *schema.Resource {
	return &schema.Resource{
		Schema: map[string]*schema.Schema{
			"id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `An identifier for the dashboard, the same value as name. A google_monitoring_dashboard resource has the same id after it creates the dashboard.`,
			},
			"name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The resource name of the dashboard, with format projects/{{project_number}}/dashboards/{{dashboard_id}}.`,
			},
			"display_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The mutable, human-readable name of the dashboard.`,
			},
		},
	}
}

// dataSourceMonitoringDashboardsRead lists every custom dashboard of the project and keeps the name and the display name of each one.
func dataSourceMonitoringDashboardsRead(d *schema.ResourceData, meta interface{}) error {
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

	id := fmt.Sprintf("projects/%s/dashboards", project)
	// Dashboards are served by v1 of the Monitoring API, as in google_monitoring_dashboard.
	url := transport_tpg.BaseUrl(Product, config) + "v1/" + id

	item := dataSourceMonitoringDashboardsItem()
	dashboards := make([]map[string]interface{}, 0)
	// ListPages follows the pages and hands over each dashboard as the data of one item of the list.
	err = transport_tpg.ListPages(transport_tpg.ListPagesOptions{
		Config:         config,
		TempData:       item.Data(&terraform.InstanceState{}),
		Resource:       item,
		ListURL:        url,
		BillingProject: billingProject,
		UserAgent:      userAgent,
		ItemName:       "dashboards",
		Flattener: func(res map[string]interface{}, rd *schema.ResourceData, config *transport_tpg.Config) error {
			if err := rd.Set("name", res["name"]); err != nil {
				return fmt.Errorf("Error reading Dashboard: %s", err)
			}
			if err := rd.Set("display_name", res["displayName"]); err != nil {
				return fmt.Errorf("Error reading Dashboard: %s", err)
			}
			return nil
		},
		Callback: func(rd *schema.ResourceData) error {
			dashboards = append(dashboards, map[string]interface{}{
				// The id of a google_monitoring_dashboard is its name.
				"id":           rd.Get("name"),
				"name":         rd.Get("name"),
				"display_name": rd.Get("display_name"),
			})
			return nil
		},
	})
	if err != nil {
		return fmt.Errorf("Error retrieving list of dashboards: %w", err)
	}

	if err := d.Set("dashboards", dashboards); err != nil {
		return fmt.Errorf("Error setting dashboards: %w", err)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %w", err)
	}

	d.SetId(id)

	return nil
}

func init() {
	registry.Schema{
		Name:        "google_monitoring_dashboards",
		ProductName: "monitoring",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceMonitoringDashboards(),
	}.Register()
}
