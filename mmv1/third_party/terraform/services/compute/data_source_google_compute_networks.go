package compute

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceGoogleComputeNetworks() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceGoogleComputeNetworksRead,

		Schema: map[string]*schema.Schema{

			"self_link": {
				Type:     schema.TypeString,
				Computed: true,
			},

			"project": {
				Type:     schema.TypeString,
				Optional: true,
			},

			"networks": {
				Type:     schema.TypeList,
				Computed: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
			},
		},
	}
}

func dataSourceGoogleComputeNetworksRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%sprojects/%s/global/networks", transport_tpg.VersionedUrl(Product, config), project)
	networkList, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:     config,
		Method:     "GET",
		Project:    project,
		RawURL:     url,
		UserAgent:  userAgent,
		ApiVersion: computeDataSourceApiVersion,
	})
	if err != nil {
		return transport_tpg.HandleNotFoundError(err, d, fmt.Sprintf("Network Not Found : %s", project))
	}

	var networks []string
	if rawItems, ok := networkList["items"].([]interface{}); ok {
		networks = make([]string, len(rawItems))
		for i, raw := range rawItems {
			network, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			networks[i], _ = network["name"].(string)
		}
	}

	if err := d.Set("networks", networks); err != nil {
		return fmt.Errorf("Error setting the network names: %s", err)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting the network names: %s", err)
	}

	selfLink, _ := networkList["selfLink"].(string)
	if err := d.Set("self_link", selfLink); err != nil {
		return fmt.Errorf("Error setting self_link: %s", err)
	}

	d.SetId(fmt.Sprintf("projects/%s/global/networks", project))
	return nil
}

func init() {
	registry.Schema{
		Name:        "google_compute_networks",
		ProductName: "compute",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceGoogleComputeNetworks(),
	}.Register()
}
