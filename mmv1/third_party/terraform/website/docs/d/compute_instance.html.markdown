---
subcategory: "Compute Engine"
description: |-
  Get a VM instance within GCE.
---

# google_compute_instance

Get information about a VM instance resource within GCE. For more information see
[the official documentation](https://cloud.google.com/compute/docs/instances)
and
[API](https://cloud.google.com/compute/docs/reference/latest/instances).


## Example Usage

```hcl
data "google_compute_instance" "appserver" {
  name = "primary-application-server"
  zone = "us-central1-a"
}
```

## Argument Reference

The following arguments are supported:

* `self_link` - (Optional) The self link of the instance. One of `name` or `self_link` must be provided.

* `name` - (Optional) The name of the instance. One of `name` or `self_link` must be provided.

---

* `project` - (Optional) The ID of the project in which the resource belongs.
    If `self_link` is provided, this value is ignored.  If neither `self_link`
    nor `project` are provided, the provider project is used.

* `zone` - (Optional) The zone of the instance. If `self_link` is provided, this
    value is ignored.  If neither `self_link` nor `zone` are provided, the
    provider zone is used.

## Attributes Reference

* `boot_disk` - The boot disk for the instance. Structure is [documented below](#nested_boot_disk).

* `machine_type` - The machine type to create.

* `network_interface` - The networks attached to the instance. Structure is [documented below](#nested_network_interface).

* `attached_disk` - List of disks attached to the instance. Structure is [documented below](#nested_attached_disk).

* `can_ip_forward` - Whether sending and receiving of packets with non-matching source or destination IPs is allowed.

* `description` - A brief description of the resource.

* `deletion_protection` - Whether deletion protection is enabled on this instance.

* `guest_accelerator` - List of the type and count of accelerator cards attached to the instance. Structure is [documented below](#nested_guest_accelerator).

* `labels` - All of labels (key/value pairs) present on the resource in GCP, including the labels configured through Terraform, other clients and services.

* `metadata` - Metadata key/value pairs made available within the instance.

* `min_cpu_platform` - The minimum CPU platform specified for the VM instance. Set to "AUTOMATIC" to remove a previously-set value.

* `scheduling` - The scheduling strategy being used by the instance. Structure is [documented below](#nested_scheduling)

* `scratch_disk` - The scratch disks attached to the instance. Structure is [documented below](#nested_scratch_disk).

* `service_account` - The service account to attach to the instance. Structure is [documented below](#nested_service_account).

* `tags` - The list of tags attached to the instance.

* `instance_id` - The server-assigned unique identifier of this instance.

* `creation_timestamp` - Creation timestamp in RFC3339 text format.

* `last_start_timestamp` - Last start timestamp in RFC3339 text format.

* `last_stop_timestamp` - Last stop timestamp in RFC3339 text format.

* `last_suspended_timestamp` - Last suspended timestamp in RFC3339 text format.

* `resource_status` - Specifies values set for instance attributes as compared to the values requested by the user in the corresponding input fields. Structure is [documented below](#nested_resource_status).

* `satisfies_pzi` - Reserved for future use.

* `satisfies_pzs` - Reserved for future use.

* `start_restricted` - Whether a VM has been restricted for start because Compute Engine has detected suspicious activity.

* `status_message` - An optional, human-readable explanation of the status.

* `metadata_fingerprint` - The unique fingerprint of the metadata.

* `self_link` - The URI of the created resource.

* `tags_fingerprint` - The unique fingerprint of the tags.

* `label_fingerprint` - The unique fingerprint of the labels.

* `cpu_platform` - The CPU platform used by this instance.

* `shielded_instance_config` - The shielded vm config being used by the instance. Structure is [documented below](#nested_shielded_instance_config).

* `enable_display` - Whether the instance has virtual displays enabled.

* `current_status` - The current status of the instance. This could be one of the following values: PROVISIONING, STAGING, RUNNING, STOPPING, SUSPENDING, SUSPENDED, REPAIRING, and TERMINATED. For more information about the status of the instance, see [Instance life cycle](https://cloud.google.com/compute/docs/instances/instance-life-cycle).

* `network_interface.0.network_ip` - The internal ip address of the instance, either manually or dynamically assigned.

* `network_interface.0.access_config.0.nat_ip` - If the instance has an access config, either the given external ip (in the `nat_ip` field) or the ephemeral (generated) ip (if you didn't provide one).

* `network_performance_config` - The network performance configuration setting for the instance, if set. Structure is [documented below](#nested_network_performance_config).

* `attached_disk.0.disk_encryption_key_sha256` - The [RFC 4648 base64](https://tools.ietf.org/html/rfc4648#section-4)
    encoded SHA-256 hash of the [customer-supplied encryption key]
    (https://cloud.google.com/compute/docs/disks/customer-supplied-encryption) that protects this resource.

* `boot_disk.disk_encryption_key_sha256` - The [RFC 4648 base64](https://tools.ietf.org/html/rfc4648#section-4)
    encoded SHA-256 hash of the [customer-supplied encryption key]
    (https://cloud.google.com/compute/docs/disks/customer-supplied-encryption) that protects this resource.

* `disk.0.disk_encryption_key_sha256` - The [RFC 4648 base64](https://tools.ietf.org/html/rfc4648#section-4)
    encoded SHA-256 hash of the [customer-supplied encryption key]
    (https://cloud.google.com/compute/docs/disks/customer-supplied-encryption) that protects this resource.

* `key_revocation_action_type` - Action to be taken when a customer's encryption key is revoked.

* `local_ssd_encryption_mode` - Specifies which method is used for encrypting the Local SSDs attached to the VM.

* `private_ipv6_google_access` - The private IPv6 google access type for the VM.

---

<a name="nested_boot_disk"></a>The `boot_disk` block supports:

* `auto_delete` - Whether the disk will be auto-deleted when the instance is deleted.

* `device_name` - Name with which attached disk will be accessible under `/dev/disk/by-id/`

* `initialize_params` - Parameters with which a disk was created alongside the instance.
    Structure is [documented below](#nested_initialize_params).

* `source` - The name or self_link of an existing disk (such as those managed by
    `google_compute_disk`) that was attached to the instance.

* `architecture` - The architecture of the attached disk.

* `boot` - Indicates that this is a boot disk.

* `index` - A zero-based index to this disk, where 0 is reserved for the boot disk.

* `kind` - Type of the resource. Always `compute#attachedDisk` for attached disks.

* `licenses` - Any valid publicly visible licenses.

* `shielded_instance_initial_state` - Any shielded instance initial state. Structure is [documented below](#nested_disk_shielded_instance_initial_state).

* `type` - Specifies the type of the disk, either `SCRATCH` or `PERSISTENT`.

<a name="nested_initialize_params"></a>The `initialize_params` block supports:

* `size` - The size of the image in gigabytes.

* `type` - The GCE disk type. One of `pd-standard` or `pd-ssd`.

* `image` - The image from which this disk was initialised.

* `labels` - A set of key/value label pairs assigned to the disk.

* `resource_policies` - A list of self_links to resource policies attached to the selected `boot_disk`

* `description` - An optional description of the disk.

* `disk_name` - Specifies the disk name.

* `licenses` - A list of publicly visible licenses. Reserved for Google's use.

<a name="nested_scratch_disk"></a>The `scratch_disk` block supports:

* `interface` - The disk interface used for attaching this disk. One of `SCSI` or `NVME`.

* `boot` - Indicates that this is a boot disk.

* `index` - A zero-based index to this disk, where 0 is reserved for the boot disk.

* `kind` - Type of the resource. Always `compute#attachedDisk` for attached disks.

* `saved_state` - For LocalSSD disks on VM Instances in `STOPPED` or `SUSPENDED` state, this field is set to `PRESERVED` if the LocalSSD data has been saved to a persistent location by customer request.

* `type` - Specifies the type of the disk, either `SCRATCH` or `PERSISTENT`.

<a name="nested_attached_disk"></a>The `attached_disk` block supports:

* `source` - The self_link of the disk attached to this instance.

* `device_name` - Name with which the attached disk is accessible
    under `/dev/disk/by-id/`

* `mode` - Read/write mode for the disk. One of `"READ_ONLY"` or `"READ_WRITE"`.

* `architecture` - The architecture of the attached disk.

* `boot` - Indicates that this is a boot disk.

* `index` - A zero-based index to this disk, where 0 is reserved for the boot disk.

* `kind` - Type of the resource. Always `compute#attachedDisk` for attached disks.

* `licenses` - Any valid publicly visible licenses.

* `shielded_instance_initial_state` - Any shielded instance initial state. Structure is [documented below](#nested_disk_shielded_instance_initial_state).

* `type` - Specifies the type of the disk, either `SCRATCH` or `PERSISTENT`.

<a name="nested_disk_shielded_instance_initial_state"></a>The `shielded_instance_initial_state` block contains:

* `dbs` - The Key Database (db). Structure is [documented below](#nested_disk_shielded_instance_initial_state_file_content_buffer).

* `dbxs` - The forbidden key database (dbx). Structure is [documented below](#nested_disk_shielded_instance_initial_state_file_content_buffer).

* `keks` - The Key Exchange Key (KEK). Structure is [documented below](#nested_disk_shielded_instance_initial_state_file_content_buffer).

* `pk` - The Platform Key (PK). Structure is [documented below](#nested_disk_shielded_instance_initial_state_file_content_buffer).

<a name="nested_disk_shielded_instance_initial_state_file_content_buffer"></a>The `dbs`, `dbxs`, `keks`, and `pk` blocks contain:

* `content` - The raw content in the secure keys file.

* `file_type` - The file type of source file.

<a name="nested_network_interface"></a>The `network_interface` block supports:

* `network` - The name or self_link of the network attached to this interface.

*  `subnetwork` - The name or self_link of the subnetwork attached to this interface.

*  `subnetwork_project` - The project in which the subnetwork belongs.

* `network_ip` - The private IP address assigned to the instance.

* `access_config` - Access configurations, i.e. IPs via which this
    instance can be accessed via the Internet. Structure [documented below](#nested_access_config).

* `alias_ip_range` - An array of alias IP ranges for this network interface. Structure [documented below](#nested_alias_ip_range).

* `network_attachment` - The URL of the network attachment to this interface.

* `enable_vpc_scoped_dns` - If true, DNS resolution will be enabled over this interface. Only valid with `network_attachment`.

* `service_class_id` - Producer Service's Service class Id for the region of this network interface. Can only be used with `network_attachment`. It is not possible to use on its own; however, `network_attachment` can be used without `service_class_id`.

<a name="nested_access_config"></a>The `access_config` block supports:

* `name` - The name of this access configuration.

* `nat_ip` - The IP address that is be 1:1 mapped to the instance's
    network ip.

* `public_ptr_domain_name` - The DNS domain name for the public PTR record.

* `network_tier` - The [networking tier][network-tier] used for configuring this instance. One of `PREMIUM` or `STANDARD`.

<a name="nested_alias_ip_range"></a>The `alias_ip_range` block supports:

* `ip_cidr_range` - The IP CIDR range represented by this alias IP range.

* `subnetwork_range_name` - The subnetwork secondary range name specifying
    the secondary range from which to allocate the IP CIDR range for this alias IP
    range.

<a name="nested_service_account"></a>The `service_account` block supports:

* `email` - The service account e-mail address.

* `scopes` - A list of service scopes.

<a name="nested_scheduling"></a>The `scheduling` block supports:

* `host_error_timeout_seconds` - Time in seconds for host error detection.

* `preemptible` - Whether the instance is preemptible.

* `on_host_maintenance` - Describes maintenance behavior for the
    instance. One of `MIGRATE` or `TERMINATE`, for more info, read
    [here](https://cloud.google.com/compute/docs/instances/setting-instance-scheduling-options)

* `automatic_restart` - Specifies if the instance should be
    restarted if it was terminated by Compute Engine (not a user).
    
* `provisioning_model` - Describe the type of provisioning model for the instance. Can be `STANDARD`, `SPOT`, `FLEX_START`, or `RESERVATION_BOUND`.

* `instance_termination_action` - Describe the type of termination action for `SPOT` VM. Can be `STOP` or `DELETE`.  Read more on [here](https://cloud.google.com/compute/docs/instances/create-use-spot) 

* `graceful_shutdown` - Settings for the instance to perform a graceful shutdown. Structure is [documented below](#nested_graceful_shutdown).

<a name="nested_graceful_shutdown"></a>The `graceful_shutdown` block supports:

* `enabled` - Opts-in for graceful shutdown.

* `max_duration` - The time allotted for the instance to gracefully shut down. Structure is [documented below](#nested_max_duration).

<a name="nested_max_duration"></a>The `max_duration` block supports:

* `seconds` - Span of time at a resolution of a second.

* `nanos` - Span of time that's a fraction of a second at nanosecond resolution.

<a name="nested_guest_accelerator"></a>The `guest_accelerator` block supports:

* `type` - The accelerator type resource exposed to this instance. E.g. `nvidia-tesla-k80`.

* `count` - The number of the guest accelerator cards exposed to this instance.

[network-tier]: https://cloud.google.com/network-tiers/docs/overview

<a name="nested_shielded_instance_config"></a>The `shielded_instance_config` block supports:

* `enable_secure_boot` -- Whether secure boot is enabled for the instance.

* `enable_vtpm` -- Whether the instance uses vTPM.

* `enable_integrity_monitoring` -- Whether integrity monitoring is enabled for the instance.

<a name="nested_network_performance_config"></a>The `network_performance_config` block supports:

* `total_egress_bandwidth_tier` - The egress bandwidth tier for the instance.

<a name="nested_resource_status"></a>The `resource_status` block contains:

* `effective_instance_metadata` - Effective metadata consolidating project, zonal instance settings, and instance-level predefined metadata keys to provide the overridden value for those metadata keys at the instance level. Structure is [documented below](#nested_resource_status_effective_instance_metadata).

* `physical_host` - The precise location of the instance within the zone's data center, including the block, sub-block, and host, formatted as `blockId/subBlockId/hostId`.

* `physical_host_topology` - A series of fields containing the global name of the Compute Engine cluster, as well as the ID of the block, sub-block, and host on which the running instance is located. Structure is [documented below](#nested_resource_status_physical_host_topology).

* `reservation_consumption_info` - Reservation information that the instance is consuming from. Structure is [documented below](#nested_resource_status_reservation_consumption_info).

* `scheduling` - Actual scheduling status fields set on the instance. Structure is [documented below](#nested_resource_status_scheduling).

* `shutdown_details` - Details about the instance stopping state when the instance is in `PENDING_STOP` state or has a programmed stop scheduled. Structure is [documented below](#nested_resource_status_shutdown_details).

* `upcoming_maintenance` - Upcoming maintenance notification information. Structure is [documented below](#nested_resource_status_upcoming_maintenance).

<a name="nested_resource_status_effective_instance_metadata"></a>The `effective_instance_metadata` block contains:

* `block_project_ssh_keys_metadata_value` - Effective `block-project-ssh-keys` value at the instance level.

* `enable_guest_attributes_metadata_value` - Effective `enable-guest-attributes` value at the instance level.

* `enable_os_inventory_metadata_value` - Effective `enable-os-inventory` value at the instance level.

* `enable_osconfig_metadata_value` - Effective `enable-osconfig` value at the instance level.

* `enable_oslogin_metadata_value` - Effective `enable-oslogin` value at the instance level.

* `serial_port_enable_metadata_value` - Effective `serial-port-enable` value at the instance level.

* `serial_port_logging_enable_metadata_value` - Effective `serial-port-logging-enable` value at the instance level.

* `vm_dns_setting_metadata_value` - Effective VM DNS setting at the instance level.

<a name="nested_resource_status_physical_host_topology"></a>The `physical_host_topology` block contains:

* `additional_attributes` - Additional location information of the running instance. Structure is [documented below](#nested_resource_status_physical_host_topology_additional_attributes).

* `block` - The ID of the block in which the running instance is located.

* `cluster` - The global name of the Compute Engine cluster where the running instance is located.

* `host` - The ID of the host on which the running instance is located.

* `subblock` - The ID of the sub-block in which the running instance is located.

<a name="nested_resource_status_physical_host_topology_additional_attributes"></a>The `additional_attributes` block contains:

* `accelerator_topology_ids` - The IDs of the accelerator topologies the instance belongs to. Keys are topologies such as `"4x4"` or `"2x2x2"` and values are the location IDs of the topologies.

<a name="nested_resource_status_reservation_consumption_info"></a>The `reservation_consumption_info` block contains:

* `consumed_reservation` - The full resource name of the reservation that this instance is consuming from.

* `consumed_reservation_block` - The full resource name of the reservation block that this instance is consuming from.

* `consumed_reservation_sub_block` - The full resource name of the reservation sub-block that this instance is consuming from.

<a name="nested_resource_status_scheduling"></a>The `scheduling` block contains:

* `availability_domain` - The availability domain in which the instance is placed.

* `graceful_shutdown_timestamp` - The timestamp when the instance will start the graceful shutdown process, in RFC3339 text format.

* `termination_timestamp` - Time in the future when the instance will be terminated, in RFC3339 text format.

<a name="nested_resource_status_shutdown_details"></a>The `shutdown_details` block contains:

* `max_duration` - The duration for graceful shutdown. Only applicable when `stop_state` is `PENDING_STOP`. Structure is [documented below](#nested_resource_status_shutdown_details_max_duration).

* `request_timestamp` - Past timestamp indicating the beginning of the current `stop_state`, in RFC3339 text format.

* `stop_state` - Current stopping state of the instance. See the [Compute Engine instances REST API documentation](https://cloud.google.com/compute/docs/reference/rest/v1/instances) for possible values.

* `target_state` - Target instance state. See the [Compute Engine instances REST API documentation](https://cloud.google.com/compute/docs/reference/rest/v1/instances) for possible values.

<a name="nested_resource_status_shutdown_details_max_duration"></a>The `max_duration` block contains:

* `nanos` - Span of time that is a fraction of a second at nanosecond resolution, from 0 to 999,999,999 inclusive.

* `seconds` - Span of time at a resolution of a second, from 0 to 315,576,000,000 inclusive.

<a name="nested_resource_status_upcoming_maintenance"></a>The `upcoming_maintenance` block contains:

* `can_reschedule` - Indicates whether the maintenance can be customer triggered.

* `latest_window_start_time` - The latest time for the planned maintenance window to start, in RFC3339 text format.

* `maintenance_on_shutdown` - Indicates whether the upcoming maintenance will be triggered on VM shutdown.

* `maintenance_reasons` - The reasons for the maintenance. See the [Compute Engine instances REST API documentation](https://cloud.google.com/compute/docs/reference/rest/v1/instances) for possible values.

* `maintenance_status` - Status of the upcoming maintenance. See the [Compute Engine instances REST API documentation](https://cloud.google.com/compute/docs/reference/rest/v1/instances) for possible values.

* `type` - Defines the type of maintenance. See the [Compute Engine instances REST API documentation](https://cloud.google.com/compute/docs/reference/rest/v1/instances) for possible values.

* `window_end_time` - The time by which the maintenance disruption will be completed, in RFC3339 text format.

* `window_start_time` - The current start time of the maintenance window, in RFC3339 text format.
