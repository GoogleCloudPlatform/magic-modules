// Copyright 2024 Google Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package api

import (
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/utils"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
	"go.yaml.in/yaml/v3"
)

// Existing resources that combine default_from_api with output.
// These are grandfathered to avoid breaking existing resource schemas.
// Do not add new fields to this list; see:
// https://github.com/hashicorp/terraform-provider-google/issues/18832
var defaultFromApiConflictAllowlist = []string{
	"DataPolicy.etag",
	"EkmConnection.service_resolvers.server_certificates.subject_alternative_dns_names",
	"LinkedDataset.bigquery_dataset",
	"Rule.rule_id",
}

// Existing output-only fields under a writable parent that also set send_empty_value,
// grandfathered to avoid changing existing request-expansion behavior.
// Keys use "<product_folder>/<Resource>.<field_path>". Do not add new fields to this list.
var sendEmptyValueOutputAllowlist = []string{
	"agentidentity/AuthProvider.auth_provider_type_params.ge_auth_provider",
}

// Existing KeyValueLabels and KeyValueAnnotations fields that set default_from_api,
// grandfathered to avoid breaking existing resource schemas.
// Keys use "<product_folder>/<Resource>.<field_path>". Do not add new fields to this list.
var keyValueLabelsAnnotationsDefaultFromApiAllowlist = []string{
	"colab/RuntimeTemplate.labels",
	"gkeonprem/VmwareAdminCluster.annotations",
}

// Existing direct NestedObject fields with no non-excluded properties that omit
// allow_empty_object and/or send_empty_value, grandfathered to avoid changing
// existing request-expansion or state-flattening behavior.
// Keys use "<product_folder>/<Resource>.<field_path>". Do not add new fields to this list.
var emptyNestedObjectAllowlist = []string{
	"agenticapplications/AnalystAgentPersona.external_data_sources.air_quality",
	"agenticapplications/AnalystAgentPersona.external_data_sources.bureau_labor_statistics",
	"agenticapplications/AnalystAgentPersona.external_data_sources.coindesk",
	"agenticapplications/AnalystAgentPersona.external_data_sources.finnhub",
	"agenticapplications/AnalystAgentPersona.external_data_sources.fred",
	"agenticapplications/AnalystAgentPersona.external_data_sources.sec_edgar",
	"agenticapplications/AnalystAgentPersona.external_data_sources.treasury_securities_auctions",
	"agenticapplications/AnalystAgentPersona.external_data_sources.usda",
	"ces/AppVersion.snapshot.agents.llm_agent",
	"ces/AppVersion.snapshot.toolsets.open_api_toolset.api_authentication.service_agent_id_token_auth_config",
	"ces/Tool.mcp_tool.api_authentication.service_agent_id_token_auth_config",
	"chronicle/Feed.details.amazon_kinesis_firehose_settings",
	"chronicle/Feed.details.webhook_settings",
	"compute/Interconnect.application_aware_interconnect.strict_priority_policy",
	"dataprocgdc/ServiceInstance.spark_service_instance_config",
	"migrationcenter/AssetsExportJob.inventory",
	"migrationcenter/AssetsExportJob.network_dependencies",
	"workbench/Instance.health_info",
}

// Existing Array item_type or Map value_type NestedObject fields with no
// non-excluded properties, grandfathered to avoid breaking existing schemas.
// Keys use "<product_folder>/<Resource>.<field_path>". Do not add new fields to this list.
var emptyContainerNestedObjectAllowlist = []string{
	"migrationcenter/AssetsExportJob.recent_executions.result.error.details",
	"migrationcenter/DiscoveryClient.errors.details",
}

// Existing fields using deprecated_bool_to_object.go.tmpl or object_to_bool.go.tmpl,
// grandfathered to avoid breaking existing Boolean schemas.
// Keys use "<product_folder>/<Resource>.<field_path>". Do not add new fields to this list.
var boolToObjectTemplateAllowlist = []string{
	"billingbudgets/Budget.amount.last_period_amount",
	"dlp/DeidentifyTemplate.deidentify_config.info_type_transformations.transformations.primitive_transformation.replace_with_info_type_config",
	"dns/ManagedZone.reverse_lookup",
}

// Reserved root-level Terraform resource field names.
//
// Sources:
//   - Terraform Core internal/configs/resource.go (ResourceBlockSchema & commonResourceAttributes):
//     connection, count, depends_on, for_each, lifecycle, locals, provider, provisioner, _
//   - Terraform Plugin Framework internal/fwschema/attribute_name_validation.go (ReservedResourceAttributeNames):
//     connection, count, depends_on, for_each, lifecycle, provider, provisioner
//   - Terraform Plugin SDK v2 helper/schema/resource.go (ReservedResourceFields & ReservedDataSourceFields):
//     connection, count, depends_on, lifecycle, provider, provisioner
//   - Terraform SDK v2 / Plugin Framework & MMv1 implicitly managed resource fields:
//     id (managed via d.SetId / ResourceData.State, hardcoded in resource_fw.go.tmpl and docs),
//     timeouts (SDK v2 TimeoutsConfigKey, unconditionally generated on MMv1 resources)
var reservedTerraformRootFieldNames = []string{
	"_",
	"connection",
	"count",
	"depends_on",
	"for_each",
	"id",
	"lifecycle",
	"locals",
	"provider",
	"provisioner",
	"timeouts",
}

// Reserved Terraform/HCL field names disallowed at any nesting level.
//
// HCL's dynblock extension reserves "dynamic" for dynamic nested block
// expansion at every block level (root and nested), breaking literal blocks
// named "dynamic" and shadowing dynamic blocks in .tf.json when used as an
// attribute.
var reservedTerraformFieldNames = []string{
	"dynamic",
}

