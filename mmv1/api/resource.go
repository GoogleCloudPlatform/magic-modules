// Copyright 2024 Google Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package api

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/utils"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

const RELATIVE_MAGICIAN_LOCATION = "mmv1/"
const GITHUB_BASE_URL = "https://github.com/GoogleCloudPlatform/magic-modules/tree/main/" + RELATIVE_MAGICIAN_LOCATION

// Regular expressions shared by Resource helpers. Compiled once at init rather
// than per call, as these helpers are invoked from templates for every resource.
var (
	// {{name}} markers in id/url formats.
	fieldMarkerRegexp = regexp.MustCompile(`\{\{(\w+)\}\}`)
	// {{name}} or {{%name}} markers in IAM url/import formats.
	iamFieldMarkerRegexp = regexp.MustCompile(`\{\{%?(\w+)\}\}`)
	// {{ name }} markers, tolerating surrounding whitespace.
	looseFieldMarkerRegexp = regexp.MustCompile(`{{\s*([^}]+)\s*}}`)
	// "key": entries in an extra_schema_entry file.
	schemaEntryKeyRegexp = regexp.MustCompile(`"([^"]+)"\s*:`)
	// Internal-only Google URLs, shortlinks, and source paths disallowed in public docs.
	internalRefPatterns = []struct {
		label string
		re    *regexp.Regexp
	}{
		{"corp.google.com", regexp.MustCompile(`(?i)(?:^|[^a-z0-9-])corp\.google\.com\b`)},
		{"goto.google.com", regexp.MustCompile(`(?i)(?:^|[^a-z0-9-])goto\.google\.com\b`)},
		{"go/", regexp.MustCompile(`(?i)(?:https?://go/|(?:^|[^a-z0-9_./:-])go/[a-z0-9][a-z0-9._-]*)`)},
		{"b/", regexp.MustCompile(`(?i)(?:https?://b/[0-9]+|(?:^|[^a-z0-9_./:-])b/[0-9]{5,}\b)`)},
		{"//depot/", regexp.MustCompile(`(?i)//depot/`)},
		{"google3/", regexp.MustCompile(`(?i)\bgoogle3/`)},
	}
)

type Resource struct {
	Name string

	// original value of :name before the provider override happens
	// same as :name if not overridden in provider
	ApiName string `yaml:"api_name,omitempty"`

	// The API "resource type kind" used for this resource e.g., "Function".
	// If this is not set, then :name is used instead, which is strongly
	// preferred wherever possible. Its main purpose is for supporting
	// fine-grained resources and legacy resources.
	ApiResourceTypeKind string `yaml:"api_resource_type_kind,omitempty"`

	// The API URL patterns used by this resource that represent variants e.g.,
	// "folders/{folder}/feeds/{feed}". Each pattern must match the value
	// defined in the API exactly. The use of `api_variant_patterns` is only
	// meaningful when the resource type has multiple parent types available.
	// This is commonly used for resources that have a project, folder, and
	// organization variant, however most resources do not need it.
	ApiVariantPatterns []string `yaml:"api_variant_patterns,omitempty"`

	// ApiResourceField indicates what field on the API resource is managed by a resource.
	// This is generally relevant for fine-grained resources. For example,
	// google_compute_router_nat manages the `nat` field on the `Router` resource. Can be
	// set to "." to indicate explicitly that the resource's fields aren't
	// "nested", even if the resource uses NestedQuery. This is useful for resources that
	// use "list" instead of "get" as the read endpoint.
	ApiResourceField string `yaml:"api_resource_field,omitempty"`

	// [Required] A description of the resource that's surfaced in provider
	// documentation.
	Description string

	// [Required] Reference links provided in
	// downstream documentation. Expected to follow the format as follows:
	//
	//	references:
	//  	guides:
	//			'Guide name': 'official_documentation_url'
	//		api: 'rest_api_reference_url/version'
	//
	References resource.ReferenceLinks `yaml:"references,omitempty"`
	Docs       resource.Docs           `yaml:"docs,omitempty"`

	// [Required] The GCP "relative URI" of a resource, relative to the product
	// base URL. It can often be inferred from the `create` path.
	BaseUrl string `yaml:"base_url,omitempty"`

	// ====================
	// Common Configuration
	// ====================
	//
	// [Optional] The minimum API version this resource is in. Defaults to ga.
	MinVersion string `yaml:"min_version,omitempty"`

	// [Optional] If set to true, don't generate the resource.
	Exclude bool `yaml:"exclude,omitempty"`

	// [Optional] If set to true, the resource is not able to be updated.
	Immutable bool `yaml:"immutable,omitempty"`

	// [Optional] If set to true, bypasses the generated client-side only check during update.
	// This should only be used for edge cases of an edge case where virtual field flags that can be set
	// in advance of an intended change are being used to detect explicit nulls on Optional+Computed fields.
	BypassClientsideUpdateCheck bool `yaml:"bypass_clientside_update_check,omitempty"`

	// [Optional] If set to true, the object has a `self_link` field. This is
	// typical of older GCP APIs.
	HasSelfLink bool `yaml:"has_self_link,omitempty"`

	// [Optional] The validator "relative URI" of a resource, relative to the product
	// base URL. Specific to defining the resource as a CAI asset.
	CaiBaseUrl string `yaml:"cai_base_url,omitempty"`

	// ====================
	// URL / HTTP Configuration
	// ====================
	//
	// [Optional] The "identity" URL of the resource. Defaults to:
	// * base_url when the create_verb is POST
	// * self_link when the create_verb is PUT  or PATCH
	SelfLink string `yaml:"self_link,omitempty"`

	// [Optional] The URL used to creating the resource. Defaults to:
	// * collection url when the create_verb is POST
	// * self_link when the create_verb is PUT or PATCH
	CreateUrl string `yaml:"create_url,omitempty"`

	// [Optional] The URL used to delete the resource. Defaults to the self
	// link.
	DeleteUrl string `yaml:"delete_url,omitempty"`

	// [Optional] The URL used to update the resource. Defaults to the self
	// link.
	UpdateUrl string `yaml:"update_url,omitempty"`

	// [Optional] If set to true, this resource uses an update mask to perform
	// updates. This is typical of newer GCP APIs.
	UpdateMask bool `yaml:"update_mask,omitempty"`

	// [Optional] The HTTP verb used during create. Defaults to POST.
	CreateVerb string `yaml:"create_verb,omitempty"`

	// [Optional] The HTTP verb used during read. Defaults to GET.
	ReadVerb string `yaml:"read_verb,omitempty"`

	// [Optional] The HTTP verb used during update. Defaults to PUT.
	UpdateVerb string `yaml:"update_verb,omitempty"`

	// [Optional] The HTTP verb used during delete. Defaults to DELETE.
	DeleteVerb string `yaml:"delete_verb,omitempty"`

	// [Optional] Additional Query Parameters to append to GET. Defaults to ""
	ReadQueryParams string `yaml:"read_query_params,omitempty"`

	// ====================
	// Collection / Identity URL Configuration
	// ====================
	//
	// [Optional] This is the name of the list of items
	// within the collection (list) json. Will default to the
	// camelcase plural name of the resource.
	CollectionUrlKey string `yaml:"collection_url_key,omitempty"`

	// [Optional] An ordered list of names of parameters that uniquely identify
	// the resource.
	// Generally, it's safe to leave empty, in which case it defaults to `name`.
	// Other values are normally useful in cases where an object has a parent
	// and is identified by some non-name value, such as an ip+port pair.
	// If you're writing a fine-grained resource (eg with nested_query) a value
	// must be set.
	Identity []string `yaml:"identity,omitempty"`

	// [Optional] If set to true, the identity values will not be included in identity() generation
	ExcludeIdentityFromIdentityImport bool `yaml:"exclude_identity_from_identity_import,omitempty"`

	// [Optional] (Api::Resource::NestedQuery) This is useful in case you need
	// to change the query made for GET requests only. In particular, this is
	// often used to extract an object from a parent object or a collection.
	// Note that if both nested_query and custom_code.decoder are provided,
	// the decoder will be included within the code handling the nested query.
	NestedQuery *resource.NestedQuery `yaml:"nested_query,omitempty"`

	// ====================
	// IAM Configuration
	// ====================
	//
	// [Optional] (Api::Resource::IamPolicy) Configuration of a resource's
	// resource-specific IAM Policy.
	IamPolicy *resource.IamPolicy `yaml:"iam_policy,omitempty"`

	// [Optional] If set to true, don't generate the resource itself; only
	// generate the IAM policy.
	// TODO rewrite: rename?
	ExcludeResource bool `yaml:"exclude_resource,omitempty"`

	// [Optional] GCP kind, e.g. `compute//disk`
	Kind string `yaml:"kind,omitempty"`

	// [Optional] If set to true, indicates that a resource is not configurable
	// such as GCP regions.
	Readonly bool `yaml:"readonly,omitempty"`

	// ====================
	// Terraform Overrides
	// ====================
	// [Optional] If non-empty, overrides the full filename prefix
	// i.e. google/resource_product_{{resource_filename_override}}.go
	// i.e. google/resource_product_{{resource_filename_override}}_test.go
	FilenameOverride string `yaml:"filename_override,omitempty"`

	// If non-empty, overrides the full given resource name.
	// i.e. 'google_project' for resourcemanager.Project
	// Use Provider::Terraform::Config.legacy_name to override just
	// product name.
	// Note: This should not be used for vanity names for new products.
	// This was added to handle preexisting handwritten resources that
	// don't match the natural generated name exactly, and to support
	// services with a mix of handwritten and generated resources.
	LegacyName string `yaml:"legacy_name,omitempty"`

	// The Terraform resource id format used when calling //setId(...).
	// For instance, `{{name}}` means the id will be the resource name.
	IdFormat string `yaml:"id_format,omitempty"`

	// Override attribute used to handwrite the formats for generating regex strings
	// that match templated values to a self_link when importing, only necessary when
	// a resource is not adequately covered by the standard provider generated options.
	// Leading a token with `%`
	// i.e. {{%parent}}/resource/{{resource}}
	// will allow that token to hold multiple /'s.
	//
	// Expected to be formatted as follows:
	//
	//	import_format:
	//		- example_import_one
	//		- example_import_two
	//
	ImportFormat []string `yaml:"import_format,omitempty"`

	Timeouts *Timeouts `yaml:"timeouts,omitempty"`

	// This block inserts entries into the customdiff.All() block in the
	// resource schema -- the code for these custom diff functions must
	// be included in the resource constants or come from tpgresource
	CustomDiff []string `yaml:"custom_diff,omitempty"`

	// Lock name for a mutex to prevent concurrent API calls for a given
	// resource.
	Mutex string `yaml:"mutex,omitempty"`

	// If true, resource is not importable
	ExcludeImport bool `yaml:"exclude_import,omitempty"`

	// EXPERIMENTAL: If true, resource should be autogenerated as a data source
	Datasource *resource.Datasource `yaml:"datasource_experimental,omitempty"`

	GenerateListResource bool `yaml:"generate_list_resource,omitempty"`

	// [Optional] A static filter string appended as a ?filter= query parameter when
	// listing this resource. Useful when the list endpoint returns multiple resource
	// types that share the same API URL (e.g. engines filtered by solutionType).
	ListFilter string `yaml:"list_filter,omitempty"`

	// [Optional] If true, the list API response is a bare JSON array instead of
	// a wrapped object with a named key. Use ListArrayPages instead of ListPages
	// when generating the list function.
	ListResponseIsArray bool `yaml:"list_response_is_array,omitempty"`

	// If true, skip sweeper generation for this resource
	ExcludeSweeper bool `yaml:"exclude_sweeper,omitempty"`

	// If true, skip identity generation for this resource
	ExcludeIdentityGeneration bool `yaml:"exclude_identity_generation,omitempty"`

	// Override sweeper settings
	Sweeper resource.Sweeper `yaml:"sweeper,omitempty"`

	Async *Async `yaml:"async,omitempty"`

	// An array of function names that determine whether an error is retryable.
	// Names without a package qualifier refer to exported functions in the
	// resource's service package (for example, from custom_code.constants).
	ErrorRetryPredicates []string `yaml:"error_retry_predicates,omitempty"`

	// An array of function names that determine whether an error is not retryable.
	// Names without a package qualifier refer to exported functions in the
	// resource's service package (for example, from custom_code.constants).
	ErrorAbortPredicates []string `yaml:"error_abort_predicates,omitempty"`

	// If true, retries the Create and Update requests when the async operation
	// fails with a retryable error matching ErrorRetryPredicates.
	ErrorRetryOnAsync bool `yaml:"error_retry_on_async,omitempty"`

	// Optional attributes for declaring a resource's current version and generating
	// state_upgrader code to the output .go file from files stored at
	// mmv1/templates/terraform/state_migrations/
	// used for maintaining state stability with resources first provisioned on older api versions.
	SchemaVersion int `yaml:"schema_version,omitempty"`

	// The version of the identity schema for the resource.
	IdentitySchemaVersion int `yaml:"identity_schema_version,omitempty"`

	IdentityUpgraders bool `yaml:"identity_upgraders,omitempty"`

	// From this schema version on, state_upgrader code is generated for the resource.
	// When unset, state_upgrade_base_schema_version defauts to 0.
	// Normally, it is not needed to be set.
	StateUpgradeBaseSchemaVersion int `yaml:"state_upgrade_base_schema_version,omitempty"`

	StateUpgraders bool `yaml:"state_upgraders,omitempty"`

	// Do not apply the default attribution label
	ExcludeAttributionLabel bool `yaml:"exclude_attribution_label,omitempty"`

	// This block inserts the named function and its attribute into the
	// resource schema -- the code for the migrate_state function must
	// be included in the resource constants or come from tpgresource
	// included for backwards compatibility as an older state migration method
	// and should not be used for new resources.
	MigrateState string `yaml:"migrate_state,omitempty"`

	// Set to true for resources that are unable to be deleted, such as KMS keyrings or project
	// level resources such as firebase project
	ExcludeDelete bool `yaml:"exclude_delete,omitempty"`

	// Set to true for resources that are unable to be read from the API, such as
	// public ca external account keys
	ExcludeRead bool `yaml:"exclude_read,omitempty"`

	// Set to true for resources that are excluded from universal deletion policy due to differing
	// behavior on a universal option or use a different data type
	DeletionPolicyExclude bool `yaml:"deletion_policy_exclude,omitempty"`

	// Set to true for resources that have deletion policy fields with custom options that are
	// compatible with the universal deletion policy
	// if set to true, use implement `deletion_policy` within the yaml of the resource
	DeletionPolicyCustomDocs bool `yaml:"deletion_policy_custom_docs,omitempty"`

	// Set to the default deletion policy value for the resource.
	// By default this will be "DELETE".
	DeletionPolicyDefault string `yaml:"deletion_policy_default,omitempty"`

	// Set to true for resources that wish to disable automatic generation of default provider
	// value customdiff functions
	// TODO rewrite: 1 instance used
	ExcludeDefaultCdiff bool `yaml:"exclude_default_cdiff,omitempty"`

	// This enables resources that get their project via a reference to a different resource
	// instead of a project field to use User Project Overrides
	SupportsIndirectUserProjectOverride bool `yaml:"supports_indirect_user_project_override,omitempty"`

	// If true, the resource's project field can be specified as either the short form project
	// id or the long form projects/project-id. The extra projects/ string will be removed from
	// urls and ids. This should only be used for resources that previously supported long form
	// project ids for backwards compatibility.
	LegacyLongFormProject bool `yaml:"legacy_long_form_project,omitempty"`

	// Function to transform a read error so that handleNotFound recognises
	// it as a 404. This should be added as a handwritten fn that takes in
	// an error and returns one.
	ReadErrorTransform string `yaml:"read_error_transform,omitempty"`

	// If true, resources that failed creation will be marked as tainted. As a consequence
	// these resources will be deleted and recreated on the next apply call. This pattern
	// is preferred over deleting the resource directly in post_create_failure hooks.
	TaintResourceOnFailedCreate bool `yaml:"taint_resource_on_failed_create,omitempty"`

	// Add a deprecation message for a resource that's been deprecated in the API.
	DeprecationMessage string `yaml:"deprecation_message,omitempty"`

	// Tag autogen resources so that we can track them. In the future this will
	// control if a resource is continuously generated from public OpenAPI docs
	AutogenStatus string `yaml:"autogen_status,omitempty"`

	// If true, generates product operation handling logic.
	AutogenAsync bool `yaml:"autogen_async,omitempty"`

	// EXPERIMENTAL: this is an incomplete feature and may have several build errors.
	// If true, this resource generates with the new plugin framework resource template
	FrameworkResource bool `yaml:"plugin_framework_experimental,omitempty"`

	ProductMetadata *Product `yaml:"-"`

	// The version name provided by the user through CI
	TargetVersionName string `yaml:"-"`

	ImportPath     string `yaml:"-"`
	SourceYamlFile string `yaml:"-"`

	constraintGroupRegistry     map[string]*[]string `yaml:"-"`
	constraintGroupsInitialized bool                 `yaml:"-"`

	// Shallow copy of the resource schema at the maximum version
	// rather than the run version, used for cross-version validations.
	// This will only account for the highest loaded overrides for the
	// run; a run at nightly will not have loaded internal overrides
	// so we can only reason about the merged public+nightly schemas.
	maxVersionSchema *Resource `yaml:"-"`

	// ====================
	// TGC
	// ====================
	TGCResource `yaml:",inline"`

	// EXPERIMENTAL: RPC settings are not fully implemented, and should not be
	// used at this time.
	RPCService      string `yaml:"rpc_service,omitempty"`
	RPCCreateMethod string `yaml:"rpc_create_method,omitempty"`
	RPCReadMethod   string `yaml:"rpc_read_method,omitempty"`
	RPCUpdateMethod string `yaml:"rpc_update_method,omitempty"`
	RPCDeleteMethod string `yaml:"rpc_delete_method,omitempty"`

	CustomCode resource.CustomCode `yaml:"custom_code,omitempty"`

	// Examples in documentation. Backed by generated tests, and have
	// corresponding OiCS walkthroughs.
	Examples []*resource.Examples `yaml:"examples,omitempty"`

	// Samples for generating tests and documentation
	Samples []*resource.Sample `yaml:"samples,omitempty"`

	// The three groups of []*Type fields are expected to be strictly ordered within a yaml file
	// in the sequence of Virtual Fields -> Parameters -> Properties

	// Virtual fields are Terraform-only fields that control Terraform's
	// behaviour. They don't map to underlying API fields (although they
	// may map to parameters), and will require custom code to be added to
	// control them.
	//
	// Virtual fields are similar to url_param_only fields in that they create
	// a schema entry which is not read from or submitted to the API. However
	// virtual fields are meant to provide toggles for Terraform-specific behavior in a resource
	// (eg: delete_contents_on_destroy) whereas url_param_only fields _should_
	// be used for url construction.
	//
	// Both are resource level fields and do not make sense, and are also not
	// supported, for nested fields. Nested fields that shouldn't be included
	// in API payloads are better handled with custom expand/encoder logic.
	VirtualFields []*Type `yaml:"virtual_fields,omitempty"`

	Parameters []*Type `yaml:"parameters,omitempty"`

	Properties []*Type

	// Runtime contains information about the currently-running generation process.
	Runtime Runtime `yaml:"-"`

	// Map of provider version (e.g. ga, beta, nightly) to the MV API version
	// string to be attached in all request headers.
	ApiVersions map[string]string `yaml:"api_version,omitempty"`
}

