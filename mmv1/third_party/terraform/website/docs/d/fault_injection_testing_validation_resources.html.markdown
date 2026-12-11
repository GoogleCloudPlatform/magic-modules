---
subcategory: "Fault Injection Testing"
description: |-
  List validation resources for a Fault Injection Testing Validation.
---

# google_fault_injection_testing_validation_resources

Use this data source to list the Google Cloud resources identified by a Fault Injection Testing Validation dry run.

## Example Usage

```hcl
data "google_fault_injection_testing_validation_resources" "default" {
  location      = "us-central1"
  validation_id = "my-validation"
}
```

## Argument Reference

The following arguments are supported:

* `location` - (Required) The location of the validation dry run, for example `us-central1`.

* `validation_id` - (Required) The ID of the validation dry run from which to list validation resources.

* `project` - (Optional) The ID of the project in which the resource belongs. If it is not provided, the provider project is used.

* `filter` - (Optional) A filter expression to restrict the validation resources returned. Follows AIP-160 and supports all fields.

## Attributes Reference

In addition to the arguments listed above, the following computed attributes are exported:

* `id` - An identifier for the data source with format `projects/{{project}}/locations/{{location}}/validations/{{validation_id}}/validationResources` (or with `/filter={{filter}}` appended when `filter` is set).

* `validation_resources` - A list of validation resources from the specified validation dry run. Structure is [documented below](#nested_validation_resources).

<a name="nested_validation_resources"></a>The `validation_resources` block contains:

* `name` - Unique identifier for this validation resource record. Format: `projects/{project}/locations/{location}/validations/{validation}/validationResources/{validation_resource}`.

* `display_name` - A human-readable name for the validation resource record.

* `affected_resource_uri` - The full unique address (URI) of the Google Cloud resource that was identified.

* `cloud_console_path` - A direct link to view this specific resource in the Google Cloud Console.

* `state` - The current state of this resource within the dry run (for example, `PREPARING` or `PREPARED`). Validated resources report `PREPARED` once the parent validation completes.

* `state_message` - A human-readable description of the validation status for this resource.

* `error` - Details of any error encountered while checking the resource during the dry run. Structure is [documented below](#nested_validation_resources_error).

<a name="nested_validation_resources_error"></a>The `error` block contains:

* `code` - The status code, which should be an enum value of `google.rpc.Code`.

* `message` - A developer-facing error message, which should be in English.

* `details` - A list of maps that carry the error details.
