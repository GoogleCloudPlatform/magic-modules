package compute

import (
	"fmt"
	neturl "net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/hashicorp/terraform-provider-google/google/registry"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func DataSourceGoogleComputeMachineType() *schema.Resource {
	return &schema.Resource{
		Read:          dataSourceGoogleComputeMachineTypeRead,
		UseJSONNumber: true,

		Schema: map[string]*schema.Schema{
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotWhiteSpace,
				Description:  `The name of the machine type.`,
			},
			"zone": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The name of the zone for this request.`,
			},
			"project": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: `The ID of the project in which the resource belongs. If it is not provided, the provider project is used.`,
			},
			"accelerators": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `A list of accelerator configurations assigned to this machine type.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"guest_accelerator_type": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The accelerator type resource name, not a full URL, e.g. nvidia-tesla-t4.`,
						},
						"guest_accelerator_count": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: `Number of accelerator cards exposed to the guest.`,
						},
					},
				},
			},
			"architecture": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The architecture of the machine type, either X86_64 or ARM64 when reported by the API. May be empty for legacy machine types.`,
			},
			"bundled_local_ssds": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The configuration of bundled local SSD for the machine type.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"default_interface": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The default disk interface if the interface is not specified.`,
						},
						"partition_count": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: `The number of partitions.`,
						},
					},
				},
			},
			"deprecated": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `The deprecation status associated with this machine type. Only applicable if the machine type is unavailable.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"deleted": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `An optional RFC3339 timestamp on or after which the state of this resource is intended to change to DELETED.`,
						},
						"deprecated": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `An optional RFC3339 timestamp on or after which the state of this resource is intended to change to DEPRECATED.`,
						},
						"obsolete": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `An optional RFC3339 timestamp on or after which the state of this resource is intended to change to OBSOLETE.`,
						},
						"replacement": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The URL of the suggested replacement for a deprecated machine type.`,
						},
						"state": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `The deprecation state of this resource. This can be ACTIVE, DEPRECATED, OBSOLETE, or DELETED.`,
						},
					},
				},
			},
			"description": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `A textual description of the machine type.`,
			},
			"guest_cpus": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: `The number of virtual CPUs that are available to the instance.`,
			},
			"is_shared_cpu": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: `Whether this machine type has a shared CPU.`,
			},
			"maximum_persistent_disks": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: `The maximum persistent disks allowed.`,
			},
			"maximum_persistent_disks_size_gb": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: `The maximum total persistent disks size (GB) allowed.`,
			},
			"memory_mb": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: `The amount of physical memory available to the instance, defined in MB.`,
			},
			"self_link": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The server-defined URL for the machine type.`,
			},
		},
	}
}

