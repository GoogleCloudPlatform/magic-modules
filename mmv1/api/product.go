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
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

// Represents a product to be managed
type Product struct {
	// The name of the product's API capitalised in the appropriate places.
	// This isn't just the API name because it doesn't meaningfully separate
	// words in the api name - "accesscontextmanager" vs "AccessContextManager"
	// Example inputs: "Compute", "AccessContextManager"
	Name string

	// This is the name of the package path relative to mmv1 root repo
	PackagePath string `yaml:"package_path,omitempty"`

	// original value of :name before the provider override happens
	// same as :name if not overridden in provider
	ApiName string `yaml:"api_name,omitempty"`

	// Display Name: The full name of the GCP product; eg "Cloud Bigtable"
	DisplayName string `yaml:"display_name,omitempty"`

	Objects []*Resource `yaml:"objects,omitempty"`

	// The list of permission scopes available for the service
	// For example: `https://www.googleapis.com/auth/compute`
	Scopes []string

	// The API versions of this product
	Versions []*product.Version

	// VersionedUrl is the base URL used for interface-based versioning (IBV)
	// requests across all provider versions when a resource has api_version set.
	VersionedUrl string `yaml:"versioned_url,omitempty"`

	// The service name from CAI asset name, e.g. bigtable.googleapis.com.
	CaiAssetService string `yaml:"cai_asset_service,omitempty"`

	// CaiResourceType of resources that already have an AssetType constant defined in the product.
	ResourcesWithCaiAssetType map[string]struct{} `yaml:"-"`

	// A function reference designed for the rare case where you
	// need to use retries in operation calls. Used for the service api
	// as it enables itself (self referential) and can result in occasional
	// failures on operation_get. see github.com/hashicorp/terraform-provider-google/issues/9489
	OperationRetry string `yaml:"operation_retry,omitempty"`

	Async *Async `yaml:"async,omitempty"`

	LegacyName string `yaml:"legacy_name,omitempty"`

	ClientName string `yaml:"client_name,omitempty"`

	// RepByDefault is if this product should default to REP endpoints if
	// available. Changing this requires REP to be supported in *ALL* regions.
	// Setting this is currently disallowed.
	RepByDefault bool `yaml:"rep_by_default,omitempty"`

	// The version of the product which is currently being generated.
	Version *product.Version `yaml:"-"`

	// The compiler to generate the downstream files, for example "terraformgoogleconversion-codegen".
	Compiler string `yaml:"-"`

	// ImportPath contains the prefix used for importing packages in generated files.
	ImportPath string `yaml:"-"`

	// Runtime contains information about the currently-running generation process.
	Runtime Runtime `yaml:"-"`
}

func (p *Product) UnmarshalYAML(unmarshal func(interface{}) error) error {
	type productAlias Product
	if err := unmarshal((*productAlias)(p)); err != nil {
		return err
	}

	p.SetApiName()
	p.SetDisplayName()

	return nil
}

func (p *Product) Validate() {
	if len(p.Name) == 0 {
		log.Fatalf("Missing `name` for product")
	}

	// product names must start with a capital
	for i, ch := range p.Name {
		if !unicode.IsUpper(ch) {
			log.Fatalf("product name `%s` must start with a capital letter.", p.Name)
		}
		if i == 0 {
			break
		}
	}

	if len(p.Scopes) == 0 {
		log.Fatalf("Missing `scopes` for product %s", p.Name)
	}

	if p.Versions == nil {
		log.Fatalf("Missing `versions` for product %s", p.Name)
	}

	for _, v := range p.Versions {
		v.Validate(p.Name)
	}

	if p.VersionedUrl != "" {
		if n := len(google.ExtractTemplateVariables(p.VersionedUrl)); n > 1 {
			log.Fatalf("`versioned_url` %q for product %s must contain at most one template variable (e.g. {{location}} or {{region}}), found %d", p.VersionedUrl, p.Name, n)
		}
	}

	if p.RepByDefault {
		log.Fatalf("cannot set `rep_by_default` to true for product %s", p.Name)
	}
}

