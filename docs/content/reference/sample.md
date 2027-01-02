---
title: "MMv1 sample reference"
weight: 25
---

# MMv1 sample reference

A sample is a collection of one or more `steps`, where each step represents a distinct Terraform configuration and test step (for example, create, update). If `steps` is omitted (0-step shorthand), MMv1 expands the sample to a single step with `name` equal to the sample's `name`.

Each sample supports the following attributes at the top level, with more granular control inside each step.

---

## Sample Attributes (Top-Level)

These attributes are defined once for an entire sample.

* `name`: `snake_case` name for the overall sample. This is used for generating test names.
* `primary_resource_id`: The ID of the main resource under test for the entire sample. Tests use this to run additional checks automatically.
* `primary_resource_type`: Optional resource type override of the primary resource. Used for import assertion validations.
* `bootstrap_iam`: Specify member/role pairs that should exist before the test runs. This avoids race conditions on global IAM permissions. `{project_number}` and `{organization_id}` are replaced automatically.
* `min_version`: Sets a minimum provider version for the entire sample (for example, `beta`). When set on the resource or sample, MMv1 uses `ProtoV5ProviderBetaFactories` and every Google resource/data block in the template must set `provider = google-beta` (or `google-nightly`). Can be narrowed by `min_version` on an individual step.
* `exclude_test`: If `true`, no tests are generated for this entire sample.
* `exclude_basic_doc`: If `true`, excludes the first step of this sample from generated documentation and Open in Cloud Shell (OiCS) configs. By default, only the first step is included in docs and OiCS.
* `skip_vcr`: If `true`, skips VCR testing for the entire sample.
* `skip_test`: If not empty, the entire sample is skipped during tests. The value should be a link to a ticket explaining why.
* `skip_func`: A custom function call to run to determine if tests should be skipped.
* `region_override`: Overrides location/region identifiers specifically inside IAM assertion checks.
* `external_providers`: A list of external providers (such as `random`, `time`) needed for the sample.
* `sequential_test_group`: Optional `UpperCamelCase` grouping key (`^[A-Z][a-zA-Z0-9]*$`) that runs grouped samples in the same product sequentially as subtests under a single generated runner (`TestAcc<Product><Group>`). See [Sequential Test Groups](#sequential-test-groups).
* `tgc_skip_test`: Skips generated conversion tests specifically running inside the TGC (Terraform Google Conversion) suite (value should be a ticket link reason).

### Inheritable Defaults (Sample-Level)

You can also specify `config_path`, `resource_id_vars`, `vars`, `test_env_vars`, `test_vars_overrides`, `oics_vars_overrides`, and `ignore_read_extra` at the top `sample` level. Steps inherit these defaults and override any keys they specify (`ignore_read_extra` merges without duplicates).

* Sample-inherited variables in `vars`, `resource_id_vars`, and `test_vars_overrides` that are not referenced by a particular step's rendered test HCL are automatically pruned from that step's generated `context` map (so multi-step samples with different `.tf.tmpl` files do not fail per-step unused-variable checks). Sample validation still fails if a sample-level variable is unused across every loaded step.

### Sequential Test Groups

Use `sequential_test_group` when acceptance tests within the same product/service package (`services/<api_name>/`) mutate shared singletons or quotas and must not run concurrently with one another.

* **Cross-resource grouping & generated files:** Any number of samples on the same resource or across multiple resources in the same product can share a `sequential_test_group` key. Grouped samples emit unexported non-parallel helper functions in each resource's `resource_<product>_<resource>_generated_test.go`, and MMv1 generates a product-level runner file `services/<api_name>/<product_snake>_generated_test.go`. Each group runner calls `t.Parallel()` and executes its member subtests sequentially via `acctest.RunVcrSubtest`, so distinct sequential groups and ungrouped samples remain independent and run concurrently.
* **Naming behavior:**
  * Group runner function: `TestAcc<Product><Group>` (for example, product `Example` with `sequential_test_group: SharedSingleton` generates `TestAccExampleSharedSingleton`).
  * Subtest name: `<ResourceName>_<sampleNameCamel>Example` (full subtest path: `TestAcc<Product><Group>/<ResourceName>_<sampleNameCamel>Example`).
  * Per-resource helper function: `testAcc<ProductName><ResourceName>_<sampleNameCamel>ExampleTest`.
* **Validation rules:**
  * `sequential_test_group` must match `^[A-Z][a-zA-Z0-9]*$` (`UpperCamelCase`).
  * When `sequential_test_group` is set, the sample `name` must match `^[a-zA-Z][a-zA-Z0-9_]*$`.
  * Product-level validation rejects duplicate subtest names within a group and duplicate helper function names across groups in the same product (identical sample `name` values across different resources in the same group are allowed because `<ResourceName>` prefixes each subtest).
* **Attribute interactions:**
  * `exclude_test`: Takes precedence over `sequential_test_group`. When `exclude_test: true` is set on a grouped sample, no helper function or runner entry is generated for that sample (and groups with no remaining active members are omitted), while `sequential_test_group` and sample `name` format validation still apply.
  * `min_version`: Group membership respects resource, sample, and step `min_version` filtering for each target provider build. Samples excluded at the target version (or left with zero active steps) are omitted from that build's group, and groups with no active members are omitted (along with the runner file if no groups remain).
  * `skip_test`, `skip_func`, `skip_vcr`, `external_providers`, and `bootstrap_iam`: Preserved inside each member sample's helper function in `resource_<product>_<resource>_generated_test.go`, so skipping one sample skips only that subtest while the rest of the group still runs.
  * `iam_policy`: Generated IAM policy tests (`iam_<product>_<resource>_generated_test.go`) and IAM member list-query tests (`list_iam_<product>_<resource>_generated_test.go`) automatically inherit `sequential_test_group` from the sample config they reuse (`FirstTestConfig`, including `exclude_resource: true` IAM-only YAMLs). When that sample is grouped, those generated tests emit unexported non-parallel helpers (`testAcc<Product><Resource>Iam{Binding,Member,Policy}Generated[*_]Test`, `testAcc<Product><Resource>IamMemberListQuery_generatedTest`) and join the same `TestAcc<Product><Group>` runner under subtest names `<Resource>Iam{Binding,Member,Policy}Generated[*_]` and `<Resource>IamMemberListQuery_generated`.

---

## Step Attributes

A sample optionally contains a list of `steps` (omit `steps` for single-step samples). Each step has its own configuration and test-specific attributes.

* `name`: Optional `snake_case` name of the individual step. Defaults to the parent sample's `name` if omitted. Used for generating test configuration function names and documentation headers.
* `config_path`: The path to the step's configuration file. If omitted, inherits the sample-level `config_path`, or defaults to `templates/terraform/samples/services/{{product}}/{{step_name}}.tf.tmpl`. Omit `config_path` when it matches that default (unless needed by differently named steps inheriting from the sample) or repeats the parent sample's `config_path`.
* `resource_id_vars`: Key/value pairs to inject into the configuration file. Reference them with `{{index $.ResourceIdVars "key"}}`. Values here automatically receive a `tf-test` prefix and random suffix, unless they contain an underscore `_`, in which case they receive a `tf_test` prefix and random suffix. Do **not** prefix `resource_id_vars` values with `tf-test-` or `tf_test_` (MMv1 would double-prefix them). **Note:** If a resource name doesn't support hyphens `-` or underscores `_`, use `test_vars_overrides` instead. For non-identifier variables, use `vars`.
* `vars`: Key/value pairs that are copied directly to tests without a prefix. Reference with `{{index $.Vars "key"}}`. **Note:** This should ONLY be used for fields that vary between steps (for example, to test update functionality). Constant values should be hardcoded directly in the `.tf.tmpl` file. Set a value to `null` (or `~`) to unset the field in that step (`field = null` in generated tests, and omitted in generated documentation and OiCS configs).
* `test_env_vars`: Key/value pairs that map variable names to environment variables for tests (for example, `PROJECT_NAME`, `REGION`, `ORG_ID`).
* `test_vars_overrides`: Key/value pairs to override variables with literal Go expressions or helper calls specifically for tests. For net-new resources, declare parent Terraform resources directly in HCL rather than stubbing fake placeholder parent IDs via `test_vars_overrides` (unless the parent has no Terraform resource and cannot be created).
* `oics_vars_overrides`: Key/value pairs to override variables with literal values specifically for Open in Cloud Shell (OiCS) tutorial generation.
* `min_version`: Sets a minimum provider version for this specific step (for example, `beta`). **Note:** When used on a step inside a GA sample, MMv1 still generates `ProtoV5ProviderFactories` (backed by the beta provider in `google-beta` builds), so do **not** add `provider = google-beta` to that step's template.
* `ignore_read_extra`: A list of properties to ignore during the import test for this step, typically for write-only fields or configurable fields the API genuinely omits, normalizes, or augments on read. Include an adjacent comment explaining the verified API behavior for non-standard entries (standard entries such as Terraform-only `deletion_protection` or `deletion_policy` are exempt; see [Review a pull request]({{< ref "/code-review/review-pr" >}})), and ignore only the affected subfield(s) rather than blanket-ignoring an entire nested block. For `output: true` fields that change server-side without user activity, set [`volatile: true`]({{< ref "/reference/field#volatile" >}}) on the field instead—overlapping `ignore_read_extra` entries (exact or dot-delimited descendant paths) fail validation.
* `exclude_import_test`: If `true`, no import test is generated for this specific step.
* `include_step_doc`: If `true`, forces this specific step to be included in generated documentation and OiCS configs. By default, only the first step of a sample is included in docs and OiCS (undocumented steps are skipped in both). This overrides a top-level `exclude_basic_doc` setting if applied to the first step.

### Template Validation

* Templates execute with `missingkey=error` and strict map indexing (`strictIndex`), so referencing an undefined key via `index $.Vars`, `index $.ResourceIdVars`, or `index $.TestEnvVars` fails generation.
* Values in `vars`, `resource_id_vars`, and `oics_vars_overrides` are substituted verbatim into HCL templates and must not be wrapped in literal quotes (for example, use `DELETE`, not `'"DELETE"'`; literal Go string quotes belong only in `test_vars_overrides`).

---

## Example

```yaml
samples:
  - name: service_resource_update
    primary_resource_id: example
    bootstrap_iam:
      - member: "serviceAccount:service-{project_number}@gcp-sa-healthcare.iam.gserviceaccount.com"
        role: "roles/bigquery.dataEditor"
      - member: "serviceAccount:service-org-{organization_id}@gcp-sa-osconfig.iam.gserviceaccount.com"
        role: "roles/osconfig.serviceAgent"
    min_version: "beta"
    skip_vcr: true
    external_providers:
      - "time"
    resource_id_vars: # Inherited by all steps; unused keys are pruned per step
      dataset_id: "my-dataset"
      network_name: "my-network"
    steps:
      - name: service_resource_minimal # Matches templates/terraform/samples/services/{{product}}/service_resource_minimal.tf.tmpl
        vars: # Varies between steps to test update functionality
          description: "A minimal description"
        test_env_vars:
          org_id: "ORG_ID"
        test_vars_overrides:
          network_name: 'servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "service-resource-network-config")'
        ignore_read_extra:
          - 'foo'
        exclude_import_test: true
      - name: service_resource_update # Matches templates/terraform/samples/services/{{product}}/service_resource_update.tf.tmpl
        vars:
          description: "An updated description" # This value updates the description field
```

### Cross-Resource Sequential Test Group

Two resources in the same product (`mmv1/products/example/Parent.yaml` and `mmv1/products/example/Child.yaml`) can share a `sequential_test_group` key so their tests run sequentially under `TestAccExampleSharedSingleton`:

```yaml
# mmv1/products/example/Parent.yaml
samples:
  - name: basic
    primary_resource_id: example
    sequential_test_group: SharedSingleton # Subtest: Parent_basicExample

# mmv1/products/example/Child.yaml
samples:
  - name: basic
    primary_resource_id: example
    sequential_test_group: SharedSingleton # Subtest: Child_basicExample
```
