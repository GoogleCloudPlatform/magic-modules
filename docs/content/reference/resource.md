---
title: "MMv1 resource reference"
weight: 10
aliases:
  - /reference/resource-reference
  - /reference/iam-policy-reference
  - /develop/resource-reference
---

# MMv1 resource reference

This page documents commonly-used properties for resources. For a full list of
available properties, see [resource.go ↗](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/api/resource.go).

## Basic

### `name`

API resource name.

### `description`

Resource description. Used in documentation.

Example:

```yaml
description: |
  This is a multi-line description
  of a resource. All multi-line descriptions must follow
  this format of using a vertical bar followed by a line-break,
  with the remaining description being indented.
```

### `references`

Links to reference documentation for a resource. Contains two attributes:

- `guides`: Link to quickstart in the API's Guides section
- `api`: Link to the REST API reference for the resource

Example:

```yaml
references:
  guides:
    'Create and connect to a database': 'https://cloud.google.com/alloydb/docs/quickstart/create-and-connect'
  api: 'https://cloud.google.com/alloydb/docs/reference/rest/v1/projects.locations.backups'
```

### `min_version: beta`
Marks the field (and any subfields) as beta-only. Ensure a beta version block
is present in provider.yaml.

### `docs`
Inserts styled markdown into the header of the resource's page in the provider
documentation. Can contain two attributes:

- `warning`: Warning text which will be displayed at the top of the resource docs on a yellow background.
- `note`: Note text which will be displayed at the top of the resource docs on a blue background.

Example:

```yaml
docs:
  warning: |
    This is a multi-line warning and will be
    displayed on a yellow background.
  note: |
    This is a multi-line note and will be
    displayed on a blue background.
```


## API interactions

### `base_url`

URL for the resource's [standard List method](https://google.aip.dev/132).
Terraform field names enclosed in double curly braces are replaced with
the field values from the resource at runtime.

```yaml
base_url: 'projects/{{project}}/locations/{{location}}/resourcenames'
```

### `self_link`

URL for the resource's [standard Get method](https://google.aip.dev/131).
Terraform field names enclosed in double curly braces are replaced with
the field values from the resource at runtime.

```yaml
self_link: 'projects/{{project}}/locations/{{location}}/resourcenames/{{name}}'
```

### `read_query_params`

Additional query parameters to append to `GET` requests (for example, `view=FULL` when the default view omits fields).

```yaml
read_query_params: '?view=FULL'
```

### `immutable`

If true, the resource and all its fields are considered immutable - that is,
only creatable, not updatable. Individual fields can override this for themselves and
their subfields with [`update_url`]({{< ref "/reference/field#update_url" >}})
if they have a custom update method in the API.

See [Best practices: Immutable fields]({{< ref "/best-practices/immutable-fields/" >}}) for more information.

Default: `false`

Example:

```yaml
immutable: true
```

### `timeouts`

Overrides one or more timeouts, in minutes. All timeouts default to 20.

Example:

```yaml
timeouts:
  insert_minutes: 40
  update_minutes: 40
  delete_minutes: 40
```

### `create_url`

URL for the resource's [standard Create method](https://google.aip.dev/133), including query parameters.
Terraform field names enclosed in double curly braces are replaced with
the field values from the resource at runtime.

Example:

```yaml
create_url: 'projects/{{project}}/locations/{{location}}/resourcenames?resourceId={{name}}'
```

### `create_verb`

Overrides the HTTP verb used to create a new resource.
Allowed values: `'POST'`, `'PUT'`, `'PATCH'`.

Default: `'POST'`

```yaml
create_verb: 'PATCH'
```