// ValidateSequentialTestGroups checks product-wide naming and collision
// invariants across all sequential_test_group samples in p.
func (p *Product) ValidateSequentialTestGroups() (es []error) {
	if p == nil || len(p.Objects) == 0 {
		return nil
	}

	activeObjs := make([]*Resource, 0, len(p.Objects))
	for _, obj := range p.Objects {
		if obj == nil || obj.IsExcluded() {
			continue
		}
		activeObjs = append(activeObjs, obj)
	}
	slices.SortStableFunc(activeObjs, func(a, b *Resource) int {
		return strings.Compare(a.Name, b.Name)
	})

	seenSubtests := make(map[string]string) // groupKey + "\x00" + subtestName -> description
	seenHelpers := make(map[string]string)  // helperFunc -> description with group

	for _, obj := range activeObjs {
		for _, s := range obj.Samples {
			if s == nil || s.ExcludeTest || s.SequentialTestGroup == "" {
				continue
			}
			key := s.SequentialTestGroup

			desc := fmt.Sprintf("resource %s sample %q", obj.Name, s.Name)
			subtestName := s.SequentialSubtestName(obj.Name)
			subtestKey := key + "\x00" + subtestName
			subtestCollided := false
			if prev, exists := seenSubtests[subtestKey]; exists {
				subtestCollided = true
				es = append(es, fmt.Errorf("product %s: sequential_test_group %q has duplicate subtest name %q between %s and %s", p.Name, key, subtestName, prev, desc))
			} else {
				seenSubtests[subtestKey] = desc
			}

			helperFunc := s.SequentialTestFuncName(p.Name, obj.Name)
			helperDesc := fmt.Sprintf("%s (group %q)", desc, key)
			if prev, exists := seenHelpers[helperFunc]; exists {
				if !subtestCollided {
					es = append(es, fmt.Errorf("product %s: duplicate sequential helper function %q between %s and %s", p.Name, helperFunc, prev, helperDesc))
				}
			} else {
				seenHelpers[helperFunc] = helperDesc
			}
		}
	}

	return es
}

// ====================
// Custom Setters
// ====================

func (p *Product) SetApiName() {
	// The name of the product's API; "compute", "accesscontextmanager"
	p.ApiName = strings.ToLower(p.Name)
}

// The product full name is the "display name" in string form intended for
// users to read in documentation; "Google Compute Engine", "Cloud Bigtable"
func (p *Product) SetDisplayName() {
	if p.DisplayName == "" {
		p.DisplayName = google.SpaceSeparated(p.Name)
	}
}

func (p *Product) SetCompiler(t string) {
	switch t {
	case "tgc":
		p.Compiler = "terraformgoogleconversion-codegen"
	case "tgc_next":
		p.Compiler = "terraformgoogleconversionnext-codegen"
	case "tgc_cai2hcl":
		p.Compiler = "caitoterraformconversion-codegen"
	case "terraform", "oics", "bics":
		p.Compiler = "terraform-codegen"
	default:
		p.Compiler = fmt.Sprintf("%s-codegen", strings.ToLower(t))
	}
}

func (p Product) IsTgcCompiler() bool {
	return p.Compiler == "terraformgoogleconversionnext-codegen"
}

// ====================
// Version-related methods
// ====================

// Most general version that exists for the product
// If GA is present, use that, else beta, else alpha
func (p Product) lowestVersion() *product.Version {
	for _, orderedVersionName := range product.ORDER {
		for _, productVersion := range p.Versions {
			if orderedVersionName == productVersion.Name {
				return productVersion
			}
		}
	}

	log.Fatalf("Unable to find lowest version for product %s", p.DisplayName)
	return nil
}

func (p Product) versionObj(name string) *product.Version {
	for _, v := range p.Versions {
		if v.Name == name {
			return v
		}
	}

	log.Fatalf("API version '%s' does not exist for product '%s'", name, p.Name)
	return nil
}

// Get the version of the object specified by the version given if present
// Or else fall back to the closest version in the chain defined by product.ORDER
func (p Product) VersionObjOrClosest(name string) *product.Version {
	if p.ExistsAtVersion(name) {
		return p.versionObj(name)
	}

	// versions should fall back to the closest version to them that exists
	if name == "" {
		name = product.ORDER[0]
	}

	lowerVersions := make([]string, 0)
	for _, v := range product.ORDER {
		lowerVersions = append(lowerVersions, v)
		if v == name {
			break
		}
	}

	for i := len(lowerVersions) - 1; i >= 0; i-- {
		if p.ExistsAtVersion(lowerVersions[i]) {
			return p.versionObj(lowerVersions[i])
		}
	}

	log.Fatalf("Could not find object for version %s and product %s", name, p.DisplayName)
	return nil
}

func (p *Product) ExistsAtVersionOrLower(name string) bool {
	if !slices.Contains(product.ORDER, name) {
		return false
	}

	for i := 0; i <= slices.Index(product.ORDER, name); i++ {
		if p.ExistsAtVersion(product.ORDER[i]) {
			return true
		}
	}

	return false
}

func (p *Product) ExistsAtVersion(name string) bool {
	for _, v := range p.Versions {
		if v.Name == name {
			return true
		}
	}
	return false
}

func (p *Product) TerraformName() string {
	if p.LegacyName != "" {
		return google.Underscore(p.LegacyName)
	}
	return google.Underscore(p.Name)
}