type TestConfig struct {
	Sample *resource.Sample
	Step   *resource.Step
}

type TGCResource struct {
	// If true, exclude resource from Terraform Validator
	// (i.e. terraform-provider-conversion)
	ExcludeTgc bool `yaml:"exclude_tgc,omitempty"`

	// If true, include resource in the new package of TGC (terraform-provider-conversion)
	IncludeInTGCNext bool `yaml:"include_in_tgc_next,omitempty"`

	// The resource kind in CAI.
	// If this is not set, then :name is used instead.
	// For example: compute.googleapis.com/Address has Address for CaiResourceKind,
	// and compute.googleapis.com/GlobalAddress has GlobalAddress for CaiResourceKind.
	// But they have the same api resource type: address
	CaiResourceKind string `yaml:"cai_resource_kind,omitempty"`

	// [Optional] The parameter that uniquely identifies the resource.
	// Generally, it shouldn't be set when the identity can be decided.
	// Otherswise, it should be set.
	CaiIdentity string `yaml:"cai_identity,omitempty"`

	// Tests for TGC, will automatically be filled with resource's examples
	// and handwritten tests. Can be specified in order to skip specific tests.
	TGCTests []resource.TGCTest `yaml:"tgc_tests,omitempty"`

	// [Optional] It overrides the default Cai asset name format, which is the resource id format
	CaiAssetNameFormat string `yaml:"cai_asset_name_format,omitempty"`

	// [Optional] It overrides the Cai asset name format during cai2hcl conversion.
	// Its usage is strictly limited to scenarios requiring the extraction of parameters
	// from the Google Cloud Asset Inventory (CAI) asset name format
	Cai2hclNameFormat string `yaml:"cai2hcl_name_format,omitempty"`
}

// // MarshalYAML implements a custom marshaller to omit dynamic default values.
func (r *Resource) MarshalYAML() (interface{}, error) {
	type resourceAlias Resource

	defaults := Resource{}

	// Pre-populate fields needed for shallow default calculation.
	defaults.Name = r.Name
	defaults.ApiResourceTypeKind = r.ApiResourceTypeKind
	defaults.SelfLink = r.SelfLink
	defaults.MinVersion = r.MinVersion
	// Calculate shallow defaults.
	defaults.setShallowDefaults()
	defaults.Name = ""
	defaults.ApiResourceTypeKind = ""
	defaults.SelfLink = ""
	defaults.MinVersion = ""

	clone, err := utils.OmitDefaultsForMarshaling(*r, defaults)
	if err != nil {
		return nil, err
	}

	return (*resourceAlias)(clone.(*Resource)), nil
}

// SetShallowDefaults calculates and sets default values for the immediate fields
// of this Resource, without recursing into its children (Properties, etc.).
func (r *Resource) setShallowDefaults() {
	if r.CreateVerb == "" {
		r.CreateVerb = "POST"
	}
	if r.ReadVerb == "" {
		r.ReadVerb = "GET"
	}
	if r.DeleteVerb == "" {
		r.DeleteVerb = "DELETE"
	}
	if r.UpdateVerb == "" {
		r.UpdateVerb = "PUT"
	}

	if r.ApiName == "" {
		r.ApiName = r.Name
	}
	if r.CollectionUrlKey == "" {
		key := r.Name
		if r.ApiResourceTypeKind != "" {
			key = r.ApiResourceTypeKind
		}
		r.CollectionUrlKey = google.Camelize(google.Plural(key), "lower")
	}
	if r.IdFormat == "" {
		r.IdFormat = r.SelfLinkUri()
	}

	if len(r.VirtualFields) > 0 {
		for _, f := range r.VirtualFields {
			f.ClientSide = true
		}
	}

	if r.IamPolicy != nil && r.IamPolicy.MinVersion == "" {
		r.IamPolicy.MinVersion = r.MinVersion
	}
	if r.Timeouts == nil {
		r.Timeouts = NewTimeouts() // This only sets defaults if Timeouts is nil
	}
	if !r.DeletionPolicyExclude {
		if r.DeletionPolicyDefault == "" {
			r.DeletionPolicyDefault = "DELETE"
		}
	}
}

// SetDefault sets default values for this Resource and all its properties.
func (r *Resource) SetDefault(product *Product) {
	r.setShallowDefaults() // Set defaults for the current level.

	r.ProductMetadata = product
	for _, property := range r.AllProperties() {
		property.SetDefault(r)
	}
	for _, vf := range r.VirtualFields {
		vf.SetDefault(r)
	}

	if r.IamPolicy != nil && r.DeprecationMessage != "" && r.IamPolicy.DeprecationMessage == "" {
		r.IamPolicy.DeprecationMessage = fmt.Sprintf("The parent resource has been deprecated: %v", r.DeprecationMessage)
	}
}

func (r *Resource) Validate() (es []error) {
	if r.Name == "" {
		es = append(es, fmt.Errorf("missing `name` for resource"))
	}

	if r.NestedQuery != nil && r.NestedQuery.IsListOfIds && len(r.Identity) != 1 {
		es = append(es, fmt.Errorf("`is_list_of_ids: true` implies resource has exactly one `identity` property"))
	}

	if r.Description == "" {
		es = append(es, fmt.Errorf("missing `description` for resource %s", r.Name))
	}

	// TODO: Resource-level internal Google reference validation is temporarily
	// disabled while an alternative approach is worked out. Re-enable together
	// with TestResourceValidateInternalRefs.
	// for _, f := range []struct{ name, val string }{
	// 	{"description", r.Description},
	// 	{"deprecation_message", r.DeprecationMessage},
	// 	{"references.api", r.References.Api},
	// 	{"docs.warning", r.Docs.Warning},
	// 	{"docs.note", r.Docs.Note},
	// 	{"docs.required_properties", r.Docs.RequiredProperties},
	// 	{"docs.optional_properties", r.Docs.OptionalProperties},
	// 	{"docs.write_only_properties", r.Docs.WriteOnlyProperties},
	// 	{"docs.attributes", r.Docs.Attributes},
	// } {
	// 	if err := ValidateNoInternalRefs(f.val, "resource %s `%s`", r.Name, f.name); err != nil {
	// 		es = append(es, err)
	// 	}
	// }
	// for _, k := range slices.Sorted(maps.Keys(r.References.Guides)) {
	// 	if err := ValidateNoInternalRefs(k, "resource %s `references.guides[%q]`", r.Name, k); err != nil {
	// 		es = append(es, err)
	// 	} else if err := ValidateNoInternalRefs(r.References.Guides[k], "resource %s `references.guides[%q]`", r.Name, k); err != nil {
	// 		es = append(es, err)
	// 	}
	// }

	if !r.Exclude {
		// Ensures we have all properties defined
		for _, i := range r.Identity {
			hasIdentify := slices.ContainsFunc(r.AllUserProperties(), func(p *Type) bool {
				return p.Name == i
			})
			if !hasIdentify {
				es = append(es, fmt.Errorf("missing property/parameter for identity %s", i))
			}
		}

		if len(r.Properties) == 0 {
			es = append(es, fmt.Errorf("missing `properties` for resource %s", r.Name))
		}
	}

	allowed := []string{"POST", "PUT", "PATCH"}
	if !slices.Contains(allowed, r.CreateVerb) {
		es = append(es, fmt.Errorf("value on `create_verb` should be one of %#v", allowed))
	}

	allowed = []string{"GET", "POST"}
	if !slices.Contains(allowed, r.ReadVerb) {
		es = append(es, fmt.Errorf("value on `read_verb` should be one of %#v", allowed))
	}

	allowed = []string{"POST", "PUT", "PATCH", "DELETE"}
	if !slices.Contains(allowed, r.DeleteVerb) {
		es = append(es, fmt.Errorf("value on `delete_verb` should be one of %#v", allowed))
	}

	allowed = []string{"POST", "PUT", "PATCH"}
	if !slices.Contains(allowed, r.UpdateVerb) {
		es = append(es, fmt.Errorf("value on `update_verb` should be one of %#v", allowed))
	}

	for k := range r.ApiVersions {
		if !slices.Contains(product.ORDER, k) {
			es = append(es, fmt.Errorf("invalid provider version %q in `api_version` for resource %s; must be one of %v", k, r.Name, product.ORDER))
		}
	}

	for _, property := range google.Concat(r.AllProperties(), r.VirtualFields) {
		es = append(es, property.Validate(r.Name)...)
	}

	if r.IamPolicy != nil {
		es = append(es, r.IamPolicy.Validate(r.Name)...)
	}

	if r.NestedQuery != nil {
		es = append(es, r.NestedQuery.Validate(r.Name)...)
	}

	if r.Examples != nil {
		es = append(es, fmt.Errorf("Examples weren't converted to samples on %s; this should never happen.", r.Name))
	}

	for _, sample := range r.Samples {
		es = append(es, sample.Validate(r.Name)...)
	}

	if cc := r.CustomCode; (cc.PostCreateFailure != "" || cc.PostUpdateFailure != "" || cc.PostDeleteFailure != "") && r.GetAsync() == nil {
		es = append(es, fmt.Errorf("resource %s: post_*_failure hooks only run when an async operation fails; use post_*_request_failure for resources without async", r.Name))
	}

	return es
}

// ValidateNoInternalRefs rejects internal-only Google URLs, shortlinks, and source paths in public documentation text.
func ValidateNoInternalRefs(text, contextFormat string, args ...any) error {
	if text == "" {
		return nil
	}
	for _, p := range internalRefPatterns {
		if p.re.MatchString(text) {
			return fmt.Errorf("%s must not contain internal Google reference %q; replace with a public link or move to a comment", fmt.Sprintf(contextFormat, args...), p.label)
		}
	}
	return nil
}

// ====================
// Custom Getters and Setters
// ====================

// Returns all properties and parameters including the ones that are
// excluded. This is used for PropertyOverride validation
func (r Resource) AllProperties() []*Type {
	return google.Concat(r.Properties, r.Parameters)
}

func (r Resource) AllPropertiesInVersion() []*Type {
	return google.Reject(google.Concat(r.Properties, r.Parameters), func(p *Type) bool {
		return p.Exclude
	})
}

