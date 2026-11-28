---
subcategory: "Cloud (Stackdriver) Monitoring"
description: |-
  Get a list of the Cloud Monitoring groups in a project.
---

# google_monitoring_groups

Get a list of the Cloud Monitoring groups in a project. For more information see
[the official documentation](https://cloud.google.com/monitoring/groups/)
and [API](https://cloud.google.com/monitoring/api/ref_v3/rest/v3/projects.groups/list).

## Example Usage

```hcl
data "google_monitoring_groups" "all" {
  project = "my-project"
}
```

## Argument Reference

The following arguments are supported:

* `project` - (Optional) The ID of the project whose groups are listed. If it
    is not provided, the provider project is used.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `id` - an identifier for the resource with format `projects/{{project}}/groups`

* `groups` - The list of groups in the project, subgroups included. Each group has the attributes of the
    [google_monitoring_group](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/monitoring_group)
    resource, including its `id`, except `project` and `deletion_policy`.
