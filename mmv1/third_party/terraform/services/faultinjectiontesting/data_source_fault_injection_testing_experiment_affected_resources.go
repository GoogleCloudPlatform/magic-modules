package faultinjectiontesting

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceFaultInjectionTestingExperimentAffectedResources() *schema.Resource {
	return &schema.Resource{
		Read: dataSourceFaultInjectionTestingExperimentAffectedResourcesRead,
		Schema: map[string]*schema.Schema{
			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The ID of the project in which the resource belongs. If it is not provided, the provider project is used.`,
			},
			"location": {
				Type:        schema.TypeString,
				Required:    true,
				Description: `The location of the experiment, for example us-central1.`,
			},
			"experiment_id": {
				Type:        schema.TypeString,
				Required:    true,
				Description: `The ID of the experiment from which to list affected resources.`,
			},
			"filter": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: `A filter expression to restrict the affected resources returned. Follows AIP-160 and supports all fields.`,
			},
			"affected_resources": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The list of affected resources from the specified experiment.`,
				Elem:        faultInjectionTestingListResourceElemSchema("affected resource"),
			},
		},
	}
}

func dataSourceFaultInjectionTestingExperimentAffectedResourcesRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	baseURL, err := tpgresource.ReplaceVars(d, config, transport_tpg.BaseUrl(Product, config)+"projects/{{project}}/locations/{{location}}/experiments/{{experiment_id}}/affectedResources")
	if err != nil {
		return err
	}

	filter, hasFilter := d.GetOk("filter")
	if hasFilter {
		baseURL, err = transport_tpg.AddQueryParams(baseURL, map[string]string{"filter": filter.(string)})
		if err != nil {
			return err
		}
	}

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return fmt.Errorf("error fetching project for ExperimentAffectedResources: %w", err)
	}
	billingProject := project
	if bp, err := tpgresource.GetBillingProject(d, config); err == nil {
		billingProject = bp
	}

	id, err := tpgresource.ReplaceVars(d, config, "projects/{{project}}/locations/{{location}}/experiments/{{experiment_id}}/affectedResources")
	if err != nil {
		return fmt.Errorf("error constructing id: %w", err)
	}
	if hasFilter {
		id += "/filter=" + filter.(string)
	}

	allResources := make([]interface{}, 0)
	token := ""
	for {
		reqURL := baseURL
		if token != "" {
			reqURL, err = transport_tpg.AddQueryParams(reqURL, map[string]string{"pageToken": token})
			if err != nil {
				return err
			}
		}
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:               config,
			Method:               "GET",
			Project:              billingProject,
			RawURL:               reqURL,
			UserAgent:            userAgent,
			Timeout:              d.Timeout(schema.TimeoutRead),
			ErrorRetryPredicates: []transport_tpg.RetryErrorPredicateFunc{transport_tpg.Is429RetryableQuotaError},
		})
		if err != nil {
			return transport_tpg.HandleListGoogleApiError(err, reqURL)
		}
		if items, ok := res["affectedResources"].([]interface{}); ok {
			allResources = append(allResources, items...)
		}
		nextToken, _ := res["nextPageToken"].(string)
		if nextToken == "" || nextToken == token {
			break
		}
		token = nextToken
	}

	if err := d.Set("affected_resources", flattenFaultInjectionTestingListResources(allResources)); err != nil {
		return fmt.Errorf("error setting affected_resources: %w", err)
	}
	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("error setting project: %w", err)
	}

	d.SetId(id)

	return nil
}

func init() {
	registry.Schema{
		Name:        "google_fault_injection_testing_experiment_affected_resources",
		ProductName: "faultinjectiontesting",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceFaultInjectionTestingExperimentAffectedResources(),
	}.Register()
}
