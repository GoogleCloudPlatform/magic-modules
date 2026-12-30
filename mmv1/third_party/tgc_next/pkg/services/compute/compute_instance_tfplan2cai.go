package compute

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/api/compute/v1"
	"google.golang.org/api/googleapi"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/caiasset"
	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/tfplan2cai/converters/cai"

	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/tpgresource"
	transport_tpg "github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/transport"
)

func ComputeInstanceTfplan2caiConverter() cai.Tfplan2caiConverter {
	return cai.Tfplan2caiConverter{
		Convert: GetComputeInstanceAndDisksCaiObjects,
	}
}

func GetComputeInstanceAndDisksCaiObjects(d tpgresource.TerraformResourceData, config *transport_tpg.Config) ([]caiasset.Asset, error) {
	if instanceAsset, err := GetComputeInstanceCaiObject(d, config); err == nil {
		return []caiasset.Asset{instanceAsset}, nil
	} else {
		return []caiasset.Asset{}, err
	}
}

func GetComputeInstanceCaiObject(d tpgresource.TerraformResourceData, config *transport_tpg.Config) (caiasset.Asset, error) {
	name, err := cai.AssetName(d, config, "//compute.googleapis.com/projects/{{project}}/zones/{{zone}}/instances/{{name}}")
	if err != nil {
		return caiasset.Asset{}, err
	}
	if data, err := GetComputeInstanceData(d, config); err == nil {
		location, _ := tpgresource.GetLocation(d, config)
		return caiasset.Asset{
			Name: name,
			Type: ComputeInstanceAssetType,
			Resource: &caiasset.AssetResource{
				Version:              "v1",
				DiscoveryDocumentURI: "https://www.googleapis.com/discovery/v1/apis/compute/v1/rest",
				DiscoveryName:        "Instance",
				Data:                 data,
				Location:             location,
			},
		}, nil
	} else {
		return caiasset.Asset{}, err
	}
}

func GetComputeInstanceData(d tpgresource.TerraformResourceData, config *transport_tpg.Config) (map[string]interface{}, error) {
	project, err := tpgresource.GetProject(d, config)
	if err != nil {
		return nil, err
	}

	instance, err := expandComputeInstance(project, d, config)
	if err != nil {
		return nil, err
	}

	return cai.JsonMap(instance)
}

