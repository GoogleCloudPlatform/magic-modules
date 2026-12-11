---
subcategory: "Fault Injection Testing"
description: |-
  Get information about a Fault Injection Testing Exclusion Window.
---

# google_fault_injection_testing_exclusion_window

Use this data source to get information about a Fault Injection Testing Exclusion Window.

## Example Usage

```hcl
data "google_fault_injection_testing_exclusion_window" "default" {
  location            = "us-central1"
  exclusion_window_id = "my-exclusion-window"
}
```

## Argument Reference

The following arguments are supported:

* `location` - (Required) The location of the exclusion window, for example `us-central1`.

* `exclusion_window_id` - (Required) The ID of the exclusion window.

* `project` - (Optional) The ID of the project in which the resource belongs. If it is not provided, the provider project is used.

## Attributes Reference

See [google_fault_injection_testing_exclusion_window](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/fault_injection_testing_exclusion_window) resource for details of all the available attributes. Note that write-only `tags` are not exposed by this data source, and client-side `deletion_policy` is not read from the API.