func (r Resource) PropertiesWithExcluded() []*Type {
	return r.Properties
}

func (r Resource) UserProperites() []*Type {
	return google.Reject(r.Properties, func(p *Type) bool {
		return p.Exclude
	})
}

func (r Resource) UserParameters() []*Type {
	return google.Reject(r.Parameters, func(p *Type) bool {
		return p.Exclude
	})
}

func (r Resource) UserVirtualFields() []*Type {
	return google.Reject(r.VirtualFields, func(p *Type) bool {
		return p.Exclude
	})
}

func (r Resource) ServiceVersion() string {
	if r.CaiBaseUrl != "" {
		return extractVersionFromBaseUrl(r.CaiBaseUrl)
	}
	return extractVersionFromBaseUrl(r.BaseUrl)
}

// ApiVersion returns the MV API version for TargetVersionName, falling back
// to the closest lower version in product.ORDER (matching VersionObjOrClosest).
func (r Resource) ApiVersion() string {
	if len(r.ApiVersions) == 0 {
		return ""
	}
	name := r.TargetVersionName
	if name == "" {
		name = product.ORDER[0]
	}
	if v, ok := r.ApiVersions[name]; ok {
		return v
	}
	for i := slices.Index(product.ORDER, name) - 1; i >= 0; i-- {
		if v, ok := r.ApiVersions[product.ORDER[i]]; ok {
			return v
		}
	}
	return ""
}

// UseVersionedUrl reports whether this resource should send requests to the
// product's VersionedUrl instead of the version-specific BaseUrl.
func (r Resource) UseVersionedUrl() bool {
	return r.ApiVersion() != ""
}

// ProductBaseUrl returns the product base URL for this resource, using
// VersionedUrl when UseVersionedUrl is true and the product defines one.
func (r Resource) ProductBaseUrl() string {
	if r.UseVersionedUrl() && r.ProductMetadata != nil && r.ProductMetadata.VersionedUrl != "" {
		return r.ProductMetadata.VersionedUrl
	}
	return r.ProductMetadata.Version.BaseUrl
}

func extractVersionFromBaseUrl(baseUrl string) string {
	parts := strings.Split(baseUrl, "/")
	// Do not check more than 3 parts
	// This supports just enough for a prefix before the version
	maxParts := min(3, len(parts))
	for i := 0; i < maxParts-1; i++ {
		part := parts[i]
		if versionRegexp.MatchString(part) {
			return part
		}
	}
	return ""
}

// Return the user-facing properties in client tools; this ends up meaning
// both properties and parameters but without any that are excluded due to
// version mismatches or manual exclusion
func (r Resource) AllUserProperties() []*Type {
	return google.Concat(r.UserProperites(), r.UserParameters())
}

func (r Resource) RequiredProperties() []*Type {
	return google.Select(r.AllUserProperties(), func(p *Type) bool {
		return p.Required
	})
}

func (r Resource) AllNestedProperties(props []*Type) []*Type {
	nested := props
	for _, prop := range props {
		if nestedProperties := prop.NestedProperties(); !prop.FlattenObject && nestedProperties != nil {
			nested = google.Concat(nested, r.AllNestedProperties(nestedProperties))
		}
	}

	return nested
}

// resolvePropertySchemaPath resolves a Terraform field path (e.g. 'a_field',
// 'parent_field.0.child_name') against the resource's user-facing properties,
// returning the terminal *Type and the updated Terraform schema path with
// flattened object segments removed. It returns (nil, "") if the property is
// not included in the resource's properties or if an intermediate segment is an
// unbounded Array.
//
// FYI: Fields that have been renamed should use the new name, however, flattened
// fields still need to be included, ie:
// flattenedField > newParent > renameMe should be passed to this function as
// flattened_field.0.new_parent.0.im_renamed
// TODO: Change format of input for
// exactly_one_of/at_least_one_of/etc to use camelcase, MM properities and
// convert to snake in this method
func (r *Resource) resolvePropertySchemaPath(schemaPath string) (*Type, string) {
	if r == nil {
		return nil, ""
	}
	nestedProps := google.Concat(r.AllUserProperties(), r.UserVirtualFields())

	pathSegments := strings.Split(schemaPath, ".0.")
	var pathTkns []string
	var lastProp *Type
	for i, pname := range pathSegments {
		camelPname := google.Camelize(pname, "lower")
		prop := findPropByNameInFlattenedList(nestedProps, camelPname)

		// if we couldn't find it, see if it was renamed at the top level
		if prop == nil {
			prop = findPropByNameInFlattenedList(nestedProps, schemaPath)
		}

		if prop == nil {
			return nil, ""
		}

		// Terraform SDK rejects ExactlyOneOf/ConflictsWith/etc. paths that
		// traverse an unbounded TypeList (TypeArray without MaxSize:1) as an
		// intermediate segment. The terminal segment itself may be any type, so
		// only apply this guard to non-final path tokens.
		isIntermediate := i < len(pathSegments)-1
		if isIntermediate && prop.IsA("Array") && (prop.MaxSize == nil || *prop.MaxSize != 1) {
			return nil, ""
		}

		lastProp = prop
		nestedProps = prop.NestedProperties()
		if !prop.FlattenObject {
			pathTkns = append(pathTkns, google.Underscore(pname))
		}
	}

	if len(pathTkns) == 0 || pathTkns[len(pathTkns)-1] == "" {
		return nil, ""
	}

	return lastProp, strings.Join(pathTkns[:], ".0.")
}

// findPropByNameInFlattenedList searches for a property by camelCase name in a
// list of properties. It also searches recursively inside any FlattenObject
// nested objects, since those appear as top-level fields in the Terraform schema.
func findPropByNameInFlattenedList(props []*Type, name string) *Type {
	for _, p := range props {
		if p.Name == name {
			return p
		}
		if p.FlattenObject {
			if found := findPropByNameInFlattenedList(p.UserProperties(), name); found != nil {
				return found
			}
		}
	}
	return nil
}

// appendSynthesizedProviderDefaultFields appends synthesized Type entries for "project", "zone", and "region"
// when they appear in the given scope (a list of identifier names) but are not already present in props.
func (r Resource) appendSynthesizedProviderDefaultFields(props []*Type, scope []string) []*Type {
	found := map[string]bool{}
	for _, p := range props {
		found[google.Underscore(p.Name)] = true
	}
	hasField := map[string]bool{"project": r.HasProject(), "zone": r.HasZone(), "region": r.HasRegion()}
	for _, field := range []string{"project", "zone", "region"} {
		if slices.Contains(scope, field) && !found[field] && hasField[field] {
			props = append(props, &Type{Name: field, Type: "string"})
		}
	}
	return props
}

func (r Resource) IdentityProperties() []*Type {
	props := make([]*Type, 0)
	identities := r.Identity
	if r.ExcludeIdentityFromIdentityImport {
		identities = nil
	}
	importFormat := r.ExtractIdentifiers(ImportIdFormats(r.ImportFormat, identities, r.BaseUrl)[0])
	// Collapse any nested objects marked with flatten_object so that identifiers
	// nested under them (e.g. datasetReference.datasetId -> dataset_id) are
	// matched against the import format.
	allProps := make([]*Type, 0)
	for _, p := range r.AllProperties() {
		if p.FlattenObject {
			allProps = google.Concat(allProps, p.RootProperties())
		} else {
			allProps = append(allProps, p)
		}
	}

	for _, p := range allProps {
		if slices.Contains(importFormat, google.Underscore(p.Name)) {
			props = append(props, p)
		}
	}

	props = r.appendSynthesizedProviderDefaultFields(props, importFormat)

	if len(r.CustomCode.CustomIdentity) > 0 {
		for _, fieldName := range r.CustomCode.CustomIdentity {
			props = append(props, &Type{Name: google.Underscore(fieldName), Type: "string", Required: true})
		}
	}

	return props
}

func (r Resource) ListScopeProperties() []*Type {
	scope := r.ExtractIdentifiers(r.CollectionUrl())
	props := google.Select(r.AllUserProperties(), func(p *Type) bool {
		return slices.Contains(scope, google.Underscore(p.Name))
	})
	return r.appendSynthesizedProviderDefaultFields(props, scope)
}

func (r Resource) ListResultDisplayNameKeyStrings() []string {
	var keys []string
	if slices.ContainsFunc(r.RootProperties(), func(p *Type) bool { return p.Name == "display_name" }) {
		keys = append(keys, "display_name")
	}
	if slices.ContainsFunc(r.RootProperties(), func(p *Type) bool { return p.Name == "name" }) {
		keys = append(keys, "name")
	}
	markers := fieldMarkerRegexp.FindAllStringSubmatch(r.IdFormat, -1)
	if len(markers) > 0 {
		tail := markers[len(markers)-1][1]
		if !slices.Contains(keys, tail) {
			keys = append(keys, tail)
		}
	}
	return keys
}

func (r Resource) SensitiveProps() []*Type {
	props := r.AllNestedProperties(r.RootProperties())
	return google.Select(props, func(p *Type) bool {
		return p.Sensitive
	})
}

func (r Resource) WriteOnlyProps() []*Type {
	props := r.AllNestedProperties(r.RootProperties())
	return google.Select(props, func(p *Type) bool {
		return p.WriteOnly
	})
}

func (r Resource) SensitivePropsToString() string {
	var props []string

	for _, prop := range r.SensitiveProps() {
		props = append(props, fmt.Sprintf("`%s`", strings.Join(prop.Lineage(), ".")))
	}

	return strings.Join(props, ", ")
}

func (r Resource) WriteOnlyPropsToString() string {
	var props []string

	for _, prop := range r.WriteOnlyProps() {
		props = append(props, fmt.Sprintf("`%s`", strings.Join(prop.Lineage(), ".")))
	}

	return strings.Join(props, ", ")
}

// All settable properties in the resource.
// Fingerprints aren't *really" settable properties, but they behave like one.
// At Create, they have no value but they can just be read in anyways, and after a Read
// they will need to be set in every Update.
func (r Resource) SettableProperties() []*Type {
	props := make([]*Type, 0)

	props = google.Reject(r.AllUserProperties(), func(v *Type) bool {
		return v.Output && !v.IsA("Fingerprint") && !v.IsA("KeyValueEffectiveLabels")
	})

	props = google.Reject(props, func(v *Type) bool {
		return v.UrlParamOnly
	})

	props = google.Reject(props, func(v *Type) bool {
		return v.ClientSide
	})

	props = google.Reject(props, func(v *Type) bool {
		return v.IsA("KeyValueLabels") || v.IsA("KeyValueAnnotations")
	})

	return props
}

func (r Resource) IsSettableProperty(t *Type) bool {
	return slices.Contains(r.SettableProperties(), t)
}

func (r Resource) UnorderedListProperties() []*Type {
	return google.Select(r.SettableProperties(), func(t *Type) bool {
		return t.UnorderedList
	})
}

// Properties that are read from the API response.
func (r Resource) GettableProperties() []*Type {
	return google.Reject(r.AllUserProperties(), func(v *Type) bool {
		return v.UrlParamOnly || v.IgnoreRead
	})
}

// Returns the list of top-level properties once any nested objects with flatten_object
// set to true have been collapsed
func (r Resource) RootProperties() []*Type {
	props := make([]*Type, 0)

	for _, p := range r.AllUserProperties() {
		if p.FlattenObject {
			props = google.Concat(props, p.RootProperties())
		} else {
			props = append(props, p)
		}
	}
	return props
}

// Return the product-level async object, or the resource-specific one
// if one exists.
func (r Resource) GetAsync() *Async {
	if r.Async != nil {
		return r.Async
	}

	return r.ProductMetadata.Async
}

// Return the resource-specific identity properties, or a best guess of the
// `name` value for the resource.
func (r Resource) GetIdentity() []*Type {
	props := r.AllUserProperties()

	if r.Identity != nil {
		identities := google.Select(props, func(p *Type) bool {
			return slices.Contains(r.Identity, p.Name)
		})

		slices.SortFunc(identities, func(a, b *Type) int {
			return slices.Index(r.Identity, a.Name) - slices.Index(r.Identity, b.Name)
		})

		return identities
	}

	return google.Select(props, func(p *Type) bool {
		return p.Name == "name"
	})
}

func deduplicateSliceOfStrings(slice []string) []string {
	seen := make(map[string]bool, len(slice))
	result := make([]string, 0, len(slice))

	for _, str := range slice {
		if !seen[str] {
			seen[str] = true
			result = append(result, str)
		}
	}

	return result
}

func (r *Resource) initializeConstraintGroups() {
	if r.constraintGroupsInitialized {
		return
	}
	r.constraintGroupRegistry = make(map[string]*[]string)

	props := r.AllNestedProperties(google.Concat(r.RootProperties(), r.UserVirtualFields()))
	for _, prop := range props {
		prop.ConflictsGroup = r.attachConstraintGroup("conflicts", prop.Conflicts)
		prop.AtLeastOneOfGroup = r.attachConstraintGroup("at_least_one_of", prop.AtLeastOneOf)
		prop.ExactlyOneOfGroup = r.attachConstraintGroup("exactly_one_of", prop.ExactlyOneOf)
		prop.RequiredWithGroup = r.attachConstraintGroup("required_with", prop.RequiredWith)
	}
	r.constraintGroupsInitialized = true
}

func (r *Resource) attachConstraintGroup(groupType string, source []string) *[]string {
	if len(source) == 0 {
		return nil
	}

	sorted := slices.Clone(source)
	slices.Sort(sorted)
	key := fmt.Sprintf("%s|%s", groupType, strings.Join(sorted, ","))

	if existing, ok := r.constraintGroupRegistry[key]; ok {
		return existing
	}

	newGroup := slices.Clone(sorted)
	r.constraintGroupRegistry[key] = &newGroup
	return &newGroup
}