func expandComputeInstance(project string, d tpgresource.TerraformResourceData, config *transport_tpg.Config) (*compute.Instance, error) {
	// Get the machine type
	var machineTypeUrl string
	if mt, ok := d.GetOk("machine_type"); ok {
		machineType, err := tpgresource.ParseMachineTypesFieldValue(mt.(string), d, config)
		if err != nil {
			return nil, fmt.Errorf(
				"Error loading machine type: %s",
				err)
		}
		machineTypeUrl = machineType.RelativeLink()
	}

	// Build up the list of disks
	disks := []*compute.AttachedDisk{}
	if _, hasBootDisk := d.GetOk("boot_disk"); hasBootDisk {
		bootDisk, err := expandBootDisk(d, config, project)
		if err != nil {
			return nil, err
		}
		disks = append(disks, bootDisk)
	}

	if _, hasScratchDisk := d.GetOk("scratch_disk"); hasScratchDisk {
		scratchDisks, err := expandScratchDisks(d, config, project)
		if err != nil {
			return nil, err
		}
		disks = append(disks, scratchDisks...)
	}

	attachedDisksCount := d.Get("attached_disk.#").(int)

	for i := 0; i < attachedDisksCount; i++ {
		diskConfig := d.Get(fmt.Sprintf("attached_disk.%d", i)).(map[string]interface{})
		disk, err := expandAttachedDisk(diskConfig, d, config)
		if err != nil {
			return nil, err
		}

		disks = append(disks, disk)
	}

	scheduling, err := expandSchedulingTgc(d.Get("scheduling"))
	if err != nil {
		return nil, fmt.Errorf("error creating scheduling: %s", err)
	}

	params, err := expandParams(d)
	if err != nil {
		return nil, fmt.Errorf("Error creating params: %s", err)
	}

	metadataMap, err := resourceInstanceMetadata(d)
	if err != nil {
		return nil, fmt.Errorf("Error creating metadata: %s", err)
	}

	networkInterfaces, err := expandNetworkInterfacesTgc(d, config)
	if err != nil {
		return nil, fmt.Errorf("Error creating network interfaces: %s", err)
	}

	networkPerformanceConfigMap, err := expandNetworkPerformanceConfig(d, config)
	if err != nil {
		return nil, fmt.Errorf("Error creating network performance config: %s", err)
	}
	var networkPerformanceConfig *compute.NetworkPerformanceConfig
	if networkPerformanceConfigMap != nil {
		networkPerformanceConfig = &compute.NetworkPerformanceConfig{}
		if v, ok := networkPerformanceConfigMap["totalEgressBandwidthTier"].(string); ok {
			networkPerformanceConfig.TotalEgressBandwidthTier = v
		}
	}

	accels, err := expandInstanceGuestAccelerators(d, config)
	if err != nil {
		return nil, fmt.Errorf("Error creating guest accelerators: %s", err)
	}

	reservationAffinity, err := expandReservationAffinityTgc(d)
	if err != nil {
		return nil, fmt.Errorf("Error creating reservation affinity: %s", err)
	}

	instanceEncryptionKeyMap := expandComputeInstanceEncryptionKey(d)
	var instanceEncryptionKey *compute.CustomerEncryptionKey
	if instanceEncryptionKeyMap != nil {
		instanceEncryptionKey = &compute.CustomerEncryptionKey{}
		if v, ok := instanceEncryptionKeyMap["kmsKeyName"].(string); ok {
			instanceEncryptionKey.KmsKeyName = v
		}
		if v, ok := instanceEncryptionKeyMap["sha256"].(string); ok {
			instanceEncryptionKey.Sha256 = v
		}
		if v, ok := instanceEncryptionKeyMap["kmsKeyServiceAccount"].(string); ok {
			instanceEncryptionKey.KmsKeyServiceAccount = v
		}
	}

	tagsMap := resourceInstanceTags(d)
	var tags *compute.Tags
	if tagsMap != nil {
		tags = &compute.Tags{
			Items:       tagsMap["items"].([]string),
			Fingerprint: tagsMap["fingerprint"].(string),
		}
	}

	// Create the instance information
	instance := &compute.Instance{
		CanIpForward:             d.Get("can_ip_forward").(bool),
		Description:              d.Get("description").(string),
		Disks:                    disks,
		MachineType:              machineTypeUrl,
		Name:                     d.Get("name").(string),
		Zone:                     d.Get("zone").(string),
		NetworkInterfaces:        networkInterfaces,
		NetworkPerformanceConfig: networkPerformanceConfig,
		Tags:                     tags,
		Params:                   params,
		Labels:                   tpgresource.ExpandLabels(d),
		GuestAccelerators:        accels,
		MinCpuPlatform:           d.Get("min_cpu_platform").(string),
		Scheduling:               scheduling,
		DeletionProtection:       d.Get("deletion_protection").(bool),
		Hostname:                 d.Get("hostname").(string),
		AdvancedMachineFeatures:  expandAdvancedMachineFeaturesTypedTgcNext(d),
		ResourcePolicies:         tpgresource.ConvertStringArr(d.Get("resource_policies").([]interface{})),
		ReservationAffinity:      reservationAffinity,
		KeyRevocationActionType:  d.Get("key_revocation_action_type").(string),
		InstanceEncryptionKey:    instanceEncryptionKey,
	}
	if serviceAccount := expandServiceAccounts(d.Get("service_account").([]interface{})); len(serviceAccount) > 0 {
		if err := convertViaJSONTgcNext(serviceAccount, &instance.ServiceAccounts); err != nil {
			return nil, fmt.Errorf("Error converting service_accounts: %s", err)
		}
	}
	if metadataMap != nil {
		if err := convertViaJSONTgcNext(metadataMap, &instance.Metadata); err != nil {
			return nil, fmt.Errorf("Error converting metadata: %s", err)
		}
	}
	if cic := expandConfidentialInstanceConfig(d); cic != nil {
		instance.ConfidentialInstanceConfig = &compute.ConfidentialInstanceConfig{
			EnableConfidentialCompute: cic["enableConfidentialCompute"].(bool),
			ConfidentialInstanceType:  cic["confidentialInstanceType"].(string),
		}
	}
	if sicMap := expandShieldedVmConfigs(d); sicMap != nil {
		instance.ShieldedInstanceConfig = &compute.ShieldedInstanceConfig{
			EnableSecureBoot:          sicMap["enableSecureBoot"].(bool),
			EnableVtpm:                sicMap["enableVtpm"].(bool),
			EnableIntegrityMonitoring: sicMap["enableIntegrityMonitoring"].(bool),
			ForceSendFields:           []string{"EnableSecureBoot", "EnableVtpm", "EnableIntegrityMonitoring"},
		}
	}

	if dd := expandDisplayDevice(d); dd != nil {
		enabled, _ := dd["enableDisplay"].(bool)
		instance.DisplayDevice = &compute.DisplayDevice{
			EnableDisplay:   enabled,
			ForceSendFields: []string{"EnableDisplay"},
		}
	}

	if wicMap := expandWorkloadIdentityConfig(d); len(wicMap) > 0 {
		wic := &compute.WorkloadIdentityConfig{}
		if v, ok := wicMap["identity"].(string); ok && v != "" {
			wic.Identity = v
			wic.ForceSendFields = append(wic.ForceSendFields, "Identity")
		}
		if v, ok := wicMap["identityCertificateEnabled"].(bool); ok {
			wic.IdentityCertificateEnabled = v
			wic.ForceSendFields = append(wic.ForceSendFields, "IdentityCertificateEnabled")
		}
		if len(wic.ForceSendFields) > 0 {
			instance.WorkloadIdentityConfig = wic
		}
	}
	return instance, nil
}

