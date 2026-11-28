---
subcategory: "Cloud (Stackdriver) Monitoring"
description: |-
  Get a list of the custom Cloud Monitoring dashboards in a project.
---

# google_monitoring_dashboards

Get a list of the custom Cloud Monitoring dashboards in a project. For more information see
[the official documentation](https://cloud.google.com/monitoring/dashboards)
and [API](https://cloud.google.com/monitoring/api/ref_v3/rest/v1/projects.dashboards/list).

## Example Usage

```hcl
data "google_monitoring_dashboards" "all" {
  project = "my-project"
}
```

## Argument Reference

The following arguments are supported:

* `project` - (Optional) The ID of the project whose dashboards are listed. If it
    is not provided, the provider project is used.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `id` - an identifier for the resource with format `projects/{{project}}/dashboards`

* `dashboards` - The list of custom dashboards in the project. Structure is [documented below](#nested_dashboards).

<a name="nested_dashboards"></a>The `dashboards` block contains:

* `id` - An identifier for the dashboard, the same value as `name`. A
    [google_monitoring_dashboard](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/monitoring_dashboard)
    resource has the same `id` after it creates the dashboard. A resource that was imported keeps the `id` it was
    imported with, which can hold the project ID instead of the project number. In that case compare only the last
    segment, the dashboard ID.

* `name` - The resource name of the dashboard, with format `projects/{{project_number}}/dashboards/{{dashboard_id}}`.

* `display_name` - The mutable, human-readable name of the dashboard.

The content of a dashboard is not part of the list. Use the
[google_monitoring_dashboard](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/monitoring_dashboard)
resource to manage it.
