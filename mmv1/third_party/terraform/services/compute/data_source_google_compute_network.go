package compute

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// ComputeNetworkApiVersion is currently only used by the
// google_compute_network and google_compute_networks data sources and should
// be moved up to google_compute_network when that resource migrates to IBV.
const ComputeNetworkApiVersion = "2026-11-01"

func DataSourceGoogleComputeNetwork() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceGoogleComputeNetworkRead,

		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
			},

			"description": {
				Type:     schema.TypeString,
				Computed: true,
			},

			"network_id": {
				Type:     schema.TypeInt,
				Computed: true,
			},

			// Deprecated in favor of network_id
			"numeric_id": {
				Type:       schema.TypeString,
				Computed:   true,
				Deprecated: "`numeric_id` is deprecated and will be removed in a future major release. Use `network_id` instead.",
			},

			"gateway_ipv4": {
				Type:     schema.TypeString,
				Computed: true,
			},

			"internal_ipv6_range": {
				Type:     schema.TypeString,
				Computed: true,
			},

			"network_profile": {
				Type:     schema.TypeString,
				Optional: true,
			},

			"self_link": {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
			},

			"project": {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
			},

			"subnetworks_self_links": {
				Type:     schema.TypeList,
				Computed: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
			},

			"peerings": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The network peerings configured on this network, including peerings not managed by Terraform.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `Name of the peering.`,
						},
						"network": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The URI of the peer network.`,
						},
						"state": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `State for the peering, either ACTIVE or INACTIVE.`,
						},
						"state_details": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `Details about the current state of the peering.`,
						},
						"export_custom_routes": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: `Whether custom routes are exported to the peer network.`,
						},
						"import_custom_routes": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: `Whether custom routes are imported from the peer network.`,
						},
						"export_subnet_routes_with_public_ip": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: `Whether subnet routes with public IP ranges are exported to the peer network.`,
						},
						"import_subnet_routes_with_public_ip": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: `Whether subnet routes with public IP ranges are imported from the peer network.`,
						},
						"stack_type": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `Which IP version(s) of traffic and routes are exchanged with the peer network, either IPV4_ONLY or IPV4_IPV6.`,
						},
						"update_strategy": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The update strategy of the peering, either INDEPENDENT or CONSENSUS.`,
						},
					},
				},
			},
		},
	}
}

func flattenDataSourceComputeNetworkPeerings(v interface{}, d *schema.ResourceData, config *transport_tpg.Config) []map[string]interface{} {
	raw, ok := v.([]interface{})
	if !ok {
		return nil
	}
	peerings := make([]map[string]interface{}, 0, len(raw))
	for _, p := range raw {
		peering, ok := p.(map[string]interface{})
		if !ok {
			continue
		}
		peerings = append(peerings, map[string]interface{}{
			"name":                                peering["name"],
			"network":                             peering["network"],
			"state":                               peering["state"],
			"state_details":                       peering["stateDetails"],
			"export_custom_routes":                peering["exportCustomRoutes"],
			"import_custom_routes":                peering["importCustomRoutes"],
			"export_subnet_routes_with_public_ip": peering["exportSubnetRoutesWithPublicIp"],
			"import_subnet_routes_with_public_ip": peering["importSubnetRoutesWithPublicIp"],
			"stack_type":                          flattenNetworkPeeringStackType(peering["stackType"], d, config),
			"update_strategy":                     flattenNetworkPeeringUpdateStrategy(peering["updateStrategy"], d, config),
		})
	}
	return peerings
}

func dataSourceGoogleComputeNetworkRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	var project, name string

	if v, ok := d.GetOk("self_link"); ok {
		// Parse project and name from the self_link.
		// Network self_links have the form:
		// https://www.googleapis.com/compute/v1/projects/{project}/global/networks/{name}
		// or a partial path like projects/{project}/global/networks/{name}
		selfLink := v.(string)
		nameFromLink := tpgresource.GetResourceNameFromSelfLink(selfLink)
		if nameFromLink == "" {
			return fmt.Errorf("invalid self_link %q: could not extract network name", selfLink)
		}
		name = nameFromLink

		// Extract project from self_link
		parts := strings.Split(selfLink, "/")
		for i, part := range parts {
			if part == "projects" && i+1 < len(parts) {
				project = parts[i+1]
				break
			}
		}
		if project == "" {
			// Fall back to provider project
			project, err = tpgresource.GetProject(d, config)
			if err != nil {
				return err
			}
		}
	} else if v, ok := d.GetOk("name"); ok {
		name = v.(string)
		project, err = tpgresource.GetProject(d, config)
		if err != nil {
			return err
		}
	} else {
		return fmt.Errorf("must provide either `self_link` or `name`")
	}

	id := fmt.Sprintf("projects/%s/global/networks/%s", project, name)

	url := fmt.Sprintf("%sprojects/%s/global/networks/%s", transport_tpg.VersionedUrl(Product, config), project, name)
	network, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:     config,
		Method:     "GET",
		Project:    project,
		RawURL:     url,
		UserAgent:  userAgent,
		ApiVersion: ComputeNetworkApiVersion,
	})
	if err != nil {
		return transport_tpg.HandleDataSourceNotFoundError(err, d, fmt.Sprintf("Network Not Found : %s", name), id)
	}
	if err := d.Set("name", network["name"]); err != nil {
		return fmt.Errorf("Error setting name: %s", err)
	}
	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %s", err)
	}
	// Note the API casing: gatewayIPv4 but internalIpv6Range.
	if err := d.Set("gateway_ipv4", network["gatewayIPv4"]); err != nil {
		return fmt.Errorf("Error setting gateway_ipv4: %s", err)
	}
	if err := d.Set("internal_ipv6_range", network["internalIpv6Range"]); err != nil {
		return fmt.Errorf("Error setting internal_ipv6_range: %s", err)
	}
	if err := d.Set("network_profile", network["networkProfile"]); err != nil {
		return fmt.Errorf("Error setting network_profile: %s", err)
	}
	if err := d.Set("self_link", network["selfLink"]); err != nil {
		return fmt.Errorf("Error setting self_link: %s", err)
	}
	if err := d.Set("description", network["description"]); err != nil {
		return fmt.Errorf("Error setting description: %s", err)
	}
	// The API returns the uint64 id as a JSON string.
	idStr, _ := network["id"].(string)
	if idStr == "" {
		idStr = "0"
	}
	networkId, err := tpgresource.StringToFixed64(idStr)
	if err != nil {
		return fmt.Errorf("Error parsing network_id %q: %s", idStr, err)
	}
	if err := d.Set("network_id", networkId); err != nil {
		return fmt.Errorf("Error setting network_id: %s", err)
	}
	// numeric_id keeps the raw API value, matching the google_compute_network resource.
	if err := d.Set("numeric_id", idStr); err != nil {
		return fmt.Errorf("Error setting numeric_id: %s", err)
	}
	if err := d.Set("subnetworks_self_links", network["subnetworks"]); err != nil {
		return fmt.Errorf("Error setting subnetworks_self_links: %s", err)
	}
	if err := d.Set("peerings", flattenDataSourceComputeNetworkPeerings(network["peerings"], d, config)); err != nil {
		return fmt.Errorf("Error setting peerings: %s", err)
	}
	d.SetId(id)
	return nil
}

func init() {
	registry.Schema{
		Name:        "google_compute_network",
		ProductName: "compute",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceGoogleComputeNetwork(),
	}.Register()
}
