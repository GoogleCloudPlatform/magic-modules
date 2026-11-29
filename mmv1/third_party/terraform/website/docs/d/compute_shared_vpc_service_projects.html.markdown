---
subcategory: "Compute Engine"
description: |-
  Get a list of the service projects attached to a Shared VPC host project.
---

# google_compute_shared_vpc_service_projects

Get a list of the service projects attached to a Shared VPC host project. For more information see
[the official documentation](https://cloud.google.com/vpc/docs/shared-vpc)
and [API](https://cloud.google.com/compute/docs/reference/rest/v1/projects/getXpnResources),
where the Shared VPC feature is referred to by its former name "XPN".

## Example Usage

```hcl
data "google_compute_shared_vpc_service_projects" "attached" {
  host_project = "my-host-project"
}
```

## Argument Reference

The following arguments are supported:

* `host_project` - (Required) The ID of the Shared VPC host project whose service projects are listed.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `id` - an identifier for the resource with format `projects/{{host_project}}/getXpnResources`

* `service_projects` - The list of service projects attached to the host project. Structure is [documented below](#nested_service_projects).

<a name="nested_service_projects"></a>The `service_projects` block supports:

* `id` - The ID of the service project.
* `type` - The type of the attached resource, which is `PROJECT` for a service project.
