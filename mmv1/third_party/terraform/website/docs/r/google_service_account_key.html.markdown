---
subcategory: "Cloud Platform"
description: |-
  Allows management of a Google Cloud Platform service account Key
---

# google_service_account_key

Creates and manages service account keys, which allow the use of a service account with Google Cloud.

-> **Warning**: This resource persists a sensitive credential in plaintext in the [remote state](https://developer.hashicorp.com/terraform/language/manage-sensitive-data) used by Terraform.
Please take appropriate measures to protect your remote state.

* [API documentation](https://cloud.google.com/iam/reference/rest/v1/projects.serviceAccounts.keys)
* How-to Guides
    * [Official Documentation](https://cloud.google.com/iam/docs/creating-managing-service-account-keys)


## Example Usage, creating a new Key

```hcl
resource "google_service_account" "myaccount" {
  account_id   = "myaccount"
  display_name = "My Service Account"
}

resource "google_service_account_key" "mykey" {
  service_account_id = google_service_account.myaccount.name
  public_key_type    = "TYPE_X509_PEM_FILE"
}
```

## Example Usage, creating and regularly rotating a key

```hcl
resource "google_service_account" "myaccount" {
  account_id   = "myaccount"
  display_name = "My Service Account"
}

# note this requires the terraform to be run regularly
resource "time_rotating" "mykey_rotation" {
  rotation_days = 30
}

resource "google_service_account_key" "mykey" {
  service_account_id = google_service_account.myaccount.name

  keepers = {
    rotation_time = time_rotating.mykey_rotation.rotation_rfc3339
  }
}
```

## Example Usage, save key in Kubernetes secret - DEPRECATED

```hcl
# Workload Identity is the recommended way of accessing Google Cloud APIs from pods.
# https://cloud.google.com/kubernetes-engine/docs/how-to/workload-identity

resource "google_service_account" "myaccount" {
  account_id   = "myaccount"
  display_name = "My Service Account"
}

resource "google_service_account_key" "mykey" {
  service_account_id = google_service_account.myaccount.name
}

resource "kubernetes_secret" "google-application-credentials" {
  metadata {
    name = "google-application-credentials"
  }
  data = {
    "credentials.json" = base64decode(google_service_account_key.mykey.private_key)
  }
}
```

## Argument Reference

The following arguments are supported:

* `service_account_id` - (Required) The Service account id of the Key. This can be a string in the format
`{ACCOUNT}` or `projects/{PROJECT_ID}/serviceAccounts/{ACCOUNT}`. If the `{ACCOUNT}`-only syntax is used, either
the **full** email address of the service account or its name can be specified as a value, in which case the project will
automatically be inferred from the account. Otherwise, if the `projects/{PROJECT_ID}/serviceAccounts/{ACCOUNT}`
syntax is used, the `{ACCOUNT}` specified can be the full email address of the service account or the service account's
unique id. Substituting `-` as a wildcard for the `{PROJECT_ID}` will infer the project from the account.

* `key_algorithm` - (Optional) The algorithm used to generate the key. KEY_ALG_RSA_2048 is the default algorithm.
Valid values are listed at
[ServiceAccountPrivateKeyType](https://cloud.google.com/iam/reference/rest/v1/projects.serviceAccounts.keys#ServiceAccountKeyAlgorithm)
(only used on create)

* `public_key_type` (Optional) The output format of the public key requested. TYPE_X509_PEM_FILE is the default output format.

* `private_key_type` (Optional) The output format of the private key. TYPE_GOOGLE_CREDENTIALS_FILE is the default output format.

* `public_key_data` (Optional) Public key data to create a service account key for given service account. The expected format for this field is a base64 encoded X509_PEM and it conflicts with `public_key_type` and `private_key_type`.

* `keepers` (Optional) Arbitrary map of values that, when changed, will trigger a new key to be generated.

* `disabled` - (Optional) Whether the service account key is disabled. Defaults to `false`.

* `deletion_policy` - (Optional) Whether Terraform will be prevented from destroying the resource. Defaults to "DELETE".
    When a 'terraform destroy' or 'terraform apply' would delete the resource,
    the command will fail if this field is set to "PREVENT" in Terraform state.
    When set to "ABANDON", the command will remove the resource from Terraform
    management without updating or deleting the resource in the API.
    When set to "DELETE", deleting the resource is allowed.

## Attributes Reference

The following attributes are exported in addition to the arguments listed above:

* `id` - an identifier for the resource with format `projects/{{project}}/serviceAccounts/{{account}}/keys/{{key}}`

* `name` - The name used for this key pair

* `public_key` - The public key, base64 encoded

* `private_key` - The private key in JSON format, base64 encoded. This is what you normally get as a file when creating
service account keys through the CLI or web console. This is only populated when creating a new key.

* `valid_after` - The key can be used after this timestamp. A timestamp in RFC3339 UTC "Zulu" format, accurate to nanoseconds. Example: "2014-10-02T15:01:23.045123456Z".

* `valid_before` - The key can be used before this timestamp.
A timestamp in RFC3339 UTC "Zulu" format, accurate to nanoseconds. Example: "2014-10-02T15:01:23.045123456Z".

* `key_origin` - The key origin. Possible values are `ORIGIN_UNSPECIFIED`, `USER_PROVIDED`, and `GOOGLE_PROVIDED`.

* `key_type` - The key type. Possible values are `KEY_TYPE_UNSPECIFIED`, `USER_MANAGED`, and `SYSTEM_MANAGED`.

* `disable_reason` - If the key is disabled, it may have a `disable_reason` describing why it was disabled. Possible values are `SERVICE_ACCOUNT_KEY_DISABLE_REASON_UNSPECIFIED`, `SERVICE_ACCOUNT_KEY_DISABLE_REASON_USER_INITIATED`, `SERVICE_ACCOUNT_KEY_DISABLE_REASON_EXPOSED`, and `SERVICE_ACCOUNT_KEY_DISABLE_REASON_COMPROMISE_DETECTED`.

* `extended_status` - Extended status provides permanent information about a service account key. Structure is [documented below](#nested_extended_status).

<a name="nested_extended_status"></a>The `extended_status` block contains:

* `key` - The key for this extended status.

* `value` - The value for the extended status.

## Import

This resource does not support import.
