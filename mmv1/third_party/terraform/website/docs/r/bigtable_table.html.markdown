---
subcategory: "Cloud Bigtable"
description: |-
  Creates a Google Cloud Bigtable table inside an instance.
---

# google_bigtable_table

Creates a Google Cloud Bigtable table inside an instance. For more information see
[the official documentation](https://cloud.google.com/bigtable/) and
[API](https://cloud.google.com/bigtable/docs/go/reference).

-> **Note:** It is strongly recommended to set `lifecycle { prevent_destroy = true }`
on tables in order to prevent accidental data loss. See
[Terraform docs](https://www.terraform.io/docs/configuration/resources.html#prevent_destroy)
for more information on lifecycle parameters.


## Example Usage

```hcl
resource "google_bigtable_instance" "instance" {
  name = "tf-instance"

  cluster {
    cluster_id   = "tf-instance-cluster"
    zone         = "us-central1-b"
    num_nodes    = 3
    storage_type = "HDD"
  }

  lifecycle {
    prevent_destroy = true
  }
}

resource "google_bigtable_table" "table" {
  name          = "tf-table"
  instance_name = google_bigtable_instance.instance.name
  split_keys    = ["a", "b", "c"]

  lifecycle {
    prevent_destroy = true
  }

  column_family {
    family = "family-first"
  }

  column_family {
    family = "family-second"
    type   = "intsum"
  }

  column_family {
    family = "family-third"
    type   = <<EOF
        {
					"aggregateType": {
						"max": {},
						"inputType": {
							"int64Type": {
								"encoding": {
									"bigEndianBytes": {}
								}
							}
						}
					}
				}
        EOF
  }

  change_stream_retention = "24h0m0s"

  automated_backup_policy {
    retention_period = "72h0m0s"
    frequency = "24h0m0s"
  }
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the table. Must be 1-50 characters and must only contain hyphens, underscores, periods, letters and numbers.

* `instance_name` - (Required) The name of the Bigtable instance.

* `split_keys` - (Optional) A list of predefined keys to split the table on.
!> **Warning:** Modifying the `split_keys` of an existing table will cause Terraform
to delete/recreate the entire `google_bigtable_table` resource.

* `column_family` - (Optional) A group of columns within a table which share a common configuration. This can be specified multiple times. Structure is [documented below](#nested_column_family).

* `project` - (Optional) The ID of the project in which the resource belongs. If it
    is not provided, the provider project is used.

* `deletion_protection` - (Optional) A field to make the table protected against data loss i.e. when set to PROTECTED, deleting the table, the column families in the table, and the instance containing the table would be prohibited. If not provided, deletion protection will be set to UNPROTECTED.

* `change_stream_retention` - (Optional) Duration to retain change stream data for the table. Set to 0 to disable. Must be between 1 and 7 days.

* `automated_backup_policy` - (Optional) Defines an automated backup policy for a table, specified by `retention_period` and `frequency`. To create a table with automated backup disabled, either omit the `automated_backup_policy` argument or set both `retention_period` and `frequency` to "0". To disable automated backup on an existing table that has automated backup enabled, set both `retention_period` and `frequency` to "0". When updating an existing table, change the `retention_period` or `frequency` by setting the respective property to a non-zero value. The policy also accepts an optional `locations` list to specify backup storage locations; if `locations` is omitted, the policy defaults to all clusters in the instance. If the `automated_backup_policy` argument is not provided on update, the resource's automated backup policy will not be modified. Structure is [documented below](#nested_automated_backup_policy).

* `granularity` - (Optional) The granularity (i.e. `MILLIS` or `MICROS`) at which timestamps are stored in this table. Timestamps not matching the granularity will be rejected. If unspecified at creation time, the value will be set to `MILLIS`. `MICROS` is only allowed on `ENTERPRISE_PLUS` instances. Possible values are `MILLIS` and `MICROS`.
!> **Warning:** Modifying the `granularity` of an existing table will cause Terraform to delete/recreate the entire `google_bigtable_table` resource.
  
* `deletion_policy` - (Optional) Whether Terraform will be prevented from destroying the resource. Defaults to "DELETE".
    When a 'terraform destroy' or 'terraform apply' would delete the resource,
    the command will fail if this field is set to "PREVENT" in Terraform state.
    When set to "ABANDON", the command will remove the resource from Terraform
    management without updating or deleting the resource in the API.
    When set to "DELETE", deleting the resource is allowed.

* `tiered_storage_config` - (Optional, [Beta](../guides/provider_versions.html.markdown)) Configuration to enable tiered storage on a table, specified by `infrequent_access`. Enabling this configuration stores infrequently accessed data in a separate, lower-cost storage tier. To create a table with the tiered storage feature disabled or to disable the tiered storage config on an existing table, omit the `tiered_storage_config` argument entirely. Structure is [documented below](#nested_tiered_storage_config).

* `ignore_warnings` - (Optional, [Beta](../guides/provider_versions.html.markdown)) If set to `true`, safety checks are skipped when updating `tiered_storage_config`. This must be set to `true` to enable `tiered_storage_config` on an existing table. It is not required when creating a table, changing `include_if_older_than`, or removing `tiered_storage_config`. This is an option on the update request, not a property of the table, so the API does not store or return it.

-----

<a name="nested_column_family"></a>The `column_family` block supports the following arguments:

* `family` - (Optional) The name of the column family.
* `type`   - (Optional) The type of the column family.

-----

<a name="nested_automated_backup_policy"></a>The `automated_backup_policy` block supports the following arguments:

* `retention_period` - (Optional) How long the automated backups should be retained.

* `frequency` - (Optional) How frequently automated backups should occur.

* `locations` - (Optional) A list of Cloud Bigtable zones where automated backups are allowed to be created. If empty, automated backups will be created in all zones of the instance. Locations are in the format projects/{project}/locations/{zone}. This field can only be set for tables in Enterprise Plus instances.

* `keep_hot_duration` - (Optional) The amount of time that the automated backups remain hot. If specified, the backups created by this policy are `HOT` backups. If not specified, the backups are `STANDARD` backups. The value must be at least 24 hours and at most 10 days, and cannot exceed the policy's `retention_period`. Only SSD instances support `HOT` automated backups.

-----

<a name="nested_tiered_storage_config"></a>The `tiered_storage_config` block supports the following arguments:

* `infrequent_access` - (Required) Configuration of the infrequently accessed data. Structure is [documented below](#nested_tiered_storage_config_infrequent_access).

-----

<a name="nested_tiered_storage_config_infrequent_access"></a>The `infrequent_access` block supports the following arguments:

* `include_if_older_than` - (Required) Configuration for the minimum duration to retain data in the standard storage tier. For the infrequent access tier, this value must be at least 30 days.

## Attributes Reference

In addition to the arguments listed above, the following computed attributes are
exported:

* `id` - an identifier for the resource with format `projects/{{project}}/instances/{{instance_name}}/tables/{{name}}`

## Timeouts

This resource provides the following
[Timeouts](https://developer.hashicorp.com/terraform/plugin/sdkv2/resources/retries-and-customizable-timeouts) configuration options:

- `create` - Default is 45 minutes.
- `update` - Default is 20 minutes.

## Import

-> **Fields affected by import** The following fields can't be read and will show diffs if set in config when imported: `split_keys`

Bigtable Tables can be imported using any of these accepted formats:

* `projects/{{project}}/instances/{{instance_name}}/tables/{{name}}`
* `{{project}}/{{instance_name}}/{{name}}`
* `{{instance_name}}/{{name}}`

In Terraform v1.5.0 and later, use an [`import` block](https://developer.hashicorp.com/terraform/language/import) to import Bigtable Tables using one of the formats above. For example:

```tf
import {
  id = "projects/{{project}}/instances/{{instance_name}}/tables/{{name}}"
  to = google_bigtable_table.default
}
```

When using the [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import), Bigtable Tables can be imported using one of the formats above. For example:

```
$ terraform import google_bigtable_table.default projects/{{project}}/instances/{{instance_name}}/tables/{{name}}
$ terraform import google_bigtable_table.default {{project}}/{{instance_name}}/{{name}}
$ terraform import google_bigtable_table.default {{instance_name}}/{{name}}
```


