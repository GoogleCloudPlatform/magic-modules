package compute

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// ComputeForwardingRuleApiVersion is currently only used by the
// google_compute_forwarding_rules data source and should be moved up to
// google_compute_forwarding_rule when that resource migrates to IBV.
const ComputeForwardingRuleApiVersion = "2026-11-01"

func DataSourceGoogleComputeForwardingRules() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceGoogleComputeForwardingRulesRead,

		Schema: map[string]*schema.Schema{

			"project": {
				Type:     schema.TypeString,
				Optional: true,
			},

			"region": {
				Type:     schema.TypeString,
				Optional: true,
			},

			"rules": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Resource{
					Schema: tpgresource.DatasourceSchemaFromResourceSchema(ResourceComputeForwardingRule().Schema),
				},
			},
		},
	}
}

func dataSourceGoogleComputeForwardingRulesRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	region, err := tpgresource.GetRegion(d, config)
	if err != nil {
		return err
	}

	id := fmt.Sprintf("projects/%s/regions/%s/forwardingRules", project, region)
	d.SetId(id)

	url, err := tpgresource.ReplaceVars(d, config, transport_tpg.VersionedUrl(Product, config)+"projects/{{project}}/regions/{{region}}/forwardingRules")
	if err != nil {
		return err
	}

	forwardingRulesAggregatedList, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:     config,
		Method:     "GET",
		Project:    project,
		RawURL:     url,
		UserAgent:  userAgent,
		ApiVersion: ComputeForwardingRuleApiVersion,
	})
	if err != nil {
		return transport_tpg.HandleNotFoundError(err, d, fmt.Sprintf("Forwarding Rules Not Found : %s", project))
	}

	items, _ := forwardingRulesAggregatedList["items"].([]interface{})
	forwardingRules := make([]map[string]interface{}, 0, len(items))

	for _, raw := range items {
		rule, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		mappedData := map[string]interface{}{
			"name":                 rule["name"],
			"network":              rule["network"],
			"subnetwork":           rule["subnetwork"],
			"backend_service":      rule["backendService"],
			"ip_address":           rule["IPAddress"],
			"service_name":         rule["serviceName"],
			"service_label":        rule["serviceLabel"],
			"description":          rule["description"],
			"self_link":            rule["selfLink"],
			"labels":               rule["labels"],
			"ports":                rule["ports"],
			"region":               rule["region"],
			"target":               rule["target"],
			"ip_version":           rule["ipVersion"],
			"network_tier":         rule["networkTier"],
			"base_forwarding_rule": rule["baseForwardingRule"],
			"port_range":           rule["portRange"],
		}
		forwardingRules = append(forwardingRules, mappedData)
	}

	if err := d.Set("rules", forwardingRules); err != nil {
		return fmt.Errorf("Error setting the forwarding rules names: %s", err)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting the network names: %s", err)
	}

	if err := d.Set("region", region); err != nil {
		return fmt.Errorf("Error setting the region: %s", err)
	}

	return nil
}

func init() {
	registry.Schema{
		Name:        "google_compute_forwarding_rules",
		ProductName: "compute",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceGoogleComputeForwardingRules(),
	}.Register()
}