func (p *Product) ServiceBaseUrl() string {
	if p.Version.CaiBaseUrl != "" {
		return p.Version.CaiBaseUrl
	}
	return p.Version.BaseUrl
}

func (p *Product) ServiceName() string {
	parts := strings.Split(p.ServiceBaseUrl(), "/")
	// remove location prefix if present
	trimmed, _ := strings.CutPrefix(parts[2], "{{location}}-")
	return trimmed
}

var versionRegexp = regexp.MustCompile(`^v[0-9]+|beta`)

func (p *Product) ServiceVersion() string {
	parts := strings.Split(p.ServiceBaseUrl(), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		part := parts[i]
		// stop when we get to the domain name
		if strings.Contains(part, ".com") {
			break
		}
		v := versionRegexp.FindString(part)
		if v != "" {
			return part
		}
	}
	return ""
}

// ====================
// Debugging Methods
// ====================

// Prints a dot notation path to where the field is nested within the parent
// object when called on a property. eg: parent.meta.label.foo
// Redefined on Product to terminate the calls up the parent chain.
func (p Product) Lineage() string {
	return p.Name
}

func Merge(self, otherObj reflect.Value, version string) {
	selfObj := reflect.Indirect(self)

	// Skip merge if otherObj targets a higher version than what is being generated
	for i := 0; i < otherObj.NumField(); i++ {
		if otherObj.Type().Field(i).Name == "MinVersion" {
			otherMinVersion := otherObj.Field(i).String()
			if otherMinVersion == "" {
				break
			}
			otherIdx := slices.Index(product.ORDER, otherMinVersion)
			if otherIdx == -1 {
				log.Fatalf("invalid min_version %q on %s override; must be one of %v", otherMinVersion, otherObj.Type(), product.ORDER)
			}
			if otherIdx > slices.Index(product.ORDER, version) {
				return
			}
			break
		}
	}

	var baseWasEmptyObject, baseHadNilProperties bool
	var otherType Type
	if selfObj.CanAddr() && selfObj.Type() == reflect.TypeOf(Type{}) && otherObj.Type() == reflect.TypeOf(Type{}) {
		selfType := selfObj.Addr().Interface().(*Type)
		otherType = otherObj.Interface().(Type)
		baseWasEmptyObject = selfType.Type == "EmptyObject"
		baseHadNilProperties = selfType.Properties == nil
	}

	for i := 0; i < selfObj.NumField(); i++ {

		// skip unexported fields
		if !selfObj.Field(i).CanSet() {
			continue
		}

		// Preserve selfObj.MinVersion; otherObj.MinVersion only gates whether the override applies.
		if selfObj.Type().Field(i).Name == "MinVersion" {
			continue
		}

		// skip if the override is the "empty" value
		emptyOverrideValue := reflect.DeepEqual(reflect.Zero(otherObj.Field(i).Type()).Interface(), otherObj.Field(i).Interface())

		if emptyOverrideValue && selfObj.Type().Field(i).Name != "Required" {
			continue
		}

		if selfObj.Field(i).Kind() == reflect.Slice {
			DeepMerge(selfObj.Field(i), otherObj.Field(i), version)
		} else if selfObj.Field(i).Kind() == reflect.Map {
			if selfObj.Field(i).IsNil() {
				selfObj.Field(i).Set(otherObj.Field(i))
			} else {
				iter := otherObj.Field(i).MapRange()
				for iter.Next() {
					selfObj.Field(i).SetMapIndex(iter.Key(), iter.Value())
				}
			}
		} else if selfObj.Field(i).Kind() == reflect.Pointer {
			// merge the objects that are being pointed to, if both exist (namely, ItemTypes)
			if reflect.Indirect(selfObj.Field(i)).IsValid() && reflect.Indirect(otherObj.Field(i)).IsValid() {
				Merge(selfObj.Field(i), reflect.Indirect(otherObj.Field(i)), version)
			} else {
				selfObj.Field(i).Set(otherObj.Field(i))
			}
		} else if selfObj.Field(i).Type() == reflect.TypeOf(resource.CustomCode{}) {
			// Merge custom_code key by key rather than replacing the whole block, so
			// an override only needs to set the hooks it adds or changes, and hooks
			// later added to the base resource are not silently dropped.
			Merge(selfObj.Field(i), otherObj.Field(i), version)
		} else {
			selfObj.Field(i).Set(otherObj.Field(i))
		}
	}

	if baseWasEmptyObject {
		selfType := selfObj.Addr().Interface().(*Type)
		switch otherType.Type {
		case "", "NestedObject":
			if len(otherType.Properties) > 0 {
				// Promote EmptyObject when an override adds child properties,
				// preserving its implicit flags because SetDefault has not run yet.
				selfType.Type = "NestedObject"
				selfType.AllowEmptyObject = true
				if !selfType.Output && !selfType.SendEmptyValue {
					selfType.SendEmptyValue = true
					selfType.autoSendEmptyValue = true
				}
			} else {
				// Avoid silently downgrading EmptyObject or setting a non-nil
				// empty Properties slice when an override adds no children.
				selfType.Type = "EmptyObject"
				if baseHadNilProperties {
					selfType.Properties = nil
				}
			}
		}
	}
}

