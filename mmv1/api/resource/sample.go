// Copyright 2025 Google Inc.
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

package resource

import (
	"fmt"
	"log"
	"maps"
	"slices"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

type IamMember struct {
	Member, Role string
}

type Sample struct {
	Name string

	// If the test should be skipped during VCR testing.
	// This is the case when something about the resource or config causes VCR to fail for example
	// a resource with a unique identifier generated within the resource via id.UniqueId()
	// Or a config with two fine grained resources that have a race condition during create
	SkipVcr bool `yaml:"skip_vcr,omitempty"`

	// The reason to skip a test. For example, a link to a ticket explaining the issue that needs to be resolved before
	// unskipping the test. If this is not empty, the test will be skipped.
	SkipTest string `yaml:"skip_test,omitempty"`

	// SkipFunc is a function call to a custom skip check
	SkipFunc string `yaml:"skip_func,omitempty"`

	// Whether to skip generating tests for this resource
	ExcludeTest bool `yaml:"exclude_test,omitempty"`

	// Whether to EXCLUDE the first step from doc generation
	ExcludeBasicDoc bool `yaml:"exclude_basic_doc,omitempty"`

	// Specify which external providers are needed for the testcase.
	// Think before adding as there is latency and adds an external dependency to
	// your test so avoid if you can.
	ExternalProviders []string `yaml:"external_providers,omitempty"`

	// BootstrapIam will automatically bootstrap the given member/role pairs.
	// This should be used in cases where specific IAM permissions must be
	// present on the default test project, to avoid race conditions between
	// tests. Permissions attached to resources created in a test should instead
	// be provisioned with standard terraform resources.
	BootstrapIam []IamMember `yaml:"bootstrap_iam,omitempty"`

	// The version name of the sample's version if it's different than the
	// resource version, eg. `beta`
	MinVersion string `yaml:"min_version,omitempty"`

	// The id of the "primary" resource in a Test. Used in import test steps.
	// This is the value that will appear in the Terraform config url. For
	// example:
	// resource "google_compute_address" {{primary_resource_id}} {
	//   ...
	// }
	PrimaryResourceId string `yaml:"primary_resource_id"`

	// Optional resource type of the "primary" resource. Used in import tests.
	// If set, this will override the default resource type implied from the
	// object parent
	PrimaryResourceType string `yaml:"primary_resource_type,omitempty"`

	// Sample-level defaults inherited by steps (step entries override sample entries)
	ConfigPath        string            `yaml:"config_path,omitempty"`
	ResourceIdVars    map[string]string `yaml:"resource_id_vars,omitempty"`
	Vars              StepVars          `yaml:"vars,omitempty"`
	TestEnvVars       map[string]string `yaml:"test_env_vars,omitempty"`
	TestVarsOverrides map[string]string `yaml:"test_vars_overrides,omitempty"`
	OicsVarsOverrides map[string]string `yaml:"oics_vars_overrides,omitempty"`
	IgnoreReadExtra   []string          `yaml:"ignore_read_extra,omitempty"`
	Omit              []string          `yaml:"omit,omitempty"`
	Keep              []string          `yaml:"keep,omitempty"`

	// Steps
	Steps []*Step

	// The version name provided by the user through CI
	TargetVersionName  string `yaml:"-"`
	ResourceMinVersion string `yaml:"-"`

	// Step configs that first appears
	NewConfigFuncs []*Step `yaml:"-"`

	// The name of the location/region override for use in IAM tests. IAM
	// tests may need this if the location is not inherited on the resource
	// for one reason or another
	RegionOverride string `yaml:"region_override,omitempty"`

	// ====================
	// TGC
	// ====================
	// The reason to skip a test. For example, a link to a ticket explaining the issue that needs to be resolved before
	// unskipping the test. If this is not empty, the test will be skipped.
	TGCSkipTest string `yaml:"tgc_skip_test,omitempty"`
}

func MaxVersion(v1, v2 string) string {
	if v1 == "" {
		v1 = "ga"
	}
	if v2 == "" {
		v2 = "ga"
	}
	if slices.Index(product.ORDER, v2) > slices.Index(product.ORDER, v1) {
		return v2
	}
	return v1
}

func (s *Sample) EffectiveMinVersion() string {
	return MaxVersion(s.ResourceMinVersion, s.MinVersion)
}

func (s *Sample) TestSampleSlug(productName, resourceName string) string {
	ret := fmt.Sprintf("%s%s_%sExample", productName, resourceName, google.Camelize(s.Name, "lower"))
	return ret
}

func (s *Sample) TestSteps() []*Step {
	return google.Reject(s.Steps, func(st *Step) bool {
		return st.MinVersion != "" && slices.Index(product.ORDER, s.TargetVersionName) < slices.Index(product.ORDER, st.MinVersion)
	})
}

// TestDependencies returns a map of service names to import aliases that are required
// by this sample's steps.
func (s *Sample) TestDependencies(resourcePrefixPkgMap map[string]string) map[string]string {
	deps := map[string]string{}
	if len(s.BootstrapIam) > 0 {
		deps["services/resourcemanager"] = ""
	}
	for _, step := range s.TestSteps() {
		for pkg, alias := range step.TestDependencies(resourcePrefixPkgMap) {
			if depsAlias, ok := deps[pkg]; ok && alias != depsAlias {
				if (alias == "_" && depsAlias == "") || (alias == "" && depsAlias == "_") {
					deps[pkg] = ""
					continue
				}
				log.Fatalf("Conflicting aliases (%s vs %s) for pkg dependency %s for sample %s", depsAlias, alias, pkg, s.Name)
			}
			deps[pkg] = alias
		}
	}
	return deps
}

func (s *Sample) ResourceType(terraformName string) string {
	if s.PrimaryResourceType != "" {
		return s.PrimaryResourceType
	}
	return terraformName
}

func (s *Sample) Validate(rName string) (es []error) {
	if s.Name == "" {
		es = append(es, fmt.Errorf("missing `name` for one sample in resource %s", rName))
	}
	for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
		if _, exists := s.ResourceIdVars[k]; exists {
			es = append(es, fmt.Errorf("variable key '%s' cannot exist in both 'vars' and 'resource_id_vars' for sample '%s' of resource '%s'", k, s.Name, rName))
		}
	}
	for _, p := range s.Omit {
		if p != "*" && !isValidTagName(p) {
			es = append(es, fmt.Errorf("invalid tag pattern %q in 'omit' for sample %q of resource %q", p, s.Name, rName))
		}
	}
	for _, p := range s.Keep {
		if p != "*" && !isValidTagName(p) {
			es = append(es, fmt.Errorf("invalid tag pattern %q in 'keep' for sample %q of resource %q", p, s.Name, rName))
		}
	}
	es = append(es, s.ValidateExternalProviders()...)

	// TestSampleSetUp skips samples and steps above TargetVersionName (e.g.
	// min_version: beta during GA builds), and unit tests may call Validate
	// directly without loading templates; only check sample-level unused
	// variables when every step's template has been loaded (hclLoaded) so
	// variables consumed solely by skipped version-gated steps are not flagged.
	allLoaded := len(s.Steps) > 0
	anyLoaded := false
	usedOrReferenced := make(map[string]bool)
	unionKnownTags := make(map[string]bool)
	for _, step := range s.Steps {
		es = append(es, step.Validate(rName, s.Name)...)
		if !step.hclLoaded {
			allLoaded = false
			continue
		}
		anyLoaded = true
		for k := range step.usedPlaceholders() {
			usedOrReferenced[k] = true
		}
		for t := range step.knownTemplateTags {
			unionKnownTags[t] = true
		}
	}
	if anyLoaded {
		for _, p := range s.Omit {
			if p != "*" && isValidTagName(p) && !matchesAnyTag(p, unionKnownTags) {
				es = append(es, fmt.Errorf("unknown tag %q in 'omit' for sample %q of resource %q (known tags: %v)", p, s.Name, rName, slices.Sorted(maps.Keys(unionKnownTags))))
			}
		}
		for _, p := range s.Keep {
			if p != "*" && isValidTagName(p) && !matchesAnyTag(p, unionKnownTags) {
				es = append(es, fmt.Errorf("unknown tag %q in 'keep' for sample %q of resource %q (known tags: %v)", p, s.Name, rName, slices.Sorted(maps.Keys(unionKnownTags))))
			}
		}
	}
	if allLoaded {
		isUsed := func(k string) bool {
			if usedOrReferenced[k] {
				return true
			}
			for _, step := range s.Steps {
				if step.templateRefsVarKey(k) {
					return true
				}
			}
			return false
		}
		for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
			if !isUsed(k) {
				es = append(es, fmt.Errorf("unused variable %q in 'vars' for sample %q of resource %q", k, s.Name, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.ResourceIdVars)) {
			if !isUsed(k) {
				es = append(es, fmt.Errorf("unused variable %q in 'resource_id_vars' for sample %q of resource %q", k, s.Name, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.TestEnvVars)) {
			if !isUsed(k) {
				es = append(es, fmt.Errorf("unused variable %q in 'test_env_vars' for sample %q of resource %q", k, s.Name, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.TestVarsOverrides)) {
			if !isUsed(k) {
				es = append(es, fmt.Errorf("unused variable %q in 'test_vars_overrides' for sample %q of resource %q", k, s.Name, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.OicsVarsOverrides)) {
			_, inVars := s.Vars[k]
			_, inResourceIdVars := s.ResourceIdVars[k]
			if (inVars || inResourceIdVars) && !isUsed(k) {
				es = append(es, fmt.Errorf("unused variable %q in 'oics_vars_overrides' for sample %q of resource %q", k, s.Name, rName))
			}
		}
	}
	if !s.ExcludeTest {
		active := s.TestSteps()
		for i := 1; i < len(active); i++ {
			prev, curr := active[i-1], active[i]
			if !prev.hclLoaded || !curr.hclLoaded || len(prev.templateErrs) > 0 || len(curr.templateErrs) > 0 {
				continue
			}
			if prev.TestHCLText == curr.TestHCLText &&
				maps.Equal(prev.TestContextVars, curr.TestContextVars) &&
				maps.Equal(prev.TestEnvVars, curr.TestEnvVars) {
				es = append(es, fmt.Errorf(
					"consecutive active test steps %d (%q) and %d (%q) in sample %q of resource %q render identical Terraform config and context; remove the duplicate step or set min_version on stage-specific steps",
					i-1, prev.Name, i, curr.Name, s.Name, rName,
				))
			}
		}
	}

	return es
}

func (s *Sample) ValidateExternalProviders() (es []error) {
	// Official providers supported by HashiCorp
	// https://registry.terraform.io/search/providers?namespace=hashicorp&tier=official
	HASHICORP_PROVIDERS := []string{"aws", "random", "null", "template", "azurerm", "kubernetes", "local",
		"external", "time", "vault", "archive", "tls", "helm", "azuread", "http", "cloudinit", "tfe", "dns",
		"consul", "vsphere", "nomad", "awscc", "googleworkspace", "hcp", "boundary", "ad", "azurestack", "opc",
		"oraclepaas", "hcs", "salesforce"}

	var unallowedProviders []string
	for _, p := range s.ExternalProviders {
		if !slices.Contains(HASHICORP_PROVIDERS, p) {
			unallowedProviders = append(unallowedProviders, p)
		}
	}

	if len(unallowedProviders) > 0 {
		es = append(es, fmt.Errorf("providers %#v are not allowed. Only providers published by HashiCorp are allowed.", unallowedProviders))
	}

	return es
}