func buildWriteOnlyField(name string, versionFieldName string, originalField *Type) *Type {
	originalFieldLineage := strings.Join(originalField.Lineage(), ".0.")
	newFieldLineage := strings.ReplaceAll(originalFieldLineage, google.Underscore(originalField.Name), google.Underscore(name))
	requiredWith := strings.ReplaceAll(originalFieldLineage, google.Underscore(originalField.Name), google.Underscore(versionFieldName))

	apiName := originalField.ApiName
	if apiName == "" {
		apiName = originalField.Name
	}

	options := []func(*Type){
		propertyWithType("String"),
		propertyWithRequired(false),
		propertyWithDescription(originalField.Description),
		propertyWithWriteOnly(true),
		propertyWithApiName(apiName),
		propertyWithIgnoreRead(true),
		propertyWithRequiredWith([]string{requiredWith}),
	}

	if originalField.Required || len(originalField.ExactlyOneOf) > 0 {
		originalField.Required = false
		if originalField.ExactlyOneOfGroup == nil {
			base := []string{originalFieldLineage, newFieldLineage}
			originalField.ExactlyOneOfGroup = &base
		} else {
			*originalField.ExactlyOneOfGroup = deduplicateSliceOfStrings(append(*originalField.ExactlyOneOfGroup, originalFieldLineage, newFieldLineage))
		}
		options = append(options, propertyWithExactlyOneOfPointer(originalField.ExactlyOneOfGroup))
	} else {
		newConflicts := deduplicateSliceOfStrings(append([]string{originalFieldLineage}, originalField.Conflicts...))
		newConflicts = slices.DeleteFunc(newConflicts, func(s string) bool {
			return s == newFieldLineage
		})
		options = append(options, propertyWithConflicts(newConflicts))

		if originalField.ConflictsGroup != nil {
			*originalField.ConflictsGroup = deduplicateSliceOfStrings(append(*originalField.ConflictsGroup, newFieldLineage))
		} else {
			originalField.Conflicts = deduplicateSliceOfStrings(append(originalField.Conflicts, newFieldLineage))
		}
	}

	if originalField.AtLeastOneOfGroup != nil {
		*originalField.AtLeastOneOfGroup = deduplicateSliceOfStrings(append(*originalField.AtLeastOneOfGroup, originalFieldLineage, newFieldLineage))
		options = append(options, propertyWithAtLeastOneOfPointer(originalField.AtLeastOneOfGroup))
	}

	return NewProperty(name, originalField.ApiName, options)
}

func buildWriteOnlyVersionField(name string, originalField *Type, writeOnlyField *Type) *Type {
	description := fmt.Sprintf("Triggers update of `%s` write-only. Increment this value when an update to `%s` is needed. For more info see [updating write-only arguments](/docs/providers/google/guides/using_write_only_arguments.html#updating-write-only-arguments)", google.Underscore(writeOnlyField.Name), google.Underscore(writeOnlyField.Name))
	requiredWith := strings.ReplaceAll(strings.Join(originalField.Lineage(), ".0."), google.Underscore(originalField.Name), google.Underscore(writeOnlyField.Name))

	options := []func(*Type){
		propertyWithType("String"),
		propertyWithImmutable(originalField.IsForceNew()),
		propertyWithDescription(description),
		propertyWithRequiredWith([]string{requiredWith}),
		propertyWithClientSide(true),
	}

	return NewProperty(name, name, options)
}

func (r *Resource) addWriteOnlyFields(props []*Type, propWithWoConfigured *Type) []*Type {
	propWithWoConfigured.WriteOnly = false
	propWithWoConfigured.Sensitive = true
	if len(propWithWoConfigured.RequiredWith) > 0 {
		log.Fatalf("WriteOnly property '%s' in resource '%s' cannot have RequiredWith set. This combination is not supported.", propWithWoConfigured.Name, r.Name)
	}
	// Don't add write only fields to tgc, as write only fields don't exist in tfplan json,
	// the input of tfplan2cai.
	if !strings.Contains(r.ProductMetadata.Compiler, "terraformgoogleconversion") {
		woFieldName := fmt.Sprintf("%sWo", propWithWoConfigured.Name)
		woVersionFieldName := fmt.Sprintf("%sVersion", woFieldName)
		writeOnlyField := buildWriteOnlyField(woFieldName, woVersionFieldName, propWithWoConfigured)
		writeOnlyVersionField := buildWriteOnlyVersionField(woVersionFieldName, propWithWoConfigured, writeOnlyField)
		props = append(props, writeOnlyField, writeOnlyVersionField)
	}
	return props
}

// AddExtraFields processes properties and adds supplementary fields based on property types.
// It handles write-only properties, labels, and annotations.
func (r *Resource) AddExtraFields(props []*Type, parent *Type) []*Type {
	if !r.constraintGroupsInitialized {
		r.initializeConstraintGroups()
	}

	for _, p := range props {
		if p.WriteOnly && !strings.HasSuffix(p.Name, "Wo") {
			props = r.addWriteOnlyFields(props, p)
		}
		if p.IsA("KeyValueLabels") {
			props = r.addLabelsFields(props, parent, p)
		} else if p.IsA("KeyValueAnnotations") {
			props = r.addAnnotationsFields(props, parent, p)
		} else if p.IsA("NestedObject") && len(p.AllProperties()) > 0 {
			p.Properties = r.AddExtraFields(p.AllProperties(), p)
		}
	}
	return props
}

func (r *Resource) addLabelsFields(props []*Type, parent *Type, labels *Type) []*Type {
	if parent == nil || parent.FlattenObject {
		if r.ExcludeAttributionLabel {
			r.CustomDiff = append(r.CustomDiff, "tpgresource.SetLabelsDiffWithoutAttributionLabel")
		} else {
			r.CustomDiff = append(r.CustomDiff, "tpgresource.SetLabelsDiff")
		}
	} else if parent.Name == "metadata" {
		if idx := slices.Index(r.CustomDiff, "tpgresource.SetMetadataAnnotationsDiff"); idx != -1 {
			r.CustomDiff[idx] = "tpgresource.SetMetadataLabelsAndAnnotationsDiff"
		} else {
			r.CustomDiff = append(r.CustomDiff, "tpgresource.SetMetadataLabelsDiff")
		}
	}

	terraformLabelsField := buildTerraformLabelsField("labels", parent, labels)
	effectiveLabelsField := buildEffectiveLabelsField("labels", labels)
	props = append(props, terraformLabelsField, effectiveLabelsField)

	// The effective_labels field is used to write to API, instead of the labels field.
	labels.IgnoreWrite = true
	labels.Description = fmt.Sprintf("%s\n\n%s", labels.Description, getLabelsFieldNote(labels.Name))

	if parent == nil {
		labels.Immutable = false
	}

	return props
}

func (r *Resource) HasLabelsField() bool {
	for _, p := range r.Properties {
		if p.Name == "labels" {
			return true
		}
	}
	return false
}

func (r *Resource) addAnnotationsFields(props []*Type, parent *Type, annotations *Type) []*Type {

	// The effective_annotations field is used to write to API,
	// instead of the annotations field.
	annotations.IgnoreWrite = true
	annotations.Description = fmt.Sprintf("%s\n\n%s", annotations.Description, getLabelsFieldNote(annotations.Name))

	if parent == nil {
		r.CustomDiff = append(r.CustomDiff, "tpgresource.SetAnnotationsDiff")
	} else if parent.Name == "metadata" {
		if idx := slices.Index(r.CustomDiff, "tpgresource.SetMetadataLabelsDiff"); idx != -1 {
			r.CustomDiff[idx] = "tpgresource.SetMetadataLabelsAndAnnotationsDiff"
		} else {
			r.CustomDiff = append(r.CustomDiff, "tpgresource.SetMetadataAnnotationsDiff")
		}
	}

	effectiveAnnotationsField := buildEffectiveLabelsField("annotations", annotations)
	props = append(props, effectiveAnnotationsField)
	return props
}

func buildEffectiveLabelsField(name string, labels *Type) *Type {
	description := fmt.Sprintf("All of %s (key/value pairs) present on the resource in GCP, "+
		"including the %s configured through Terraform, other clients and services.", name, name)

	t := "KeyValueEffectiveLabels"

	n := fmt.Sprintf("effective%s", strings.Title(name))

	options := []func(*Type){
		propertyWithType(t),
		propertyWithOutput(true),
		propertyWithDescription(description),
		propertyWithMinVersion(labels.fieldMinVersion()),
		propertyWithUpdateVerb(labels.UpdateVerb),
		propertyWithUpdateUrl(labels.UpdateUrl),
		propertyWithImmutable(labels.Immutable),
	}
	return NewProperty(n, name, options)
}

func buildTerraformLabelsField(name string, parent *Type, labels *Type) *Type {
	description := fmt.Sprintf("The combination of %s configured directly on the resource\n"+
		" and default %s configured on the provider.", name, name)

	immutable := false
	if parent != nil {
		immutable = labels.Immutable
	}

	n := fmt.Sprintf("terraform%s", strings.Title(name))

	options := []func(*Type){
		propertyWithType("KeyValueTerraformLabels"),
		propertyWithOutput(true),
		propertyWithDescription(description),
		propertyWithMinVersion(labels.fieldMinVersion()),
		propertyWithIgnoreWrite(true),
		propertyWithUpdateUrl(labels.UpdateUrl),
		propertyWithImmutable(immutable),
	}
	return NewProperty(n, name, options)
}

// Check if the resource has root "labels" field
func (r Resource) RootLabels() bool {
	for _, p := range r.RootProperties() {
		if p.IsA("KeyValueLabels") {
			return true
		}
	}
	return false
}

// Return labels fields that should be added to ImportStateVerifyIgnore
func (r Resource) IgnoreReadLabelsFields(props []*Type) []string {
	fields := make([]string, 0)
	for _, p := range props {
		if p.IsA("KeyValueLabels") ||
			p.IsA("KeyValueTerraformLabels") ||
			p.IsA("KeyValueAnnotations") {
			fields = append(fields, strings.Join(p.Lineage(), ".0."))
		} else if p.IsA("NestedObject") && len(p.AllProperties()) > 0 {
			fields = google.Concat(fields, r.IgnoreReadLabelsFields(p.AllProperties()))
		}
	}
	return fields
}

func getLabelsFieldNote(title string) string {
	return fmt.Sprintf(
		"**Note**: This field is non-authoritative, and will only manage the %s present "+
			"in your configuration.\n"+
			"Please refer to the field `effective_%s` for all of the %s present on the resource.",
		title, title, title)
}

func (r Resource) StateMigrationFile() string {
	return fmt.Sprintf("templates/terraform/state_migrations/%s_%s.go.tmpl", google.Underscore(r.ProductMetadata.Name), google.Underscore(r.Name))
}

func (r Resource) IdentityUpgraderFile() string {
	return fmt.Sprintf("templates/terraform/identity_upgraders/%s_%s.go.tmpl", google.Underscore(r.ProductMetadata.Name), google.Underscore(r.Name))
}

// ====================
// Version-related methods
// ====================
func (r Resource) MinVersionObj() *product.Version {
	if r.MinVersion != "" {
		return r.ProductMetadata.versionObj(r.MinVersion)
	} else {
		return r.ProductMetadata.lowestVersion()
	}
}

func (r Resource) NotInVersion(version *product.Version) bool {
	return version.CompareTo(r.MinVersionObj()) < 0
}

// Recurses through all nested properties, parameters, and virtual fields and
// changes their 'exclude' instance variable if the property is at a version
// below the one that is passed in.
func (r *Resource) ExcludeIfNotInVersion(version *product.Version) {
	r.populateMaxVersionSchema() // set before filtering exclusions out of schema

	if !r.Exclude {
		r.Exclude = r.NotInVersion(version)
	}

	if r.Properties != nil {
		for _, p := range r.Properties {
			p.ExcludeIfNotInVersion(version)
		}
	}

	if r.Parameters != nil {
		for _, p := range r.Parameters {
			p.ExcludeIfNotInVersion(version)
		}
	}

	if r.VirtualFields != nil {
		for _, p := range r.VirtualFields {
			p.ExcludeIfNotInVersion(version)
		}
	}
}

func (r *Resource) populateMaxVersionSchema() {
	if r.maxVersionSchema != nil {
		return
	}
	maxSchemaResource := &Resource{
		Name:            r.Name,
		MinVersion:      r.MinVersion,
		Exclude:         r.Exclude,
		ProductMetadata: r.ProductMetadata,
	}
	if r.Properties != nil {
		maxSchemaResource.Properties = make([]*Type, len(r.Properties))
		for i, p := range r.Properties {
			maxSchemaResource.Properties[i] = p.cloneForMaxSchema(maxSchemaResource, nil)
		}
	}
	if r.Parameters != nil {
		maxSchemaResource.Parameters = make([]*Type, len(r.Parameters))
		for i, p := range r.Parameters {
			maxSchemaResource.Parameters[i] = p.cloneForMaxSchema(maxSchemaResource, nil)
		}
	}
	if r.VirtualFields != nil {
		maxSchemaResource.VirtualFields = make([]*Type, len(r.VirtualFields))
		for i, p := range r.VirtualFields {
			maxSchemaResource.VirtualFields[i] = p.cloneForMaxSchema(maxSchemaResource, nil)
		}
	}

	r.maxVersionSchema = maxSchemaResource
}

// ====================
// URL-related methods
// ====================

// Returns the "self_link_url" which is generally really the resource's GET
// URL. In older resources generally, this was the self_link value & was the
// product.base_url + resource.base_url + '/name'
// In newer resources there is much less standardisation in terms of value.
// Generally for them though, it's the product.base_url + resource.name
func (r Resource) SelfLinkUrl() string {
	s := []string{r.ProductBaseUrl(), r.SelfLinkUri()}
	return strings.Join(s, "")
}

// Returns the partial uri / relative path of a resource. In newer resources,
// this is the name. This fn is named self_link_uri for consistency, but
// could otherwise be considered to be "path"
func (r Resource) SelfLinkUri() string {
	// If the terms in this are not snake-cased, this will require
	// an override in Terraform.
	if r.SelfLink != "" {
		return r.SelfLink
	}

	return strings.Join([]string{r.BaseUrl, "{{name}}"}, "/")
}

func (r Resource) CollectionUrl() string {
	s := []string{r.ProductBaseUrl(), r.collectionUri()}
	return strings.Join(s, "")
}

func (r Resource) collectionUri() string {
	return r.BaseUrl
}

func (r Resource) CreateUri() string {
	if r.CreateUrl != "" {
		return r.CreateUrl
	}

	if r.CreateVerb == "" || r.CreateVerb == "POST" {
		return r.collectionUri()
	}

	return r.SelfLinkUri()
}

func (r Resource) UpdateUri() string {
	if r.UpdateUrl != "" {
		return r.UpdateUrl
	}

	return r.SelfLinkUri()
}

func (r Resource) DeleteUri() string {
	if r.DeleteUrl != "" {
		return r.DeleteUrl
	}

	return r.SelfLinkUri()
}

func (r Resource) ResourceName() string {
	return fmt.Sprintf("%s%s", r.ProductMetadata.Name, r.Name)
}

// Filter the properties to keep only the ones don't have custom update
// method and group them by update url & verb.
func propertiesWithoutCustomUpdate(properties []*Type) []*Type {
	return google.Select(properties, func(p *Type) bool {
		return p.UpdateUrl == "" || p.UpdateVerb == "" || p.UpdateVerb == "NOOP"
	})
}

func (r Resource) UpdateBodyProperties() []*Type {
	updateProp := propertiesWithoutCustomUpdate(r.SettableProperties())
	if r.UpdateVerb == "PATCH" {
		updateProp = google.Reject(updateProp, func(p *Type) bool {
			return p.Immutable
		})
	}
	return updateProp
}