func expandAttachedDisk(diskConfig map[string]interface{}, d tpgresource.TerraformResourceData, meta interface{}) (*compute.AttachedDisk, error) {
	config := meta.(*transport_tpg.Config)

	s := diskConfig["source"].(string)
	var sourceLink string
	if strings.Contains(s, "regions/") {
		source, err := tpgresource.ParseRegionDiskFieldValue(s, d, config)
		if err != nil {
			return nil, err
		}
		sourceLink = source.RelativeLink()
	} else {
		source, err := tpgresource.ParseDiskFieldValue(s, d, config)
		if err != nil {
			return nil, err
		}
		sourceLink = source.RelativeLink()
	}

	disk := &compute.AttachedDisk{
		Source: fmt.Sprintf("https://www.googleapis.com/compute/v1/%s", sourceLink),
	}

	if v, ok := diskConfig["mode"]; ok {
		disk.Mode = v.(string)
	}

	if v, ok := diskConfig["device_name"]; ok {
		disk.DeviceName = v.(string)
	}

	keyValue, keyOk := diskConfig["disk_encryption_key_raw"]
	if keyOk {
		if keyValue != "" {
			disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
				RawKey: keyValue.(string),
			}
		}
	}

	keyValue, keyOk = diskConfig["disk_encryption_key_rsa"]
	if keyOk {
		if keyValue != "" {
			disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
				RsaEncryptedKey: keyValue.(string),
			}
		}
	}

	kmsValue, kmsOk := diskConfig["kms_key_self_link"]
	if kmsOk {
		if keyOk && keyValue != "" && kmsValue != "" {
			return nil, errors.New("Only one of kms_key_self_link and disk_encryption_key_raw can be set")
		}
		if kmsValue != "" {
			disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
				KmsKeyName: kmsValue.(string),
			}
		}
	}

	kmsServiceAccount, kmsServiceAccountOk := diskConfig["disk_encryption_service_account"]
	if kmsServiceAccountOk {
		if kmsServiceAccount != "" {
			if disk.DiskEncryptionKey == nil {
				disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
					KmsKeyServiceAccount: kmsServiceAccount.(string),
				}
			}
			disk.DiskEncryptionKey.KmsKeyServiceAccount = kmsServiceAccount.(string)
		}
	}
	return disk, nil
}

// See comment on expandInstanceTemplateGuestAccelerators regarding why this
// code is duplicated.
func expandInstanceGuestAccelerators(d tpgresource.TerraformResourceData, config *transport_tpg.Config) ([]*compute.AcceleratorConfig, error) {
	configs, ok := d.GetOk("guest_accelerator")
	if !ok {
		return nil, nil
	}
	accels := configs.([]interface{})
	guestAccelerators := make([]*compute.AcceleratorConfig, 0, len(accels))
	for _, raw := range accels {
		data := raw.(map[string]interface{})
		if data["count"].(int) == 0 {
			continue
		}
		at, err := tpgresource.ParseAcceleratorFieldValue(data["type"].(string), d, config)
		if err != nil {
			return nil, fmt.Errorf("cannot parse accelerator type: %v", err)
		}
		guestAccelerators = append(guestAccelerators, &compute.AcceleratorConfig{
			AcceleratorCount: int64(data["count"].(int)),
			AcceleratorType:  at.RelativeLink(),
		})
	}

	return guestAccelerators, nil
}

