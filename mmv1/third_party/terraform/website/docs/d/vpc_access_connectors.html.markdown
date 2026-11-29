---
subcategory: "Serverless VPC Access"
description: |-
  Get a list of the Serverless VPC Access connectors in a project.
---

# google_vpc_access_connectors

Get a list of the Serverless VPC Access connectors in a project, in one region or in every region. For more information see
[the official documentation](https://cloud.google.com/vpc/docs/configure-serverless-vpc-access)
and [API](https://cloud.google.com/vpc/docs/reference/vpcaccess/rest/v1/projects.locations.connectors/list).

## Example Usage

```hcl
data "google_vpc_access_connectors" "all" {
  project = "my-project"
}

data "google_vpc_access_connectors" "us_central1" {
  project = "my-project"
  region  = "us-central1"
}
```

## Argument Reference

The following arguments are supported:

* `project` - (Optional) The ID of the project whose connectors are listed. If it
    is not provided, the provider project is used.

* `region` - (Optional) The region to list, as a name or a self link. If it is not
    provided, the connectors of every region are listed. The provider region is not used.

~> **Note:** The API lists the connectors of one region per request. When no `region` is given, the data source
reads the [locations](https://cloud.google.com/vpc/docs/reference/vpcaccess/rest/v1/projects.locations/list) of the project
and then lists each of them in turn, on every refresh. This needs the `vpcaccess.locations.list` permission in addition to
`vpcaccess.connectors.list`, and the read fails if any location cannot be listed.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `id` - an identifier for the resource with format `projects/{{project}}/locations/{{region}}/connectors`, or `projects/{{project}}/locations/-/connectors` when no region is given

* `connectors` - The list of connectors, sorted by region. Each connector has the attributes of the
    [google_vpc_access_connector](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/vpc_access_connector)
    resource, including its `id`, except `project` and `deletion_policy`.