func DeepMerge(arr1, arr2 reflect.Value, version string) {
	if arr1.Len() == 0 {
		arr1.Set(arr2)
		return
	}
	if arr2.Len() == 0 {
		return
	}

	// Scopes is an array of standard strings. In which case return the
	// version in the overrides. This allows scopes to be removed rather
	// than allowing for a merge of the two arrays
	if arr1.Index(0).Kind() == reflect.String {
		arr1.Set(arr2)
		return
	}

	// Struct slices without a Name field (e.g. ExtraMetadataFields) cannot be keyed by Name; append entries.
	firstElem := arr1.Index(0)
	if firstElem.Kind() == reflect.Ptr {
		firstElem = firstElem.Elem()
	}
	if firstElem.Kind() == reflect.Struct && !firstElem.FieldByName("Name").IsValid() {
		arr1.Set(reflect.AppendSlice(arr1, arr2))
		return
	}

	// Merge any elements that exist in both
	for i := 0; i < arr1.Len(); i++ {
		currentVal := arr1.Index(i)
		pointer := currentVal.Kind() == reflect.Ptr
		if pointer {
			currentVal = currentVal.Elem()
		}
		var otherVal reflect.Value
		for j := 0; j < arr2.Len(); j++ {
			currentName := currentVal.FieldByName("Name").Interface()
			tempOtherVal := arr2.Index(j)
			if pointer {
				tempOtherVal = tempOtherVal.Elem()
			}
			otherName := tempOtherVal.FieldByName("Name").Interface()

			if otherName == currentName {
				otherVal = tempOtherVal
				break
			}
		}
		if otherVal.IsValid() {
			Merge(currentVal, otherVal, version)
		}
	}

	// Add any elements of arr2 that don't exist in arr1
	for i := 0; i < arr2.Len(); i++ {
		otherVal := arr2.Index(i)
		pointer := otherVal.Kind() == reflect.Ptr
		if pointer {
			otherVal = otherVal.Elem()
		}

		found := false
		for j := 0; j < arr1.Len(); j++ {
			currentVal := arr1.Index(j)
			if pointer {
				currentVal = currentVal.Elem()
			}
			currentName := currentVal.FieldByName("Name").Interface()
			otherName := otherVal.FieldByName("Name").Interface()

			if otherName == currentName {
				found = true
				break
			}
		}
		if !found {
			arr1.Set(reflect.Append(arr1, arr2.Index(i)))
		}
	}
}

type OutputFieldExclusionGroup struct {
	Resource string
	Fields   []string
}

// OutputFieldExclusions collects sorted resource -> field patterns for all
// active properties in this product marked with ignore_output_check: true.
func (p Product) OutputFieldExclusions() []OutputFieldExclusionGroup {
	byRes := map[string][]string{}
	for _, obj := range p.Objects {
		if obj.IsExcluded() || obj.NotInVersion(p.Version) {
			continue
		}
		var patterns []string
		var appendIgnored func(prop *Type)
		appendIgnored = func(prop *Type) {
			if prop.Exclude || prop.Removed() {
				return
			}
			if prop.FlattenObject {
				for _, child := range prop.NestedProperties() {
					appendIgnored(child)
				}
				return
			}
			pat := strings.Join(prop.Lineage(), ".")
			if len(prop.NestedProperties()) > 0 {
				pat += ".*"
			}
			patterns = append(patterns, pat)
		}
		var walk func(props []*Type)
		walk = func(props []*Type) {
			for _, prop := range props {
				if prop.Exclude || prop.Removed() {
					continue
				}
				if prop.IgnoreOutputCheck {
					appendIgnored(prop)
					continue
				}
				walk(prop.NestedProperties())
			}
		}
		walk(obj.AllUserProperties())
		if len(patterns) > 0 {
			slices.Sort(patterns)
			patterns = slices.Compact(patterns)
			byRes[obj.TerraformName()] = patterns
		}
	}
	if len(byRes) == 0 {
		return nil
	}
	out := make([]OutputFieldExclusionGroup, 0, len(byRes))
	for _, res := range slices.Sorted(maps.Keys(byRes)) {
		out = append(out, OutputFieldExclusionGroup{Resource: res, Fields: byRes[res]})
	}
	return out
}
