---
subcategory: "Compute Engine"
description: |-
  Get information about a Google Compute Engine machine type.
---

# google_compute_machine_type

Get information about a Google Compute Engine machine type in a given zone and project.
See more about [machine types](https://cloud.google.com/compute/docs/machine-resource) in the upstream docs.

To get more information about machine types, see:

* [API Documentation](https://cloud.google.com/compute/docs/reference/rest/v1/machineTypes/get)
* [Comparison Guide](https://cloud.google.com/compute/docs/machine-resource)

## Example Usage

```hcl
data "google_compute_machine_type" "example" {
  name = "e2-standard-2"
  zone = "us-central1-a"
}

output "machine_type_memory_mb" {
  value = data.google_compute_machine_type.example.memory_mb
}

output "machine_type_vcpus" {
  value = data.google_compute_machine_type.example.guest_cpus
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the machine type (for example, `e2-standard-2` or `custom-2-4096`).

- - -

* `zone` - (Optional) The name of the zone for this request. If it is not provided, the provider zone is used.

* `project` - (Optional) The ID of the project in which the resource belongs. If it is not provided, the provider project is used.

## Attributes Reference

In addition to the arguments listed above, the following computed attributes are exported:

* `id` - An identifier for the resource with format `projects/{{project}}/zones/{{zone}}/machineTypes/{{name}}`.

* `architecture` - The architecture of the machine type, either `X86_64` or `ARM64` when reported by the API. May be empty for legacy machine types.

* `description` - A textual description of the machine type.

* `guest_cpus` - The number of virtual CPUs that are available to the instance.

* `memory_mb` - The amount of physical memory available to the instance, defined in MB.

* `is_shared_cpu` - Whether this machine type has a shared CPU.

* `maximum_persistent_disks` - The maximum persistent disks allowed.

* `maximum_persistent_disks_size_gb` - The maximum total persistent disks size (GB) allowed.

* `self_link` - The server-defined URL for the machine type.

* `accelerators` - A list of accelerator configurations assigned to this machine type. Structure is [documented below](#nested_accelerators).

* `bundled_local_ssds` - The configuration of bundled local SSD for the machine type. Structure is [documented below](#nested_bundled_local_ssds).

* `deprecated` - The deprecation status associated with this machine type. Only applicable if the machine type is unavailable. Structure is [documented below](#nested_deprecated).

<a name="nested_accelerators"></a>The `accelerators` block contains:

* `guest_accelerator_type` - The accelerator type resource name, not a full URL, e.g. `nvidia-tesla-t4`.

* `guest_accelerator_count` - Number of accelerator cards exposed to the guest.

<a name="nested_bundled_local_ssds"></a>The `bundled_local_ssds` block contains:

* `default_interface` - The default disk interface if the interface is not specified.

* `partition_count` - The number of partitions.

<a name="nested_deprecated"></a>The `deprecated` block contains:

* `deleted` - An optional RFC3339 timestamp on or after which the state of this resource is intended to change to `DELETED`.

* `deprecated` - An optional RFC3339 timestamp on or after which the state of this resource is intended to change to `DEPRECATED`.

* `obsolete` - An optional RFC3339 timestamp on or after which the state of this resource is intended to change to `OBSOLETE`.

* `replacement` - The URL of the suggested replacement for a deprecated machine type.

* `state` - The deprecation state of this resource. This can be `ACTIVE`, `DEPRECATED`, `OBSOLETE`, or `DELETED`.