// Handwritten TF Operation objects will be shaped like accessContextManager
// while the Google Go Client will have a name like accesscontextmanager
func (r Resource) ClientNamePascal() string {
	clientName := r.ProductMetadata.ClientName
	if clientName == "" {
		clientName = r.ProductMetadata.Name
	}

	return google.Camelize(clientName, "upper")
}

func (r Resource) PackageName() string {
	return strings.ToLower(r.ProductMetadata.Name)
}

// In order of preference, use TF override,
// general defined timeouts, or default Timeouts
func (r Resource) GetTimeouts() *Timeouts {
	timeoutsFiltered := r.Timeouts
	if timeoutsFiltered == nil || timeoutsFiltered.IsZero() {
		if async := r.GetAsync(); async != nil && async.Operation != nil {
			timeoutsFiltered = async.Operation.Timeouts
		}

		if timeoutsFiltered == nil {
			timeoutsFiltered = NewTimeouts()
		}
	}

	return timeoutsFiltered
}

func (r Resource) HasProject() bool {
	return strings.Contains(r.BaseUrl, "{{project}}") || strings.Contains(r.CreateUrl, "{{project}}")
}

func (r Resource) IncludeProjectForOperation() bool {
	return strings.Contains(r.BaseUrl, "{{project}}") || (r.GetAsync().IsA("OpAsync") && r.GetAsync().IncludeProject)
}

func (r Resource) HasRegion() bool {
	found := false
	for _, p := range r.Parameters {
		if p.Name == "region" && p.IgnoreRead {
			found = true
			break
		}
	}
	return found && strings.Contains(r.BaseUrl, "{{region}}")
}

func (r Resource) HasZone() bool {
	found := false
	for _, p := range r.Parameters {
		if p.Name == "zone" && p.IgnoreRead {
			found = true
			break
		}
	}
	return found && strings.Contains(r.BaseUrl, "{{zone}}")
}

// resource functions needed for template that previously existed in terraform.go
// but due to how files are being inherited here it was easier to put in here
// taken wholesale from tpgtools
func (r Resource) Updatable() bool {
	if !r.Immutable {
		return true
	}
	for _, p := range r.AllNestedProperties(r.RootProperties()) {
		if p.UpdateUrl != "" {
			return true
		}
	}
	return false
}

// ====================
// Debugging Methods
// ====================

// Prints a dot notation path to where the field is nested within the parent
// object when called on a property. eg: parent.meta.label.foo
// Redefined on Resource to terminate the calls up the parent chain.
func (r Resource) Lineage() string {
	return r.Name
}

func (r Resource) TerraformName() string {
	if r.LegacyName != "" {
		return r.LegacyName
	}
	return fmt.Sprintf("google_%s_%s", r.ProductMetadata.TerraformName(), google.Underscore(r.Name))
}

func (r Resource) AutogenVersion() int {
	if r.AutogenStatus == "" {
		return 0
	}
	decodedBytes, err := base64.StdEncoding.DecodeString(r.AutogenStatus)
	if err != nil {
		return 1
	}
	decoded := string(decodedBytes)
	if strings.HasSuffix(decoded, "AutogenV2Agent") {
		return 2
	}
	return 1
}

func (r Resource) ImportIdFormatsFromResource() []string {
	return ImportIdFormats(r.ImportFormat, r.Identity, r.BaseUrl)
}

// Returns a list of import id formats for a given resource. If an id
// contains provider-default values, this fn will return formats both
// including and omitting the value.
//
// If a resource has an explicit import_format value set, that will be the
// base import url used. Next, the values of `identity` will be used to
// construct a URL. Finally, `{{name}}` will be used by default.
//
// For instance, if the resource base url is:
//
//	projects/{{project}}/global/networks
//
// It returns 3 formats:
// a) self_link: projects/{{project}}/global/networks/{{name}}
// b) short id: {{project}}/{{name}}
// c) short id w/o defaults: {{name}}
func ImportIdFormats(importFormat, identity []string, baseUrl string) []string {
	var idFormats []string
	if len(importFormat) == 0 {
		underscoredBaseUrl := baseUrl

		if len(identity) == 0 {
			idFormats = []string{fmt.Sprintf("%s/{{name}}", underscoredBaseUrl)}
		} else {
			var transformedIdentity []string
			for _, id := range identity {
				transformedIdentity = append(transformedIdentity, fmt.Sprintf("{{%s}}", id))
			}
			identityPath := strings.Join(transformedIdentity, "/")
			idFormats = []string{fmt.Sprintf("%s/%s", underscoredBaseUrl, google.Underscore(identityPath))}
		}
	} else {
		idFormats = importFormat
	}

	// short id: {{project}}/{{zone}}/{{name}}
	fieldMarkers := fieldMarkerRegexp.FindAllString(idFormats[0], -1)
	shortIdFormat := strings.Join(fieldMarkers, "/")

	// short ids without fields with provider-level defaults:

	// without project
	fieldMarkers = slices.DeleteFunc(fieldMarkers, func(s string) bool { return s == "{{project}}" })
	shortIdDefaultProjectFormat := strings.Join(fieldMarkers, "/")

	// without project or location
	fieldMarkers = slices.DeleteFunc(fieldMarkers, func(s string) bool { return s == "{{region}}" })
	fieldMarkers = slices.DeleteFunc(fieldMarkers, func(s string) bool { return s == "{{zone}}" })
	shortIdDefaultFormat := strings.Join(fieldMarkers, "/")

	// If the id format can include `/` characters we cannot allow short forms such as:
	// `{{project}}/{{%name}}` as there is no way to differentiate between
	// project-name/resource-name and resource-name/with-slash
	if !strings.Contains(idFormats[0], "%") {
		idFormats = append(idFormats, shortIdFormat, shortIdDefaultProjectFormat, shortIdDefaultFormat)
	}

	slices.SortFunc(idFormats, func(a, b string) int {
		i := strings.Count(a, "/")
		j := strings.Count(b, "/")
		if i == j {
			return strings.Count(a, "{{") - strings.Count(b, "{{")
		}
		return i - j
	})
	slices.Reverse(idFormats)

	// Remove duplicates from idFormats
	uniq := make([]string, len(idFormats))
	uniq[0] = idFormats[0]
	i := 1
	j := 1
	for j < len(idFormats) {
		format := idFormats[j]
		if format != uniq[i-1] {
			uniq[i] = format
			i++
		}
		j++
	}

	uniq = google.Reject(slices.Compact(uniq), func(i string) bool {
		return i == ""
	})
	return uniq
}

// IgnoreReadProperties returns a sorted slice of property names (snake_case) that should be ignored when reading.
// This is useful for downstream code that needs to iterate over these properties.
func (r Resource) IgnoreReadProperties(s *resource.Step) []string {
	var props []string
	for _, tp := range r.AllUserProperties() {
		if tp.UrlParamOnly || tp.IsA("ResourceRef") {
			props = append(props, google.Underscore(tp.Name))
		}
	}
	props = append(props, s.IgnoreReadExtra...)
	props = append(props, r.IgnoreReadLabelsFields(r.PropertiesWithExcluded())...)
	props = append(props, ignoreReadFields(r.AllUserProperties())...)

	slices.Sort(props)
	return props
}

// IgnoreReadPropertiesToString returns the ignore read properties as a Go-syntax string slice.
// This is a wrapper around IgnoreReadProperties for backwards compatibility.
func (r Resource) IgnoreReadPropertiesToString(s *resource.Step) string {
	props := r.IgnoreReadProperties(s)
	if len(props) > 0 {
		return fmt.Sprintf("[]string{%s}", strings.Join(quoteStrings(props), ", "))
	}
	return ""
}

// quoteStrings returns a new slice with each string quoted.
func quoteStrings(strs []string) []string {
	quoted := make([]string, len(strs))
	for i, s := range strs {
		quoted[i] = fmt.Sprintf("\"%s\"", s)
	}
	return quoted
}

func ignoreReadFields(props []*Type) []string {
	var fields []string
	for _, tp := range props {
		if (tp.IgnoreRead || tp.ClientSide) && !tp.UrlParamOnly && !tp.IsA("ResourceRef") {
			fields = append(fields, strings.Join(tp.Lineage(), ".0."))
		} else if tp.IsA("NestedObject") && tp.AllProperties() != nil {
			fields = append(fields, ignoreReadFields(tp.AllProperties())...)
		}
	}
	return fields
}

// Returns the id format of an object, or self_link_uri if none is explicitly defined
// We prefer the long name of a resource as the id so that users can reference
// resources in a standard way, and most APIs accept short name, long name or self_link
func (r Resource) GetIdFormat() string {
	idFormat := r.IdFormat
	if idFormat == "" {
		idFormat = r.SelfLinkUri()
	}
	return idFormat
}

// Returns true if the Type is in the ID format and false otherwise.
func (r Resource) InPostCreateComputed(prop Type) bool {
	fields := map[string]struct{}{}
	for _, f := range r.ExtractIdentifiers(r.GetIdFormat()) {
		fields[f] = struct{}{}
	}
	for _, f := range r.ExtractIdentifiers(r.SelfLinkUri()) {
		fields[f] = struct{}{}
	}
	_, ok := fields[google.Underscore(prop.Name)]
	return ok
}

// Returns true if at least one of the fields in the ID format is computed
func (r Resource) HasPostCreateComputedFields() bool {
	fields := map[string]struct{}{}
	for _, f := range r.ExtractIdentifiers(r.GetIdFormat()) {
		fields[f] = struct{}{}
	}
	for _, f := range r.ExtractIdentifiers(r.SelfLinkUri()) {
		fields[f] = struct{}{}
	}
	for _, p := range r.GettableProperties() {
		// Skip fields not in the id format
		if _, ok := fields[google.Underscore(p.Name)]; !ok {
			continue
		}
		if p.Output || p.DefaultFromApi {
			return true
		}
	}
	return false
}

// ====================
// Template Methods
// ====================
// Functions used to create slices of resource properties that could not otherwise be called from within generating templates.
func (r Resource) FlattenedProperties() []*Type {
	return google.Select(r.GettableProperties(), func(p *Type) bool {
		return p.FlattenObject
	})
}

func (r Resource) IsInIdentity(t Type) bool {
	for _, i := range r.GetIdentity() {
		if i.Name == t.Name {
			return true
		}
	}
	return false
}

// ====================
// Iam Methods
// ====================
func (r Resource) IamParentResourceName() string {
	var parentResourceName string

	if r.IamPolicy != nil {
		parentResourceName = r.IamPolicy.ParentResourceAttribute
	}

	if parentResourceName == "" {
		parentResourceName = google.Underscore(r.Name)
	}

	return parentResourceName
}

// For example: "projects/{{project}}/schemas/{{name}}"
func (r Resource) IamResourceUri() string {
	var resourceUri string
	if r.IamPolicy != nil {
		resourceUri = r.IamPolicy.BaseUrl
	}
	if resourceUri == "" {
		resourceUri = r.SelfLinkUri()
	}
	return resourceUri
}

// For example: "projects/%s/schemas/%s"
func (r Resource) IamResourceUriFormat() string {
	return iamFieldMarkerRegexp.ReplaceAllString(r.IamResourceUri(), "%s")
}

// For example: the uri "projects/{{project}}/schemas/{{name}}"
// The paramerters are "project", "schema".
func (r Resource) IamResourceParams() []string {
	resourceUri := strings.ReplaceAll(r.IamResourceUri(), "{{name}}", fmt.Sprintf("{{%s}}", r.IamParentResourceName()))

	return r.ExtractIdentifiers(resourceUri)
}

func (r Resource) IsInIamResourceParams(param string) bool {
	return slices.Contains(r.IamResourceParams(), param)
}

// For example: for the uri "projects/{{project}}/schemas/{{name}}",
// the string qualifiers are "u.project, u.schema"
func (r Resource) IamResourceUriStringQualifiers() string {
	var transformed []string
	for _, param := range r.IamResourceParams() {
		transformed = append(transformed, fmt.Sprintf("u.%s", google.Camelize(param, "lower")))
	}
	return strings.Join(transformed[:], ", ")
}

// For example, for the url "projects/{{project}}/schemas/{{schema}}",
// the identifiers are "project", "schema".
func (r Resource) ExtractIdentifiers(url string) []string {
	matches := iamFieldMarkerRegexp.FindAllStringSubmatch(url, -1)
	var result []string
	for _, match := range matches {
		result = append(result, match[1])
	}
	return result
}

func (r Resource) IamImportFormats() []string {
	var importFormat []string

	if r.IamPolicy != nil {
		importFormat = r.IamPolicy.ImportFormat
	}
	if len(importFormat) == 0 {
		importFormat = r.ImportFormat
	}
	return importFormat
}

// For example, "projects/{{project}}/schemas/{{name}}", "{{project}}/{{name}}", "{{name}}"
func (r Resource) RawImportIdFormatsFromIam() []string {
	return ImportIdFormats(r.IamImportFormats(), r.Identity, r.BaseUrl)
}

// For example, projects/(?P<project>[^/]+)/schemas/(?P<schema>[^/]+)", "(?P<project>[^/]+)/(?P<schema>[^/]+)", "(?P<schema>[^/]+)
func (r Resource) ImportIdRegexesFromIam() string {
	var transformed []string

	importIdFormats := r.RawImportIdFormatsFromIam()
	for _, s := range importIdFormats {
		s = google.Format2Regex(s)
		s = strings.ReplaceAll(s, "<name>", fmt.Sprintf("<%s>", r.IamParentResourceName()))
		transformed = append(transformed, s)
	}

	return strings.Join(slices.Compact(transformed[:]), "\", \"")
}

// For example, "projects/{{project}}/schemas/{{name}}", "{{project}}/{{name}}", "{{name}}"
func (r Resource) ImportIdFormatsFromIam() []string {
	importIdFormats := r.RawImportIdFormatsFromIam()
	var transformed []string
	for _, s := range importIdFormats {
		transformed = append(transformed, strings.ReplaceAll(s, "%", ""))
	}
	return transformed
}

// For example, projects/{{project}}/schemas/{{schema}}
func (r Resource) FirstIamImportIdFormat() string {
	importIdFormats := r.ImportIdFormatsFromIam()
	if len(importIdFormats) == 0 {
		return ""
	}
	first := importIdFormats[0]
	first = strings.ReplaceAll(first, "{{name}}", fmt.Sprintf("{{%s}}", google.Underscore(r.Name)))
	return first
}

func (r Resource) IamTerraformName() string {
	return fmt.Sprintf("%s_iam", r.TerraformName())
}

func (r Resource) IamSelfLinkIdentifiers() []string {
	var selfLink string
	if r.IamPolicy != nil {
		selfLink = r.IamPolicy.SelfLink
	}
	if selfLink == "" {
		selfLink = r.SelfLinkUrl()
	}

	return r.ExtractIdentifiers(selfLink)
}

