---
subcategory: "Fault Injection Testing"
description: |-
  List affected resources for a Fault Injection Testing Experiment.
---

# google_fault_injection_testing_experiment_affected_resources

Use this data source to list the Google Cloud resources affected by a Fault Injection Testing Experiment.

## Example Usage

```hcl
data "google_fault_injection_testing_experiment_affected_resources" "default" {
  location      = "us-central1"
  experiment_id = "my-experiment"
}
```

## Argument Reference

The following arguments are supported:

* `location` - (Required) The location of the experiment, for example `us-central1`.

* `experiment_id` - (Required) The ID of the experiment from which to list affected resources.

* `project` - (Optional) The ID of the project in which the resource belongs. If it is not provided, the provider project is used.

* `filter` - (Optional) A filter expression to restrict the affected resources returned. Follows AIP-160 and supports all fields.

## Attributes Reference

In addition to the arguments listed above, the following computed attributes are exported:

* `id` - An identifier for the data source with format `projects/{{project}}/locations/{{location}}/experiments/{{experiment_id}}/affectedResources` (or with `/filter={{filter}}` appended when `filter` is set).

* `affected_resources` - A list of affected resources from the specified experiment. Structure is [documented below](#nested_affected_resources).

<a name="nested_affected_resources"></a>The `affected_resources` block contains:

* `name` - Unique identifier for this affected resource record. Format: `projects/{project}/locations/{location}/experiments/{experiment}/affectedResources/{affected_resource}`.

* `display_name` - A human-readable name for the affected resource record.

* `affected_resource_uri` - The full unique address (URI) of the Google Cloud resource affected by this experiment.

* `cloud_console_path` - A direct link to view this specific resource in the Google Cloud Console.

* `state` - The current state of this resource within the experiment (for example, `PREPARING`, `PREPARED`, `INJECTING`, `INJECTED`, `REVERTING`, or `COMPLETED`).

* `state_message` - A plain-language explanation of what is currently happening with this resource in the experiment.

* `error` - Details of any error that occurred while setting up, running, or stopping the experiment on this specific resource. Structure is [documented below](#nested_affected_resources_error).

<a name="nested_affected_resources_error"></a>The `error` block contains:

* `code` - The status code, which should be an enum value of `google.rpc.Code`.

* `message` - A developer-facing error message, which should be in English.

* `details` - A list of maps that carry the error details.