// Represents a property type
type Type struct {
	Name string `yaml:"name,omitempty"`

	// original value of :name before the provider override happens
	// same as :name if not overridden in provider
	ApiName string `yaml:"api_name,omitempty"`

	// TODO rewrite: improve the parsing of properties based on type in resource yaml files.
	Type string `yaml:"type"`

	// For nested fields, this only applies within the parent.
	// For example, an optional parent can contain a required child.
	Required bool `yaml:"required,omitempty"`

	DefaultValue interface{} `yaml:"default_value,omitempty"`

	// Expected to follow the format as follows:
	//
	//	description: |
	//		This is a description of a field.
	//		If it comprises multiple lines, it must continue to be indented.
	//
	Description string `yaml:"description,omitempty"`

	Exclude bool `yaml:"exclude,omitempty"`

	// Add a deprecation message for a field that's been deprecated in the API
	// use the YAML chomping folding indicator (>-) if this is a multiline
	// string, as providers expect a single-line one w/o a newline.
	DeprecationMessage string `yaml:"deprecation_message,omitempty"`

	// Add a removed message for fields no longer supported in the API. This should
	// be used for fields supported in one version but have been removed from
	// a different version.
	RemovedMessage string `yaml:"removed_message,omitempty"`

	// If set value will not be sent to server on sync.
	// For nested fields, this also needs to be set on each descendant (ie. self,
	// child, etc.).
	Output bool `yaml:"output,omitempty"`

	// If true, indicates an output-only field whose value may change on the
	// server between refreshes without any user activity on this resource
	// (for example, async job status fields or dataset metadata updated by
	// child resources or external catalogs). Volatile fields are still read
	// normally from API responses and are automatically added to
	// ImportStateVerifyIgnore (and generated data source state ignores).
	Volatile bool `yaml:"volatile,omitempty"`

	// If set to true, changes in the field's value require recreating the
	// resource.
	// For nested fields, this only applies at the current level. This means
	// it should be explicitly added to each field that needs the ForceNew
	// behavior.
	Immutable bool `yaml:"immutable,omitempty"`

	// Indicates that this field is client-side only (aka virtual.)
	ClientSide bool `yaml:"client_side,omitempty"`

	// url_param_only will not send the field in the resource body and will
	// not attempt to read the field from the API response.
	// NOTE - this doesn't work for nested fields
	UrlParamOnly bool `yaml:"url_param_only,omitempty"`

	// Additional query Parameters to append to GET calls.
	ReadQueryParams string `yaml:"read_query_params,omitempty"`

	UpdateVerb string `yaml:"update_verb,omitempty"`

	UpdateUrl string `yaml:"update_url,omitempty"`

	// Some updates only allow updating certain fields at once (generally each
	// top-level field can be updated one-at-a-time). If this is set, we group
	// fields to update by (verb, url, fingerprint, id) instead of just
	// (verb, url, fingerprint), to allow multiple fields to reuse the same
	// endpoints.
	UpdateId string `yaml:"update_id,omitempty"`

	// The fingerprint value required to update this field. Downstreams should
	// GET the resource and parse the fingerprint value while doing each update
	// call. This ensures we can supply the fingerprint to each distinct
	// request.
	FingerprintName string `yaml:"fingerprint_name,omitempty"`

	// If true, we will include the empty value in requests made including
	// this attribute (both creates and updates).  This rarely needs to be
	// set to true, and corresponds to both the "NullFields" and
	// "ForceSendFields" concepts in the autogenerated API clients.
	SendEmptyValue bool `yaml:"send_empty_value,omitempty"`

	// Tracks whether SendEmptyValue was auto-populated when Merge promoted an
	// EmptyObject to a NestedObject before ParentMetadata was wired, so
	// SetDefault can clear it if the field sits under an output-only ancestor.
	autoSendEmptyValue bool `yaml:"-"`

	// [Optional] If true, empty nested objects are sent to / read from the
	// API instead of flattened to null.
	// The difference between this and send_empty_value is that send_empty_value
	// applies when the key of an object is empty; this applies when the values
	// are all nil / default. eg: "expiration: null" vs "expiration: {}"
	// In the case of Terraform, this occurs when a block in config has optional
	// values, and none of them are used. Terraform returns a nil instead of an
	// empty map[string]interface{} like we'd expect.
	AllowEmptyObject bool `yaml:"allow_empty_object,omitempty"`

	MinVersion string `yaml:"min_version,omitempty"`

	ExactVersion string `yaml:"exact_version,omitempty"`

	// A list of properties that conflict with this property. Uses the "lineage"
	// field to identify the property eg: parent.meta.label.foo
	Conflicts []string `yaml:"conflicts,omitempty"`

	// A list of properties that at least one of must be set.
	AtLeastOneOf []string `yaml:"at_least_one_of,omitempty"`

	// A list of properties that exactly one of must be set.
	ExactlyOneOf []string `yaml:"exactly_one_of,omitempty"`

	// A list of properties that are required to be set together.
	RequiredWith []string `yaml:"required_with,omitempty"`

	// Shared constraint group pointers (populated post-unmarshal)
	ConflictsGroup    *([]string) `yaml:"-"`
	AtLeastOneOfGroup *([]string) `yaml:"-"`
	ExactlyOneOfGroup *([]string) `yaml:"-"`
	RequiredWithGroup *([]string) `yaml:"-"`

	// Can only be overridden - we should never set this ourselves.
	NewType string `yaml:"-"`

	EnumValues []string `yaml:"enum_values,omitempty"`

	ExcludeDocsValues bool `yaml:"exclude_docs_values,omitempty"`

	// ====================
	// Array Fields
	// ====================
	MinSize *int `yaml:"min_size,omitempty"`
	MaxSize *int `yaml:"max_size,omitempty"`
	// Adds a ValidateFunc to the item schema
	ItemValidation resource.Validation `yaml:"item_validation,omitempty"`

	ParentName string `yaml:"parent_name,omitempty"`

	// ====================
	// ResourceRef Fields
	// ====================
	Resource string `yaml:"resource,omitempty"`
	Imports  string `yaml:"imports,omitempty"`

	// ====================
	// Terraform Overrides
	// ====================

	// Adds a DiffSuppressFunc to the schema
	DiffSuppressFunc string `yaml:"diff_suppress_func,omitempty"`

	StateFunc string `yaml:"state_func,omitempty"` // Adds a StateFunc to the schema

	Sensitive bool `yaml:"sensitive,omitempty"` // Adds `Sensitive: true` to the schema

	// If true, write-only arguments will be automatically generated for this field.
	// (`[field_name]_wo` and `[field_name]_wo_version`).
	// For more information, see: https://developer.hashicorp.com/terraform/plugin/sdkv2/resources/write-only-arguments
	WriteOnly bool `yaml:"write_only,omitempty"`

	// Does not set this value to the returned API value.  Useful for fields
	// like secrets where the returned API value is not helpful.
	IgnoreRead bool `yaml:"ignore_read,omitempty"`

	// Excludes this output field, and any fields nested in it, from
	// TF_ACC_CHECK_OUTPUT_FIELDS checks in acceptance tests.
	IgnoreOutputCheck bool `yaml:"ignore_output_check,omitempty"`

	// Adds a ValidateFunc to the schema
	Validation resource.Validation `yaml:"validation,omitempty"`

	// Indicates that this is an Array that should have Set diff semantics.
	UnorderedList bool `yaml:"unordered_list,omitempty"`

	IsSet bool `yaml:"is_set,omitempty"` // Uses a Set instead of an Array

	// Optional function to determine the unique ID of an item in the set
	// If not specified, schema.HashString (when elements are string) or
	// schema.HashSchema are used.
	SetHashFunc string `yaml:"set_hash_func,omitempty"`

	// if true, then we get the default value from the Google API if no value
	// is set in the terraform configuration for this field.
	// It translates to setting the field to Computed & Optional in the schema.
	// For nested fields, this only applies at the current level. This means
	// it should be explicitly added to each field that needs the defaulting
	// behavior.
	DefaultFromApi bool `yaml:"default_from_api,omitempty"`

	// https://github.com/hashicorp/terraform/pull/20837
	// Apply a ConfigMode of SchemaConfigModeAttr to the field.
	// This should be avoided for new fields, and only used with old ones.
	SchemaConfigModeAttr bool `yaml:"schema_config_mode_attr,omitempty"`

	// Names of fields that should be included in the updateMask.
	UpdateMaskFields []string `yaml:"update_mask_fields,omitempty"`

	// For a TypeMap, the expander function to call on the key.
	// Defaults to expandString.
	KeyExpander string `yaml:"key_expander,omitempty"`

	// For a TypeMap, the DSF to apply to the key.
	KeyDiffSuppressFunc string `yaml:"key_diff_suppress_func,omitempty"`

	// ====================
	// Map Fields
	// ====================
	// The type definition of the contents of the map.
	ValueType *Type `yaml:"value_type,omitempty"`

	// While the API doesn't give keys an explicit name, we specify one
	// because in Terraform the key has to be a property of the object.
	//
	// The name of the key. Used in the Terraform schema as a field name.
	KeyName string `yaml:"key_name,omitempty"`

	// Optional API field name inside the map's value object that duplicates the
	// map key (e.g., "rapidCacheId" when `policies[k]` also requires
	// `policies[k].rapidCacheId == k` and is populated via custom_expand).
	// When set, metadata generation emits `<map>.value.<value_key_api_name>`
	// mapped to `<map>.<key_name>` in addition to `<map>.key`.
	ValueKeyApiName string `yaml:"value_key_api_name,omitempty"`

	// ====================
	// KeyValuePairs Fields
	// ====================
	// Ignore writing the "effective_labels" and "effective_annotations" fields to API.
	IgnoreWrite bool `yaml:"ignore_write,omitempty"`

	// ====================
	// Schema Modifications
	// ====================
	// Schema modifications change the schema of a resource in some
	// fundamental way. They're not very portable, and will be hard to
	// generate so we should limit their use. Generally, if you're not
	// converting existing Terraform resources, these shouldn't be used.
	//
	// With great power comes great responsibility.

	// Flattens a NestedObject by removing that field from the Terraform
	// schema but will preserve it in the JSON sent/retrieved from the API
	//
	// EX: a API schema where fields are nested (eg: `one.two.three`) and we
	// desire the properties of the deepest nested object (eg: `three`) to
	// become top level properties in the Terraform schema. By overriding
	// the properties `one` and `one.two` and setting flatten_object then
	// all the properties in `three` will be at the root of the TF schema.
	//
	// We need this for cases where a field inside a nested object has a
	// default, if we can't spend a breaking change to fix a misshapen
	// field, or if the UX is _much_ better otherwise.
	//
	// WARN: only fully flattened properties are currently supported. In the
	// example above you could not flatten `one.two` without also flattening
	// all of it's parents such as `one`
	FlattenObject bool `yaml:"flatten_object,omitempty"`

	// ===========
	// Custom code
	// ===========
	// All custom code attributes are string-typed.  The string should
	// be the name of a template file which will be compiled in the
	// specified / described place.

	// A custom expander replaces the default expander for an attribute.
	// It is called as part of Create, and as part of Update if
	// object.input is false.  It can return an object of any type,
	// so the function header *is* part of the custom code template.
	// As with flatten, `property` and `prefix` are available.
	CustomExpand string `yaml:"custom_expand,omitempty"`

	// A custom flattener replaces the default flattener for an attribute.
	// It is called as part of Read.  It can return an object of any
	// type, and may sometimes need to return an object with non-interface{}
	// type so that the d.Set() call will succeed, so the function
	// header *is* a part of the custom code template.  To help with
	// creating the function header, `property` and `prefix` are available,
	// just as they are in the standard flattener template.
	CustomFlatten string `yaml:"custom_flatten,omitempty"`

	ResourceMetadata *Resource `yaml:"-"`

	ParentMetadata *Type `yaml:"-"`

	// The prefix used as part of the property expand/flatten function name
	// flatten{{$.GetPrefix}}{{$.TitlelizeProperty}}
	Prefix string `yaml:"prefix,omitempty"`

	// The field is not present in CAI asset
	IsMissingInCai bool `yaml:"is_missing_in_cai,omitempty"`

	// A custom expander replaces the default expander for an attribute.
	// It is called as part of tfplan2cai conversion if
	// object.input is false.  It can return an object of any type,
	// so the function header *is* part of the custom code template.
	// As with flatten, `property` and `prefix` are available.
	CustomTgcExpand string `yaml:"custom_tgc_expand,omitempty"`

	// A custom flattener replaces the default flattener for an attribute.
	// It is called as part of cai2hcl conversion. It can return an object of any type,
	// so the function header *is* a part of the custom code template. To help with
	// creating the function header, `property` and `prefix` are available,
	// just as they are in the standard flattener template.
	CustomTgcFlatten string `yaml:"custom_tgc_flatten,omitempty"`

	// If true, the empty value of this attribute in CAI asset is included.
	IncludeEmptyValueInCai bool `yaml:"include_empty_value_in_cai,omitempty"`

	// If the property is type of bool and has `defaul_from_api: true`,
	// include empty value in CAI asset by default during tfplan2cai conversion.
	// Use `exclude_false_in_cai` to override the default behavior
	// when the default value on API side is true.
	//
	// If a property is missing in CAI asset, use `is_missing_in_cai: true`
	// and `exclude_false_in_cai: true` is not needed
	ExcludeFalseInCai bool `yaml:"exclude_false_in_cai,omitempty"`

	// If true, the custom flatten function is not applied during cai2hcl
	TGCIgnoreTerraformCustomFlatten bool `yaml:"tgc_ignore_terraform_custom_flatten,omitempty"`

	TGCIgnoreRead bool `yaml:"tgc_ignore_read,omitempty"`

	Properties []*Type `yaml:"properties,omitempty"`
	ItemType   *Type   `yaml:"item_type,omitempty"`
}

const MAX_NAME = 20

func (t *Type) MarshalYAML() (interface{}, error) {
	// Use a type alias to prevent the marshaller from recursively calling this method.
	type typeAlias Type

	resourceMetadata := t.ResourceMetadata
	if resourceMetadata == nil {
		resourceMetadata = &Resource{}
	}

	// Calculate the default values for a Type struct.
	// setShallowDefaults is safe to call with a nil ResourceMetadata.
	defaults := Type{}
	// Pre-populate fields that the default calculation depends on.
	defaults.Name = t.Name
	defaults.Type = t.Type
	defaults.Resource = t.Resource
	defaults.ParentName = t.ParentName
	if t.IsA("EmptyObject") {
		defaults.Output = t.Output
		defaults.ParentMetadata = t.ParentMetadata
	}
	defaults.setShallowDefaults(resourceMetadata)
	if t.IsA("EmptyObject") {
		// Reset Output so OmitDefaultsForMarshaling preserves output: true on
		// output-only EmptyObject fields (unlike Fingerprint, which defaults it).
		defaults.Output = false
		defaults.ParentMetadata = nil
	}
	defaults.Type = ""
	defaults.Resource = ""
	if defaults.ParentName != defaults.Name {
		defaults.ParentName = ""
		defaults.Name = ""
	}

	// OmitDefaultsForMarshaling creates a clone of the struct where any field
	// matching its default value is set to its zero-value, allowing `omitempty` to work.
	// It returns a pointer to the clone.
	clone, err := utils.OmitDefaultsForMarshaling(*t, defaults)
	if err != nil {
		return nil, err
	}

	clonePtr := clone.(*Type)

	// Explicitly break the parent cycle in the clone to prevent deep recursion.
	clonePtr.ParentMetadata = nil

	// Encode the cleaned-up struct into a yaml.Node.
	var node yaml.Node
	err = node.Encode((*typeAlias)(clonePtr)) // Use the alias to prevent recursion
	if err != nil {
		return nil, err
	}

	// Fix: Ensure float values (like 0.0) are marshaled as floats (0.0) with !!float tag.
	// If we don't set the tag, it might be emitted as '0' (int) or '!!int 0.0' (invalid).
	if _, ok := t.DefaultValue.(float64); ok {
		for i := 0; i < len(node.Content); i += 2 {
			if node.Content[i].Value == "default_value" {
				valNode := node.Content[i+1]
				if !strings.Contains(valNode.Value, ".") && !strings.Contains(strings.ToLower(valNode.Value), "e") {
					valNode.Value = valNode.Value + ".0"
				}
				valNode.Tag = "!!float"
				break
			}
		}
	}

	// Special handling for `properties` field.
	// If the original `properties` slice was explicitly empty (`[]`), `omitempty`
	// would have removed it during the node encoding. We need to add it back in.
	if t.Properties != nil && len(t.Properties) == 0 {
		// Check if the key was omitted.
		found := false
		for i := 0; i < len(node.Content); i += 2 { // Iterate over key nodes
			if node.Content[i].Value == "properties" {
				found = true
				break
			}
		}

		if !found {
			// Add the key and an empty sequence node to the mapping.
			keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "properties"}
			valueNode := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			node.Content = append(node.Content, keyNode, valueNode)
		}
	}

	return &node, nil
}