// Returns the resource properties that are idenfifires in Iam resource when generating the docs.
// The "project" and "organization" properties are excluded, as they are handled seperated in the docs.
func (r Resource) IamResourceProperties() []*Type {
	urlProperties := make([]*Type, 0)
	for _, param := range r.IamResourceParams() {
		if param == "project" {
			continue
		}

		found := false
		for _, p := range r.AllUserProperties() {
			if param == google.Underscore(p.Name) {
				urlProperties = append(urlProperties, p)
				found = true
				break
			}
		}
		if !found {
			urlProperties = append(urlProperties, &Type{Name: param})
		}
	}

	return urlProperties
}

// Returns the attributes from the selflink url
func (r Resource) IamAttributes() []string {
	var attributes []string
	ids := r.IamSelfLinkIdentifiers()
	for i, p := range ids {
		var attribute string
		if i == len(ids)-1 {
			attribute = r.IamPolicy.ParentResourceAttribute
			if attribute == "" {
				attribute = p
			}
		} else {
			attribute = p
		}
		attributes = append(attributes, attribute)
	}
	return attributes
}

// Use the first valid config to create datasource and IAM resource test
func (r Resource) FirstTestConfig() TestConfig {
	for _, sample := range r.Samples {
		if sample.ExcludeTest || (r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName).CompareTo(r.ProductMetadata.VersionObjOrClosest(sample.MinVersion)) < 0) {
			continue
		}
		for _, step := range sample.Steps {
			if r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName).CompareTo(r.ProductMetadata.VersionObjOrClosest(step.MinVersion)) >= 0 {
				return TestConfig{
					Sample: sample,
					Step:   step,
				}
			}
		}
	}
	return TestConfig{}
}

// FirstRunnableTestConfig is FirstTestConfig plus skip_test. List-query tests
// use this so they do not apply a skipped sample as setup.
func (r Resource) FirstRunnableTestConfig() TestConfig {
	for _, sample := range r.Samples {
		if sample.ExcludeTest || sample.SkipTest != "" || (r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName).CompareTo(r.ProductMetadata.VersionObjOrClosest(sample.MinVersion)) < 0) {
			continue
		}
		for _, step := range sample.Steps {
			if r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName).CompareTo(r.ProductMetadata.VersionObjOrClosest(step.MinVersion)) >= 0 {
				return TestConfig{
					Sample: sample,
					Step:   step,
				}
			}
		}
	}
	return TestConfig{}
}

func (r Resource) SamplePrimaryResourceId() string {
	samples := google.Reject(r.Samples, func(s *resource.Sample) bool {
		return s.ExcludeTest
	})
	samples = google.Reject(samples, func(s *resource.Sample) bool {
		return (r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName).CompareTo(r.ProductMetadata.VersionObjOrClosest(s.MinVersion)) < 0)
	})

	if len(samples) == 0 {
		samples = google.Reject(r.Samples, func(s *resource.Sample) bool {
			return (r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName).CompareTo(r.ProductMetadata.VersionObjOrClosest(s.MinVersion)) < 0)
		})
	}
	if len(samples) == 0 {
		return ""
	}
	return samples[0].PrimaryResourceId
}

func (r Resource) IamParentSourceType() string {
	t := r.IamPolicy.ParentResourceType
	if t == "" {
		t = r.TerraformName()
	}
	return t
}

func (r Resource) IamImportFormatTemplate() string {
	var importFormat string
	if len(r.IamPolicy.ImportFormat) > 0 {
		importFormat = r.IamPolicy.ImportFormat[0]
	} else {
		importFormat = r.IamPolicy.SelfLink
		if importFormat == "" {
			if len(r.ImportFormat) > 0 {
				importFormat = r.ImportFormat[0]
			} else {
				importFormat = r.SelfLinkUrl()
			}
		}
	}
	return strings.ReplaceAll(importFormat, "{{name}}", fmt.Sprintf("{{%s}}", r.IamParentResourceName()))
}

func (r Resource) IamImportFormat() string {
	importFormat := r.IamImportFormatTemplate()

	importFormat = iamFieldMarkerRegexp.ReplaceAllString(importFormat, "%s")
	return strings.ReplaceAll(importFormat, r.ProductBaseUrl(), "")
}

func (r Resource) IamImportParams() []string {
	importFormat := r.IamImportFormatTemplate()

	return r.ExtractIdentifiers(importFormat)
}

func (r Resource) IamImportQualifiersForTestSample() string {
	params := r.IamImportParams()
	var importQualifiers []string
	for i, param := range params {
		if param == "project" {
			if i != len(params)-1 {
				// If the last parameter is project then we want to create a new project to use for the test, so don't default from the environment
				if r.IamPolicy.TestProjectName == "" {
					importQualifiers = append(importQualifiers, "envvar.GetTestProjectFromEnv()")
				} else {
					importQualifiers = append(importQualifiers, `context["project_id"]`)
				}
			}
		} else if param == "zone" && r.IamPolicy.SubstituteZoneValue {
			importQualifiers = append(importQualifiers, "envvar.GetTestZoneFromEnv()")
		} else if param == "region" || param == "location" {
			testConfig := r.FirstTestConfig()
			sample := testConfig.Sample
			if sample.RegionOverride == "" {
				importQualifiers = append(importQualifiers, "envvar.GetTestRegionFromEnv()")
			} else {
				importQualifiers = append(importQualifiers, fmt.Sprintf("\"%s\"", sample.RegionOverride))
			}
		} else if param == "universe_domain" {
			importQualifiers = append(importQualifiers, "envvar.GetTestUniverseDomainFromEnv()")
		} else {
			break
		}
	}

	if len(importQualifiers) == 0 {
		return ""
	}

	return strings.Join(importQualifiers, ", ")
}

func (r Resource) OrderProperties(props []*Type) []*Type {
	req := google.Select(props, func(p *Type) bool {
		return p.Required
	})
	slices.SortFunc(req, CompareByName)
	rest := google.Reject(props, func(p *Type) bool {
		return p.Output || p.Required
	})
	slices.SortFunc(rest, CompareByName)
	output := google.Select(props, func(p *Type) bool {
		return p.Output
	})
	slices.SortFunc(output, CompareByName)
	returnProps := google.Concat(req, rest)
	return google.Concat(returnProps, output)
}

func CompareByName(a, b *Type) int {
	return strings.Compare(a.Name, b.Name)
}

func (r Resource) GetPropertyUpdateMasksGroupKeys(properties []*Type) []string {
	keys := []string{}
	for _, prop := range properties {
		if prop.FlattenObject {
			k := r.GetPropertyUpdateMasksGroupKeys(prop.Properties)
			keys = append(keys, k...)
		} else {
			keys = append(keys, google.Underscore(prop.Name))
		}
	}
	return keys
}

func (r Resource) GetPropertyUpdateMasksGroups(properties []*Type, maskPrefix string) map[string][]string {
	maskGroups := map[string][]string{}
	for _, prop := range properties {
		if prop.FlattenObject {
			maps.Copy(maskGroups, r.GetPropertyUpdateMasksGroups(prop.Properties, prop.ApiName+"."))
		} else if len(prop.UpdateMaskFields) > 0 {
			maskGroups[google.Underscore(prop.Name)] = prop.UpdateMaskFields
		} else {
			maskGroups[google.Underscore(prop.Name)] = []string{maskPrefix + prop.ApiName}
		}
	}
	return maskGroups
}

// Formats whitespace in the style of the old Ruby generator's descriptions in documentation
func (r Resource) FormatDocDescription(desc string, indent bool) string {
	if desc == "" {
		return ""
	}
	returnString := desc
	if indent {
		returnString = strings.ReplaceAll(returnString, "\n\n", "\n")
		returnString = strings.ReplaceAll(returnString, "\n", "\n  ")

		// fix removing for ruby -> go transition diffs
		returnString = strings.ReplaceAll(returnString, "\n  \n  **Note**: This field is non-authoritative,", "\n\n  **Note**: This field is non-authoritative,")

		return fmt.Sprintf("\n  %s", strings.TrimSuffix(returnString, "\n  "))
	}
	return strings.TrimSuffix(returnString, "\n")
}

// Returns the key of the list of resources in the List API response
// Used to get the list of resources to sweep
func (r Resource) ResourceListKey() string {
	var k string
	if r.NestedQuery != nil && len(r.NestedQuery.Keys) > 0 {
		k = r.NestedQuery.Keys[0]
	}

	if k == "" {
		k = r.CollectionUrlKey
	}

	return k
}

func (r Resource) ListUrlTemplate() string {
	return strings.Replace(r.CollectionUrl(), "zones/{{zone}}", "aggregated", 1)
}

func (r Resource) DeleteUrlTemplate() string {
	return fmt.Sprintf("%s%s", r.ProductBaseUrl(), r.DeleteUri())
}

func (r Resource) LastNestedQueryKey() string {
	if r.NestedQuery == nil {
		return ""
	}
	len := len(r.NestedQuery.Keys)
	return r.NestedQuery.Keys[len-1]
}

func (r Resource) FirstIdentityProp() *Type {
	idProps := r.GetIdentity()
	if len(idProps) == 0 {
		return nil
	}

	return idProps[0]
}

type UpdateGroup struct {
	UpdateUrl       string
	UpdateVerb      string
	UpdateId        string
	FingerprintName string
}

func (r Resource) propertiesWithCustomUpdate(properties []*Type) []*Type {
	return google.Reject(properties, func(p *Type) bool {
		return p.UpdateUrl == "" || p.UpdateVerb == "" || p.UpdateVerb == "NOOP" ||
			p.IsA("KeyValueTerraformLabels") || p.IsA("KeyValueLabels")
	})
}

func (r Resource) PropertiesByCustomUpdate(properties []*Type) map[UpdateGroup][]*Type {
	customUpdateProps := r.propertiesWithCustomUpdate(properties)
	groupedCustomUpdateProps := map[UpdateGroup][]*Type{}
	for _, prop := range customUpdateProps {
		groupedProperty := UpdateGroup{UpdateUrl: prop.UpdateUrl,
			UpdateVerb:      prop.UpdateVerb,
			UpdateId:        prop.UpdateId,
			FingerprintName: prop.FingerprintName}
		groupedCustomUpdateProps[groupedProperty] = append(groupedCustomUpdateProps[groupedProperty], prop)
	}
	return groupedCustomUpdateProps
}

func (r Resource) PropertiesByCustomUpdateGroups() []UpdateGroup {
	customUpdateProps := r.propertiesWithCustomUpdate(r.RootProperties())
	var updateGroups []UpdateGroup
	for _, prop := range customUpdateProps {
		groupedProperty := UpdateGroup{UpdateUrl: prop.UpdateUrl,
			UpdateVerb:      prop.UpdateVerb,
			UpdateId:        prop.UpdateId,
			FingerprintName: prop.FingerprintName}

		if slices.Contains(updateGroups, groupedProperty) {
			continue
		}
		updateGroups = append(updateGroups, groupedProperty)
	}
	sort.Slice(updateGroups, func(i, j int) bool {
		a := updateGroups[i]
		b := updateGroups[j]
		if a.UpdateVerb != b.UpdateVerb {
			return a.UpdateVerb > b.UpdateVerb
		}
		return a.UpdateId < b.UpdateId
	})
	return updateGroups
}

func (r Resource) FieldSpecificUpdateMethods() bool {
	return (len(r.PropertiesByCustomUpdate(r.RootProperties())) > 0)
}

func (r Resource) CustomUpdatePropertiesByKey(properties []*Type, updateUrl string, updateId string, fingerprintName string, updateVerb string) []*Type {
	groupedProperties := r.PropertiesByCustomUpdate(properties)
	groupedProperty := UpdateGroup{UpdateUrl: updateUrl,
		UpdateVerb:      updateVerb,
		UpdateId:        updateId,
		FingerprintName: fingerprintName}
	return google.Reject(groupedProperties[groupedProperty], func(p *Type) bool {
		return p.UrlParamOnly
	})
}

func (r Resource) PropertyNamesToStrings(properties []*Type) []string {
	var propertyNames []string
	for _, prop := range properties {
		propertyNames = append(propertyNames, google.Underscore(prop.Name))
	}
	return propertyNames
}

func (r Resource) IsExcluded() bool {
	return r.Exclude || r.ExcludeResource
}

func (r Resource) TestSamples() []*resource.Sample {
	return google.Reject(r.Samples, func(s *resource.Sample) bool {
		if s.ExcludeTest {
			return true
		}
		if s.MinVersion != "" && slices.Index(product.ORDER, r.TargetVersionName) < slices.Index(product.ORDER, s.MinVersion) {
			return true
		}
		return len(s.TestSteps()) == 0
	})
}

func disambiguateStepSlug(sampleName, stepName string, activeIdx int, seenCamel map[string]string) string {
	if activeIdx == 0 && sampleName != "" {
		if _, taken := seenCamel[google.Camelize(sampleName, "lower")]; !taken {
			return sampleName
		}
	}
	base := stepName
	if sampleName != "" && sampleName != stepName {
		base = sampleName
	}
	candidate := fmt.Sprintf("%s_step%d", base, activeIdx+1)
	if _, taken := seenCamel[google.Camelize(candidate, "lower")]; !taken {
		return candidate
	}
	for n := 2; ; n++ {
		c := fmt.Sprintf("%s_%d", candidate, n)
		if _, taken := seenCamel[google.Camelize(c, "lower")]; !taken {
			return c
		}
	}
}

func (r Resource) TestSampleSetUp(sysfs fs.FS) {
	for _, sample := range r.Samples {
		sample.TargetVersionName = r.TargetVersionName
		if len(sample.Steps) == 0 {
			sample.Steps = []*resource.Step{{}}
		}
		for _, st := range sample.Steps {
			if st.Name == "" {
				st.Name = sample.Name
			}
		}
	}
	var firstStep *resource.Step
	var iamSampleBody string
	if r.IamPolicy != nil && !r.IamPolicy.Exclude && r.IamPolicy.SampleConfigBody != "" {
		if b, err := fs.ReadFile(sysfs, r.IamPolicy.SampleConfigBody); err == nil {
			firstStep = r.FirstTestConfig().Step
			iamSampleBody = string(b)
		}
	}
	seenHCLByCamelSlug := make(map[string]string)
	slugByBaseAndHCL := make(map[string]string)
	packageName := filepath.Base(filepath.Dir(r.SourceYamlFile))
	for _, sample := range r.Samples {
		sample.NewConfigFuncs = nil
		if sample.MinVersion != "" && slices.Index(product.ORDER, r.TargetVersionName) < slices.Index(product.ORDER, sample.MinVersion) {
			continue
		}
		activeIdx := 0
		for _, step := range sample.Steps {
			if step.MinVersion != "" && slices.Index(product.ORDER, r.TargetVersionName) < slices.Index(product.ORDER, step.MinVersion) {
				continue
			}
			step.PrimaryResourceId = sample.PrimaryResourceId
			step.InheritFromSample(sample)
			if step.ConfigPath == "" {
				step.ConfigPath = fmt.Sprintf("templates/terraform/samples/services/%s/%s.tf.tmpl", packageName, step.Name)
			}
			step.SetHCLText(sysfs)
			if step == firstStep {
				step.IamHCLText = iamSampleBody
			}
			step.PruneUnusedInheritedVars()
			if !sample.ExcludeTest {
				camelBase := google.Camelize(step.Name, "lower")
				dedupKey := camelBase + "\x00" + step.TestHCLText
				if existingSlug, ok := slugByBaseAndHCL[dedupKey]; ok {
					step.StepSlug = existingSlug
				} else {
					slug := step.Name
					if _, taken := seenHCLByCamelSlug[google.Camelize(slug, "lower")]; taken {
						slug = disambiguateStepSlug(sample.Name, step.Name, activeIdx, seenHCLByCamelSlug)
					}
					step.StepSlug = slug
					seenHCLByCamelSlug[google.Camelize(slug, "lower")] = step.TestHCLText
					slugByBaseAndHCL[dedupKey] = slug
					sample.NewConfigFuncs = append(sample.NewConfigFuncs, step)
				}
				activeIdx++
			}
		}
	}
}

