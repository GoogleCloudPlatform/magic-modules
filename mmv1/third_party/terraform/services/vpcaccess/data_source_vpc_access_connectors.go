package vpcaccess

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// DataSourceVPCAccessConnectors returns the schema of the google_vpc_access_connectors data source.
func DataSourceVPCAccessConnectors() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceVPCAccessConnectorsRead,

		Schema: map[string]*schema.Schema{
			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The ID of the project whose connectors are listed. If it is not provided, the provider project is used.`,
			},
			"region": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: `The region whose connectors are listed, as a name or a self link. If it is not provided, the connectors of every region are listed, and the provider region is not used.`,
			},
			"connectors": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The connectors of the project, sorted by region.`,
				Elem:        &schema.Resource{Schema: dataSourceVPCAccessConnectorsItemSchema()},
			},
		},
	}
}

// dataSourceVPCAccessConnectorsItemSchema returns the schema of one connector of the list, built from google_vpc_access_connector.
func dataSourceVPCAccessConnectorsItemSchema() map[string]*schema.Schema {
	connectorSchema := tpgresource.DatasourceSchemaFromResourceSchema(ResourceVPCAccessConnector().Schema)
	// These fields are left out: project repeats the argument, and deletion_policy is a setting of the resource that the API never returns.
	tpgresource.DeleteFieldsFromSchema(connectorSchema, "project", "deletion_policy")
	// The description of the resource names the provider region as the default, which does not apply to a listed connector.
	connectorSchema["region"].Description = `The region of the connector.`
	// A nested block gets no id from the SDK, so the id of the resource is added by hand, as in google_kms_crypto_keys.
	connectorSchema["id"] = &schema.Schema{
		Type:        schema.TypeString,
		Computed:    true,
		Description: `An identifier for the connector with format projects/{{project}}/locations/{{region}}/connectors/{{name}}.`,
	}
	return connectorSchema
}

// dataSourceVPCAccessConnectorsRead lists the connectors of one region, or of every region when none is given, and maps each one the way the google_vpc_access_connector resource reads it.
func dataSourceVPCAccessConnectorsRead(d *schema.ResourceData, meta interface{}) error {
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

	// Only the region argument selects a region: the provider region is not used, so leaving it out lists every region.
	var regions []string
	id := fmt.Sprintf("projects/%s/locations/-/connectors", project)
	if region, ok := d.GetOk("region"); ok {
		regions = []string{tpgresource.GetResourceNameFromSelfLink(region.(string))}
		id = fmt.Sprintf("projects/%s/locations/%s/connectors", project, regions[0])
	} else {
		regions, err = dataSourceVPCAccessConnectorsRegions(config, project, billingProject, userAgent)
		if err != nil {
			return err
		}
	}

	connectorSchema := dataSourceVPCAccessConnectorsItemSchema()
	connectors := make([]map[string]interface{}, 0)
	// The API lists one region per request, so every region is read in turn.
	for _, region := range regions {
		url := transport_tpg.BaseUrl(Product, config) + fmt.Sprintf("projects/%s/locations/%s/connectors", project, region)
		// ListPages follows the pages and hands over each connector as the data of a google_vpc_access_connector resource.
		err = transport_tpg.ListPages(transport_tpg.ListPagesOptions{
			Config:         config,
			TempData:       ResourceVPCAccessConnector().Data(&terraform.InstanceState{}),
			Resource:       ResourceVPCAccessConnector(),
			ListURL:        url,
			BillingProject: billingProject,
			UserAgent:      userAgent,
			ItemName:       "connectors",
			Flattener: func(res map[string]interface{}, rd *schema.ResourceData, config *transport_tpg.Config) error {
				if err := ResourceVPCAccessConnectorFlatten(rd, config, res, config, project, userAgent, billingProject, url, nil); err != nil {
					return err
				}
				// The API returns the region only inside the name, projects/{project}/locations/{region}/connectors/{name}, which the resource keeps as self_link.
				name, _ := res["name"].(string)
				parts := strings.Split(name, "/")
				if len(parts) != 6 || parts[2] != "locations" || parts[4] != "connectors" {
					return fmt.Errorf("unexpected connector name %q", name)
				}
				if err := rd.Set("self_link", name); err != nil {
					return err
				}
				return rd.Set("region", parts[3])
			},
			Callback: func(rd *schema.ResourceData) error {
				connector := make(map[string]interface{}, len(connectorSchema))
				for key := range connectorSchema {
					if key == "id" {
						// This is the id format of a google_vpc_access_connector resource.
						connector[key] = fmt.Sprintf("projects/%s/locations/%s/connectors/%s", project, rd.Get("region"), rd.Get("name"))
					} else {
						connector[key] = rd.Get(key)
					}
				}
				connectors = append(connectors, connector)
				return nil
			},
		})
		if err != nil {
			// A region that cannot be read fails the read: otherwise it would look like a region with no connectors.
			return fmt.Errorf("Error retrieving list of connectors: %w", err)
		}
	}

	if err := d.Set("connectors", connectors); err != nil {
		return fmt.Errorf("Error setting connectors: %w", err)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %w", err)
	}

	d.SetId(id)

	return nil
}

// dataSourceVPCAccessConnectorsRegions returns the regions the API reports for the project, sorted by name.
func dataSourceVPCAccessConnectorsRegions(config *transport_tpg.Config, project, billingProject, userAgent string) ([]string, error) {
	// ListPages hands each item over as the data of a resource, and a location is not one, so this resource has no fields.
	location := &schema.Resource{Schema: map[string]*schema.Schema{}}
	regions := make([]string, 0)
	err := transport_tpg.ListPages(transport_tpg.ListPagesOptions{
		Config:         config,
		TempData:       location.Data(&terraform.InstanceState{}),
		Resource:       location,
		ListURL:        transport_tpg.BaseUrl(Product, config) + fmt.Sprintf("projects/%s/locations", project),
		BillingProject: billingProject,
		UserAgent:      userAgent,
		ItemName:       "locations",
		Flattener: func(res map[string]interface{}, _ *schema.ResourceData, _ *transport_tpg.Config) error {
			region, _ := res["locationId"].(string)
			if region == "" {
				return fmt.Errorf("the API returned a location with no locationId: %v", res)
			}
			regions = append(regions, region)
			return nil
		},
		Callback: func(*schema.ResourceData) error { return nil },
	})
	if err != nil {
		return nil, fmt.Errorf("Error retrieving list of regions: %w", err)
	}
	// The locations of a project include the public ones, so an empty answer is an error, not a project with no connectors.
	if len(regions) == 0 {
		return nil, fmt.Errorf("Error retrieving list of regions: the API returned no locations for project %s", project)
	}
	sort.Strings(regions)
	return regions, nil
}

func init() {
	registry.Schema{
		Name:        "google_vpc_access_connectors",
		ProductName: "vpcaccess",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceVPCAccessConnectors(),
	}.Register()
}
