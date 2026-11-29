package compute

import (
	"fmt"
	neturl "net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// DataSourceGoogleComputeSharedVpcServiceProjects returns the schema of the google_compute_shared_vpc_service_projects data source.
func DataSourceGoogleComputeSharedVpcServiceProjects() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceGoogleComputeSharedVpcServiceProjectsRead,

		Schema: map[string]*schema.Schema{
			"host_project": {
				Type:        schema.TypeString,
				Required:    true,
				Description: `The ID of the Shared VPC host project whose service projects are listed.`,
			},
			"service_projects": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The service projects attached to the host project.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The ID of the service project.`,
						},
						"type": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The type of the attached resource, which is PROJECT for a service project.`,
						},
					},
				},
			},
		},
	}
}

// dataSourceGoogleComputeSharedVpcServiceProjectsRead lists every resource attached to the host project, following pages.
func dataSourceGoogleComputeSharedVpcServiceProjectsRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	hostProject := d.Get("host_project").(string)

	billingProject := hostProject
	// err == nil indicates that the billing_project value was found
	if bp, err := tpgresource.GetBillingProject(d, config); err == nil {
		billingProject = bp
	}

	id := fmt.Sprintf("projects/%s/getXpnResources", hostProject)
	// The project is escaped so that a value holding "?" or "#" cannot turn the request into a different one.
	listURL := transport_tpg.BaseUrl(Product, config) + fmt.Sprintf("projects/%s/getXpnResources", neturl.PathEscape(hostProject))

	params := map[string]string{}
	serviceProjects := make([]map[string]interface{}, 0)
	for {
		url, err := transport_tpg.AddQueryParams(listURL, params)
		if err != nil {
			return err
		}

		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   billingProject,
			RawURL:    url,
			UserAgent: userAgent,
		})
		if err != nil {
			return fmt.Errorf("Error retrieving list of service projects: %w", err)
		}

		items, ok := res["resources"].([]interface{})
		// A page with no attached resources has no resources field: anything else that is not a list is an error, not an empty page.
		if !ok && res["resources"] != nil {
			return fmt.Errorf("Error reading list of service projects: expected a list, got %T", res["resources"])
		}
		for _, item := range items {
			attached, ok := item.(map[string]interface{})
			if !ok {
				return fmt.Errorf("Error reading list of service projects: expected an object, got %T", item)
			}
			serviceProjects = append(serviceProjects, map[string]interface{}{
				"id":   attached["id"],
				"type": attached["type"],
			})
		}

		pageToken, _ := res["nextPageToken"].(string)
		if pageToken == "" {
			break
		}
		params["pageToken"] = pageToken
	}

	if err := d.Set("service_projects", serviceProjects); err != nil {
		return fmt.Errorf("Error setting service_projects: %w", err)
	}

	d.SetId(id)

	return nil
}

func init() {
	registry.Schema{
		Name:        "google_compute_shared_vpc_service_projects",
		ProductName: "compute",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceGoogleComputeSharedVpcServiceProjects(),
	}.Register()
}