// SetShallowDefaults calculates and sets default values for the immediate fields
// of this Type, without recursing into its children (like ItemType or Properties).
// This is used by MarshalYAML to create a "defaults" object for comparison.
func (t *Type) setShallowDefaults(r *Resource) {
	t.ResourceMetadata = r
	if t.UpdateVerb == "" {
		t.UpdateVerb = r.UpdateVerb
	}

	switch {
	case t.IsA("Map"):
		if t.KeyExpander == "" {
			t.KeyExpander = "tpgresource.ExpandString"
		}
	case t.IsA("NestedObject"):
		if t.Name == "" {
			t.Name = t.ParentName
		}
		if t.Description == "" {
			t.Description = "A nested object resource."
		}
		if t.autoSendEmptyValue && (t.Output || t.HasOutputAncestor()) {
			t.SendEmptyValue = false
			t.autoSendEmptyValue = false
		}
	case t.IsA("EmptyObject"):
		if t.Description == "" {
			t.Description = "A nested object resource."
		}
		t.AllowEmptyObject = true
		if !t.Output && !t.HasOutputAncestor() {
			t.SendEmptyValue = true
		}
	case t.IsA("ResourceRef"):
		if t.Name == "" {
			t.Name = t.Resource
		}
		if t.Description == "" {
			t.Description = fmt.Sprintf("A reference to %s resource", t.Resource)
		}
	case t.IsA("Fingerprint"):
		t.Output = true
	}

	if t.ApiName == "" {
		t.ApiName = t.Name
	}
}

// SetDefault recursively sets default values for this Type and all its children.
// This is used during the initial unmarshalling/compilation phase.
func (t *Type) SetDefault(r *Resource) {
	t.setShallowDefaults(r) // First, set defaults for the current level.

	switch {
	case t.IsA("Array"):
		if t.ItemType != nil {
			t.ItemType.Name = t.Name
			t.ItemType.ParentName = t.Name
			t.ItemType.ParentMetadata = t
			t.ItemType.SetDefault(r) // Recurse
		}
	case t.IsA("Map"):
		if t.ValueType != nil {
			t.ValueType.ParentName = t.Name
			t.ValueType.ParentMetadata = t
			oldName := t.ValueType.Name
			t.ValueType.SetDefault(r)  // Recurse
			t.ValueType.Name = oldName // unset name if it was previously unset
		}
	case t.IsA("NestedObject"):
		for _, p := range t.Properties {
			p.ParentMetadata = t
			p.SetDefault(r) // Recurse
		}
	}
}

