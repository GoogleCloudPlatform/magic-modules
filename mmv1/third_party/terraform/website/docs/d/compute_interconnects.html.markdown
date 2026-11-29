---
subcategory: "Compute Engine"
description: |-
  Get a list of the interconnects in a project.
---

# google_compute_interconnects

Get a list of the interconnects in a project. For more information see
[the official documentation](https://cloud.google.com/network-connectivity/docs/interconnect/concepts/dedicated-overview)
and [API](https://cloud.google.com/compute/docs/reference/rest/v1/interconnects/list).

## Example Usage

```hcl
data "google_compute_interconnects" "all" {
  project = "my-project"
}
```

## Argument Reference

The following arguments are supported:

* `project` - (Optional) The ID of the project whose interconnects are listed. If it
    is not provided, the provider project is used.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `id` - an identifier for the resource with format `projects/{{project}}/global/interconnects`

* `interconnects` - The list of interconnects in the project. Each interconnect has the attributes of the
    [google_compute_interconnect](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_interconnect)
    resource, including its `id`, except `project`, `deletion_policy` and `params`.
    `labels`, `terraform_labels` and `effective_labels` all hold every label of the interconnect.
    `interconnect_type` is returned as the API sends it, which can be `IT_PRIVATE` for an interconnect that was created as `DEDICATED`.
