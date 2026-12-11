---
subcategory: "Fault Injection Testing"
description: |-
  Get information about a Fault Injection Testing Validation.
---

# google_fault_injection_testing_validation

Use this data source to get information about a Fault Injection Testing Validation dry run.

## Example Usage

```hcl
data "google_fault_injection_testing_validation" "default" {
  location      = "us-central1"
  validation_id = "my-validation"
}
```

## Argument Reference

The following arguments are supported:

* `location` - (Required) The location of the validation dry run, for example `us-central1`.

* `validation_id` - (Required) The ID of the validation dry run.

* `project` - (Optional) The ID of the project in which the resource belongs. If it is not provided, the provider project is used.

## Attributes Reference

See [google_fault_injection_testing_validation](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/fault_injection_testing_validation) resource for details of all the available attributes. Note that write-only `tags` are not exposed by this data source, and client-side `deletion_policy` is not read from the API.