func (t *Type) Validate(rName string) (es []error) {
	// Use Lineage to get the full path (e.g. "parent.child.grandchild") for clearer error messages.
	fullFieldPath := t.Name
	if lineage := t.Lineage(); len(lineage) > 0 {
		fullFieldPath = strings.Join(lineage, ".")
	}

	if t.Name == "" {
		es = append(es, fmt.Errorf("missing `name` for property with type %s in resource %s", t.Type, rName))
	}

	es = append(es, t.validateReservedFieldName(fullFieldPath, rName)...)

	// Check type is valid.
	if !slices.Contains([]string{"Boolean", "Double", "Integer", "String", "Time", "Duration", "Enum", "ResourceRef", "NestedObject", "EmptyObject", "Array", "KeyValuePairs", "KeyValueLabels", "KeyValueTerraformLabels", "KeyValueEffectiveLabels", "KeyValueAnnotations", "Map", "Fingerprint", "JsonValue"}, t.Type) {
		es = append(es, fmt.Errorf("property %s unknown type %q in resource %s", fullFieldPath, t.Type, rName))
	}

	if t.CustomExpand == "templates/terraform/custom_expand/json_schema.tmpl" ||
		t.CustomExpand == "templates/terraform/custom_expand/json_value.tmpl" ||
		t.CustomFlatten == "templates/terraform/custom_flatten/json_schema.tmpl" {
		es = append(es, fmt.Errorf("property %s cannot use json_schema.tmpl or json_value.tmpl in resource %s; use type JsonValue instead", fullFieldPath, rName))
	}

	if (t.CustomExpand == "templates/terraform/custom_expand/deprecated_bool_to_object.go.tmpl" ||
		t.CustomFlatten == "templates/terraform/custom_flatten/object_to_bool.go.tmpl") &&
		!slices.Contains(boolToObjectTemplateAllowlist, t.allowlistKey(rName, fullFieldPath)) {
		es = append(es, fmt.Errorf("property %s cannot use deprecated_bool_to_object.go.tmpl or object_to_bool.go.tmpl in resource %s; use type EmptyObject instead", fullFieldPath, rName))
	}

	if t.Output && t.Required {
		es = append(es, fmt.Errorf("property %s cannot be output and required at the same time in resource %s.", fullFieldPath, rName))
	}

	if t.Required && t.HasOutputAncestor() {
		es = append(es, fmt.Errorf("property %s cannot be required because it has an output ancestor in resource %s", fullFieldPath, rName))
	}

	if t.IgnoreOutputCheck && !t.Output && !t.HasOutputAncestor() {
		es = append(es, fmt.Errorf("property %s sets ignore_output_check without output: true or an output ancestor in resource %s", fullFieldPath, rName))
	}

	if t.MinVersion == "beta" {
		if t.ResourceMetadata != nil && t.ResourceMetadata.MinVersion == "beta" {
			es = append(es, fmt.Errorf("property %s has redundant `min_version: beta` because resource %s already has `min_version: beta`", fullFieldPath, rName))
		} else if t.ResourceMetadata != nil && t.ResourceMetadata.MinVersion == "" &&
			t.ResourceMetadata.ProductMetadata != nil && len(t.ResourceMetadata.ProductMetadata.Versions) > 0 &&
			!t.ResourceMetadata.ProductMetadata.ExistsAtVersion("ga") && t.ResourceMetadata.ProductMetadata.ExistsAtVersion("beta") {
			es = append(es, fmt.Errorf("property %s has redundant `min_version: beta` because product %s has no GA version", fullFieldPath, t.ResourceMetadata.ProductMetadata.Name))
		} else if t.hasBetaAncestor() {
			es = append(es, fmt.Errorf("property %s has redundant `min_version: beta` because an ancestor field already has `min_version: beta` in resource %s", fullFieldPath, rName))
		}
	}

	if t.Output && (t.IsA("Enum") || (t.IsA("Array") && t.ItemType != nil && t.ItemType.IsA("Enum"))) {
		es = append(es, fmt.Errorf("property %s cannot be an output-only Enum in resource %s; use String instead", fullFieldPath, rName))
	}

	if !t.isExcluded() && t.IsA("Enum") && len(t.EnumValues) == 0 {
		es = append(es, fmt.Errorf("property %s of type Enum must specify non-empty enum_values in resource %s", fullFieldPath, rName))
	}

	if !t.isExcluded() && (t.IsA("Enum") || (t.IsA("Array") && t.ItemType != nil && t.ItemType.IsA("Enum"))) &&
		strings.Contains(strings.ToLower(t.Description), "possible values:") {
		es = append(es, fmt.Errorf("property %s cannot manually include 'Possible values:' in description in resource %s; enum_values are appended automatically", fullFieldPath, rName))
	}

	if !t.isExcluded() && t.SendEmptyValue && t.Output && !slices.Contains(sendEmptyValueOutputAllowlist, t.allowlistKey(rName, fullFieldPath)) {
		es = append(es, fmt.Errorf("property %s cannot set both send_empty_value and output in resource %s", fullFieldPath, rName))
	}

	if t.DefaultFromApi && t.Required {
		es = append(es, fmt.Errorf("property %s cannot set both default_from_api and required in resource %s", fullFieldPath, rName))
	}

	if t.DefaultFromApi && t.Output && !slices.Contains(defaultFromApiConflictAllowlist, fmt.Sprintf("%s.%s", rName, fullFieldPath)) {
		es = append(es, fmt.Errorf("property %s cannot set both default_from_api and output in resource %s", fullFieldPath, rName))
	}

	if t.DefaultFromApi && t.DefaultValue != nil {
		es = append(es, fmt.Errorf("property %s 'default_value' and 'default_from_api' cannot be both set in resource %s ", fullFieldPath, rName))
	}

	if !t.isExcluded() && (t.IsA("KeyValueLabels") || t.IsA("KeyValueAnnotations")) && t.DefaultFromApi && !slices.Contains(keyValueLabelsAnnotationsDefaultFromApiAllowlist, t.allowlistKey(rName, fullFieldPath)) {
		es = append(es, fmt.Errorf("property %s of type %s cannot set default_from_api in resource %s", fullFieldPath, t.Type, rName))
	}

	if t.DeprecationMessage != "" && t.Required {
		es = append(es, fmt.Errorf("property %s cannot deprecate a required field in resource %s; make it optional first", fullFieldPath, rName))
	}

	if t.Validation != (resource.Validation{}) {
		if t.IsA("Array") {
			es = append(es, fmt.Errorf("property %s must use item_validation instead of validation on Array fields in resource %s", fullFieldPath, rName))
		} else {
			es = append(es, t.Validation.Validate(rName, fullFieldPath, t.Type)...)
		}
	}

	if t.ItemValidation != (resource.Validation{}) {
		if !t.IsA("Array") {
			es = append(es, fmt.Errorf("property %s item_validation can only be set on Array fields in resource %s", fullFieldPath, rName))
		} else if t.ItemType != nil {
			es = append(es, t.ItemValidation.Validate(rName, fullFieldPath+"[]", t.ItemType.Type)...)
		}
	}

	if len(t.EnumValues) > 0 && !t.IsA("Enum") {
		es = append(es, fmt.Errorf("property %s enum_values can only be set on Enum fields (got %s) in resource %s", fullFieldPath, t.Type, rName))
	}

	if t.IsA("EmptyObject") {
		if t.Properties != nil {
			es = append(es, fmt.Errorf("property %s of type EmptyObject cannot set properties in resource %s; remove properties or change type to NestedObject", fullFieldPath, rName))
		}
		if t.FlattenObject {
			es = append(es, fmt.Errorf("property %s of type EmptyObject cannot set flatten_object in resource %s", fullFieldPath, rName))
		}
		if t.IsSet {
			es = append(es, fmt.Errorf("property %s of type EmptyObject cannot set is_set in resource %s", fullFieldPath, rName))
		}
		if kind := t.containerElementKind(); kind != "" {
			es = append(es, fmt.Errorf("property %s cannot use type EmptyObject as %s in resource %s; use type JsonValue for arbitrary JSON values such as google.protobuf.Any or google.protobuf.Struct", fullFieldPath, kind, rName))
		}
	} else if len(t.Properties) > 0 && !t.IsA("NestedObject") {
		es = append(es, fmt.Errorf("property %s properties can only be set on NestedObject fields (got %s) in resource %s", fullFieldPath, t.Type, rName))
	}

	if t.AllowEmptyObject && !t.IsA("NestedObject") && !t.IsA("EmptyObject") {
		es = append(es, fmt.Errorf("property %s allow_empty_object can only be set on NestedObject fields (got %s) in resource %s", fullFieldPath, t.Type, rName))
	}

	if !t.isExcluded() && t.IsA("NestedObject") {
		if t.Properties == nil {
			es = append(es, fmt.Errorf("property %s of type NestedObject must specify properties in resource %s", fullFieldPath, rName))
		} else if !t.hasNonExcludedProperty() {
			if kind := t.containerElementKind(); kind != "" {
				if !slices.Contains(emptyContainerNestedObjectAllowlist, t.allowlistKey(rName, fullFieldPath)) {
					if len(t.Properties) == 0 {
						es = append(es, fmt.Errorf("property %s %s of type NestedObject cannot have zero non-excluded properties in resource %s; use type JsonValue for arbitrary JSON values such as google.protobuf.Any or google.protobuf.Struct", fullFieldPath, kind, rName))
					} else {
						es = append(es, fmt.Errorf("property %s %s of type NestedObject has no non-excluded properties in resource %s; set min_version on the parent field if it should be gated to a later version", fullFieldPath, kind, rName))
					}
				}
			} else {
				var missing []string
				if !t.AllowEmptyObject {
					missing = append(missing, "allow_empty_object: true")
				}
				if !t.Output && !t.HasOutputAncestor() && !t.SendEmptyValue {
					missing = append(missing, "send_empty_value: true")
				}
				if len(missing) > 0 && !slices.Contains(emptyNestedObjectAllowlist, t.allowlistKey(rName, fullFieldPath)) {
					if len(t.Properties) == 0 {
						es = append(es, fmt.Errorf("property %s is an empty NestedObject missing %s in resource %s; use type EmptyObject instead", fullFieldPath, strings.Join(missing, " and "), rName))
					} else {
						es = append(es, fmt.Errorf("property %s is a NestedObject with no non-excluded properties in resource %s; set %s, or set min_version on this field if it should be gated to a later version", fullFieldPath, rName, strings.Join(missing, " and ")))
					}
				}
			}
		}
	}

	if (t.KeyName != "" || t.ValueType != nil) && !t.IsA("Map") {
		es = append(es, fmt.Errorf("property %s key_name and value_type can only be set on Map fields (got %s) in resource %s", fullFieldPath, t.Type, rName))
	}

	if (t.Resource != "" || t.Imports != "") && !t.IsA("ResourceRef") {
		es = append(es, fmt.Errorf("property %s resource and imports can only be set on ResourceRef fields (got %s) in resource %s", fullFieldPath, t.Type, rName))
	}

	if t.IsA("Duration") {
		if t.DiffSuppressFunc == "tpgresource.DurationDiffSuppress" {
			es = append(es, fmt.Errorf("property %s of type Duration must not set redundant diff_suppress_func: tpgresource.DurationDiffSuppress in resource %s", fullFieldPath, rName))
		}
		if !t.isExcluded() && !t.Output && !t.HasOutputAncestor() && t.containerElementKind() != "value_type" {
			if setAnc := t.unhashedSetAncestor(); setAnc != nil {
				setPath := strings.Join(setAnc.Lineage(), ".")
				es = append(es, fmt.Errorf("property %s is a writable Duration inside TypeSet %s without set_hash_func in resource %s; set set_hash_func on %s because SDKv2 hashes raw strings before running DiffSuppressFunc", fullFieldPath, setPath, rName, setPath))
			}
		}
	}

	if t.IsA("Map") && t.ValueType != nil && (t.ValueType.IsA("String") || t.ValueType.IsA("Duration")) {
		es = append(es, fmt.Errorf("property %s must use KeyValuePairs instead of Map with value_type: %s in resource %s", fullFieldPath, t.ValueType.Type, rName))
	}

	if t.WriteOnly && (t.DefaultFromApi || t.Output) {
		es = append(es, fmt.Errorf("property %s cannot be write_only and default_from_api or output at the same time in resource %s", fullFieldPath, rName))
	}

	if t.WriteOnly && t.Sensitive {
		es = append(es, fmt.Errorf("property %s cannot be write_only and sensitive at the same time in resource %s", fullFieldPath, rName))
	}

	if t.ApiName == "." {
		switch {
		case t.ParentMetadata == nil:
			es = append(es, fmt.Errorf("property %s cannot set api_name to '.' at root level in resource %s", fullFieldPath, rName))
		case !t.ParentMetadata.IsA("NestedObject"):
			es = append(es, fmt.Errorf("property %s with api_name '.' must have a NestedObject parent in resource %s", fullFieldPath, rName))
		default:
			if t.ParentMetadata.CustomExpand == "" || t.ParentMetadata.CustomFlatten == "" {
				es = append(es, fmt.Errorf("property %s with api_name '.' requires its parent to set both custom_expand and custom_flatten in resource %s", fullFieldPath, rName))
			}
			if t.FlattenObject || t.ParentMetadata.FlattenObject {
				es = append(es, fmt.Errorf("property %s with api_name '.' cannot be used with flatten_object on the property or its parent in resource %s", fullFieldPath, rName))
			}
		}
	}

	// TODO: Property-level internal Google reference validation is temporarily
	// disabled while an alternative approach is worked out. Re-enable together
	// with TestTypeValidateInternalRefs.
	// for _, f := range []struct{ name, val string }{
	// 	{"description", t.Description},
	// 	{"deprecation_message", t.DeprecationMessage},
	// 	{"removed_message", t.RemovedMessage},
	// } {
	// 	if err := ValidateNoInternalRefs(f.val, "property %s `%s` in resource %s", fullFieldPath, f.name, rName); err != nil {
	// 		es = append(es, err)
	// 	}
	// }

	es = append(es, t.validateDefaultValue(fullFieldPath, rName)...)
	es = append(es, t.validateEnumValues(fullFieldPath, rName)...)
	es = append(es, t.validateRequiredConstraints(fullFieldPath, rName)...)
	es = append(es, t.validateVolatile(fullFieldPath, rName)...)

	t.validateLabelsField()

	if t.ValueKeyApiName != "" && !t.IsA("Map") {
		es = append(es, fmt.Errorf("property %s value_key_api_name can only be set on Map fields in resource %s", fullFieldPath, rName))
	}

	switch {
	case t.IsA("Array"):
		es = append(es, t.ItemType.Validate(rName)...)
	case t.IsA("Map"):
		// ValueType.Name should be empty (because it's unused) but we require types to have names in all other cases.
		// This logic allows both to be validated.
		oldName := t.ValueType.Name
		t.ValueType.Name = "any_value"
		es = append(es, t.ValueType.Validate(rName)...)
		t.ValueType.Name = oldName
		if t.ValueType.Name != "" {
			es = append(es, fmt.Errorf("property %s value_type.name can't be set in resource %s", fullFieldPath, rName))
		}
		if t.ValueKeyApiName != "" {
			if strings.Contains(t.ValueKeyApiName, "_") {
				es = append(es, fmt.Errorf("property %s value_key_api_name %q cannot contain '_' in resource %s", fullFieldPath, t.ValueKeyApiName, rName))
			}
			for _, p := range t.ValueType.Properties {
				if p.ApiName == t.ValueKeyApiName {
					es = append(es, fmt.Errorf("property %s value_key_api_name %q duplicates an existing value_type property in resource %s", fullFieldPath, t.ValueKeyApiName, rName))
				}
			}
		}
	case t.IsA("NestedObject"):
		for _, p := range t.Properties {
			es = append(es, p.Validate(rName)...)
		}
	default:
	}

	// UpdateMask isn't supported on nested fields: https://github.com/hashicorp/terraform-provider-google/issues/26382
	if t.ParentMetadata != nil && !t.ParentMetadata.FlattenObject && len(t.UpdateMaskFields) > 0 {
		es = append(es, fmt.Errorf("property %s cannot set update_mask_fields because it is nested in resource %s", fullFieldPath, rName))
	}

	if !t.isExcluded() {
		es = append(es, t.validateSchemaPathConstraint(fullFieldPath, rName, "conflicts", "ConflictsWith", &t.Conflicts, &t.ConflictsGroup, Type.Conflicting)...)
		es = append(es, t.validateSchemaPathConstraint(fullFieldPath, rName, "at_least_one_of", "AtLeastOneOf", &t.AtLeastOneOf, &t.AtLeastOneOfGroup, Type.AtLeastOneOfList)...)
		es = append(es, t.validateSchemaPathConstraint(fullFieldPath, rName, "exactly_one_of", "ExactlyOneOf", &t.ExactlyOneOf, &t.ExactlyOneOfGroup, Type.ExactlyOneOfList)...)
		es = append(es, t.validateSchemaPathConstraint(fullFieldPath, rName, "required_with", "RequiredWith", &t.RequiredWith, &t.RequiredWithGroup, Type.RequiredWithList)...)
	}

	return es
}

// Validate a schema-path constraint list (`conflicts`, `at_least_one_of`,
// `exactly_one_of`, or `required_with`), first culling entries that are valid
// in the maximum schema version for the run (e.g. beta) when generating a
// lower version (e.g. GA).
func (t *Type) validateSchemaPathConstraint(
	fullFieldPath, rName, yamlAttr, schemaAttr string,
	rawField *[]string,
	groupField **[]string,
	getter func(Type) []string,
) []error {
	raw := getter(*t)
	if len(raw) == 0 {
		return nil
	}

	filtered := make([]string, 0, len(raw))
	for _, entry := range raw {
		_, resolved := t.ResourceMetadata.resolvePropertySchemaPath(entry)
		if resolved == "" && t.isValidHigherVersionConstraint(entry, getter) {
			continue
		}
		filtered = append(filtered, entry)
	}
	if len(filtered) != len(raw) {
		*rawField = filtered
		if *groupField != nil {
			*groupField = &filtered
		}
	}

	var es []error
	for _, entry := range getter(*t) {
		if _, path := t.ResourceMetadata.resolvePropertySchemaPath(entry); path == "" {
			es = append(es, fmt.Errorf("property %s has `%s` entry %q that resolved to an empty %s in resource %s", fullFieldPath, yamlAttr, entry, schemaAttr, rName))
		}
	}
	return es
}

