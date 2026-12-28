---
subcategory: "Cloud Key Management Service"
description: |-
  Provides ephemeral access to secret data encrypted with Google Cloud KMS
---

# google_kms_secret

This ephemeral resource allows you to decrypt data encrypted with Google Cloud KMS and use the decrypted plaintext in your Terraform configuration without persisting the plaintext in Terraform state.

For more information see [the official documentation](https://cloud.google.com/kms/docs/encrypt-decrypt) and [API](https://cloud.google.com/kms/docs/reference/rest/v1/projects.locations.keyRings.cryptoKeys/decrypt).

## Example Usage

First, create a KMS KeyRing and CryptoKey using the resource definitions:

```hcl
resource "google_kms_key_ring" "my_key_ring" {
  project  = "my-project"
  name     = "my-key-ring"
  location = "us-central1"
}

resource "google_kms_crypto_key" "my_crypto_key" {
  name     = "my-crypto-key"
  key_ring = google_kms_key_ring.my_key_ring.id
}
```

Next, use the [Cloud SDK](https://cloud.google.com/sdk/gcloud/reference/kms/encrypt) to encrypt some sensitive information:

```bash
$ echo -n my-secret-password | gcloud kms encrypt \
> --project my-project \
> --location us-central1 \
> --keyring my-key-ring \
> --key my-crypto-key \
> --plaintext-file - \
> --ciphertext-file - \
> | base64
CiQAqD+xX4SXOSziF4a8JYvq4spfAuWhhYSNul33H85HnVtNQW4SOgDu2UZ46dQCRFl5MF6ekabviN8xq+F+2035ZJ85B+xTYXqNf4mZs0RJitnWWuXlYQh6axnnJYu3kDU=
```

Finally, decrypt the ciphertext ephemerally and pass the plaintext to a resource with write-only arguments, such as `google_secret_manager_secret_version`:

```hcl
ephemeral "google_kms_secret" "example" {
  crypto_key = google_kms_crypto_key.my_crypto_key.id
  ciphertext = "CiQAqD+xX4SXOSziF4a8JYvq4spfAuWhhYSNul33H85HnVtNQW4SOgDu2UZ46dQCRFl5MF6ekabviN8xq+F+2035ZJ85B+xTYXqNf4mZs0RJitnWWuXlYQh6axnnJYu3kDU="
}

resource "google_secret_manager_secret" "example" {
  secret_id = "my-secret"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "example" {
  secret                 = google_secret_manager_secret.example.id
  secret_data_wo         = ephemeral.google_kms_secret.example.plaintext
  secret_data_wo_version = 1
}
```

## Argument Reference

The following arguments are supported:

* `crypto_key` - (Required) The id of the CryptoKey that will be used to
  decrypt the provided ciphertext. Accepted formats:
  `{projectId}/{location}/{keyRingName}/{cryptoKeyName}`,
  `{location}/{keyRingName}/{cryptoKeyName}` (uses the provider project), or
  `projects/{projectId}/locations/{location}/keyRings/{keyRingName}/cryptoKeys/{cryptoKeyName}`.
* `ciphertext` - (Required) The ciphertext to be decrypted, encoded in base64.
* `additional_authenticated_data` - (Optional) The [additional authenticated data](https://cloud.google.com/kms/docs/additional-authenticated-data) used for integrity checks during encryption and decryption, encoded in base64.

## Attributes Reference

The following attribute is exported:

* `plaintext` - Contains the result of decrypting the provided ciphertext.