// TestDependencies returns a map of service names to import aliases that are required
// by this resource's samples.
func (r Resource) TestDependencies() map[string]string {
	deps := map[string]string{}
	for _, s := range r.TestSamples() {
		for pkg, alias := range s.TestDependencies(r.Runtime.ResourcePrefixPkgMap) {
			if depsAlias, ok := deps[pkg]; ok && alias != depsAlias {
				if (alias == "_" && depsAlias == "") || (alias == "" && depsAlias == "_") {
					deps[pkg] = ""
					continue
				}
				log.Fatalf("Conflicting aliases (%s vs %s) for pkg dependency %s for resource %s", depsAlias, alias, pkg, r.ApiName)
			}
			deps[pkg] = alias
		}
	}
	delete(deps, "services/"+strings.ToLower(r.ProductMetadata.Name))
	return deps
}

func (r Resource) VersionedProvider(exampleVersion string) bool {
	var vp string
	if exampleVersion != "" {
		vp = exampleVersion
	} else if r.MinVersion == "" {
		vp = r.ProductMetadata.lowestVersion().Name
	} else {
		vp = r.MinVersion
	}
	return vp != "" && vp != "ga"
}

func (r Resource) StateUpgradersCount() []int {
	var nums []int
	for i := r.StateUpgradeBaseSchemaVersion; i < r.SchemaVersion; i++ {
		nums = append(nums, i)
	}
	return nums
}

func (r Resource) IdentityUpgradersCount() []int {
	var nums []int
	for i := 1; i < r.IdentitySchemaVersion; i++ {
		nums = append(nums, i)
	}
	return nums
}

func (r Resource) GetIdentitySchemaVersion() int {
	if r.IdentitySchemaVersion == 0 { // default to 1 if not set; a resource with no identity support has a version of 0
		return 1
	}
	return r.IdentitySchemaVersion
}

func (r Resource) CaiProductBaseUrl() string {
	return r.ProductMetadata.ServiceBaseUrl()
}

// Gets the CAI product legacy base url.
// For example, https://www.googleapis.com/compute/v1/ for compute
func (r Resource) CaiProductLegacyBaseUrl() string {
	version := r.ProductMetadata.VersionObjOrClosest(r.TargetVersionName)
	baseUrl := version.CaiLegacyBaseUrl
	if baseUrl == "" {
		baseUrl = version.CaiBaseUrl
	}
	if baseUrl == "" {
		baseUrl = version.BaseUrl
	}
	return baseUrl
}

// Returns the Cai product backend name from the version base url
// base_url: https://accessapproval.googleapis.com/v1/ -> accessapproval
func (r Resource) CaiProductBackendName(caiProductBaseUrl string) string {
	backendUrl := strings.Split(strings.Split(caiProductBaseUrl, "://")[1], ".googleapis.com")[0]
	return strings.ToLower(backendUrl)
}

// Returns the asset type for this resource.
func (r Resource) CaiAssetType() string {
	return fmt.Sprintf("%s/%s", r.ProductMetadata.ServiceName(), r.CaiResourceName())
}

// DefineAssetTypeForResourceInProduct marks the AssetType constant for this resource as defined.
// It returns true if this is the first time it's been called for this resource,
// and false otherwise, preventing duplicate definitions.
func (r Resource) DefineAssetTypeForResourceInProduct() bool {
	if r.ProductMetadata.ResourcesWithCaiAssetType == nil {
		r.ProductMetadata.ResourcesWithCaiAssetType = make(map[string]struct{}, 1)
	}
	if _, alreadyDefined := r.ProductMetadata.ResourcesWithCaiAssetType[r.CaiResourceType()]; alreadyDefined {
		return false
	}
	r.ProductMetadata.ResourcesWithCaiAssetType[r.CaiResourceType()] = struct{}{}
	return true
}

// Gets the Cai asset name format
func (r Resource) GetCaiAssetNameFormat() string {
	caiBaseUrl := ""
	caiId := ""
	if r.CaiIdentity != "" {
		caiId = r.CaiIdentity
	} else {
		caiId = r.getCaiId()
	}
	caiIdTemplate := fmt.Sprintf("{{%s}}", caiId)
	if r.CaiBaseUrl != "" {
		if caiId == "" || strings.Contains(r.CaiBaseUrl, caiIdTemplate) {
			caiBaseUrl = r.CaiBaseUrl
		} else {
			caiBaseUrl = fmt.Sprintf("%s/%s", r.CaiBaseUrl, caiIdTemplate)
		}
	}
	if caiBaseUrl == "" {
		caiBaseUrl = r.SelfLink
	}
	if caiBaseUrl == "" {
		if caiId == "" || strings.Contains(r.BaseUrl, caiIdTemplate) {
			caiBaseUrl = r.BaseUrl
		} else {
			caiBaseUrl = fmt.Sprintf("%s/%s", r.BaseUrl, caiIdTemplate)
		}
	}
	return caiBaseUrl
}

// Gets the Cai asset name template, which could include version
// For example: //monitoring.googleapis.com/v3/projects/{{project}}/services/{{service_id}}
func (r Resource) rawCaiAssetNameTemplate(productBackendName string) string {
	return fmt.Sprintf("//%s.googleapis.com/%s", productBackendName, r.GetCaiAssetNameFormat())
}

// Guesses the identifier of the resource, as "name" is not always the identifier
// For example, the cai identifier is feed_id in google_cloud_asset_folder_feed
func (r Resource) getCaiId() string {
	for _, p := range r.AllUserProperties() {
		if p.Name == "name" && !p.Output {
			return "name"
		}
	}

	// Get the last identifier extracted from selfLink
	id := r.getCandidateCaiId(r.SelfLink)
	if id != "" {
		return id
	}

	// Get the last identifier extracted from createUrl
	id = r.getCandidateCaiId(r.CreateUrl)
	if id != "" {
		return id
	}

	return ""
}

// Extracts the last identifier from the url, if it is not computed,
// then it is the candidate identifier
func (r Resource) getCandidateCaiId(url string) string {
	identifiers := r.ExtractIdentifiers(url)
	if len(identifiers) > 0 {
		id := identifiers[len(identifiers)-1]
		for _, p := range r.AllUserProperties() {
			if google.Underscore(p.Name) == id && !p.Output {
				return id
			}
		}
	}
	return ""
}

// Gets a format string that is used to override the default format from resource id format
func (r Resource) CAIFormatOverride() string {
	caiAssetService := strings.Trim(r.ProductMetadata.CaiAssetService, "/")
	if r.CaiAssetNameFormat != "" || caiAssetService != "" {
		if caiAssetService == "" {
			caiAssetService = r.ProductMetadata.ServiceName()
		}

		caiAssetName := r.CaiAssetNameFormat
		if caiAssetName == "" {
			caiAssetName = r.IdFormat
		}
		return fmt.Sprintf("//%s/%s", caiAssetService, caiAssetName)
	}
	return ""
}

// Gets a format string for CAI asset name
func (r Resource) GetCaiAssetNameTemplate() string {
	caiAssetNameFormat := r.CAIFormatOverride()
	if caiAssetNameFormat != "" {
		return caiAssetNameFormat
	}

	return fmt.Sprintf("//%s/%s", r.ProductMetadata.ServiceName(), r.IdFormat)
}

// Gets a format string for CAI asset name
func (r Resource) Cai2hclAssetNameTemplate() string {
	if r.Cai2hclNameFormat != "" {
		return fmt.Sprintf("//%s/%s", r.ProductMetadata.ServiceName(), r.Cai2hclNameFormat)
	}

	return r.GetCaiAssetNameTemplate()
}

// Ignores verifying CAI asset name if it is one computed field
// For example, the CAI asset name format is //monitoring.googleapis.com/{{name}}
// for google_monitoring_notification_channel
func (r Resource) IgnoreCaiAssetName() bool {
	nameTemplate := r.GetCaiAssetNameTemplate()
	parts := strings.Split(nameTemplate, "/")
	if len(parts) > 4 {
		return false
	}

	params := r.ExtractIdentifiers(nameTemplate)
	if len(params) == 1 {
		param := params[0]
		for _, p := range r.GettableProperties() {
			if google.Underscore(p.Name) == param {
				return p.Output
			}
		}
	}
	return false
}

// Gets the Cai API version
func (r Resource) CaiApiVersion(productBackendName, caiProductBaseUrl string) string {
	template := r.rawCaiAssetNameTemplate(productBackendName)

	versionRegex, err := regexp.Compile(`\/(v\d[^\/]*)\/`)
	if err != nil {
		log.Fatalf("Cannot compile the regular expression: %v", err)
	}

	apiVersion := strings.ReplaceAll(versionRegex.FindString(template), "/", "")
	if apiVersion != "" {
		return apiVersion
	}

	splits := strings.Split(caiProductBaseUrl, "/")
	for i := 0; i < len(splits); i++ {
		if splits[len(splits)-1-i] != "" {
			return splits[len(splits)-1-i]
		}
	}
	return ""
}

// For example: the uri "projects/{{project}}/schemas/{{name}}"
// The paramerter is "schema" as "project" is not returned.
func (r Resource) CaiIamResourceParams() []string {
	resourceUri := strings.ReplaceAll(r.IamResourceUri(), "{{name}}", fmt.Sprintf("{{%s}}", r.IamParentResourceName()))

	return google.Reject(r.ExtractIdentifiers(resourceUri), func(param string) bool {
		return param == "project"
	})
}

// Gets the Cai IAM asset name template
// For example: //monitoring.googleapis.com/v3/projects/{{project}}/services/{{service_id}}
func (r Resource) CaiIamAssetNameTemplate(productBackendName string) string {
	iamImportFormat := r.IamImportFormats()
	if len(iamImportFormat) > 0 {
		name := strings.ReplaceAll(iamImportFormat[0], "{{name}}", fmt.Sprintf("{{%s}}", r.IamParentResourceName()))
		name = strings.ReplaceAll(name, "%", "")
		return fmt.Sprintf("//%s.googleapis.com/%s", productBackendName, name)
	}

	caiBaseUrl := r.CaiBaseUrl

	if caiBaseUrl == "" {
		caiBaseUrl = r.SelfLink
	}
	if caiBaseUrl == "" {
		caiBaseUrl = r.BaseUrl
	}
	return fmt.Sprintf("//%s.googleapis.com/%s/{{%s}}", productBackendName, caiBaseUrl, r.IamParentResourceName())
}

func urlContainsOnlyAllowedKeys(templateURL string, allowedKeys []string) bool {
	// Create regex to match anything between {{ and }}
	re := looseFieldMarkerRegexp

	// Find all matches in the template URL
	matches := re.FindAllStringSubmatch(templateURL, -1)

	// Create a map of allowed keys for O(1) lookup
	allowedKeysMap := make(map[string]bool)
	for _, key := range allowedKeys {
		allowedKeysMap[key] = true
	}

	// Check each found key against the allowed keys
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}

		// Trim spaces from the key
		key := strings.TrimSpace(match[1])

		// If the key isn't in our allowed list, return false
		if !allowedKeysMap[key] {
			return false
		}
	}

	return true
}

func (r *Resource) ShouldGenerateSingularDataSource() bool {

	if r.Datasource == nil {
		return false
	}

	return r.Datasource.Generate
}

func (r *Resource) ShouldGenerateSingularDataSourceTests() bool {
	if r.Datasource == nil {
		return false
	}
	return !r.Datasource.ExcludeTest
}

func (r Resource) ShouldDatasourceSetLabels() bool {
	for _, p := range r.Properties {
		if p.Name == "labels" && p.Type == "KeyValueLabels" {
			return true
		}
	}
	return false
}

func (r Resource) ShouldDatasourceSetAnnotations() bool {
	for _, p := range r.Properties {
		if p.Name == "annotations" && p.Type == "KeyValueAnnotations" {
			return true
		}
	}
	return false
}

func isDefaultDatasourceOptionalField(field string) bool {
	return field == "project" || field == "region" || field == "zone" || field == "location"
}

// DatasourceRequiredFields returns a list of fields from the resource's URI
// (plus any explicit overrides) that should be marked as "Required".
func (r Resource) DatasourceRequiredFields() []string {
	requiredFields := []string{}
	removed := r.DatasourceRemovedFields()

	for _, field := range r.ExtractIdentifiers(r.IdFormat) {
		if slices.Contains(removed, field) {
			continue
		}
		if r.Datasource != nil && slices.Contains(r.Datasource.OptionalFields, field) {
			continue
		}
		if !isDefaultDatasourceOptionalField(field) || (r.Datasource != nil && slices.Contains(r.Datasource.RequiredFields, field)) {
			if !slices.Contains(requiredFields, field) {
				requiredFields = append(requiredFields, field)
			}
		}
	}
	if r.Datasource != nil {
		for _, field := range r.Datasource.RequiredFields {
			if !slices.Contains(removed, field) && !slices.Contains(requiredFields, field) {
				requiredFields = append(requiredFields, field)
			}
		}
	}
	return requiredFields
}

// DatasourceOptionalFields returns a list of fields from the resource's URI
// (plus any explicit overrides) that should be marked as "Optional".
func (r Resource) DatasourceOptionalFields() []string {
	optionalFields := []string{}
	removed := r.DatasourceRemovedFields()

	for _, field := range r.ExtractIdentifiers(r.IdFormat) {
		if slices.Contains(removed, field) {
			continue
		}
		if r.Datasource != nil && slices.Contains(r.Datasource.RequiredFields, field) {
			continue
		}
		if isDefaultDatasourceOptionalField(field) || (r.Datasource != nil && slices.Contains(r.Datasource.OptionalFields, field)) {
			if !slices.Contains(optionalFields, field) {
				optionalFields = append(optionalFields, field)
			}
		}
	}
	if r.Datasource != nil {
		for _, field := range r.Datasource.OptionalFields {
			if !slices.Contains(removed, field) && !slices.Contains(optionalFields, field) {
				optionalFields = append(optionalFields, field)
			}
		}
	}
	return optionalFields
}

