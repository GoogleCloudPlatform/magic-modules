---
title: "MMv1 field reference"
weight: 20
aliases:
  - /reference/field-reference
  - /develop/field-reference
---

# MMv1 field reference

This page documents commonly-used properties for fields. For a full list of
available properties, see [type.go ↗](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/api/type.go).

## Shared properties

Omit YAML properties that merely restate MMv1 defaults (for example,
`immutable: false`, `required: false`, or `output: false`).

### `name`
Specifies the name of the field within Terraform. By default this will also 
be the key for the field in the API request message, if a separate `api_name`
is not declared using the corresponding property.

Avoid Terraform reserved field names (validated by MMv1 after snake_case conversion):

* **Disallowed at the resource root** (including fields promoted via `flatten_object: true`, `parameters`, and `virtual_fields`): `connection`, `count`, `depends_on`, `for_each`, `id`, `lifecycle`, `locals`, `provider`, `provisioner`, `timeouts`, and `_`.
* **Disallowed at any nesting level** (including `Map` `key_name`): `dynamic`.

When the API uses a reserved name, choose a different Terraform field `name` and set `api_name` to the original API field name (for example, `name: versionLifecycle` with `api_name: lifecycle`).

### `type`
Sets the expected data type of the field. All valid types are declared [here](https://github.com/GoogleCloudPlatform/magic-modules/blob/d7777055cb7618648725abd16d3b05e5c138fc56/mmv1/api/type.go#L673).

### `description`
Sets the human-readable description for the field in the provider schema and
generated Registry documentation.

Omit leading field-behavior tags (`Optional.`, `Required.`, `Output only.`,
`Response only.`, `Input only.`, `Immutable.`, `Non-empty default.`,
`Unordered list.`, and `Deprecated.`, plus `[...]` and `:` variants;
`Identifier.` is allowed). MMv1 generates markers like `(Optional)`,
`(Required)`, `(Output)`, and `(Deprecated)` from the field's schema attributes,
so keeping them duplicates text like `(Optional) Optional. ...`.

### `min_version: beta`
Marks the field (and any subfields) as beta-only. Ensure a beta version block
is present in provider.yaml. Do not use if an ancestor field (or the overall
resource) is already marked as beta-only.

### `exact_version`
Pins a field definition to a single provider version (for example,
`exact_version: ga` when the GA API differs in `api_name` or schema from beta
and newer providers). Do **not** use `exact_version: beta`—it silently omits the
field from `nightly`, `private`, and `internal` providers; pair
`exact_version: ga` with `min_version: beta` instead.

### `immutable`
If true, the field is considered immutable - that is, only settable on create. If
unset or false, the field is considered to support update-in-place.

Immutability is not inherited from field to field: subfields are still considered to
be updatable in place by default. However, if the overall resource has
[`immutable`]({{< ref "/reference/resource#immutable" >}}) set to true, all its
fields are considered immutable.  Individual fields can override this for themselves
and their subfields with [`update_url`]({{< ref "/reference/field#update_url" >}})
if they have a custom update method in the API.

See [Best practices: Immutable fields]({{< ref "/best-practices/immutable-fields/" >}}) for more information.

Example:

```yaml
immutable: true
```

### `update_url`
If set, changes to the field's value trigger a separate call to a specific
API method for updating the field's value. Even if the overall resource is marked
immutable, the field and its subfields are not considered immutable unless explicitly
marked as such.

Terraform field names enclosed in double curly braces are replaced with the
field values from the resource at runtime.

Example:

```yaml
update_url: 'projects/{{project}}/locations/{{location}}/resourcenames/{{name}}/setFieldName'
```

### `update_verb`
If update_url is also set, overrides the verb used to update this specific
field. Allowed values: 'POST', 'PUT', 'PATCH'. Default: Resource's update_verb
(which defaults to 'PUT' if unset).

Example:

```yaml
update_verb: 'POST'
```

### `update_mask_fields`
Overrides the field path(s) added to the `updateMask` query parameter when this
field changes on a resource with [`update_mask: true`]({{< ref "/reference/resource#update_mask" >}}).

By default, MMv1 adds the top-level field's API name to `updateMask` whenever
any subfield inside it changes. Some APIs reject a top-level mask on nested
objects—for example, when the object contains immutable or `OUTPUT_ONLY`
subfields, or when the API only accepts leaf paths in `updateMask`. Setting
`update_mask_fields` lets you declare the mutable leaf paths directly in YAML
and is preferred over writing a [`pre_update`]({{< ref "/develop/custom-code#pre_post_injection" >}})
hook to rewrite `updateMask`.

Notes and trade-offs:

- Only supported on top-level fields (or fields directly inside a
  `flatten_object: true` parent); setting `update_mask_fields` on nested fields
  fails validation.
- Whenever any part of the field changes, **all** listed paths are included in
  `updateMask`. This force-sets those subfields on update, which is generally
  fine when Terraform sends the full object values. Only fall back to a
  `pre_update` hook if the API rejects unchanged leaf paths or requires
  per-subfield change detection.

Example:

```yaml
- name: 'cacheParameters'
  type: NestedObject
  update_mask_fields:
    - 'cache_parameters.cache_config.cifs_change_notify_enabled'
    - 'cache_parameters.cache_config.writeback_enabled'
  properties:
    ...
```

### `required`
If true, the field is required. If unset or false, the field is optional.

Example:

```yaml
required: true
```

### `output`
If true, the field is output-only - that is, it cannot be configured by the
user. If unset or false, the field is configurable.

Example:

```yaml
output: true
```

### `volatile`
If true, marks an [`output: true`](#output) field whose value can change
server-side between refreshes without any user activity on this resource (for
example, async job status transitions or dataset metadata updated by child
tables). The field stays `Computed: true` and is read and flattened normally on
every Read (unlike [`ignore_read`](#ignore_read)), while MMv1 automatically adds
its Terraform state path to `ImportStateVerifyIgnore` in generated acceptance
tests and to generated data source state comparison ignores.

Being `output: true`—or having a name like `etag` or `update_time`—is not proof
of volatility. Only set `volatile: true` when the API can change the value
without user changes to this resource's configuration. Note that
`ImportStateVerifyIgnore` uses `strings.HasPrefix`, so take care if a volatile
field's name prefixes a non-volatile sibling (e.g., `status` vs `status_detail`).

Validation rules:

- Requires explicit `output: true` (`type: Fingerprint` sets it automatically);
  disallowed with `ignore_read`, `default_from_api`, `client_side`,
  `url_param_only`, or `flatten_object` (mark volatile children instead).
- Disallowed inside an `Array`, `Map`, `ignore_read`, `client_side`,
  `url_param_only`, or already-`volatile` ancestor; mark the enclosing `Array`
  or `Map` when the whole collection is volatile.
- Listing a `volatile: true` field (or any dot-delimited descendant path under
  it) in [`ignore_read_extra`]({{< ref "/reference/sample#step-attributes" >}})
  fails validation and must be removed.

```yaml
- name: 'lastModifiedTime'
  type: Integer
  output: true
  volatile: true
```

### `sensitive`
If true, the field is considered "sensitive", which means that its value will
be obscured in Terraform output such as plans. If false, the value will not be
obscured. Either way, the value will still be stored in plaintext in Terraform
state. See
[Handling Sensitive Values in State](https://developer.hashicorp.com/terraform/plugin/best-practices/sensitive-state)
for more information.

Sensitive fields are often not returned by the API (because they are sensitive).
In this case, the field will also need to use [`ignore_read` or a `custom_flatten` function]({{< ref "/develop/diffs#ignore_read" >}}).

Example:

```yaml
sensitive: true
```

### `write_only`
Set to true to enable write-only functionality for this field.
If true, the [**Write-only Arguments**](https://developer.hashicorp.com/terraform/plugin/sdkv2/resources/write-only-arguments) will be automatically generated by the code generator (`[field_name]_wo` and `[field_name]_wo_version`). 
The base field will automatically be marked as `sensitive` so that the value is obscured in Terraform output but it will still be stored in state. (This is necessary for compatibility with Terraform <v1.11.) The write-only version of the field will be obscured in Terraform output and _won't_  be stored in state. See [Ephemerality in Resources - Use Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral/write-only) for more information.

Example:

```yaml
write_only: true
```

**Warning:** This field cannot be used in combination with `exactly_one_of` on multiple write-only fields. This is planned to be [fixed in the future](https://github.com/hashicorp/terraform-provider-google/issues/24327).

### `ignore_read`
If true, the provider sets the field's value in the resource state based only
on the user's configuration. If false or unset, the provider sets the field's
value in the resource state based on the API response. Only use this attribute
if the field cannot be read from GCP due to either API or provider constraints.

Include an adjacent YAML comment explaining the verified API behavior that
requires `ignore_read`. Do not use `ignore_read` to mask a write-path bug, and
do not blanket-ignore an entire nested block when only one subfield differs.
For `output: true` fields that are returned by the API but can change
server-side without user activity, use [`volatile`](#volatile) instead.

`ignore_read` is current not supported inside arrays of nested objects. See [tpg#23630](https://github.com/hashicorp/terraform-provider-google/issues/23630)
for details and workarounds.

Example: YAML

```yaml
ignore_read: true
```

### `ignore_output_check`
If true, excludes this output field (and any fields nested in it) from
`TF_ACC_CHECK_OUTPUT_FIELDS` checks. Use only for fields that legitimately stay
unset or are flaky in acceptance tests.

Example:

```yaml
ignore_output_check: true
```

### `default_value`
Sets a client-side default value for the field. This should be used if the
API has a default value that applies in all cases and is stable. Changing a
default value, or removing it without switching to `default_from_api: true`,
is a breaking change. If unset, the field defaults to an "empty" value (such
as zero, false, or an empty string).

Example:

```yaml
default_value: DEFAULT_VALUE
```

### `default_from_api`
If true, and the field is either not set or set to an "empty" value (such as
zero, false, or empty strings), the provider accepts any value returned from
the API as the value for the field. If false, and the field is either not set
or set to an "empty" value, the provider treats the field's `default_value`
as the value for the field and shows a diff if the API returns any other
value for the field. This attribute is useful for complex or
frequently-changed API-side defaults, but provides less useful information at
plan time than `default_value` and causes the provider to ignore user
configurations that explicitly set the field to an "empty" value.

Example:

```yaml
default_from_api: true
```

### `send_empty_value`
If true, the provider sends "empty" values (such as zero, false, or empty
strings) to the API if set explicitly in the user's configuration. If false,
"empty" values cause the field to be omitted entirely from the API request.
This attribute is useful for fields where the API would behave differently
for an "empty" value vs no value for a particular field - for example,
boolean fields that have an API-side default of true.

If true simulataneously with `default_from_api`, the provider will send empty values
explicitly set in configuration. If the field is unset, the provider will
accept API values as the default as usual with `default_from_api`.

Due to a [bug](https://github.com/hashicorp/terraform-provider-google/issues/13201),
`NestedObject` and `EmptyObject` fields will currently be sent as `null` if
unset (rather than being omitted).

Example:

```yaml
send_empty_value: true
```

### `conflicts`
Specifies a list of fields (excluding the current field) that cannot be
specified at the same time as the current field. Must be set separately on
all listed fields. Not supported within
[lists of nested objects](https://github.com/hashicorp/terraform-plugin-sdk/issues/470#issue-630928923).

Example:

```yaml
- name: 'fieldOne'
  type: String
  conflicts:
    - field_two
    - nested_object.0.nested_field
```

### `required_with`
Specifies a list of fields (excluding the current field) that must all be specified
if at least one is specified. Must be set separately on all listed fields. Not supported within
[lists of nested objects](https://github.com/hashicorp/terraform-plugin-sdk/issues/470#issue-630928923).

Example:

```yaml
- name: 'fieldOne'
  type: String
  required_with:
    - field_two
    - nested_object.0.nested_field
```

### `exactly_one_of`
Specifies a list of fields (including the current field) of which exactly one
must be set. Must be set separately on all listed fields. Not supported within
[lists of nested objects](https://github.com/hashicorp/terraform-plugin-sdk/issues/470#issue-630928923).

Example:

```yaml
- name: 'fieldOne'
  type: String
  exactly_one_of:
    - field_one
    - field_two
    - nested_object.0.nested_field
```

### `at_least_one_of`
Specifies a list of fields (including the current field) of which at least one
must be set (more than one may be set at the same time). Must be set separately
on all listed fields. Not supported within
[lists of nested objects](https://github.com/hashicorp/terraform-plugin-sdk/issues/470#issue-630928923).

Example:

```yaml
- name: 'fieldOne'
  type: String
  at_least_one_of:
    - field_one
    - field_two
    - nested_object.0.nested_field
```

### `diff_suppress_func`
Specifies the name of a [diff suppress function](https://developer.hashicorp.com/terraform/plugin/sdkv2/schemas/schema-behaviors#diffsuppressfunc)
to use for this field. In many cases, a [custom flattener]({{< ref "/develop/custom-code/#custom_flatten" >}})
is preferred because it will allow the user to see a clearer diff when the field actually is being changed. See
[Fix diffs]({{< ref "/develop/diffs" >}}) for more information and best practices.

The function specified can be a
[provider-specific function](https://github.com/hashicorp/terraform-provider-google-beta/blob/main/google-beta/tpgresource/common_diff_suppress.go)
(for example, `tpgresource.CaseDiffSuppress`) or a function defined in resource-specific
[custom code]({{<ref "/develop/custom-code#add-reusable-variables-and-functions" >}}).

Example:

```yaml
- name: 'fieldOne'
  type: String
  diff_suppress_func: 'tpgresource.CaseDiffSuppress'
```

### `validation`
In many cases, it is better to avoid client-side validation. See [Best practices: Validation]({{< ref "/best-practices/validation" >}}) for more information.

Controls the value set for the field's [`ValidateFunc`](https://developer.hashicorp.com/terraform/plugin/sdkv2/schemas/schema-behaviors#validatefunc).

For Enum fields, this will override the default validation (that the provided value is one of the enum [`values`](#values)).
If you need additional validation on top of an enum, ensure that the supplied validation func also verifies the enum
values are correct.

This property has two mutually exclusive child properties:

- `function`: The name of a
  [validation function](https://developer.hashicorp.com/terraform/plugin/sdkv2/schemas/schema-behaviors#validatefunc)
  to use for validation. The function can be a
  [Terraform-provided function](https://pkg.go.dev/github.com/hashicorp/terraform-plugin-sdk/helper/validation)
  (for example, `validation.IntAtLeast(0)`), a
  [provider-specific function](https://github.com/hashicorp/terraform-provider-google-beta/blob/main/google-beta/verify/validation.go)
  (for example, `verify.ValidateBase64String`), or a function defined in
  resource-specific
  [custom code]({{<ref "/develop/custom-code#add-reusable-variables-and-functions" >}}).
- `regex`: A regex string to check values against. This can only be used on simple
  String fields. It is equivalent to
  [`function: verify.ValidateRegexp(REGEX_STRING)`](https://github.com/hashicorp/terraform-provider-google-beta/blob/0ef51142a4dd1c1a4fc308c1eb09dce307ebe5f5/google-beta/verify/validation.go#L425).

`validation` is not supported for Array fields (including sets); however, individual
elements in the array can be validated using [`item_validation`]({{<ref "#item_validation" >}}).

Example: Provider-specific function

```yaml
- name: 'fieldOne'
  type: String
  validation:
    function: 'verify.ValidateBase64String'
```

Example: Regex

```yaml
- name: 'fieldOne'
  type: String
  validation:
    regex: '^[a-zA-Z][a-zA-Z0-9_]*$'
```

### `is_set`
If true, the field is a Set rather than an Array. Set fields represent an
unordered set of unique elements. `set_hash_func` may be used to customize the
hash function used to index elements in the set, otherwise the schema default
function will be used. Adding this property to an existing field is usually a
breaking change.

```yaml
- name: 'fieldOne'
  type: Array
  is_set: true
```

### `set_hash_func`
Specifies a function for hashing elements in a Set field. If unspecified,
`schema.HashString` will be used if the elements are strings, otherwise
`schema.HashSchema`. The hash function should be defined in
`custom_code.constants`.

```yaml
set_hash_func: functionName
```

### `api_name`
Specifies a name to use for communication with the API that is different than
the name of the field in Terraform. In general, setting an `api_name` is not
recommended, because it makes it more difficult for users and maintainers to
understand how the resource maps to the underlying API.

```yaml
- name: 'fieldOne'
  type: String
  api_name: otherFieldName
```

Setting `api_name: '.'` on a nested property maps it to its parent's API field
in generated resource metadata (`_generated_meta.yaml`), which is useful for
existing synthetic child fields representing an empty API object (for example,
an `enabled` boolean inside a nested block). For new empty API objects, use
[`EmptyObject`](#emptyobject) instead. Because `api_name` is also used during
code generation, `api_name: '.'` is restricted to children of a `NestedObject`
that sets both `custom_expand` and `custom_flatten`, and cannot be used with
`flatten_object` on the property or its parent.

### `url_param_only`
If true, the field is not sent in the resource body, and the provider does
not read the field value from the API response. If unset or false, the field
is sent in the resource body, and the provider reads the field value from the
API response.

```yaml
url_param_only: true
```

## `Enum` properties

### `enum_values`
Enum only. Use `Enum` when new values require new config or values change less than yearly (excluding external versions/catalogs); otherwise use `String` and link API docs in the description.
See [Best practices: Validation]({{< ref "/best-practices/validation" >}}) for more information.

Do not include UNSPECIFIED values in this list.

MMv1 generates the `Possible values are:` section automatically from
`enum_values`, so do not duplicate a manual `Possible values:` list inside
`description`.

Enums will validate that the provided field is in the allowed list unless a
custom [`validation`]({{<ref "#validation" >}}) is provided.

Example:

```yaml
enum_values:
  - 'VALUE_ONE'
  - 'VALUE_TWO'
```

## `Array` properties

### `item_type`
Array only. Sets the expected type of the items in the array. Primitives
should use the name of the primitive class as a string; other types should
define the attributes of the nested type.

Example: Primitive value

```yaml
item_type:
  type: String
```

Example: Enum value

```yaml
item_type:
  type: Enum
  description: 'required but unused'
  values:
    - 'VALUE_ONE'
    - 'VALUE_TWO'
```

Example: Nested object

```yaml
item_type:
  type: NestedObject
  properties:
    - name: 'FIELD_NAME'
      type: String
      description: |
        MULTI_LINE_FIELD_DESCRIPTION
```

### `min_size`
Array only. Validates that the array has at least this many items in it.

In many cases, it is better to avoid client-side validation. See [Best practices: Validation]({{< ref "/best-practices/validation" >}}) for more information.

Example:

```yaml
- name: 'fieldOne'
  type: Array
  item_type:
    type: String
  min_size: 1
```

### `max_size`
Array only. Validates that the array has at most this many items in it.

In many cases, it is better to avoid client-side validation. See [Best practices: Validation]({{< ref "/best-practices/validation" >}}) for more information.

Example:

```yaml
- name: 'fieldOne'
  type: Array
  item_type:
    type: String
  max_size: 10
```

### `item_validation`
Array only. Controls the [`ValidateFunc`](https://developer.hashicorp.com/terraform/plugin/sdkv2/schemas/schema-behaviors#validatefunc)
used to validate individual items in the array. Behaves like [`validation`]({{<ref "#validation" >}}).

In many cases, it is better to avoid client-side validation. See [Best practices: Validation]({{< ref "/best-practices/validation" >}}) for more information.

For arrays of enums, this will override the default validation (that the provided value is one of the enum [`values`](#values)).
If you need additional validation on top of an enum, ensure that the supplied validation func also verifies the enum
values are correct.

Example: Provider-specific function

```yaml
- name: 'fieldOne'
  type: Array
  item_type:
    type: String
  item_validation:
    function: 'verify.ValidateBase64String'
```

Example: Regex

```yaml
- name: 'fieldOne'
  type: Array
  item_type:
    type: String
  item_validation:
    regex: '^[a-zA-Z][a-zA-Z0-9_]*$'
```

Example: Enum

```yaml
- name: 'fieldOne'
  type: Array
  item_type:
    type: Enum
    description: 'required but unused'
    values:
      - 'VALUE_ONE'
      - 'VALUE_TWO'
  item_validation: 
    function: 'customFunction'
```

## `NestedObject` properties

### `allow_empty_object`
NestedObject only. If true, the generated expander returns an empty map
(`make(map[string]interface{})`) instead of `nil` when the block is present in
config with all optional subfields unset, and the generated flattener preserves
an empty API object (`{}`) in state instead of flattening it to `nil`. Because
`tpgresource.IsEmptyValue` still prunes empty maps from outgoing requests, pair
this with [`send_empty_value: true`](#send_empty_value) on writable fields to
send `{}` to the API (omit it on `output: true` fields; note the
[unset `null` bug](https://github.com/hashicorp/terraform-provider-google/issues/13201)).
For a direct object with no subfields, use [`EmptyObject`](#emptyobject) instead.
Keep these flags on a `NestedObject` that can still be configured or returned as
`{}`, including when all subfields are `min_version: beta`.

When writing a `custom_expand` for a nested block, guard against `l[0] == nil`
and return `make(map[string]interface{})` when empty objects should be
preserved.

Example:

```yaml
send_empty_value: true
allow_empty_object: true
```

### `properties`
NestedObject only. Defines fields nested inside the current field.

Example:

```yaml
properties:
  - name: 'FIELD_NAME'
    type: String
    description: |
      MULTI_LINE_FIELD_DESCRIPTION
```

## `Duration`

Represents a `google.protobuf.Duration` JSON string (seconds ending in `s` with up to nine fractional digits, such as `"3.5s"`), exposed in Terraform as a string (`TypeString`). Do not use it for ISO-8601 durations, multi-unit strings (such as `"1m"` or `"1d"`), or `{seconds, nanos}` objects.

- Automatically sets [`diff_suppress_func`](#diff_suppress_func) to `tpgresource.DurationDiffSuppress` when writable (not `output: true` and not under an `output: true` ancestor), with no automatic `ValidateFunc` or `state_func`.
- Supports `output: true`, `Array` `item_type`, [`validation.regex`](#validation), and explicit `diff_suppress_func` overrides (for custom wrappers).
- Cannot set redundant `diff_suppress_func: tpgresource.DurationDiffSuppress`, `verify.ValidateGoDuration()` or `verify.ValidateNonNegativeGoDuration()`, or be used as a `Map` `value_type`.
- Requires [`set_hash_func`](#set_hash_func) on any enclosing `TypeSet` (`Array` with `is_set: true`, or `Map`) when writable, because SDKv2 hashes raw strings before running `DiffSuppressFunc`.

Example:

```yaml
- name: 'noSpeechTimeout'
  type: Duration
  description: |
    Maximum duration to wait for speech input, in seconds ending with `s`.
```

## `EmptyObject`

Represents an API object with no subfields (such as an empty protobuf message or `google.protobuf.Empty`) whose presence is meaningful, exposed in Terraform as an empty `field_name {}` block. Prefer it over `Boolean` or a synthetic `enabled` subfield so subfields can be added later without a breaking change.

`EmptyObject` generates the same schema and runtime code as an empty `NestedObject`:
- Automatically enables [`allow_empty_object`](#allow_empty_object), and enables [`send_empty_value`](#send_empty_value) when writable (not `output: true` and not under an `output: true` ancestor). Do not set either flag explicitly.
- Supports `output: true`, preserving `{}` in state on read.
- Sends `null` when a writable block is unset, due to the [`send_empty_value` bug](https://github.com/hashicorp/terraform-provider-google/issues/13201).

It cannot set `properties`, `flatten_object`, or `is_set`, or be used as an `Array` `item_type` or `Map` `value_type`. For free-form JSON objects (such as `google.protobuf.Struct` or `google.protobuf.Any`), use [`JsonValue`](#jsonvalue).

Example:

```yaml
- name: 'knowledgeInfoCard'
  type: EmptyObject
  description: |
    Represents an info card response. This type has no fields.
```

### Promoting to `NestedObject`

When the API adds subfields, switch `type` to `NestedObject`, add `properties`, and explicitly set `allow_empty_object: true` (plus `send_empty_value: true` when writable), even if the new child is `min_version: beta` or `output: true`. Omitting them silently breaks existing `field_name {}` blocks and is blocked by `mmv1-lint`. Keep new configurable children optional without `exactly_one_of` or `at_least_one_of` (use `conflicts` instead), following [field-level breaking changes]({{< ref "/breaking-changes/breaking-changes#field-level-breaking-changes" >}}).

## `JsonValue`

Represents an arbitrary JSON value in the REST API (such as `google.protobuf.Value`, `google.protobuf.Struct`, recursive JSON schemas, or untyped JSON objects/arrays) exposed in Terraform as a JSON-encoded string (`TypeString`).

For configurable fields, `JsonValue` automatically:
- Validates that the configured string is valid JSON (`validation.StringIsJSON`).
- Normalizes the JSON string in Terraform state (`structure.NormalizeJsonString`) to avoid whitespace/formatting diffs.
- Unmarshals the JSON string into a structured value when sending API requests, and marshals the API response back into a JSON string on read.

For output-only (`output: true`) fields, `JsonValue` marshals the API response value into a JSON string on read.

Only use `JsonValue` when the REST API sends and receives structured JSON on the wire. If the REST API field itself is a raw string containing JSON, use `type: String` instead.

Example:

```yaml
- name: 'payload'
  type: JsonValue
  description: |
    Arbitrary JSON payload passed to the service.
```