// Hierarchical exclusion check against self, parent (if nested), resource
func (t *Type) isExcluded() bool {
	if t.Exclude {
		return true
	}
	if t.ParentMetadata != nil {
		return t.ParentMetadata.isExcluded()
	}
	if t.ResourceMetadata != nil {
		return t.ResourceMetadata.IsExcluded()
	}
	return false
}

// allowlistKey returns "<product_folder>/<Resource>.<field_path>" for scoping validation allowlists.
func (t *Type) allowlistKey(rName, fullFieldPath string) string {
	productFolder := ""
	if t != nil && t.ResourceMetadata != nil && t.ResourceMetadata.ProductMetadata != nil {
		if t.ResourceMetadata.ProductMetadata.PackagePath != "" {
			productFolder = filepath.Base(t.ResourceMetadata.ProductMetadata.PackagePath)
		} else if t.ResourceMetadata.ProductMetadata.Name != "" {
			productFolder = strings.ToLower(t.ResourceMetadata.ProductMetadata.Name)
		}
	}
	if productFolder == "" {
		return fmt.Sprintf("%s.%s", rName, fullFieldPath)
	}
	return fmt.Sprintf("%s/%s.%s", productFolder, rName, fullFieldPath)
}

// hasNonExcludedProperty reports whether t.Properties contains at least one
// property that is not excluded. Unlike UserProperties, it does not drop
// output-only properties for the TGC compiler.
func (t *Type) hasNonExcludedProperty() bool {
	for _, p := range t.Properties {
		if !p.Exclude {
			return true
		}
	}
	return false
}

func (t *Type) validateReservedFieldName(fullFieldPath, rName string) (es []error) {
	if t.isExcluded() {
		return nil
	}
	if t.isEmittedSchemaField() && t.Name != "" {
		tfName := google.Underscore(t.Name)
		if slices.Contains(reservedTerraformFieldNames, tfName) {
			es = append(es, fmt.Errorf("property %s uses Terraform reserved field name %q in resource %s; rename `name` (and set `api_name` to preserve the API field name)", fullFieldPath, tfName, rName))
		} else if t.isRootSchemaField() && slices.Contains(reservedTerraformRootFieldNames, tfName) {
			es = append(es, fmt.Errorf("property %s uses Terraform reserved root field name %q in resource %s; rename `name` (and set `api_name` to preserve the API field name)", fullFieldPath, tfName, rName))
		}
	}
	if t.IsA("Map") && t.KeyName != "" {
		keyName := google.Underscore(t.KeyName)
		if slices.Contains(reservedTerraformFieldNames, keyName) {
			es = append(es, fmt.Errorf("property %s key_name %q uses Terraform reserved field name %q in resource %s", fullFieldPath, t.KeyName, keyName, rName))
		}
	}
	return es
}

// isEmittedSchemaField reports whether t produces its own named Terraform
// schema entry (as opposed to being a flattened wrapper or a container
// element such as Array.item_type or Map.value_type).
func (t *Type) isEmittedSchemaField() bool {
	return !t.FlattenObject && t.containerElementKind() == ""
}

// isRootSchemaField reports whether t is emitted as a top-level field in the
// Terraform resource schema, accounting for flatten_object ancestors.
func (t *Type) isRootSchemaField() bool {
	if !t.isEmittedSchemaField() {
		return false
	}
	seen := map[*Type]bool{t: true}
	for p := t.ParentMetadata; p != nil && !seen[p]; p = p.ParentMetadata {
		seen[p] = true
		if !p.FlattenObject {
			return false
		}
	}
	return true
}

// containerElementKind returns "item_type" when t is an Array element,
// "value_type" when t is a Map value, or "" for a direct property.
func (t *Type) containerElementKind() string {
	if t == nil || t.ParentMetadata == nil {
		return ""
	}
	if t.ParentMetadata.IsA("Array") {
		return "item_type"
	}
	if t.ParentMetadata.IsA("Map") {
		return "value_type"
	}
	return ""
}

// hasAncestor reports whether any ancestor of t satisfies pred.
func (t *Type) hasAncestor(pred func(*Type) bool) bool {
	if t == nil {
		return false
	}
	seen := map[*Type]bool{t: true}
	for p := t.ParentMetadata; p != nil && !seen[p]; p = p.ParentMetadata {
		seen[p] = true
		if pred(p) {
			return true
		}
	}
	return false
}

// HasOutputAncestor reports whether any ancestor of t has Output set to true.
func (t *Type) HasOutputAncestor() bool {
	return t.hasAncestor(func(p *Type) bool { return p.Output })
}

// unhashedSetAncestor returns the nearest enclosing TypeSet (Array with is_set
// or Map) that does not define set_hash_func, or nil if none exists.
func (t *Type) unhashedSetAncestor() *Type {
	for p := t.ParentMetadata; p != nil; p = p.ParentMetadata {
		if ((p.IsA("Array") && p.IsSet) || p.IsA("Map")) && p.SetHashFunc == "" {
			return p
		}
	}
	return nil
}

// hasBetaAncestor reports whether any ancestor of t has MinVersion set to "beta".
func (t *Type) hasBetaAncestor() bool {
	return t.hasAncestor(func(p *Type) bool { return p.MinVersion == "beta" })
}

// hasArrayOrMapAncestor reports whether any ancestor of t is an Array or Map.
func (t *Type) hasArrayOrMapAncestor() bool {
	return t.hasAncestor(func(p *Type) bool { return p.IsA("Array") || p.IsA("Map") })
}

// hasVolatileAncestor reports whether any ancestor of t has Volatile set to true.
func (t *Type) hasVolatileAncestor() bool {
	return t.hasAncestor(func(p *Type) bool { return p.Volatile })
}

// hasIgnoredOrNonResponseAncestor reports whether any ancestor of t sets
// IgnoreRead, ClientSide, or UrlParamOnly.
func (t *Type) hasIgnoredOrNonResponseAncestor() bool {
	return t.hasAncestor(func(p *Type) bool { return p.IgnoreRead || p.ClientSide || p.UrlParamOnly })
}

func (t *Type) validateVolatile(fullFieldPath, rName string) (es []error) {
	if !t.Volatile {
		return nil
	}

	if !t.Output {
		es = append(es, fmt.Errorf("property %s cannot set volatile without output: true in resource %s", fullFieldPath, rName))
	}
	if t.DefaultFromApi {
		es = append(es, fmt.Errorf("property %s cannot set both volatile and default_from_api in resource %s", fullFieldPath, rName))
	}
	if t.IgnoreRead {
		es = append(es, fmt.Errorf("property %s cannot set both volatile and ignore_read in resource %s", fullFieldPath, rName))
	}
	if t.ClientSide || t.UrlParamOnly {
		es = append(es, fmt.Errorf("property %s cannot set volatile with client_side or url_param_only in resource %s", fullFieldPath, rName))
	}
	if t.FlattenObject {
		es = append(es, fmt.Errorf("property %s cannot set volatile on a flatten_object NestedObject in resource %s; set volatile on its output child properties instead", fullFieldPath, rName))
	}
	if t.hasArrayOrMapAncestor() {
		es = append(es, fmt.Errorf("property %s cannot set volatile inside an Array or Map in resource %s; set volatile on the enclosing Array or Map if the whole collection is volatile", fullFieldPath, rName))
	}
	if t.hasVolatileAncestor() {
		es = append(es, fmt.Errorf("property %s has redundant volatile: true because an ancestor field already sets volatile: true in resource %s", fullFieldPath, rName))
	}
	if t.hasIgnoredOrNonResponseAncestor() {
		es = append(es, fmt.Errorf("property %s cannot set volatile because an ancestor field sets ignore_read, client_side, or url_param_only in resource %s", fullFieldPath, rName))
	}

	return es
}

// volatileSchemaPath returns the Terraform flatmap attribute path for t
// (e.g. "etag", "status.0.state", or "last_viewed_time" under flatten_object).
func (t *Type) volatileSchemaPath() string {
	var segments []string
	seen := map[*Type]bool{}
	for cur := t; cur != nil && !seen[cur]; cur = cur.ParentMetadata {
		seen[cur] = true
		if cur.FlattenObject {
			continue
		}
		if cur.ParentMetadata != nil && (cur.ParentMetadata.IsA("Array") || cur.ParentMetadata.IsA("Map")) {
			continue
		}
		segments = append(segments, google.Underscore(cur.Name))
	}
	slices.Reverse(segments)
	return strings.Join(segments, ".0.")
}

// TODO rewrite: add validations
// check :description, required: true
// check :update_verb, allowed: %i[POST PUT PATCH NONE],
// check the allowed fields for each type, for example, KeyName is only allowed for Map

// Returns a slice of Terraform field names representing where the field is nested within the parent resource.
// For example, []string{"parent_field", "meta", "label", "foo_bar"}.
func (t Type) Lineage() []string {
	if t.ParentMetadata == nil || t.ParentMetadata.FlattenObject {
		return []string{google.Underscore(t.Name)}
	}

	// Skip arrays & maps because otherwise the parent field name will be duplicated
	if t.ParentMetadata.IsA("Array") || t.ParentMetadata.IsA("Map") {
		return t.ParentMetadata.Lineage()
	}

	return append(t.ParentMetadata.Lineage(), google.Underscore(t.Name))
}

// Returns a slice of API field names representing where the field is nested within the parent resource.
// For example, []string{"parentField", "meta", "label", "fooBar"}. For fine-grained resources, this will
// include the field on the API resource that the fine-grained resource manages.
func (t Type) ApiLineage() []string {
	if t.ParentMetadata == nil {
		// The special value "." indicates that the resource's shouldn't be considered "nested"
		// even if it has NestedQuery set.
		if !t.UrlParamOnly && t.ResourceMetadata.ApiResourceField != "." {
			if t.ResourceMetadata.ApiResourceField != "" {
				return []string{t.ResourceMetadata.ApiResourceField, t.ApiName}
			} else if t.ResourceMetadata.NestedQuery != nil {
				// Handle `items` as a special case since that's a common container field name for a list endpoint,
				// not a fine-grained field name within a resource.
				keys := t.ResourceMetadata.NestedQuery.Keys
				if len(keys) > 1 || keys[0] != "items" {
					return append(t.ResourceMetadata.NestedQuery.Keys, t.ApiName)
				}
			}
		}
		return []string{t.ApiName}
	}

	// Skip arrays because otherwise the array will be included twice
	if t.ParentMetadata.IsA("Array") {
		return t.ParentMetadata.ApiLineage()
	}

	// Insert `value` for children of Map fields, and exclude this type because
	// it will have the same Name as the parent field.
	if t.ParentMetadata.IsA("Map") {
		return append(t.ParentMetadata.ApiLineage(), "value")
	}

	// The special value "." indicates this property maps to its parent's API field
	// (for example, a synthetic boolean representing an empty API object).
	if t.ApiName == "." {
		return t.ParentMetadata.ApiLineage()
	}

	return append(t.ParentMetadata.ApiLineage(), t.ApiName)
}

