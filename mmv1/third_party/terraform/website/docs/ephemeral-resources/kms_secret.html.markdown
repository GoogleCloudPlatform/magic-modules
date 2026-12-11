---
subcategory: "Cloud Key Management Service"
description: |-
    Decrypts secret data with Google Cloud KMS without storing the plaintext in Terraform state.
---

# google_kms_secret

This ephemeral resource decrypts secret data with Google Cloud KMS and provides access to the plaintext without persisting it in Terraform's state. The base64-encoded `ciphertext` is typically produced beforehand with the `google_kms_secret_ciphertext` resource or the [Cloud SDK](https://cloud.google.com/sdk/gcloud/reference/kms/encrypt) (`gcloud kms encrypt ... | base64`).

For more information see [the official documentation](https://cloud.google.com/kms/docs/encrypt-decrypt).

## Example Usage

Use an ephemeral resource to pass decrypted secret data to a resource with write-only arguments, such as `google_secret_manager_secret_version`:

```hcl
ephemeral "google_kms_secret" "db_password" {
  crypto_key = google_kms_crypto_key.key.id
  ciphertext = var.db_password_ciphertext
}

resource "google_secret_manager_secret_version" "db_password" {
  secret                 = google_secret_manager_secret.db_password.id
  secret_data_wo         = ephemeral.google_kms_secret.db_password.plaintext
  secret_data_wo_version = 1
}
```

## Argument Reference

The following arguments are supported:

* `crypto_key` - (Required) The id of the CryptoKey that will be used to decrypt the provided ciphertext. This is represented by the format `{projectId}/{location}/{keyRingName}/{cryptoKeyName}`.
* `ciphertext` - (Required) The ciphertext to be decrypted, encoded in base64.
* `additional_authenticated_data` - (Optional) The [additional authenticated data](https://cloud.google.com/kms/docs/additional-authenticated-data) used for integrity checks during encryption and decryption, encoded in base64.

## Attributes Reference

The following attribute is exported:

* `plaintext` - Contains the result of decrypting the provided ciphertext. This attribute is sensitive and is never stored in Terraform state.