func expandParams(d tpgresource.TerraformResourceData) (*compute.InstanceParams, error) {
	if _, ok := d.GetOk("params.0.resource_manager_tags"); ok {
		params := &compute.InstanceParams{
			ResourceManagerTags: tpgresource.ExpandStringMap(d, "params.0.resource_manager_tags"),
		}
		return params, nil
	}

	return nil, nil
}

func expandBootDisk(d tpgresource.TerraformResourceData, config *transport_tpg.Config, project string) (*compute.AttachedDisk, error) {
	disk := &compute.AttachedDisk{
		AutoDelete:      d.Get("boot_disk.0.auto_delete").(bool),
		Boot:            true,
		ForceSendFields: []string{"AutoDelete"},
	}

	if v, ok := d.GetOk("boot_disk.0.device_name"); ok {
		disk.DeviceName = v.(string)
	}

	if v, ok := d.GetOk("boot_disk.0.interface"); ok {
		disk.Interface = v.(string)
	}

	if v, ok := d.GetOk("boot_disk.0.guest_os_features"); ok {
		guestOsFeaturesSlice := expandComputeInstanceGuestOsFeatures(v)
		disk.GuestOsFeatures = make([]*compute.GuestOsFeature, len(guestOsFeaturesSlice))
		for i, raw := range guestOsFeaturesSlice {
			disk.GuestOsFeatures[i] = &compute.GuestOsFeature{}
			if m, ok := raw.(map[string]interface{}); ok && m != nil {
				if t, ok := m["type"].(string); ok {
					disk.GuestOsFeatures[i].Type = t
				}
			}
		}
	}

	if v, ok := d.GetOk("boot_disk.0.disk_encryption_key_raw"); ok {
		if v != "" {
			disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
				RawKey: v.(string),
			}
		}
	}

	if v, ok := d.GetOk("boot_disk.0.disk_encryption_key_rsa"); ok {
		if v != "" {
			disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
				RsaEncryptedKey: v.(string),
			}
		}
	}

	if v, ok := d.GetOk("boot_disk.0.kms_key_self_link"); ok {
		if v != "" {
			disk.DiskEncryptionKey = &compute.CustomerEncryptionKey{
				KmsKeyName: v.(string),
			}
		}
	}

	if v, ok := d.GetOk("boot_disk.0.disk_encryption_service_account"); ok {
		if v != "" {
			disk.DiskEncryptionKey.KmsKeyServiceAccount = v.(string)
		}
	}

	// disk_encryption_key_sha256 is computed, so it is not converted.

	if v, ok := d.GetOk("boot_disk.0.source"); ok {
		var err error
		var source interface {
			RelativeLink() string
		}
		if strings.Contains(v.(string), "regions/") {
			source, err = tpgresource.ParseRegionDiskFieldValue(v.(string), d, config)
		} else {
			source, err = tpgresource.ParseDiskFieldValue(v.(string), d, config)
		}
		if err != nil {
			return nil, err
		}
		disk.Source = fmt.Sprintf("https://www.googleapis.com/compute/v1/%s", source.RelativeLink())
	}

	if _, ok := d.GetOk("boot_disk.0.initialize_params"); ok {
		if v, ok := d.GetOk("boot_disk.0.initialize_params.0.size"); ok {
			disk.DiskSizeGb = int64(v.(int))
		}
	}

	if v, ok := d.GetOk("boot_disk.0.initialize_params.0.architecture"); ok {
		disk.Architecture = v.(string)
	}

	if v, ok := d.GetOk("boot_disk.0.mode"); ok {
		disk.Mode = v.(string)
	}

	return disk, nil
}

