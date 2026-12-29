---
title: "Add resource tests"
weight: 10
aliases:
  - /docs/how-to/add-mmv1-test
  - /how-to/add-mmv1-test
  - /develop/add-mmv1-test
  - /docs/how-to/add-handwritten-test
  - /how-to/add-handwritten-test
  - /develop/add-handwritten-test
  - /develop/test
  - /develop/test/test
---

# Add resource tests

This page describes how to add tests to a new resource in the `google` or `google-beta` Terraform provider.

The providers have two basic types of tests:

- Unit tests: test specific functions thoroughly. Unit tests do not interact with GCP APIs.
- Acceptance tests (aka VCR tests, or create and update tests): test that resources interact as expected with the APIs. Acceptance tests interact with GCP APIs, but should only test the provider's behavior in constructing the API requests and parsing the responses.

Acceptance tests are also called "VCR tests" because they use [`go-vcr`](https://github.com/dnaeon/go-vcr) to record and play back HTTP requests. This allows tests to run more quickly on PRs because the resources don't actually need to be created, updated, or destroyed by the live API.

For more information about testing, see the [official Terraform documentation](https://developer.hashicorp.com/terraform/plugin/sdkv2/testing/acceptance-tests).

## Before you begin

1. Determine whether your resources is using [MMv1 generation or handwritten]({{<ref "/" >}}).
2. If you are not adding tests to an in-progress PR, ensure that your `magic-modules`, `terraform-provider-google`, and `terraform-provider-google-beta` repositories are up to date.
   ```bash
   cd ~/magic-modules
   git checkout main && git clean -f . && git checkout -- . && git pull
   cd $GOPATH/src/github.com/hashicorp/terraform-provider-google
   git checkout main && git clean -f . && git checkout -- . && git pull
   cd $GOPATH/src/github.com/hashicorp/terraform-provider-google-beta
   git checkout main && git clean -f . && git checkout -- . && git pull
   ```

## Add unit tests

A unit test verifies isolated, package-owned Go logic—such as [diff suppress functions]({{<ref "/reference/field#diff_suppress_func" >}}), custom [validation functions]({{<ref "/reference/field#validation" >}}), `CustomizeDiff` branching, parsers, or custom expanders/flatteners—where breaking production behavior would fail an assertion.

Focus unit tests on behavior owned by the package under test, not Go's stdlib, the Terraform SDK, standard MMv1-generated code, or shared helpers already tested in their own package. Prefer acceptance tests for declarative schema behavior and standard CRUD.

Provider resource unit tests go alongside the resource in [`magic-modules/mmv1/third_party/terraform/services`](https://github.com/GoogleCloudPlatform/magic-modules/tree/main/mmv1/third_party/terraform/services) as `resource_PRODUCT_RESOURCE_test.go` (or `resource_PRODUCT_RESOURCE_internal_test.go` for unexported functions). Create the file if it does not already exist.

Unit tests should be named like `TestFunctionName` - for example, `TestDiskImageDiffSuppress` would contain tests for the `DiskImageDiffSuppress` function.

Example:

```go
func TestSignatureAlgorithmDiffSuppress(t *testing.T) {
   cases := map[string]struct {
      Old, New           string
      ExpectDiffSuppress bool
   }{
      "ECDSA_P256 equivalent": {
         Old:                "ECDSA_P256_SHA256",
         New:                "EC_SIGN_P256_SHA256",
         ExpectDiffSuppress: true,
      },
      // Additional cases excluded for brevity
   }

   for tn, tc := range cases {
      if signatureAlgorithmDiffSuppress("signature_algorithm", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
         t.Errorf("bad: %s, %q => %q expect DiffSuppress to return %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
      }
   }
}
```

## Add an acceptance test

An **acceptance test** verifies that a resource can be created, updated, and destroyed successfully.

> **Note:** All resources should have a "basic" test covering the minimal required fields. Additional tests should be added to cover all configurable fields, with updatable fields being covered by an update step. Updatable fields are fields that can be updated without recreating the entire resource; that is, they are not marked `immutable` in MMv1 or `ForceNew` in handwritten code. For full `SET`/`MODIFY`/`UNSET` coverage rules and `--exhaustive` validation patterns, see [Exhaustive acceptance testing]({{< ref "/test/exhaustive-testing" >}}).

Computed-only (`output: true` in MMv1, or `Computed: true` without `Optional`/`Required` in handwritten schemas) fields generally do not need new or separate acceptance tests—existing tests with `ImportStateVerify` already exercise read, flatten, and import. Add or update tests for an output-only field only when:

- The resource has no active acceptance test.
- The field is only populated when an optional parent block or feature is configured—extend an existing acceptance test to enable it rather than adding a new one.
- The field has non-trivial `custom_flatten` or decoder logic—prefer a focused [unit test]({{< ref "#add-unit-tests" >}}) (and run an existing acceptance test to verify live API responses).

To check that a service package's acceptance tests populate every output-only field, set `TF_ACC_CHECK_OUTPUT_FIELDS=1` (or `warn` to log without failing) and run the whole package:

```sh
TF_ACC=1 TF_ACC_CHECK_OUTPUT_FIELDS=1 go test ./google-beta/services/<product>
```

Each field on the package's managed resources must be set by at least one test. Scalar bools and numbers (`TypeBool`, `TypeInt`, `TypeFloat`) and deprecated fields are not checked. Datasources, ephemeral resources, and other resource types are not checked. To exclude a field that legitimately stays unset or is flaky:

- **MMv1 resources:** set [`ignore_output_check: true`]({{< ref "/reference/field#ignore_output_check" >}}) on the field.
- **Handwritten resources:** call `acctest.ExcludeOutputFields("<resource_type>", "<field>")` from `init()` in a service `*_test.go` file. Use `block.*` to exclude a whole block.
- **All resources:** add the field to the `"*"` entry of `outputFieldExclusions` in `mmv1/third_party/terraform/acctest/output_fields.go`.
- 

The output check is prone to false positives, and there are legitimate output fields that can't easily be exercised (like failure statuses and maintenance info). This is a useful validation step, but not exhaustive or foolproof.

When an acceptance test needs PEM certificates, public keys, or private keys (or other common fixtures), reuse committed shared fixtures in `mmv1/third_party/terraform/test-fixtures/` (such as `cert.pem` and `private-key.pem`) or service-local fixtures under `mmv1/third_party/terraform/services/<product>/test-fixtures/` rather than inline fake placeholders or split `"-----BEGIN " + "PRIVATE KEY-----"` strings. Reference shared fixtures via `../../test-fixtures/...` and service-local fixtures via `test-fixtures/...` (for example, `file("../../test-fixtures/cert.pem")` or `filebase64("../../test-fixtures/openapi.yaml")`)—MMv1 automatically renders all fixture paths as `/path/to/<file>` in generated docs. Add a new service-local fixture only when the shared ones do not fit.

{{% tabs "add-acceptance-test" %}}
{{< tab "MMv1" >}}

### Steps

1. Add an entry to your `RESOURCE_NAME.yaml` file's `samples` list. Each sample can contain multiple steps: the first step generates a `create` test, and subsequent steps generate in-place `update` tests (with `ResourceActionUpdate` plan checks and import/ResourceIdentity checks automatically). Prefer `samples` over handwritten tests for MMv1 resources, and extend existing samples or update tests instead of adding duplicates. For a comprehensive reference, see [MMv1 sample reference ↗]({{< ref "/reference/sample" >}}).

   When defining variables for your steps, follow these guidelines:
   - **Use `resource_id_vars` for resource identifiers** (like names or IDs) that need to be unique. Values automatically receive a `tf-test` prefix and random suffix, unless they contain an underscore `_`, in which case they receive a `tf_test` prefix and random suffix. If a resource name doesn't support hyphens `-` or underscores `_`, use `test_vars_overrides` instead. For non-identifier variables, use `vars`.
   - **Use `vars` only for fields that vary between steps** (for example, to test the update functionality of specific fields).
     - To unset a field in a step while reusing the same `.tf.tmpl` file, set its value to `null` (rendering `field = null` in generated tests and omitting the line in generated documentation and OiCS configs).
   - **Hardcode all other values** directly in the `.tf.tmpl` configuration file. Don't use `vars` for values that remain constant across all steps.
   ```yaml
   samples:
     # name is used to generate the test name.
     - name: "pubsub_topic_update"
       # primary_resource_id will be used for the Terraform resource id in the configuration file.
       primary_resource_id: "default"
       # min_version can be set at the top level if it applies to all steps.
       min_version: beta
       steps:
         # The first step defines the initial create configuration.
         # Step name: Matches the template file name by default (for example, pubsub_topic_minimal.tf.tmpl). Use config_path to override this.
         - name: "pubsub_topic_minimal" 
           # resource_id_vars contains key/value pairs to inject into the configuration file.
           # These can be referenced as a key inside `{{$.ResourceIdVars}}`.
           resource_id_vars:
             resource_name: "example-resource"
             network_name: "example-network"
           # test_vars_overrides contains literal overrides for variables in tests.
           test_vars_overrides:
             network_name: 'servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "pubsub-topic-network-config")'
         # Subsequent steps define update configurations.
         - name: "pubsub_topic_full"
           resource_id_vars:
             resource_name: "example-resource"
             network_name: "example-network"
           test_vars_overrides:
             network_name: 'servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "pubsub-topic-network-config")'
           # vars should ONLY be used for fields that vary between steps.
           # Fields that stay constant across steps should be hardcoded in the .tf.tmpl file.
           vars: 
             display_name: "Display Name"
         - name: "pubsub_topic_full"
           resource_id_vars:
             resource_name: "example-resource"
             network_name: "example-network"
           test_vars_overrides:
             network_name: 'servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "pubsub-topic-network-config")'
           vars:
             display_name: "Updated Display Name" # The new value for the updatable field
   ```

2. Create one or more `.tf.tmpl` files in `mmv1/templates/terraform/samples/services/SERVICE_NAME/`. The file names should match the step name (for example, `pubsub_topic_minimal.tf.tmpl` and `pubsub_topic_full.tf.tmpl`).
3. In those files, write the Terraform configuration for your test steps. This should include all required dependencies.

  `pubsub_topic_minimal.tf.tmpl`:
   ```tf
   resource "google_pubsub_topic" "{{.PrimaryResourceId}}" {
     name          = "{{index $.ResourceIdVars "resource_name"}}"
     network       = google_compute_network.network.name

     labels = {
       env = "test"
     }
   }

   resource "google_compute_network" "network" {
     name                    = "{{index $.ResourceIdVars "network_name"}}"
     auto_create_subnetworks = false
     routing_mode            = "REGIONAL"
   }
   ```

  `pubsub_topic_full.tf.tmpl`: (This file added the `display_name` variable).
   ```tf
   resource "google_pubsub_topic" "{{.PrimaryResourceId}}" {
     name          = "{{index $.ResourceIdVars "resource_name"}}"

     # This is an example of a field whose value changes between steps
     # to test update functionality of display_name
     display_name  = "{{index $.Vars "display_name"}}"
     
     # The rest of the fields can be baked in the configuration directly
     message_retention_duration = "86600s"
     labels = {
       env = "test"
     }
     
     network       = google_compute_network.network.name
   }

   resource "google_compute_network" "network" {
     name                    = "{{index $.ResourceIdVars "network_name"}}"
     auto_create_subnetworks = false
     routing_mode            = "REGIONAL"
   }
   ```

4. For beta-only resources or features:
   - If the resource or the whole test is beta-only
      - Add `provider = google-beta` to every resource in the file.
      - Add `min_version: beta` at the top sample level
   - If only a single test step is beta-only
      - Add `min_version: beta` at the individual step level
   - If a GA resource depends on a beta-only Terraform resource in tests, keep the resource schema ungated in GA, gate only the sample with `min_version: beta` (matching sibling conventions), and verify it against `google-beta` rather than gating the schema or adding a raw HTTP bootstrapper.

{{< /tab >}}
{{< tab "Handwritten" >}}

> [!NOTE]
> This workflow is an alternative for when the recommended `samples` generator framework is insufficient (for example, when you require a custom `CheckFunction` or other complex test assertions).

An update test ensures that updatable fields can be changed without recreating the entire resource. All updatable fields must be covered by at least one update test (often a single update step covering all fields is sufficient).

1. [Generate the beta provider]({{< ref "/develop/generate-providers" >}}).
2. From the beta provider, copy and paste the generated `*_generated_test.go` file into the appropriate service folder inside [`magic-modules/mmv1/third_party/terraform/services`](https://github.com/GoogleCloudPlatform/magic-modules/tree/main/mmv1/third_party/terraform/services) as a new file call `*_test.go`.
3. Using an editor of your choice, delete the `*DestroyProducer` function, and all but one test. The remaining test should be the "full" test, or if there is no "full" test, the "basic" test. This will be the starting point for your new update test.
4. Modify the `TestAcc*` *test function* to support updates.
   - Change the suffix of the test function to `_update`.
   - Copy the 2 `TestStep` blocks and paste them immediately after, so that there are 4 total test steps.
   - Change the suffix of the first `Config` value to `_full` (or `_basic`).
   - Change the suffix of the second `Config` value to `_update`.
   - Add `ConfigPlanChecks` to **every** in-place update (and in-place unset) step to verify that Terraform actually plans an in-place update (`plancheck.ResourceActionUpdate`). Without a `PreApply` plan check, a step can silently pass by destroying and recreating the resource instead of updating it, or by planning a no-op when a field change didn't take effect.
     - For other expected plan behaviors, use the corresponding `plancheck` helper (for example, `plancheck.ExpectResourceAction(..., plancheck.ResourceActionDestroyBeforeCreate)` or `plancheck.ResourceActionReplace` when explicitly testing `ForceNew` replacement, or `plancheck.ExpectEmptyPlan()` when verifying diff suppression).
     - Note that MMv1 `samples` generate `ResourceActionUpdate` plan checks automatically for subsequent steps.
   - Follow every `Config` step for an importable resource with an `ImportState: true` + `ImportStateVerify: true` step. Omit redundant `TestCheckResourceAttr` / `TestCheckResourceAttrSet` checks on fields already verified by `ImportStateVerify: true`; reserve explicit checks for values not round-tripped or listed in `ImportStateVerifyIgnore`.
   - The resulting test function would look similar to this:
   ```go
   import "github.com/hashicorp/terraform-plugin-testing/plancheck"

   func TestAccPubsubTopic_update(t *testing.T) {
      ...
      acctest.VcrTest(t, resource.TestCase{
         ...
         Steps: []resource.TestStep{
            {
               Config: testAccPubsubTopic_full(...),
            },
            {
               ...
            },
            {
               Config: testAccPubsubTopic_update(...),
               ConfigPlanChecks: resource.ConfigPlanChecks{
                  PreApply: []plancheck.PlanCheck{
                     plancheck.ExpectResourceAction("google_pubsub_topic.foo", plancheck.ResourceActionUpdate),
                  },
               },
            },
            {
               ...
            },
         },
      })
   }
   ```
5. Modify the `testAcc*` Terraform *template function* to support updates.
   - Copy the template function and paste it immediately after so that there are 2 template functions.
   - Change the suffix of the first template function to `_full` (or `_basic`).
   - Change the suffix of the second template function to `_update`.
   - The resulting template functions would look similar to this:
   ```go
   func testAccPubsubTopic_full(...) string {
       ...
   }

   func testAccPubsubTopic_update(...) string {
       ...
   }
   ```
   - **Tip:** If the steps only differ by field presence, you can reuse a single `testAcc*` template function with `acctest.Nprintf` instead of duplicating the function. Pass `nil` in `context` to unset a field in a step (rendering `field = null` in the test config).
6. Modify the test as needed.
   - Replace all occurrences of `github.com/hashicorp/terraform-provider-google-beta/google-beta` with `github.com/hashicorp/terraform-provider-google/google`
   - Modify the template function ending in `_update` so that updatable fields are changed or removed. This may require additions to the `context` map in the test function.
   - Remove the comments at the top of the file.
   - If beta-only fields are being tested, do the following:
     - Change the file suffix to `.go.tmpl`
     - Wrap each beta-only test in a separate version guard: `{{- if ne $.TargetVersionName "ga" -}}...{{- else }}...{{- end }}`
     - In each beta-only test, ensure that the TestCase sets `ProtoV5ProviderFactories: acctest.ProtoV5ProviderBetaFactories(t)`
     - In each beta-only test, ensure that all Terraform resources in all configs have `provider = google-beta` set

{{< /tab >}}
{{% /tabs %}}

## Enable new APIs in CI {#enable-apis}

Acceptance tests that run against the default CI project require the target GCP API to be enabled there. If your tests need a service not yet listed in [`.ci/infra/terraform/main.tf`](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/.ci/infra/terraform/main.tf):

- **Enable the API on the appropriate live CI projects first** (if you have access) so other PRs are not blocked waiting on the `.ci` PR. `.ci/infra/terraform/` has no automation, so editing `main.tf` only records the service for environment rebuilds and does not enable it live. If you do not have access to the shared CI projects, ask a reviewer or maintainer to enable the service.
- **Open a separate `.ci` PR** adding the service to `.ci/infra/terraform/main.tf`—do not bundle `.ci/` edits into your feature PR.

See [`.ci/infra/terraform/README.md`](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/.ci/infra/terraform/README.md#enabling-a-new-gcp-service) for the CI projects and exact steps.

## Bootstrap API resources {#bootstrapping}

Most acceptance tests run in a the default org and default test project, which means that they can conflict for quota, resource namespaces, and control over shared resources. You can work around these limitations with "bootstrapped" resources.

Declare test dependencies directly as Terraform resources in HCL whenever possible. Avoid adding new `bootstrap_test.go` files or raw `net/http` / `transport_tpg.SendRequest` bootstrap helpers unless the dependency is a genuine singleton, org-level, or non-deletable resource (or hits shared org/quota limits) and the helper is VCR-safe.

### CryptoKeys

There are a few functions provided for bootstrapping CryptoKeys, depending on your needs.

- `BootstrapKMSKeyWithPurposeInLocationAndName(t *testing.T, purpose, locationID, keyShortName string)`
- `BootstrapKMSKeyWithPurposeInLocation(t *testing.T, purpose, locationID string)`
  - Uses a default key name based on the purpose.
- `BootstrapKMSKeyWithPurpose(t *testing.T, purpose string)`
  - Uses `global` location and a key name based on the purpose.
- `BootstrapKMSKeyInLocation(t *testing.T, locationID string)`
  - Uses `ENCRYPT_DECRYPT` for the purpose and the corresponding key name.
- `BootstrapKMSKey(t *testing.T)`
  - Uses `global` location, `ENCRYPT_DECRYPT` for the purpose, and the corresponding key name for that purpose. 

Example usage:

{{% tabs "bootstrap-cryptokeys" %}}
{{< tab "MMv1" >}}
```yaml
samples:
  - name: service_resource_basic
    primary_resource_id: example
    steps:
      - name: service_resource_basic
        resource_id_vars:
          kms_key_name: 'kms-key'
        test_vars_overrides:
          kms_key_name: 'kms.BootstrapKMSKey(t).CryptoKey.Name'
```
{{< /tab >}}
{{< tab "Handwritten" >}}
```go
import (
  "github.com/hashicorp/terraform-provider-google/google/services/kms"
)

func TestAccProductResource_update(t *testing.T) {
   t.Parallel()

   context := map[string]interface{}{
      "kms": kms.BootstrapKMSKey(t).CryptoKey.Name,
      // other variables
   }
   // rest of test
}
```
{{< /tab >}}
{{% /tabs %}}

### IAM resources

Specify member/role pairs that should always exist. `{project_number}` will be replaced with the default project's project number. `{organization_id}` will be replaced with the "target" test organization's ID – we don't modify IAM in the main test org to avoid accidentally locking ourselves out.

Permissions attached to resources created _in_ a test should instead be provisioned with standard terraform resources.

Example usage:

{{% tabs "bootstrap-iam" %}}
{{< tab "MMv1" >}}
```yaml
# Project-level IAM
samples:
  - name: service_resource_basic
    primary_resource_id: example
    bootstrap_iam:
      - member: "serviceAccount:service-{project_number}@gcp-sa-healthcare.iam.gserviceaccount.com"
        role: "roles/bigquery.dataEditor"
    steps:
      - name: service_resource_basic
        config_path: samples/basic.tf.tmpl
```

```yaml
# Org-level IAM
samples:
  - name: service_resource_basic
    primary_resource_id: example
    bootstrap_iam:
      - member: "serviceAccount:service-org-{organization_id}@gcp-sa-osconfig.iam.gserviceaccount.com"
        role: "roles/osconfig.serviceAgent"
    steps:
      - name: service_resource_basic
        test_env_vars:
          org_id: ORG_TARGET # Resolves to envvar.GetTestOrgTargetFromEnv in tests
```
{{< /tab >}}
{{< tab "Handwritten" >}}
```go
// Project-level IAM
import (
  "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccProductResource_update(t *testing.T) {
    t.Parallel()

    resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
        {
            Member: "serviceAccount:service-{project_number}@gcp-sa-pubsub.iam.gserviceaccount.com",
            Role:   "roles/cloudkms.cryptoKeyEncrypterDecrypter",
        },
    })
    // rest of test
}
```
```go
// Org-level IAM
import (
  "github.com/hashicorp/terraform-provider-google/google/envvar"
  "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
)

func TestAccProductResource_update(t *testing.T) {
    t.Parallel()

    resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
        {
            Member: "serviceAccount:service-org-{organization_id}@gcp-sa-osconfig.iam.gserviceaccount.com",
            Role:   "roles/osconfig.serviceAgent",
        },
    })
    context := map[string]string{
        "org_id": envvar.GetTestOrgTargetFromEnv(t),
    }
    // rest of test
}
```
{{< /tab >}}
{{% /tabs %}}

### Networks

Bootstrapping networks can be useful for two reasons:

1. Resources like `google_service_networking_connection` use a consumer network and create a complementing tenant network which we don't control. These tenant networks never get cleaned up and they can accumulate to the point where a limit is reached for the organization. By reusing a consumer network across test runs, we can reduce the number of tenant networks that are needed. (Googlers: See b/146351146 for more context.)
2. Bootstrap networks used in tests (gke clusters, dataproc clusters...) to limit traffic to the default network (preventing conflicts).

When creating a bootstrapped network in a test, you can specify an identifier. Note that if the network is being used for a `google_service_networking_connection`, you should use an identifier unique to the test to avoid race conditions where multiple tests attempt to modify the connection at once.

You can also bootstrap one or more subnetworks within a bootstrapped network if necessary, to avoid subnetwork-level quotas and race conditions.

Example usage:

{{% tabs "bootstrap-networks" %}}
{{< tab "MMv1" >}}
```yaml
samples:
  - name: service_resource_basic
    primary_resource_id: example
    steps:
      - name: service_resource_basic
        resource_id_vars:
          network_name: 'default'
          subnetwork_name: 'default'
        test_vars_overrides:
          network_name: 'tpgcompute.BootstrapSharedTestNetwork(t, "network-identifier")'
          subnetwork_name: 'tpgcompute.BootstrapSubnet(t, "subnet-identifier", tpgcompute.BootstrapSharedTestNetwork(t, "network-identifier"))'
```
{{< /tab >}}
{{< tab "Handwritten" >}}
```go
import (
  tpgcompute "github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccProductResource_update(t *testing.T) {
   t.Parallel()

   networkName := 
   subnetName := 
   context := map[string]interface{}{
      "network_name": tpgcompute.BootstrapSharedTestNetwork(t, "network-identifier"),
      "subnetwork_name": tpgcompute.BootstrapSubnet(t, "subnet-identifier", tpgcompute.BootstrapSharedTestNetwork(t, "network-identifier")),
      // other variables
   }
   // rest of test
}
```
{{< /tab >}}
{{% /tabs %}}

## Create test projects
If [bootstrapping]({{< ref "#bootstrapping" >}}) doesn't work or isn't an option for some reason, you can also work around project quota issues or test project-global resources by creating a new test project. You will also need to enable any necessary APIs and wait for their enablement to propagate.

```go
import (
  "testing"


  "github.com/hashicorp/terraform-plugin-testing/helper/resource"
  "github.com/hashicorp/terraform-provider-google/google/acctest"
  "github.com/hashicorp/terraform-provider-google/google/envvar"
)
func TestAccProductResourceName_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix":   acctest.RandString(t, 10),
		"billing_account": envvar.GetTestBillingAccountFromEnv(t),
		"org_id":          envvar.GetTestOrgFromEnv(t),
	}
  acctest.VcrTest(t, resource.TestCase{
    // ...
    // Add ExternalProviders so you can use `time_sleep`
    ExternalProviders: map[string]resource.ExternalProvider{
      "time": {},
    },
    Steps: []resource.TestStep{
      {
        testAccProductResourceName_update1(context),
      },
      // ...
    },
  })
}

func testAccProductResourceName_update1(context map[string]interface{}) string {
  return acctest.Nprintf(`
// Set up a test project
resource "google_project" "project" {
  project_id      = "tf-test%{random_suffix}"
  name            = "tf-test%{random_suffix}"
  org_id          = "%{org_id}"
  billing_account = "%{billing_account}"
  deletion_policy = "DELETE"
}

// Enable APIs in a deterministic order to avoid inconsistent VCR recordings
// (use depends_on in handwritten/test-only configs; use skip_vcr: true on user-facing doc samples)
resource "google_project_service" "servicenetworking" {
  project = google_project.project.project_id
  service = "servicenetworking.googleapis.com"
}

resource "google_project_service" "compute" {
  project = google_project.project.project_id
  service = "compute.googleapis.com"
  depends_on = [google_project_service.servicenetworking]
}

// wait for API enablement
resource "time_sleep" "wait_120_seconds" {
  create_duration = "120s"
  depends_on = [google_project_service.compute]
}

resource "google_product_resource" "example" {
  // ...
  depends_on = [time_sleep.wait_120_seconds]
}

`, context)
}
```

## Sleeping in tests {#sleeping-in-tests}

When a handwritten Go acceptance test needs to wait (for example, inside `PreConfig`, a polling loop, or a `Check` function), use `acctest.Sleep(duration)` (or `acctest.SleepTestCheckFunc(duration)` as a `resource.TestCheckFunc`) instead of `time.Sleep(duration)`:

```go
acctest.Sleep(15 * time.Second)
```

`acctest.Sleep` is a no-op during VCR `REPLAYING` mode so PR tests don't burn wall-clock time sleeping between replayed HTTP interactions. Use `acctest.Sleep` consistently throughout handwritten tests—even in tests currently skipped in VCR—so all test sleeps remain VCR-safe.

For waits inside Terraform HCL configurations (such as waiting for API enablement to propagate), use the `time_sleep` resource as shown in [Create test projects](#create-test-projects).

## Skip tests in VCR replaying mode {#skip-vcr}

Acceptance tests are run in VCR replaying mode on PRs (using pre-recorded HTTP requests and responses) to reduce the time it takes to present results to contributors. However, not all resources or tests are possible to run in replaying mode. Incompatible tests should be skipped during VCR replaying mode. They will still run in our nightly test suite.

Any added or modified `t.Skip`, `acctest.SkipIfVcr`, `exclude_test`, `skip_test`, `skip_vcr`, or `skip_func` must include a clear justification comment and must not be used to bypass a failing test or leave a new field untested without prior maintainer sign-off.

{{% tabs "skipping-tests-in-vcr-replaying" %}}
{{< tab "Skip a generated test" >}}
Skipping acceptance tests that are generated from example files can be achieved by adding `skip_vcr: true` in the example's YAML:

```yaml
samples:
- name: 'bigtable_app_profile_anycluster'
   ...

   # bigtable instance does not use the shared HTTP client, this test creates an instance
   skip_vcr: true
   steps:
     - name: service_resource_basic
```

If you skip a test in VCR mode, include a code comment explaining the reason for skipping (for example, a link to a GitHub issue.)

{{< /tab >}}
{{< tab "Skip a handwritten test" >}}
Skipping acceptance tests that are handwritten can be achieved by adding `acctest.SkipIfVcr(t)` at the start of the test:

```go
func TestAccPubsubTopic_update(t *testing.T) {
      acctest.SkipIfVcr(t) // See: https://github.com/hashicorp/terraform-provider-google/issues/9999
      acctest.VcrTest(t, resource.TestCase{ ... })
}
```

If you skip a test in VCR mode, include a code comment explaining the reason for skipping (for example, a link to a GitHub issue.)

{{< /tab >}}
{{% /tabs %}}

## Time-based skips {#skip-until-time}

Acceptance tests can be marked to be skipped until a certain future date, such as the projected date of a launch or
rollout. This should generally be added after coordinating with your reviewer to capture a successful test run such as
through a local run with an allowlisted project, against staging, etc.

Please include a comment with context where the skip is defined.

{{% tabs "skipping-tests-until-time" %}}
{{< tab "Skip a generated test" >}}
Skipping acceptance tests that are generated from example files can be achieved by adding `skip_func: acctest.SkipTestUntil(t, "YYYY-MM-DD")` in the example's YAML:

```yaml
samples:
- name: 'compute_address_basic'
   ...
  skip_func: acctest.SkipTestUntil(t, "2026-01-31")  # waiting for rollout
  steps:
    - name: service_resource_basic
```

{{< /tab >}}
{{< tab "Skip a handwritten test" >}}
Skipping acceptance tests that are handwritten can be achieved by adding `acctest.SkipTestUntil(t, "YYYY-MM-DD")` at the start of the test:

```go
func TestAccPubsubTopic_update(t *testing.T) {
      acctest.SkipTestUntil(t, "2026-01-31") // b/1234567890
      acctest.VcrTest(t, resource.TestCase{ ... })
}
```

{{< /tab >}}
{{% /tabs %}}


### Reasons that tests are skipped in VCR replaying mode

| Problem                                          | How to fix/Other info  | Skip in VCR replaying? |
| ------------------------------------------------ | ---------------------- |------------- |
| *Incorrect or insufficient data is present in VCR recordings to replay tests*.  Tests will fail with `Requested interaction not found` errors during REPLAYING mode | Make sure that you're not introducing randomness into the test (such as the `random` provider, `uuid()`, or `timestamp()`), or non-deterministic parallel request ordering (such as multiple `google_project_service` resources batched in varying `serviceIds` order in `services:batchEnable`, or concurrent `google_*_iam_member` / `google_*_iam_binding` read-modify-write loops on the same parent). In handwritten or test-only configs (`exclude_basic_doc: true`), enforce deterministic ordering with `depends_on`. In user-facing documentation samples, do **not** add test-only `depends_on` noise—set `skip_vcr: true` with a reason comment instead. | Skip in VCR for user-facing doc samples, or if non-determinism cannot be avoided in test-only configs. |
*Bigtable acceptance tests aren't working in VCR mode*. `Requested interaction not found` errors are seen during Bigtable tests run in REPLAYING mode | Currently the provider uses a separate client than the rest of the provider to interact with the Bigtable API. As HTTP traffic to the Bigtable API doesn't go via the shared client it cannot be recorded in RECORDING mode.| Skip the test in VCR for Bigtable. |
| *Using multiple provider aliases doesn't work in VCR*. You may have two instances of the google provider in the test config but one of them doesn't seem to be using its provider arguments - for example, using the wrong default project. | See this GitHub issue: https://github.com/hashicorp/terraform-provider-google/issues/20019 . The problem is that, due to how the VCR system works, one provider instance will be configured and the other will be forced to reuse the first instance's configuration, despite them being given different provider arguments. |  Skip the test in VCR is using aliases is unavoidable. |
| *Using multiple versions of the google/google-beta provider in a single test isn't working in VCR*. Unexpected test failures may occur during tests in REPLAYING mode where `ExternalProviders` is used to pull in past versions of the google/google-beta provider. | When ExternalProviders is used to pulling in other versions of the provider, any HTTP traffic through the external provider will not be recorded. If the HTTP traffic produces an unexpected result or returns an API error then the test will fail in REPLAYING mode. | Skip the test in VCR when testing the current provider behaviour versus previous released versions. |

Some additional things to bear in mind are that VCR tests in REPLAYING mode will still interact with GCP APIs somewhat. For example:

- When the provider is configured it will use credentials to obtain access tokens from GCP
- Some acceptance tests use bootstrapping functions that ensure long-lived resources are present in a testing project before the provider is tested.

These tests can still run in VCR replaying mode; however, REPLAYING mode can't be used as a way to completely avoid HTTP traffic generally or with GCP APIs.


## What's next?

[Run your tests]({{< ref "/test/run-tests" >}})

## References

* [Official Terraform documentation on Acceptance Tests](https://developer.hashicorp.com/terraform/plugin/sdkv2/testing/acceptance-tests)
* [MMv1 resource reference: `samples` ↗]({{<ref "/reference/resource#samples" >}})