### `update_url`
Overrides the URL for the resource's [standard Update method](https://google.aip.dev/134).
If unset, the [`self_link` URL](#self_link) is used by default.
Terraform field names enclosed in double curly braces are replaced with
the field values from the resource at runtime.

```yaml
update_url: 'projects/{{project}}/locations/{{location}}/resourcenames/{{name}}'
```

### `update_verb`

The HTTP verb used to update a resource. Allowed values: `'POST'`, `'PUT'`, `'PATCH'`.

Default: `'PUT'`.

Example:

```yaml
update_verb: 'PATCH'
```

### `update_mask`

If true, the resource sets an `updateMask` query parameter listing modified
fields when updating the resource. If false, it doesn't.

If an API rejects a top-level nested object name in `updateMask` (for example,
because it contains immutable or output-only subfields) and expects leaf paths
instead, set [`update_mask_fields`]({{< ref "/reference/field#update_mask_fields" >}})
on the top-level field rather than rewriting `updateMask` in custom code.

Default: `false`

Example:

```yaml
update_mask: true
```

### `delete_url`

Overrides the URL for the resource's [standard Delete method](https://google.aip.dev/135).
If unset, the [`self_link` URL](#self_link) is used by default.
Terraform field names enclosed in double curly braces are replaced with
the field values from the resource at runtime.

Example:

```yaml
delete_url: 'projects/{{project}}/locations/{{location}}/resourcenames/{{name}}'
```

### `delete_verb`
Overrides the HTTP verb used to delete a resource.
Allowed values: `'POST'`, `'PUT'`, `'PATCH'`, `'DELETE'`.

Default: `'DELETE'`

Example:

```yaml
delete_verb: 'POST'
```

### `exclude_delete`
If true, deleting the resource will only remove it from the Terraform state and will not call an API. If false, deleting the resource will run the standard deletion behavior and/or any [custom code]({{< ref "/develop/custom-code" >}}) related to deletion.
This should be used if the resource can never be deleted in the API, and there is no other reasonable action to take on deletion. See [Deletion policy]({{< ref "/best-practices/deletion-policy" >}}) for more information.

```yaml
exclude_delete: true
```

### `autogen_async`

If true, code for handling long-running operations is generated along with
the resource. If false, that code isn't generated and must be handwritten.

Default: `false`

```yaml
autogen_async: true
```

### `async`

Sets parameters for handling operations returned by the API. Can contain several attributes:

- `actions`: Overrides which API calls return operations. Default: `['create', 'update', 'delete']`
- `operation.base_url`: This should always be set to `'{{op_id}}'` unless you know that's wrong.
- `result.resource_inside_response`: If true, the provider sets the resource's Terraform ID after
  the resource is created, taking into account values that are set by the API at create time. This
  is only possible when the completed operation's JSON includes the created resource in the
  "response" field. If false, the provider sets the resource's Terraform ID before the resource is
  created, based only on the resource configuration. Default: `false`.

Example:

```yaml
async:
  actions: ['create', 'update', 'delete']
  operation:
    base_url: '{{op_id}}'
  result:
    resource_inside_response: true
```

### `error_retry_predicates`

An array of function names that determine whether an error is retryable. Only add predicates with a narrow scope and clear justification—do not broadly retry ambiguous errors such as `13 / INTERNAL` or generic `404`s. See [Custom retry handling]({{< ref "/develop/custom-code#custom-retry-handling" >}}) for guidelines.

```yaml
error_retry_predicates:
  - 'transport_tpg.IamMemberMissing'
```

### `error_abort_predicates`

An array of function names that determine whether an error is not retryable.

```yaml
error_abort_predicates:
  - 'transport_tpg.Is429QuotaError'
```

### `import_format`

Specifies custom import ID patterns when the resource uses `custom_import` or parameters that cannot be derived from `base_url`. See [`import_format` in `resource.go`](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/api/resource.go).

```yaml
import_format:
  - 'projects/{{project}}/locations/{{location}}/resourcenames/{{name}}'
  - '{{name}}'
```

## IAM resources

### `iam_policy`

Allows configuration of generated IAM resources. Supports the following common
attributes – for a full reference, see
[iam_policy.rb ↗](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/api/resource/iam_policy.go):

- `parent_resource_attribute`: Name of the field on the terraform IAM resources
  which references the parent resource.
- `method_name_separator`: Character preceding setIamPolicy in the full URL for
  the API method. Usually `:`.
- `fetch_iam_policy_verb`: HTTP method for getIamPolicy. Usually `'POST'`.
  Allowed values: `'GET'`, `'POST'`. Default: `'GET'`
- `set_iam_policy_verb`: HTTP method for getIamPolicy. Usually `'POST'`.
  Allowed values: `'POST'`, `'PUT'`. Default: `'POST'`
- `import_format`: Must match the parent resource's `import_format` (or `self_link` if
  `import_format` is unset), but with the `parent_resource_attribute`
  value substituted for the final field.
- `allowed_iam_role`: Valid IAM role that can be set by generated tests. Default: `'roles/viewer'`
- `iam_conditions_request_type`: If IAM conditions are supported, set this attribute to indicate how the
  conditions should be passed to the API. Allowed values: `'QUERY_PARAM'`,
  `'REQUEST_BODY'`, `'QUERY_PARAM_NESTED'`. Note: `'QUERY_PARAM_NESTED'` should
  only be used if the query param field contains a `.`
- `min_version: beta`: Marks IAM support as beta-only.

Example:

```yaml
iam_policy:
  parent_resource_attribute: 'cloud_function'
  method_name_separator: ':'
  fetch_iam_policy_verb: :POST
  import_format:
    - 'projects/{{project}}/locations/{{location}}/resourcenames/{{cloud_function}}',
    - '{{cloud_function}}'
  allowed_iam_role: 'roles/viewer'
  iam_conditions_request_type: :REQUEST_BODY
  min_version: beta
```

## Data sources

### `datasource_experimental`

Generates a data source that reads one existing resource. The data source has the same name as
the resource, for example `google_compute_backend_bucket`. This feature is experimental and
[supports only some data sources](#datasource-limitations). For other data sources,
[add a handwritten data source]({{< ref "/develop/add-handwritten-datasource" >}}) instead.

Can contain two attributes:

- `generate`: If true, generates the data source and its documentation. Default: `false`
- `exclude_test`: If true, doesn't generate an acceptance test for the data source. Set this only
  for data sources that [the generated test doesn't support](#datasource-test-limitations), and
  cover them with a handwritten test instead. Default: `false`

Example:

```yaml
datasource_experimental:
  generate: true
```

#### Generation limitations {#datasource-limitations}

Generation has the following limitations. If a data source needs something that generation
doesn't support, write a handwritten data source instead.

- **It only supports singular data sources for MMv1 resources.** The data source reads one
  resource that's generated from MMv1 YAML, so it doesn't support handwritten resources or
  resources with `exclude_resource: true`. It always has the same name as the resource. Plural
  data sources and data sources that aren't backed by a resource need to be handwritten. IAM
  policy data sources are generated through [`iam_policy`](#iam_policy).
- **It only supports identifiers in the form that `id_format` uses.** Arguments are substituted
  into the URL as given, so the data source doesn't accept a full resource path or self link
  where `id_format` expects a short name.
- **It doesn't support custom read behavior.** The data source reads the resource with the
  resource's read code, including its custom code.
- **It always uses the resource's schema and versions.** The data source has every resource
  field and is available at the same versions (GA, beta, etc.) as the resource.
- **It uses the resource's field descriptions.** Argument descriptions in the generated page come
  from the resource YAML, including wording that only applies to the resource. Reword the field's
  `description` so that it's accurate for both, or write a handwritten data source.
- **It only generates a standard documentation page.** The page has one example, which is built
  from the resource's first sample and references that sample's resource without including it. If
  the resource has no samples, the example is empty. It doesn't include the resource's
  [`docs`](#docs) note or warning, and it doesn't support notes of its own.

#### Generated test limitations {#datasource-test-limitations}

The generated test creates the resource from the first sample that generates tests at the version
being generated (one without `exclude_test`), using that sample's first step. It then checks that
the data source's state matches the resource's. For data sources that it doesn't support, set
`exclude_test: true` and cover the data source with a handwritten test
(`data_source_<resource>_test.go` in `mmv1/third_party/terraform/services/<product>/`). Don't use
`exclude_test: true` to leave a data source untested. If there's no handwritten test, add one.

- **It requires a sample that generates tests.** Without one, the generated test file has no
  tests.
- **It doesn't support `skip_test` or `skip_vcr`.** The test runs even if the sample sets them.
- **It only supports helpers from the `acctest`, `envvar` and `tpgresource` packages.** If the
  sample's `test_vars_overrides` call a helper from another package, such as
  `servicenetworking.BootstrapSharedServiceNetworkingConnection`, the test doesn't compile.
- **It requires the data source's state to match the resource's.** The test fails if a compared
  field differs, for example when the data source reads a reference as a full URL but the
  resource stores a relative path.
- **It only compares some fields, from one sample.** It doesn't compare fields that are only URL
  parameters, reference (`ResourceRef`) fields, or fields that the resource's import test ignores
  (such as `ignore_read` fields and the step's `ignore_read_extra`). Keep the handwritten test if
  it checks more.

## Resource behavior

### `custom_code`

Injects arbitrary logic into a generated resource. For more information, see [Add custom resource code]({{< ref "/develop/custom-code" >}}).

### `mutex`

All resources (of all kinds) that share a mutex value will block rather than
executing concurrent API requests. Terraform field names enclosed in double
curly braces are replaced with the field values from the resource at runtime.

Example:

```yaml
mutex: 'alloydb/instance/{{name}}'
```

## Sweeper

Sweepers are a testing infrastructure mechanism that automatically clean up resources created during tests. They run before tests start and can be run manually to clean up dangling resources. Sweepers help prevent test failures due to resource quota limits and reduce cloud infrastructure costs by removing test resources that were not properly cleaned up.

Sweeper generation is enabled by default, except in the following conditions which require customization here:

- Resources with custom deletion code
- Resources with parent-child relationships (unless the parent relationship is configured)
- Resources with complex URL parameters that aren't simple region/project parameters

Define the sweeper block in a resource to override these exclusions and enable sweeper generation for that resource.

### `exclude_sweeper`

If set to `true`, no sweeper will be generated for this resource. This is useful for resources that cannot or should not be automatically cleaned up.

Default: `false`

Example:

```yaml
exclude_sweeper: true
```

### `sweeper`

Configures how test resources are swept (cleaned up) after tests. The sweeper system helps ensure resources created during tests are properly removed, even when tests fail unexpectedly. All fields within the `sweeper` block are optional, with reasonable defaults provided when not specified. See [sweeper.go ↗](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/api/resource/sweeper.go) for the implementation.

- `identifier_field`: Specifies which field in the API resource object should be used to identify resources for deletion. If not specified, defaults to "name" if present in the resource, otherwise falls back to "id".

- `prefixes`: Specifies name prefixes that identify resources eligible for sweeping. Resources whose names start with any of these prefixes will be deleted. By default, resources with the `tf-test-` prefix are automatically eligible for sweeping even if no prefixes are specified.

- `url_substitutions`: Allows customizing URL parameters when listing resources. Each map entry represents a set of key-value pairs to substitute in the URL template. This is commonly used to specify regions to sweep in. If not specified, the sweeper will only run in the default region (us-central1) and zone (us-central1-a).

- `dependencies`: Lists other resource types that must be swept before this one. This ensures proper cleanup order for resources with dependencies. If not specified, no dependencies are assumed.

- `parent`: Configures sweeping for resources that depend on parent resources (like a nodepool that belongs to a cluster).

  Required fields:
  - `resource_type`: The type of the parent resource (for example, "google_container_cluster")
  - `child_field`: The field in your resource that references the parent (for example, "cluster")
  - At least one of `parent_field` or `template` is required

  Options for getting parent reference:
  - `parent_field`: The field from parent to use (typically "name" or "id")
  - `template`: A template string like "projects/{{project}}/locations/{{location}}/clusters/{{value}}" 
  
  Options for processing the parent field value:
  - `parent_field_extract_name`: When set to true, extracts just the resource name from a self_link URL by taking the portion after the last slash. This is useful when the parent field contains a fully-qualified resource URL (like "https://www.googleapis.com/compute/v1/projects/my-project/global/networks/my-network" or "projects/my-project/zones/us-central1-a/instances/my-instance") but you only need the final resource name component ("my-network" or "my-instance").
  
  - `parent_field_regex`: A regex pattern with a capture group to extract a specific portion of the parent field value. This is useful when you need more control over extracting parts of complex resource identifiers. The pattern must contain at least one capture group (in parentheses), and the first capture group's match will be used as the extracted value.

- `query_string`: Allows appending additional query parameters to the resource's delete URL when performing delete operations. Format should include the starting character, for example, "?force=true" or "&verbose=true". If not specified, no additional query parameters are added.

- `ensure_value`: Specifies a field that must be set to a specific value before deletion. Used for resources that have fields like 'deletionProtectionEnabled' that must be explicitly disabled before the resource can be deleted. All fields within the `ensure_value` block are required except `include_full_resource`:
  
  - `field`: The API field name that needs to be updated before deletion. Can include dot notation for nested fields (for example, "settings.deletionProtectionEnabled").
  
  - `value`: The required value that `field` must be set to before deletion. For boolean fields use "true" or "false", for integers use string representation, for string fields use the exact string value required.
  
  - `include_full_resource`: Determines whether to send the entire resource object with the updated field (true) or to send just the field that needs updating (false). Some APIs require the full resource to be sent in update operations. Default: `false`.

Examples:

Basic sweeper configuration:

```yaml
sweeper:
  prefixes:
    - "tf-test-"
    - "tmp-"
```

Sweeper with parent-child relationship (basic):

```yaml
sweeper:
  dependencies: # sweep google_compute_instance before attempting to sweep this resource
    - "google_compute_instance"
  parent:
    resource_type: "google_container_cluster"
    parent_field: "name"
    child_field: "cluster"
```

Sweeper with parent_field_extract_name:

```yaml
sweeper:
  parent:
    resource_type: "google_compute_network"
    parent_field: "selfLink"  # Contains: "projects/my-project/global/networks/my-network"
    parent_field_extract_name: true  # Extracts just "my-network"
    child_field: "network"
```

Sweeper with parent template and pre-deletion field update:

```yaml
sweeper:
  parent:
    resource_type: "google_container_cluster"
    template: "projects/{{project}}/locations/{{location}}/clusters/{{value}}"
    parent_field: "displayName"  # Provides the value for {{value}}
    child_field: "cluster"
  ensure_value:
    field: "deletionProtection"
    value: "false"
    include_full_resource: false

```

Sweeper with URL substitutions for multiple regions:

```yaml
sweeper:
  url_substitutions:
    - collection_id: default_collection
      region: global
    - collection_id: default_collection
      region: eu
```

Sweeper with URL substitutions specifying only regions:

```yaml
sweeper:
  identifier_field: "displayName"
  url_substitutions:
    - region: "us-central1"
    - region: "us-east1"
    - region: "europe-west1"
```

## Fields

### `virtual_fields`

Contains a list of [virtual_fields]({{< ref "/develop/client-side-fields" >}}). By convention,
these should be fields that do not get sent to the API, and are instead used to modify
the behavior of a Terraform resource such as `deletion_protection`.

### `extra_metadata_fields`

Optional list of additional entries to emit in the resource's generated
`*_generated_meta.yaml` file when normal property traversal does not capture them
(for example, when the auto-generated `project` field is mirrored to a nested API
field via a custom expander, or for fields added via `custom_code.extra_schema_entry`).
This should only be used sparingly, in cases that can't be handled with standard tooling.

Each entry supports:
- `api_field`: REST API field path (e.g., `rowAccessPolicyReference.projectId`). Required unless `provider_only` is `true`.
- `field`: Terraform schema field path (e.g., `project`). Required if `provider_only` is `true` or if it cannot be inferred from `api_field`; must be omitted if it matches `api_field` converted to `snake_case`.
- `provider_only`: If `true`, the field is only present in the provider (`api_field` must be omitted). Default: `false`.
- `json`: If `true`, the field is a JSON field covering child API fields. Default: `false`.
- `min_version`: Optional minimum provider version (e.g., `beta`, `nightly`) in which to emit this metadata entry.

Example:

```yaml
extra_metadata_fields:
  - api_field: 'rowAccessPolicyReference.projectId'
    field: 'project'
```

### `parameters`

Contains a list of [fields]({{< ref "/reference/field" >}}). By convention,
these should be the fields that are part URL parameters such as `location` and `name`.

### `properties`

Contains a list of [fields]({{< ref "/reference/field" >}}). By convention,
these should be fields that aren't part of the URL parameters.

Example:

```yaml
properties:
  - name: 'fieldOne'
    type: String
```

## Samples

`Samples` are configurations used to generate documentation and tests. Each sample contains one or more `steps` representing consecutive update test footprints.

See the dedicated [MMv1 sample reference ↗]({{< ref "/reference/sample" >}}) page for a comprehensive list of all top-level sample and nested step attributes.