func expandScratchDisks(d tpgresource.TerraformResourceData, config *transport_tpg.Config, project string) ([]*compute.AttachedDisk, error) {
	diskType, err := readDiskType(config, d, "local-ssd")
	if err != nil {
		return nil, fmt.Errorf("Error loading disk type 'local-ssd': %s", err)
	}

	n := d.Get("scratch_disk.#").(int)
	scratchDisks := make([]*compute.AttachedDisk, 0, n)
	for i := 0; i < n; i++ {
		scratchDisks = append(scratchDisks, &compute.AttachedDisk{
			AutoDelete: true,
			Type:       "SCRATCH",
			Interface:  d.Get(fmt.Sprintf("scratch_disk.%d.interface", i)).(string),
			DeviceName: d.Get(fmt.Sprintf("scratch_disk.%d.device_name", i)).(string),
			DiskSizeGb: int64(d.Get(fmt.Sprintf("scratch_disk.%d.size", i)).(int)),
			InitializeParams: &compute.AttachedDiskInitializeParams{
				DiskType: diskType.RelativeLink(),
			},
		})
	}

	return scratchDisks, nil
}

func expandStoragePool(v interface{}, d tpgresource.TerraformResourceData, config *transport_tpg.Config) (interface{}, error) {
	// ExpandStoragePoolUrl is generated by MMv1
	// return ExpandStoragePoolUrl(v, d, config)
	return nil, nil
}

func expandNetworkInterfacesTgc(d tpgresource.TerraformResourceData, config *transport_tpg.Config) ([]*compute.NetworkInterface, error) {
	configs := d.Get("network_interface").([]interface{})
	ifaces := make([]*compute.NetworkInterface, len(configs))
	for i, raw := range configs {
		data := raw.(map[string]interface{})

		network := data["network"].(string)
		subnetwork := data["subnetwork"].(string)

		accessConfigs, err := expandAccessConfigsTyped(data["access_config"].([]interface{}))
		if err != nil {
			return nil, err
		}
		aliasIpRanges, err := expandAliasIpRangesTyped(data["alias_ip_range"].([]interface{}))
		if err != nil {
			return nil, err
		}
		ipv6AccessConfigs, err := expandIpv6AccessConfigsTyped(data["ipv6_access_config"].([]interface{}))
		if err != nil {
			return nil, err
		}

		ifaces[i] = &compute.NetworkInterface{
			NetworkIP:                data["network_ip"].(string),
			Network:                  network,
			Subnetwork:               subnetwork,
			AccessConfigs:            accessConfigs,
			AliasIpRanges:            aliasIpRanges,
			NicType:                  data["nic_type"].(string),
			StackType:                data["stack_type"].(string),
			QueueCount:               int64(data["queue_count"].(int)),
			Ipv6AccessConfigs:        ipv6AccessConfigs,
			Ipv6Address:              data["ipv6_address"].(string),
			InternalIpv6PrefixLength: int64(data["internal_ipv6_prefix_length"].(int)),
			NetworkAttachment:        data["network_attachment"].(string),
			ParentNicName:            data["parent_nic_name"].(string),
			IgmpQuery:                data["igmp_query"].(string),
			Vlan:                     int64(data["vlan"].(int)),
		}
		if v, ok := data["enable_vpc_scoped_dns"].(bool); ok && v {
			ifaces[i].EnableVpcScopedDns = v
		}
		if v, ok := data["service_class_id"].(string); ok && v != "" {
			ifaces[i].ServiceClassId = v
		}
	}
	return ifaces, nil
}