func dataSourceGoogleComputeMachineTypeRead(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*transport_tpg.Config)
	userAgent, err := tpgresource.GenerateUserAgentString(d, config.UserAgent)
	if err != nil {
		return err
	}

	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return err
	}

	zone, err := tpgresource.GetZone(d, config)
	if err != nil {
		return err
	}

	name := d.Get("name").(string)
	id := fmt.Sprintf("projects/%s/zones/%s/machineTypes/%s", project, zone, name)
	url := fmt.Sprintf("%sprojects/%s/zones/%s/machineTypes/%s", transport_tpg.BaseUrl(Product, config), neturl.PathEscape(project), neturl.PathEscape(zone), neturl.PathEscape(name))

	res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    url,
		UserAgent: userAgent,
	})
	if err != nil {
		return transport_tpg.HandleDataSourceNotFoundError(err, d, fmt.Sprintf("MachineType %q", name), id)
	}

	if err := d.Set("project", project); err != nil {
		return fmt.Errorf("Error setting project: %w", err)
	}
	if err := d.Set("zone", zone); err != nil {
		return fmt.Errorf("Error setting zone: %w", err)
	}
	if v, ok := res["name"].(string); ok && v != "" {
		if err := d.Set("name", v); err != nil {
			return fmt.Errorf("Error setting name: %w", err)
		}
	}
	if err := d.Set("architecture", res["architecture"]); err != nil {
		return fmt.Errorf("Error setting architecture: %w", err)
	}
	if err := d.Set("description", res["description"]); err != nil {
		return fmt.Errorf("Error setting description: %w", err)
	}
	if err := d.Set("guest_cpus", flattenComputeMachineTypeInt(res["guestCpus"])); err != nil {
		return fmt.Errorf("Error setting guest_cpus: %w", err)
	}
	if err := d.Set("memory_mb", flattenComputeMachineTypeInt(res["memoryMb"])); err != nil {
		return fmt.Errorf("Error setting memory_mb: %w", err)
	}
	if err := d.Set("maximum_persistent_disks", flattenComputeMachineTypeInt(res["maximumPersistentDisks"])); err != nil {
		return fmt.Errorf("Error setting maximum_persistent_disks: %w", err)
	}
	if err := d.Set("maximum_persistent_disks_size_gb", flattenComputeMachineTypeInt(res["maximumPersistentDisksSizeGb"])); err != nil {
		return fmt.Errorf("Error setting maximum_persistent_disks_size_gb: %w", err)
	}
	if err := d.Set("is_shared_cpu", res["isSharedCpu"]); err != nil {
		return fmt.Errorf("Error setting is_shared_cpu: %w", err)
	}
	if err := d.Set("self_link", res["selfLink"]); err != nil {
		return fmt.Errorf("Error setting self_link: %w", err)
	}
	if err := d.Set("accelerators", flattenComputeMachineTypeAccelerators(res["accelerators"])); err != nil {
		return fmt.Errorf("Error setting accelerators: %w", err)
	}
	if err := d.Set("bundled_local_ssds", flattenComputeMachineTypeBundledLocalSsds(res["bundledLocalSsds"])); err != nil {
		return fmt.Errorf("Error setting bundled_local_ssds: %w", err)
	}
	if err := d.Set("deprecated", flattenComputeMachineTypeDeprecated(res["deprecated"])); err != nil {
		return fmt.Errorf("Error setting deprecated: %w", err)
	}

	d.SetId(id)
	return nil
}

func flattenComputeMachineTypeInt(v interface{}) interface{} {
	if strVal, ok := v.(string); ok {
		if intVal, err := tpgresource.StringToFixed64(strVal); err == nil {
			return int(intVal)
		}
	}
	if floatVal, ok := v.(float64); ok {
		return int(floatVal)
	}
	if int64Val, ok := v.(int64); ok {
		return int(int64Val)
	}
	return v
}

func flattenComputeMachineTypeAccelerators(v interface{}) []map[string]interface{} {
	rawAccels, ok := v.([]interface{})
	if !ok || len(rawAccels) == 0 {
		return nil
	}

	accelerators := make([]map[string]interface{}, 0, len(rawAccels))
	for _, rawAccel := range rawAccels {
		a, ok := rawAccel.(map[string]interface{})
		if !ok || len(a) == 0 {
			continue
		}
		accelerators = append(accelerators, map[string]interface{}{
			"guest_accelerator_type":  a["guestAcceleratorType"],
			"guest_accelerator_count": flattenComputeMachineTypeInt(a["guestAcceleratorCount"]),
		})
	}
	return accelerators
}

func flattenComputeMachineTypeBundledLocalSsds(v interface{}) []map[string]interface{} {
	bls, ok := v.(map[string]interface{})
	if !ok || len(bls) == 0 {
		return nil
	}

	return []map[string]interface{}{
		{
			"default_interface": bls["defaultInterface"],
			"partition_count":   flattenComputeMachineTypeInt(bls["partitionCount"]),
		},
	}
}

func flattenComputeMachineTypeDeprecated(v interface{}) []map[string]interface{} {
	dep, ok := v.(map[string]interface{})
	if !ok || len(dep) == 0 {
		return nil
	}

	return []map[string]interface{}{
		{
			"deleted":     dep["deleted"],
			"deprecated":  dep["deprecated"],
			"obsolete":    dep["obsolete"],
			"replacement": dep["replacement"],
			"state":       dep["state"],
		},
	}
}

func init() {
	registry.Schema{
		Name:        "google_compute_machine_type",
		ProductName: "compute",
		Type:        registry.SchemaTypeDataSource,
		Schema:      DataSourceGoogleComputeMachineType(),
	}.Register()
}