func (t Type) EnumValuesToString(quoteSeperator string, addEmpty bool) string {
	var values []string

	for _, val := range t.EnumValues {
		values = append(values, fmt.Sprintf("%s%s%s", quoteSeperator, val, quoteSeperator))
	}

	if addEmpty && !slices.Contains(values, "\"\"") && !t.Required {
		values = append(values, "\"\"")
	}

	return strings.Join(values, ", ")
}

func (t Type) TitlelizeProperty() string {
	return google.Camelize(t.Name, "upper")
}

func (t Type) CamelizeProperty() string {
	return google.Camelize(t.Name, "lower")
}

// If the Prefix field is already set, returns the value.
// Otherwise, set the Prefix field and returns the value.
func (t *Type) GetPrefix() string {
	if t.Prefix == "" {
		if t.ParentMetadata == nil {
			nestedPrefix := ""
			// TODO: Use the nestedPrefix for tgc provider to be consistent with terraform provider
			if t.ResourceMetadata.NestedQuery != nil && !strings.Contains(t.ResourceMetadata.ProductMetadata.Compiler, "terraformgoogleconversion") {
				nestedPrefix = "Nested"
			}

			t.Prefix = fmt.Sprintf("%s%s", nestedPrefix, t.ResourceMetadata.ResourceName())
		} else {
			if t.ParentMetadata != nil && (t.ParentMetadata.IsA("Array") || t.ParentMetadata.IsA("Map")) {
				t.Prefix = t.ParentMetadata.GetPrefix()
			} else {
				if t.ParentMetadata != nil && t.ParentMetadata.ParentMetadata != nil && t.ParentMetadata.ParentMetadata.IsA("Map") {
					t.Prefix = fmt.Sprintf("%s%s", t.ParentMetadata.GetPrefix(), t.ParentMetadata.ParentMetadata.TitlelizeProperty())
				} else {
					t.Prefix = fmt.Sprintf("%s%s", t.ParentMetadata.GetPrefix(), t.ParentMetadata.TitlelizeProperty())
				}
			}
		}
	}
	return t.Prefix
}

func (t Type) ResourceType() string {
	r := t.ResourceRef()
	if r == nil {
		return ""
	}
	path := strings.Split(r.BaseUrl, "/")
	return path[len(path)-1]
}

func (t Type) FWResourceType() string {
	r := t.ResourceRef()
	if r == nil {
		return ""
	}
	path := strings.Split(r.BaseUrl, "/")
	return path[len(path)-1]
}

func (t *Type) validateDefaultValue(fullFieldPath, rName string) (es []error) {
	if t.DefaultValue == nil {
		return nil
	}

	if t.Required {
		es = append(es, fmt.Errorf("property %s cannot set both default_value and required in resource %s", fullFieldPath, rName))
	}

	if t.Output {
		es = append(es, fmt.Errorf("property %s cannot set both default_value and output in resource %s", fullFieldPath, rName))
	}

	switch {
	case t.IsA("Boolean"):
		if _, ok := t.DefaultValue.(bool); !ok {
			es = append(es, fmt.Errorf("property %s has default_value %v of type %T, expected bool for Boolean in resource %s", fullFieldPath, t.DefaultValue, t.DefaultValue, rName))
		}
	case t.IsA("Integer"):
		switch t.DefaultValue.(type) {
		case int, int64:
		default:
			es = append(es, fmt.Errorf("property %s has default_value %v of type %T, expected int or int64 for Integer in resource %s", fullFieldPath, t.DefaultValue, t.DefaultValue, rName))
		}
	case t.IsA("Double"):
		switch t.DefaultValue.(type) {
		case float64, int, int64:
		default:
			es = append(es, fmt.Errorf("property %s has default_value %v of type %T, expected float64, int, or int64 for Double in resource %s", fullFieldPath, t.DefaultValue, t.DefaultValue, rName))
		}
	case t.IsA("String"), t.IsA("Duration"), t.IsA("Enum"), t.IsA("ResourceRef"):
		val, ok := t.DefaultValue.(string)
		if !ok {
			es = append(es, fmt.Errorf("property %s has default_value %v of type %T, expected string for %s in resource %s", fullFieldPath, t.DefaultValue, t.DefaultValue, t.Type, rName))
		} else if t.IsA("Enum") && len(t.EnumValues) > 0 && !slices.Contains(t.EnumValues, val) {
			es = append(es, fmt.Errorf("property %s has default_value %q which is not in enum_values %v in resource %s", fullFieldPath, val, t.EnumValues, rName))
		} else if t.IsA("Duration") && !isValidProtobufDuration(val) {
			es = append(es, fmt.Errorf("property %s has invalid protobuf duration default_value %q in resource %s; expected seconds in [-315576000000, 315576000000] with no leading zeros, up to 9 fractional digits, and a trailing 's'", fullFieldPath, val, rName))
		}
	default:
		es = append(es, fmt.Errorf("property %s cannot set default_value for type %s in resource %s", fullFieldPath, t.Type, rName))
	}

	return es
}

const maxProtobufDurationSeconds = 315576000000