func expandSchedulingTgc(v interface{}) (*compute.Scheduling, error) {
	if v == nil {
		// We can't set default values for lists.
		return &compute.Scheduling{
			AutomaticRestart: googleapi.Bool(true),
		}, nil
	}

	ls := v.([]interface{})
	if len(ls) == 0 {
		// We can't set default values for lists
		return &compute.Scheduling{
			AutomaticRestart: googleapi.Bool(true),
		}, nil
	}

	if len(ls) > 1 || ls[0] == nil {
		return nil, fmt.Errorf("expected exactly one scheduling block")
	}

	original := ls[0].(map[string]interface{})
	scheduling := &compute.Scheduling{
		ForceSendFields: make([]string, 0, 4),
	}

	if v, ok := original["automatic_restart"]; ok {
		scheduling.AutomaticRestart = googleapi.Bool(v.(bool))
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "AutomaticRestart")
	}

	if v, ok := original["preemptible"]; ok {
		scheduling.Preemptible = v.(bool)
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "Preemptible")
	}

	if v, ok := original["on_host_maintenance"]; ok {
		scheduling.OnHostMaintenance = v.(string)
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "OnHostMaintenance")
	}

	if v, ok := original["node_affinities"]; ok && v != nil {
		naSet := v.(*schema.Set).List()
		scheduling.NodeAffinities = make([]*compute.SchedulingNodeAffinity, 0)
		for _, nodeAffRaw := range naSet {
			if nodeAffRaw == nil {
				continue
			}
			nodeAff := nodeAffRaw.(map[string]interface{})
			transformed := &compute.SchedulingNodeAffinity{
				Key:      nodeAff["key"].(string),
				Operator: nodeAff["operator"].(string),
				Values:   tpgresource.ConvertStringArr(nodeAff["values"].(*schema.Set).List()),
			}
			scheduling.NodeAffinities = append(scheduling.NodeAffinities, transformed)
		}
	}

	if v, ok := original["min_node_cpus"]; ok {
		scheduling.MinNodeCpus = int64(v.(int))
	}
	if v, ok := original["provisioning_model"]; ok {
		scheduling.ProvisioningModel = v.(string)
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "ProvisioningModel")
	}
	if v, ok := original["instance_termination_action"]; ok {
		scheduling.InstanceTerminationAction = v.(string)
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "InstanceTerminationAction")
	}
	if v, ok := original["availability_domain"]; ok && v != nil {
		scheduling.AvailabilityDomain = int64(v.(int))
	}
	if v, ok := original["max_run_duration"]; ok {
		transformedMaxRunDuration, err := expandComputeLocalSsdRecoveryTimeoutTgc(v)
		if err != nil {
			return nil, err
		}
		if transformedMaxRunDuration != nil {
			scheduling.MaxRunDuration = transformedMaxRunDuration
			scheduling.ForceSendFields = append(scheduling.ForceSendFields, "MaxRunDuration")
		}
	}

	if v, ok := original["on_instance_stop_action"]; ok {
		onInstanceStopActionMap, err := expandComputeOnInstanceStopAction(v)
		if err != nil {
			return nil, err
		}
		if onInstanceStopActionMap != nil {
			typed := &compute.SchedulingOnInstanceStopAction{}
			if err := convertViaJSONTgcNext(onInstanceStopActionMap, typed); err != nil {
				return nil, fmt.Errorf("Error converting on_instance_stop_action: %s", err)
			}
			scheduling.OnInstanceStopAction = typed
			scheduling.ForceSendFields = append(scheduling.ForceSendFields, "OnInstanceStopAction")
		}
	}

	if v, ok := original["local_ssd_recovery_timeout"]; ok {
		transformedLocalSsdRecoveryTimeout, err := expandComputeLocalSsdRecoveryTimeoutTgc(v)
		if err != nil {
			return nil, err
		}
		scheduling.LocalSsdRecoveryTimeout = transformedLocalSsdRecoveryTimeout
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "LocalSsdRecoveryTimeout")
	}
	if v, ok := original["graceful_shutdown"]; ok {
		if l, ok := v.([]interface{}); ok && len(l) > 0 && l[0] != nil {
			gsMap := l[0].(map[string]interface{})
			gs := &compute.SchedulingGracefulShutdown{
				Enabled:         gsMap["enabled"].(bool),
				ForceSendFields: []string{"Enabled"},
			}
			if mdRaw, ok := gsMap["max_duration"]; ok {
				md, err := expandComputeLocalSsdRecoveryTimeoutTgc(mdRaw)
				if err != nil {
					return nil, err
				}
				if md != nil {
					gs.MaxDuration = md
					gs.ForceSendFields = append(gs.ForceSendFields, "MaxDuration")
				}
			}
			scheduling.GracefulShutdown = gs
			scheduling.ForceSendFields = append(scheduling.ForceSendFields, "GracefulShutdown")
		}
	}
	if v, ok := original["preemption_notice_duration"]; ok {
		transformedPreemptionNoticeDuration, err := expandComputeLocalSsdRecoveryTimeoutTgc(v)
		if err != nil {
			return nil, err
		}
		if transformedPreemptionNoticeDuration != nil {
			scheduling.PreemptionNoticeDuration = transformedPreemptionNoticeDuration
			scheduling.ForceSendFields = append(scheduling.ForceSendFields, "PreemptionNoticeDuration")
		}
	}
	if v, ok := original["host_error_timeout_seconds"].(int); ok && v != 0 {
		scheduling.HostErrorTimeoutSeconds = int64(v)
	}
	if v, ok := original["skip_guest_os_shutdown"].(bool); ok && v {
		scheduling.SkipGuestOsShutdown = v
		scheduling.ForceSendFields = append(scheduling.ForceSendFields, "SkipGuestOsShutdown")
	}
	if v, ok := original["termination_time"]; ok {
		scheduling.TerminationTime = v.(string)
	}
	return scheduling, nil
}