// DatasourceHasOptionalLocation reports whether `location` is an Optional
// argument on the generated data source that must be resolved before ReplaceVars.
func (r Resource) DatasourceHasOptionalLocation() bool {
	return slices.Contains(r.DatasourceOptionalFields(), "location")
}

// DatasourceLocationProperty returns the resource's `location` property if defined.
func (r Resource) DatasourceLocationProperty() *Type {
	for _, p := range r.AllUserProperties() {
		if google.Underscore(p.Name) == "location" {
			return p
		}
	}
	return nil
}

// HasExplicitProjectProperty reports whether `project` is explicitly declared in
// AllUserProperties (as opposed to synthesized from {{project}} in URLs).
func (r Resource) HasExplicitProjectProperty() bool {
	for _, p := range r.AllUserProperties() {
		if google.Underscore(p.Name) == "project" {
			return true
		}
	}
	return false
}

func datasourceChildProperties(p *Type) []*Type {
	var raw []*Type
	switch {
	case p.IsA("NestedObject"):
		raw = p.Properties
	case p.IsA("Array") && p.ItemType != nil && p.ItemType.IsA("NestedObject"):
		raw = p.ItemType.Properties
	case p.IsA("Map") && p.ValueType != nil && p.ValueType.IsA("NestedObject"):
		raw = p.ValueType.Properties
	}
	var out []*Type
	for _, child := range raw {
		if !child.Exclude {
			out = append(out, child)
		}
	}
	return out
}

// DatasourceRemovedFields returns top-level write-only properties and explicit
// datasource_experimental.delete_fields that should be deleted from dsSchema.
func (r Resource) DatasourceRemovedFields() []string {
	var fields []string
	var collectTop func(props []*Type)
	collectTop = func(props []*Type) {
		for _, p := range props {
			if p.Exclude {
				continue
			}
			if p.FlattenObject {
				collectTop(datasourceChildProperties(p))
				continue
			}
			if p.WriteOnly {
				fields = append(fields, google.Underscore(p.Name))
			}
		}
	}
	collectTop(r.AllUserProperties())
	if r.Datasource != nil {
		fields = append(fields, r.Datasource.DeleteFields...)
	}
	slices.Sort(fields)
	return slices.Compact(fields)
}

// DatasourceNestedRemovedFieldStmts returns Go `delete(...)` statements for any
// nested WriteOnly properties stripped from nested schema.Resource elements.
func (r Resource) DatasourceNestedRemovedFieldStmts() []string {
	removedTop := r.DatasourceRemovedFields()
	var stmts []string
	var walk func(props []*Type, parentSchemaExpr string, isRoot bool)
	walk = func(props []*Type, parentSchemaExpr string, isRoot bool) {
		for _, p := range props {
			if p.Exclude {
				continue
			}
			if p.FlattenObject {
				walk(datasourceChildProperties(p), parentSchemaExpr, isRoot)
				continue
			}
			name := google.Underscore(p.Name)
			if isRoot && slices.Contains(removedTop, name) {
				continue
			}
			if !isRoot && p.WriteOnly {
				stmts = append(stmts, fmt.Sprintf("delete(%s, %q)", parentSchemaExpr, name))
				continue
			}
			if nested := datasourceChildProperties(p); len(nested) > 0 {
				nextExpr := fmt.Sprintf("%s[%q].Elem.(*schema.Resource).Schema", parentSchemaExpr, name)
				walk(nested, nextExpr, false)
			}
		}
	}
	walk(r.AllUserProperties(), "dsSchema", true)
	slices.Sort(stmts)
	return slices.Compact(stmts)
}

// DatasourceSensitiveFieldPaths returns Go schema expressions (e.g.
// `dsSchema["secret"]` or `dsSchema["cfg"].Elem.(*schema.Resource).Schema["key"]`)
// for all sensitive properties so Sensitive = true is preserved on the data source.
func (r Resource) DatasourceSensitiveFieldPaths() []string {
	removedTop := r.DatasourceRemovedFields()
	var paths []string
	var walk func(props []*Type, parentSchemaExpr string, isRoot bool)
	walk = func(props []*Type, parentSchemaExpr string, isRoot bool) {
		for _, p := range props {
			if p.Exclude {
				continue
			}
			if p.FlattenObject {
				walk(datasourceChildProperties(p), parentSchemaExpr, isRoot)
				continue
			}
			name := google.Underscore(p.Name)
			if p.WriteOnly || (isRoot && slices.Contains(removedTop, name)) {
				continue
			}
			fieldExpr := fmt.Sprintf("%s[%q]", parentSchemaExpr, name)
			if p.Sensitive {
				paths = append(paths, fieldExpr)
			}
			if nested := datasourceChildProperties(p); len(nested) > 0 {
				walk(nested, fieldExpr+".Elem.(*schema.Resource).Schema", false)
			}
		}
	}
	walk(r.AllUserProperties(), "dsSchema", true)
	return paths
}

// DatasourceClientVirtualFields returns non-output virtual fields (plus
// deletion_policy when applicable) whose client-side defaults set by
// resource<Name>Read should be cleared via d.Set(..., nil) on data sources.
func (r Resource) DatasourceClientVirtualFields() []string {
	removed := r.DatasourceRemovedFields()
	var fields []string
	for _, vf := range r.VirtualFields {
		if !vf.Exclude && !vf.Output {
			name := google.Underscore(vf.Name)
			if !slices.Contains(removed, name) {
				fields = append(fields, name)
			}
		}
	}
	if !r.ExcludeDelete && !r.DeletionPolicyExclude && !slices.Contains(removed, "deletion_policy") {
		fields = append(fields, "deletion_policy")
	}
	return fields
}

// DatasourceHasClientVirtualFields reports whether the resource has non-output
// virtual_fields that must be ignored in generated data source state parity checks.
func (r Resource) DatasourceHasClientVirtualFields() bool {
	for _, vf := range r.VirtualFields {
		if !vf.Exclude && !vf.Output {
			return true
		}
	}
	return false
}

// EffectiveBackfill pairs an ignore_read property with its effective_* counterpart.
type EffectiveBackfill struct {
	Target string
	Source string
}

// DatasourceEffectiveBackfills returns ignore_read top-level properties that
// have a matching effective_<name> property on the resource.
func (r Resource) DatasourceEffectiveBackfills() []EffectiveBackfill {
	removed := r.DatasourceRemovedFields()
	byName := make(map[string]*Type)
	for _, p := range r.AllUserProperties() {
		byName[google.Underscore(p.Name)] = p
	}
	var pairs []EffectiveBackfill
	for _, p := range r.AllUserProperties() {
		if p.Type == "KeyValueLabels" || p.Type == "KeyValueAnnotations" || p.WriteOnly {
			continue
		}
		name := google.Underscore(p.Name)
		if slices.Contains(removed, name) {
			continue
		}
		eff := "effective_" + name
		if p.IgnoreRead && byName[eff] != nil {
			pairs = append(pairs, EffectiveBackfill{Target: name, Source: eff})
		}
	}
	return pairs
}

// DatasourceIgnoreReadProperties returns fields to ignore in
// CheckDataSourceStateMatchesResourceStateWithIgnores for generated tests.
func (r Resource) DatasourceIgnoreReadProperties(s *resource.Step) []string {
	backfilled := make(map[string]bool)
	for _, pair := range r.DatasourceEffectiveBackfills() {
		backfilled[pair.Target] = true
	}
	var props []string
	for _, prop := range r.IgnoreReadProperties(s) {
		if !backfilled[prop] {
			props = append(props, prop)
		}
	}
	for _, vf := range r.VirtualFields {
		if !vf.Exclude && !vf.Output {
			props = append(props, google.Underscore(vf.Name))
		}
	}
	slices.Sort(props)
	return slices.Compact(props)
}

// DatasourceTestFields returns the fields to set on the generated test's `data`
// block: all required fields plus any optional scope fields explicitly set on
// the primary resource to a non-provider-default value (so tests exercise
// provider-default fallback whenever possible without 404ing on custom scopes).
func (r Resource) DatasourceTestFields(sample *resource.Sample, step *resource.Step) []string {
	fields := slices.Clone(r.DatasourceRequiredFields())
	if sample == nil || step == nil || step.TestHCLText == "" {
		return fields
	}

	resHeader := fmt.Sprintf("resource %q %q {", sample.ResourceType(r.TerraformName()), sample.PrimaryResourceId)
	idx := strings.Index(step.TestHCLText, resHeader)
	if idx == -1 {
		return fields
	}
	block := step.TestHCLText[idx+len(resHeader):]
	if endIdx := strings.Index(block, "\n}"); endIdx != -1 {
		block = block[:endIdx]
	}

	attrValues := make(map[string]string)
	for _, line := range strings.Split(block, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:eq])
		val := strings.TrimSpace(trimmed[eq+1:])
		if !strings.ContainsAny(key, " \t{}\"") {
			attrValues[key] = val
		}
	}

	for _, optField := range r.DatasourceOptionalFields() {
		val, exists := attrValues[optField]
		if !exists {
			continue
		}
		if (optField == "location" || optField == "region") && val == `"us-central1"` {
			continue
		}
		if optField == "zone" && val == `"us-central1-a"` {
			continue
		}
		if !slices.Contains(fields, optField) {
			fields = append(fields, optField)
		}
	}
	return fields
}

func (r Resource) ShouldGenerateSweepers() bool {
	if !r.ExcludeSweeper && !utils.IsEmpty(r.Sweeper) {
		return true
	}

	allowedKeys := []string{"project", "region", "location", "zone", "billing_account"}
	if !urlContainsOnlyAllowedKeys(r.ListUrlTemplate(), allowedKeys) {
		return false
	}
	if r.ExcludeSweeper || r.CustomCode.CustomDelete != "" || r.CustomCode.PostDelete != "" || r.ExcludeDelete || (r.DeleteVerb != "" && strings.ToUpper(r.DeleteVerb) != "DELETE") {
		return false
	}
	return true
}

func (r Resource) GithubURL() string {
	return GITHUB_BASE_URL + r.SourceYamlFile
}

func (r Resource) CodeHeader(templatePath string) string {
	templateUrl := GITHUB_BASE_URL + templatePath

	return fmt.Sprintf(`// ----------------------------------------------------------------------------
//
//     ***     AUTO GENERATED CODE    ***    Type: MMv1     ***
//
// ----------------------------------------------------------------------------
//
//     This code is generated by Magic Modules using the following:
//
//     Configuration: %s
//     Template:      %s
//
//     DO NOT EDIT this file directly. Any changes made to this file will be
//     overwritten during the next generation cycle.
//
// ----------------------------------------------------------------------------`, r.GithubURL(), templateUrl)
}

func (r Resource) MarkdownHeader(templatePath string) string {
	return strings.Replace(r.CodeHeader(templatePath), "//", "#", -1)
}

// TGC Methods
// ====================
// Lists fields that test.BidirectionalConversion should ignore
func (r Resource) TGCTestIgnorePropertiesToStrings() []string {
	props := []string{
		"depends_on",
		"count",
		"for_each",
		"provider",
		"lifecycle",
		"timeouts",
		"dynamic",
		"deletion_protection",
	}
	for _, tp := range r.VirtualFields {
		props = append(props, strings.Join(tp.Lineage(), "."))
	}
	for _, tp := range r.AllNestedProperties(r.RootProperties()) {
		if tp.UrlParamOnly {
			props = append(props, google.Underscore(tp.Name))
		} else if tp.IsMissingInCai || tp.IgnoreRead || tp.ClientSide {
			props = append(props, strings.Join(tp.Lineage(), "."))
		}
	}

	if r.Examples != nil {
		log.Fatalf("Examples block exists in %v", r.Name)
	}

	if r.Samples != nil {
		for _, s := range r.Samples {
			for _, st := range s.Steps {
				for _, p := range st.IgnoreReadExtra {
					props = append(props, strings.ReplaceAll(p, ".0.", "."))
				}
			}
		}
	}

	if r.IgnoreCaiAssetName() {
		props = append(props, "ASSETNAME")
	}

	if r.CustomCode.ExtraSchemaEntry != "" {
		b, err := os.ReadFile(r.CustomCode.ExtraSchemaEntry)

		if err != nil {
			log.Printf("Warning: failed to read extra_schema_entry file %s: %v", r.CustomCode.ExtraSchemaEntry, err)
		} else {
			re := schemaEntryKeyRegexp
			matches := re.FindAllStringSubmatch(string(b), -1)
			for _, match := range matches {
				if len(match) > 1 {
					props = append(props, match[1])
				}
			}
		}
	}

	slices.Sort(props)
	return slices.Compact(props)
}

// Filters out computed properties during cai2hcl
func (r Resource) ReadPropertiesForTgc() []*Type {
	return google.Reject(r.AllUserProperties(), func(v *Type) bool {
		return v.Output || v.UrlParamOnly || v.TGCIgnoreRead
	})
}

// OutputFieldSetStr returns a Go-syntax string representation of a set
// containing all the output properties for a resource.
// The property names are converted to snake_case.
// This is useful for generating code that requires a map literal of field names.
func (r Resource) OutputFieldSetStr() string {
	fieldNames := make(map[string]struct{})
	for _, tp := range r.AllUserProperties() {
		if tp.Output {
			fieldNames[google.Underscore(tp.Name)] = struct{}{}
		}
	}
	return fmt.Sprintf("%#v", fieldNames)
}

// For example, the CAI resource type with product of "google_compute_autoscaler" is "ComputeAutoscalerAssetType".
// The CAI resource type with product of "google_compute_region_autoscaler" is also "ComputeAutoscalerAssetType".
func (r Resource) CaiResourceType() string {
	return fmt.Sprintf("%s%s", r.ProductMetadata.Name, r.CaiResourceName())
}

// The API resource type of the resource. Normally, it is the resource name.
// Rarely, it is the API "resource type kind" or CAI "resource kind"
// For example, the CAI resource type of "google_compute_autoscaler" is "Autoscaler".
// The CAI resource type of "google_compute_region_autoscaler" is also "Autoscaler".
func (r Resource) CaiResourceName() string {
	if r.CaiResourceKind != "" {
		return r.CaiResourceKind
	}
	if r.ApiResourceTypeKind != "" {
		return r.ApiResourceTypeKind
	}
	return r.Name
}

func (r Resource) IsTgcCompiler() bool {
	return r.ProductMetadata.Compiler == "terraformgoogleconversionnext-codegen"
}