var protobufDurationRegexp = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]{1,9})?s$`)

func isValidProtobufDuration(s string) bool {
	m := protobufDurationRegexp.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	secs, err := strconv.ParseInt(m[1], 10, 64)
	return err == nil && secs <= maxProtobufDurationSeconds
}

func (t *Type) validateEnumValues(fullFieldPath, rName string) (es []error) {
	if !t.IsA("Enum") || len(t.EnumValues) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(t.EnumValues))
	reported := make(map[string]struct{})
	for _, v := range t.EnumValues {
		if _, dup := seen[v]; dup {
			if _, already := reported[v]; !already {
				es = append(es, fmt.Errorf("property %s has duplicate enum_values entry %q in resource %s", fullFieldPath, v, rName))
				reported[v] = struct{}{}
			}
		}
		seen[v] = struct{}{}
	}

	return es
}

func (t *Type) validateRequiredConstraints(fullFieldPath, rName string) (es []error) {
	if !t.Required {
		return nil
	}

	hasConstraint := func(raw []string, group *[]string) bool {
		return len(raw) > 0 || (group != nil && len(*group) > 0)
	}

	if hasConstraint(t.Conflicts, t.ConflictsGroup) {
		es = append(es, fmt.Errorf("property %s cannot set both required and conflicts in resource %s", fullFieldPath, rName))
	}
	if hasConstraint(t.ExactlyOneOf, t.ExactlyOneOfGroup) {
		es = append(es, fmt.Errorf("property %s cannot set both required and exactly_one_of in resource %s", fullFieldPath, rName))
	}
	if hasConstraint(t.AtLeastOneOf, t.AtLeastOneOfGroup) {
		es = append(es, fmt.Errorf("property %s cannot set both required and at_least_one_of in resource %s", fullFieldPath, rName))
	}

	return es
}

// Returns list of properties that are in conflict with this property.
func (t Type) Conflicting() []string {
	if t.ResourceMetadata == nil {
		return []string{}
	}
	if t.ConflictsGroup != nil {
		return *t.ConflictsGroup
	}
	return t.Conflicts
}

// Returns list of properties that needs at least one of their fields set.
func (t Type) AtLeastOneOfList() []string {
	if t.ResourceMetadata == nil {
		return []string{}
	}
	if t.AtLeastOneOfGroup != nil {
		return *t.AtLeastOneOfGroup
	}
	return t.AtLeastOneOf
}

// Returns list of properties that needs exactly one of their fields set.
func (t Type) ExactlyOneOfList() []string {
	if t.ResourceMetadata == nil {
		return []string{}
	}
	if t.ExactlyOneOfGroup != nil {
		return *t.ExactlyOneOfGroup
	}
	return t.ExactlyOneOf
}

// Returns list of properties that needs required with their fields set.
func (t Type) RequiredWithList() []string {
	if t.ResourceMetadata == nil {
		return []string{}
	}
	if t.RequiredWithGroup != nil {
		return *t.RequiredWithGroup
	}
	return t.RequiredWith
}

func (t Type) Parent() *Type {
	return t.ParentMetadata
}

func (t Type) MinVersionObj() *product.Version {
	if t.MinVersion != "" {
		return t.ResourceMetadata.ProductMetadata.versionObj(t.MinVersion)
	} else {
		return t.ResourceMetadata.MinVersionObj()
	}
}

func (t *Type) exactVersionObj() *product.Version {
	if t.ExactVersion == "" {
		return nil
	}

	return t.ResourceMetadata.ProductMetadata.versionObj(t.ExactVersion)
}

func (t *Type) ExcludeIfNotInVersion(version *product.Version) {
	if !t.Exclude {
		if versionObj := t.exactVersionObj(); versionObj != nil {
			t.Exclude = versionObj.CompareTo(version) != 0
		}

		if !t.Exclude {
			t.Exclude = version.CompareTo(t.MinVersionObj()) < 0
		}
	}

	if t.IsA("NestedObject") {
		for _, p := range t.Properties {
			p.ExcludeIfNotInVersion(version)
		}
	} else if t.IsA("Array") && t.ItemType.IsA("NestedObject") {
		t.ItemType.ExcludeIfNotInVersion(version)
	} else if t.IsA("Map") && t.ValueType != nil {
		t.ValueType.ExcludeIfNotInVersion(version)
	}
}

func (t Type) IsA(clazz string) bool {
	if clazz == "" {
		log.Fatalf("class cannot be empty")
	}

	if t.NewType != "" {
		return t.NewType == clazz
	}

	return t.Type == clazz
}

// Returns nested properties for this property.
func (t Type) NestedProperties() []*Type {
	props := make([]*Type, 0)

	switch {
	case t.IsA("Array"):
		if t.ItemType.IsA("NestedObject") {
			props = google.Reject(t.ItemType.NestedProperties(), func(p *Type) bool {
				return t.Exclude
			})
		}
	case t.IsA("NestedObject"):
		props = t.UserProperties()
	case t.IsA("Map"):
		props = google.Reject(t.ValueType.NestedProperties(), func(p *Type) bool {
			return t.Exclude
		})
	default:
	}
	return props
}

// Returns write-only properties for this property.
func (t Type) WriteOnlyProperties() []*Type {
	props := make([]*Type, 0)

	switch {
	case t.IsA("Array"):
		if t.ItemType.IsA("NestedObject") {
			props = google.Reject(t.ItemType.WriteOnlyProperties(), func(p *Type) bool {
				return t.Exclude
			})
		}
	case t.IsA("NestedObject"):
		props = google.Select(t.UserProperties(), func(p *Type) bool {
			return p.WriteOnly
		})
	case t.IsA("Map"):
		props = google.Reject(t.ValueType.WriteOnlyProperties(), func(p *Type) bool {
			return t.Exclude
		})
	default:
	}
	return props
}

// AllUniqueNestedProperties Returns all unique nested properties (regular and write-only), preserving order and sorted by name.
func (t Type) AllUniqueNestedProperties() []*Type {
	seen := make(map[string]bool)
	var result []*Type

	for _, p := range t.NestedProperties() {
		key := strings.Join(p.Lineage(), "|")
		if !seen[key] {
			result = append(result, p)
			seen[key] = true
		}
	}
	for _, p := range t.WriteOnlyProperties() {
		key := strings.Join(p.Lineage(), "|")
		if !seen[key] {
			result = append(result, p)
			seen[key] = true
		}
	}

	return result
}

func (t Type) Removed() bool {
	return t.RemovedMessage != ""
}

func (t Type) Deprecated() bool {
	return t.DeprecationMessage != ""
}

func (t *Type) GetDescription() string {
	return strings.TrimSpace(strings.TrimRight(t.Description, "\n"))
}

// AsDatasourceArgument returns a copy of the property marked as a Required or
// Optional argument, so that its documentation reflects how it is used on the
// generated data source rather than on the resource.
func (t Type) AsDatasourceArgument(required bool) *Type {
	t.Required = required
	t.Output = false
	return &t
}

func (t *Type) FieldType() []string {
	ret := []string{}
	if t.Required {
		ret = append(ret, "Required")
	} else if !t.Output {
		ret = append(ret, "Optional")
	} else if t.Output && t.ParentMetadata != nil {
		ret = append(ret, "Output")
	}

	if t.WriteOnly {
		ret = append(ret, "Write-Only")
	}

	if t.MinVersion == "beta" && t.ResourceMetadata.MinVersion != "beta" && !t.hasGaDefinition() {
		ret = append(ret, "[Beta](../guides/provider_versions.html.markdown)")
	}

	if t.DeprecationMessage != "" {
		ret = append(ret, "Deprecated")
	}

	return ret
}

// hasGaDefinition reports whether a sibling definition with the same name is
// GA-only (`exact_version: ga`), meaning the field also exists in GA even though
// this definition sets `min_version: beta`.
func (t *Type) hasGaDefinition() bool {
	var siblings []*Type
	if t.ParentMetadata != nil {
		siblings = t.ParentMetadata.Properties
	} else {
		siblings = t.ResourceMetadata.AllProperties()
	}
	return slices.ContainsFunc(siblings, func(p *Type) bool {
		return p.Name == t.Name && p.ExactVersion == "ga"
	})
}

// TODO rewrite: validation
// class Array < Composite
//     check :item_type, type: [::String, NestedObject, ResourceRef, Enum], required: true

//     unless @item_type.is_a?(NestedObject) || @item_type.is_a?(ResourceRef) \
//         || @item_type.is_a?(Enum) || type?(@item_type)
//       raise "Invalid type //{@item_type}"
//     end

// This function is for array field
func (t Type) ItemTypeClass() string {
	if !t.IsA("Array") {
		return ""
	}

	return t.ItemType.Type
}

func (t Type) TFType(s string) string {
	switch s {
	case "Boolean":
		return "schema.TypeBool"
	case "Double":
		return "schema.TypeFloat"
	case "Integer":
		return "schema.TypeInt"
	case "String":
		return "schema.TypeString"
	case "Time":
		return "schema.TypeString"
	case "Duration":
		return "schema.TypeString"
	case "Enum":
		return "schema.TypeString"
	case "ResourceRef":
		return "schema.TypeString"
	case "NestedObject":
		return "schema.TypeList"
	case "EmptyObject":
		return "schema.TypeList"
	case "Array":
		return "schema.TypeList"
	case "KeyValuePairs":
		return "schema.TypeMap"
	case "KeyValueLabels":
		return "schema.TypeMap"
	case "KeyValueTerraformLabels":
		return "schema.TypeMap"
	case "KeyValueEffectiveLabels":
		return "schema.TypeMap"
	case "KeyValueAnnotations":
		return "schema.TypeMap"
	case "Map":
		return "schema.TypeSet"
	case "Fingerprint":
		return "schema.TypeString"
	case "JsonValue":
		return "schema.TypeString"
	}

	return "schema.TypeString"
}

func (t Type) GetFWType() string {
	switch t.Type {
	case "Boolean":
		return "Bool"
	case "Double":
		return "Float64"
	case "Integer":
		return "Int64"
	case "String":
		return "String"
	case "Time":
		return "String"
	case "Duration":
		return "String"
	case "Enum":
		return "String"
	case "ResourceRef":
		return "String"
	case "NestedObject":
		return "Object"
	case "EmptyObject":
		return "Object"
	case "Array":
		return "List"
	case "KeyValuePairs":
		return "Map"
	case "KeyValueLabels":
		return "Map"
	case "KeyValueTerraformLabels":
		return "Map"
	case "KeyValueEffectiveLabels":
		return "Map"
	case "KeyValueAnnotations":
		return "Map"
	case "Map":
		return "Map"
	case "Fingerprint":
		return "String"
	case "JsonValue":
		return "String"
	}

	return "String"
}

// TODO rewrite: validation
// // Represents an enum, and store is valid values
// class Enum < Primitive
//   values
//   skip_docs_values

//   func (t *Type) validate
//     super
//     check :values, type: ::Array, item_type: [Symbol, ::String, ::Integer], required: true
//     check :skip_docs_values, type: :boolean
//   end

// // Represents a reference to another resource
// class ResourceRef < Type
//   // The fields which can be overridden in provider.yaml.
//   module Fields
//     resource
//     imports
//   end
//   include Fields

//   func (t *Type) validate
//     super
//     @name = @resource if @name.nil?
//     @description = "A reference to //{@resource} resource" \
//       if @description.nil?

//     return if @__resource.nil? || @__resource.exclude || @exclude

//     check :resource, type: ::String, required: true
//     check :imports, type: ::String, required: TrueClass

//     // TODO: (camthornton) product reference may not exist yet
//     return if @__resource.__product.nil?

//     check_resource_ref_property_exists
//   end

func (t Type) ResourceRef() *Resource {
	if !t.IsA("ResourceRef") {
		return nil
	}

	product := t.ResourceMetadata.ProductMetadata
	resources := google.Select(product.Objects, func(obj *Resource) bool {
		return obj.Name == t.Resource
	})

	return resources[0]
}

// Checks if the referenced resource is in the same product or not
func (t Type) IsResourceRefFound() bool {
	if !t.IsA("ResourceRef") {
		return false
	}

	product := t.ResourceMetadata.ProductMetadata
	resources := google.Select(product.Objects, func(obj *Resource) bool {
		return obj.Name == t.Resource
	})

	return len(resources) != 0
}

// TODO rewrite: validation
//   func (t *Type) check_resource_ref_property_exists
//     return unless defined?(resource_ref.all_user_properties)

//     exported_props = resource_ref.all_user_properties
//     exported_props << Api::Type::String.new('selfLink') \
//       if resource_ref.has_self_link
//     raise "'//{@imports}' does not exist on '//{@resource}'" \
//       if exported_props.none? { |p| p.name == @imports }
//   end
// end

// // An structured object composed of other objects.
// class NestedObject < Composite

//   func (t *Type) validate
//     @description = 'A nested object resource' if @description.nil?
//     @name = @__name if @name.nil?
//     super

//     raise "Properties missing on //{name}" if @properties.nil?

//     @properties.each do |p|
//       p.set_variable(@__resource, :__resource)
//       p.set_variable(self, :__parent)
//     end
//     check :properties, type: ::Array, item_type: Api::Type, required: true
//   end

// Returns all properties including the ones that are excluded
// This is used for PropertyOverride validation
func (t Type) AllProperties() []*Type {
	return t.Properties
}

func (t Type) UserProperties() []*Type {
	if t.IsA("NestedObject") {
		if t.Properties == nil {
			log.Fatalf("Field '{%s}' properties are nil!", strings.Join(t.Lineage(), "."))
		}

		return google.Reject(t.Properties, func(p *Type) bool {
			if t.ResourceMetadata.IsTgcCompiler() {
				return p.Exclude || p.Output
			}
			return p.Exclude
		})
	}
	return nil
}

// Returns the list of top-level properties once any nested objects with
// flatten_object set to true have been collapsed
func (t *Type) RootProperties() []*Type {
	props := make([]*Type, 0)
	for _, p := range t.UserProperties() {
		if p.FlattenObject {
			props = google.Concat(props, p.RootProperties())
		} else {
			props = append(props, p)
		}
	}
	return props
}

// An array of string -> string key -> value pairs, such as labels.
// While this is technically a map, it's split out because it's a much
// simpler property to generate and means we can avoid conditional logic
// in Map.
func NewProperty(name, apiName string, options []func(*Type)) *Type {
	p := &Type{
		Name:    name,
		ApiName: apiName,
	}

	for _, option := range options {
		option(p)
	}
	return p
}

func propertyWithType(t string) func(*Type) {
	return func(p *Type) {
		p.Type = t
	}
}

func propertyWithOutput(output bool) func(*Type) {
	return func(p *Type) {
		p.Output = output
	}
}

func propertyWithDescription(description string) func(*Type) {
	return func(p *Type) {
		p.Description = description
	}
}

func propertyWithMinVersion(minVersion string) func(*Type) {
	return func(p *Type) {
		p.MinVersion = minVersion
	}
}

func propertyWithUpdateVerb(updateVerb string) func(*Type) {
	return func(p *Type) {
		p.UpdateVerb = updateVerb
	}
}

func propertyWithUpdateUrl(updateUrl string) func(*Type) {
	return func(p *Type) {
		p.UpdateUrl = updateUrl
	}
}

func propertyWithImmutable(immutable bool) func(*Type) {
	return func(p *Type) {
		p.Immutable = immutable
	}
}

func propertyWithClientSide(clientSide bool) func(*Type) {
	return func(p *Type) {
		p.ClientSide = clientSide
	}
}

func propertyWithIgnoreWrite(ignoreWrite bool) func(*Type) {
	return func(p *Type) {
		p.IgnoreWrite = ignoreWrite
	}
}

func propertyWithRequired(required bool) func(*Type) {
	return func(p *Type) {
		p.Required = required
	}
}

func propertyWithWriteOnly(writeOnly bool) func(*Type) {
	return func(p *Type) {
		p.WriteOnly = writeOnly
	}
}

func propertyWithIgnoreRead(ignoreRead bool) func(*Type) {
	return func(p *Type) {
		p.IgnoreRead = ignoreRead
	}
}

func propertyWithConflicts(conflicts []string) func(*Type) {
	return func(p *Type) {
		p.Conflicts = conflicts
	}
}

func propertyWithRequiredWith(requiredWith []string) func(*Type) {
	return func(p *Type) {
		p.RequiredWith = requiredWith
	}
}

func propertyWithAtLeastOneOf(atLeastOneOf []string) func(*Type) {
	return func(p *Type) {
		p.AtLeastOneOf = atLeastOneOf
	}
}

func propertyWithApiName(apiName string) func(*Type) {
	return func(p *Type) {
		p.ApiName = apiName
	}
}

func propertyWithExactlyOneOfPointer(ptr *[]string) func(*Type) {
	return func(p *Type) {
		p.ExactlyOneOfGroup = ptr
	}
}

func propertyWithAtLeastOneOfPointer(ptr *[]string) func(*Type) {
	return func(p *Type) {
		p.AtLeastOneOfGroup = ptr
	}
}

func (t *Type) validateLabelsField() {
	productName := t.ResourceMetadata.ProductMetadata.Name
	resourceName := t.ResourceMetadata.Name
	lineage := strings.Join(t.Lineage(), ".")
	if lineage == "labels" || lineage == "metadata.labels" || lineage == "configuration.labels" {
		if !t.IsA("KeyValueLabels") &&
			// The label value must be empty string, so skip this resource
			!(productName == "CloudIdentity" && resourceName == "Group") &&

			// The "labels" field has type Array, so skip this resource
			!(productName == "DeploymentManager" && resourceName == "Deployment") &&

			// https://github.com/hashicorp/terraform-provider-google/issues/16219
			!(productName == "Edgenetwork" && resourceName == "Network") &&

			// https://github.com/hashicorp/terraform-provider-google/issues/16219
			!(productName == "Edgenetwork" && resourceName == "Subnet") &&

			// "userLabels" is the resource labels field
			!(productName == "Monitoring" && resourceName == "NotificationChannel") &&

			// The "labels" field has type Array, so skip this resource
			!(productName == "Monitoring" && resourceName == "MetricDescriptor") {
			log.Fatalf("Please use type KeyValueLabels for field %s in resource %s/%s", lineage, productName, resourceName)
		}
	} else if t.IsA("KeyValueLabels") {
		log.Fatalf("Please don't use type KeyValueLabels for field %s in resource %s/%s", lineage, productName, resourceName)
	}

	if lineage == "annotations" || lineage == "metadata.annotations" {
		if !t.IsA("KeyValueAnnotations") &&
			// The "annotations" field has "ouput: true", so skip this eap resource
			!(productName == "Gkeonprem" && resourceName == "BareMetalAdminClusterEnrollment") {
			log.Fatalf("Please use type KeyValueAnnotations for field %s in resource %s/%s", lineage, productName, resourceName)
		}
	} else if t.IsA("KeyValueAnnotations") {
		log.Fatalf("Please don't use type KeyValueAnnotations for field %s in resource %s/%s", lineage, productName, resourceName)
	}
}

func (t Type) fieldMinVersion() string {
	return t.MinVersion
}

// TODO rewrite: validation
// // An array of string -> string key -> value pairs used specifically for the "labels" field.
// // The field name with this type should be "labels" literally.
// class KeyValueLabels < KeyValuePairs
//   func (t *Type) validate
//     super
//     return unless @name != 'labels'

//     raise "The field //{name} has the type KeyValueLabels, but the field name is not 'labels'!"
//   end
// end

// // An array of string -> string key -> value pairs used for the "terraform_labels" field.
// class KeyValueTerraformLabels < KeyValuePairs
// end

// // An array of string -> string key -> value pairs used for the "effective_labels"
// // and "effective_annotations" fields.
// class KeyValueEffectiveLabels < KeyValuePairs
// end

// // An array of string -> string key -> value pairs used specifically for the "annotations" field.
// // The field name with this type should be "annotations" literally.
// class KeyValueAnnotations < KeyValuePairs
//   func (t *Type) validate
//     super
//     return unless @name != 'annotations'

//     raise "The field //{name} has the type KeyValueAnnotations,\
// but the field name is not 'annotations'!"
//   end
// end

// TODO rewrite: validation
// // Map from string keys -> nested object entries
// class Map < Composite
//   func (t *Type) validate
//     super
//     check :key_name, type: ::String, required: true
//     check :value_type, type: Api::Type::NestedObject, required: true
//     raise "Invalid type //{@value_type}" unless type?(@value_type)
//   end

func (t Type) PropertyNsPrefix() []string {
	return []string{
		"Google",
		google.Camelize(t.ResourceMetadata.ProductMetadata.Name, "upper"),
		"Property",
	}
}

// "Namespace" - prefix with product and resource - a property with
// information from the "object" variable
func (t Type) NamespaceProperty() string {
	name := google.Camelize(t.Name, "upper")
	p := t
	for p.Parent() != nil {
		p = *p.Parent()
		name = fmt.Sprintf("%s%s", google.Camelize(p.Name, "upper"), name)
	}

	return fmt.Sprintf("%s%s%s", google.Camelize(t.ResourceMetadata.ProductMetadata.ApiName, "lower"), t.ResourceMetadata.Name, name)
}

func (t *Type) GetIdFormat() string {
	return t.ResourceMetadata.GetIdFormat()
}

func (t *Type) GoLiteral(value interface{}) string {
	switch v := value.(type) {
	case int:
		return fmt.Sprintf("%d", v)
	case float64:
		return fmt.Sprintf("%.1f", v)
	case bool:
		return fmt.Sprintf("%v", v)
	case string:
		if !strings.HasPrefix(v, "\"") {
			return fmt.Sprintf("\"%s\"", v)
		}
		return v
	case []string:
		for i, val := range v {
			v[i] = fmt.Sprintf("\"%v\"", val)
		}
		return fmt.Sprintf("[]string{%s}", strings.Join(v, ","))

	default:
		panic(fmt.Errorf("unknown go literal type %+v", value))
	}
}

func (t *Type) IsForceNew() bool {
	if t.IsA("KeyValueLabels") && t.ResourceMetadata.RootLabels() {
		return false
	}

	if t.IsA("KeyValueTerraformLabels") && !t.ResourceMetadata.Updatable() && !t.ResourceMetadata.RootLabels() {
		return true
	}

	// Client-side fields don't inherit immutability
	if t.ClientSide {
		return t.Immutable
	}

	// WriteOnly fields are never immutable
	if t.WriteOnly {
		return false
	}

	// Output fields (except effective labels) can't be immutable
	if t.Output && !t.IsA("KeyValueEffectiveLabels") {
		return false
	}

	// Explicitly-marked fields are always immutable
	if t.Immutable {
		return true
	}

	// At this point the field can only be immutable if the resource is immutable.
	if !t.ResourceMetadata.Immutable {
		return false
	}

	// If this field has an update_url set, it's not immutable.
	if t.UpdateUrl != "" {
		return false
	}

	// If this is a top-level field, it inherits immutability from the resource.
	parent := t.Parent()
	if parent == nil {
		return true
	}

	// If the parent field _isn't_ immutable, that's inherited by this field.
	if !parent.IsForceNew() {
		return false
	}

	// Otherwise, the field is immutable unless it's a KeyValueLabels field
	// and the parent has FlattenObject set.
	return !(parent.FlattenObject && t.IsA("KeyValueLabels"))
}

// Returns true if the type does not correspond to an API type
func (t *Type) ProviderOnly() bool {
	// These are special case fields created by the generator which have no API counterpart
	if t.IsA("KeyValueEffectiveLabels") || t.IsA("KeyValueTerraformLabels") {
		return true
	}

	if t.UrlParamOnly || t.ClientSide {
		return true
	}

	// The type is provider-only if any of its ancestors are provider-only (it is inherited)
	parent := t.Parent()
	return parent != nil && parent.ProviderOnly()
}

func (t *Type) isValidHigherVersionConstraint(targetPath string, getter func(Type) []string) bool {
	if t.ResourceMetadata == nil || t.ResourceMetadata.maxVersionSchema == nil {
		return false
	}
	highSchema := t.ResourceMetadata.maxVersionSchema
	_, highSelfPath := highSchema.resolvePropertySchemaPath(strings.Join(t.Lineage(), ".0."))
	if highSelfPath == "" {
		return false
	}

	highTarget, highTargetPath := highSchema.resolvePropertySchemaPath(targetPath)
	if highTarget == nil || highTargetPath == "" {
		return false
	}

	for _, rev := range getter(*highTarget) {
		if _, revPath := highSchema.resolvePropertySchemaPath(rev); revPath == highSelfPath {
			return true
		}
	}
	return false
}

// Deep clone Type for Resource.maxVersionSchema referencing copied Resource and Type values
func (t *Type) cloneForMaxSchema(res *Resource, parent *Type) *Type {
	if t == nil {
		return nil
	}
	c := *t
	c.ResourceMetadata = res
	c.ParentMetadata = parent
	c.Conflicts = slices.Clone(t.Conflicts)
	if t.ConflictsGroup != nil {
		cg := slices.Clone(*t.ConflictsGroup)
		c.ConflictsGroup = &cg
	}
	c.AtLeastOneOf = slices.Clone(t.AtLeastOneOf)
	if t.AtLeastOneOfGroup != nil {
		ag := slices.Clone(*t.AtLeastOneOfGroup)
		c.AtLeastOneOfGroup = &ag
	}
	c.ExactlyOneOf = slices.Clone(t.ExactlyOneOf)
	if t.ExactlyOneOfGroup != nil {
		eg := slices.Clone(*t.ExactlyOneOfGroup)
		c.ExactlyOneOfGroup = &eg
	}
	c.RequiredWith = slices.Clone(t.RequiredWith)
	if t.RequiredWithGroup != nil {
		rg := slices.Clone(*t.RequiredWithGroup)
		c.RequiredWithGroup = &rg
	}
	if t.Properties != nil {
		c.Properties = make([]*Type, len(t.Properties))
		for i, p := range t.Properties {
			c.Properties[i] = p.cloneForMaxSchema(res, &c)
		}
	}
	if t.ItemType != nil {
		c.ItemType = t.ItemType.cloneForMaxSchema(res, &c)
	}
	if t.ValueType != nil {
		c.ValueType = t.ValueType.cloneForMaxSchema(res, &c)
	}
	return &c
}

func (t Type) GetPropertySchemaPathList(propertyList []string) []string {
	var list []string
	for _, path := range propertyList {
		_, path = t.ResourceMetadata.resolvePropertySchemaPath(path)
		if path != "" {
			list = append(list, path)
		}
	}
	return list
}

func (t Type) IsJsonField() bool {
	return t.IsA("JsonValue")
}

// Checks if the empty value should be set in CAI assets during tfplan2cai conversion
func (t Type) TGCSendEmptyValue() bool {
	if t.IncludeEmptyValueInCai {
		return true
	}

	// Automatically check if false value should be set in CAI assets
	if t.IsA("Boolean") {
		return t.Required || (t.DefaultFromApi && !t.IsMissingInCai && !t.ExcludeFalseInCai)
	}

	return false
}

func (t Type) ShouldIgnoreCustomFlatten() bool {
	return t.ResourceMetadata.IsTgcCompiler() && (t.IgnoreRead || t.TGCIgnoreTerraformCustomFlatten)
}

// It returns true if any of the nested properties are required, necessitating the initialization
// of an empty map to prevent "missing argument" errors in Terraform when the field is missing in CAI.
func (t Type) HasRequiredProperty() bool {
	for _, prop := range t.UserProperties() {
		if prop.Required {
			return true
		}
	}
	return false
}