func expandReservationAffinityTgc(d tpgresource.TerraformResourceData) (*compute.ReservationAffinity, error) {
	_, ok := d.GetOk("reservation_affinity")
	if !ok {
		return nil, nil
	}

	prefix := "reservation_affinity.0"
	reservationAffinityType := d.Get(prefix + ".type").(string)

	affinity := &compute.ReservationAffinity{
		ConsumeReservationType: reservationAffinityType,
	}

	_, hasSpecificReservation := d.GetOk(prefix + ".specific_reservation")
	if (reservationAffinityType == "SPECIFIC_RESERVATION") != hasSpecificReservation {
		return nil, fmt.Errorf("specific_reservation must be set when reservation_affinity is SPECIFIC_RESERVATION, and not set otherwise")
	}

	if hasSpecificReservation {
		prefix = prefix + ".specific_reservation.0"
		affinity.Key = d.Get(prefix + ".key").(string)
		affinity.Values = tpgresource.ConvertStringArr(d.Get(prefix + ".values").([]interface{}))
	}

	return affinity, nil
}

func expandComputeLocalSsdRecoveryTimeoutTgc(v interface{}) (*compute.Duration, error) {
	l := v.([]interface{})
	if len(l) == 0 || l[0] == nil {
		return nil, nil
	}
	original := l[0].(map[string]interface{})
	duration := &compute.Duration{}

	if val, ok := original["nanos"]; ok && val != nil {
		duration.Nanos = int64(val.(int))
		duration.ForceSendFields = append(duration.ForceSendFields, "Nanos")
	}

	if val, ok := original["seconds"]; ok && val != nil {
		duration.Seconds = int64(val.(int))
		duration.ForceSendFields = append(duration.ForceSendFields, "Seconds")
	}
	return duration, nil
}

func expandAccessConfigsTyped(configs []interface{}) ([]*compute.AccessConfig, error) {
	expanded := expandAccessConfigs(configs)
	acs := make([]*compute.AccessConfig, 0, len(expanded))
	if err := convertViaJSONTgcNext(expanded, &acs); err != nil {
		return nil, fmt.Errorf("Error converting access configs: %s", err)
	}
	return acs, nil
}

func expandAliasIpRangesTyped(ranges []interface{}) ([]*compute.AliasIpRange, error) {
	expanded := expandAliasIpRanges(ranges)
	out := make([]*compute.AliasIpRange, 0, len(expanded))
	if err := convertViaJSONTgcNext(expanded, &out); err != nil {
		return nil, fmt.Errorf("Error converting alias ip ranges: %s", err)
	}
	return out, nil
}

func expandIpv6AccessConfigsTyped(configs []interface{}) ([]*compute.AccessConfig, error) {
	expanded := expandIpv6AccessConfigs(configs)
	acs := make([]*compute.AccessConfig, 0, len(expanded))
	if err := convertViaJSONTgcNext(expanded, &acs); err != nil {
		return nil, fmt.Errorf("Error converting ipv6 access configs: %s", err)
	}
	return acs, nil
}

func expandAdvancedMachineFeaturesTypedTgcNext(d tpgresource.TerraformResourceData) *compute.AdvancedMachineFeatures {
	amfMap := expandAdvancedMachineFeatures(d)
	if amfMap == nil {
		return nil
	}
	typed := &compute.AdvancedMachineFeatures{}
	if err := convertViaJSONTgcNext(amfMap, typed); err != nil {
		return nil
	}
	return typed
}

func convertViaJSON(in, out interface{}) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func convertViaJSONTgcNext(in, out interface{}) error {
	return convertViaJSON(in, out)
}
