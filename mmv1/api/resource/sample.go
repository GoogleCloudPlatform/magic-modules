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
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

var (
	sequentialTestGroupRegexp  = regexp.MustCompile(`^[A-Z][a-zA-Z0-9]*$`)
	sequentialSampleNameRegexp = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)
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

	// Optional UpperCamelCase key grouping generated sample tests into a
	// product-level sequential test runner (`TestAcc<Product><Group>`).
	// Samples sharing the same key across one or more resources in the same product
	// execute sequentially relative to one another; ungrouped samples and distinct
	// groups continue to run in parallel.
	SequentialTestGroup string `yaml:"sequential_test_group,omitempty"`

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

	// Steps
	Steps []*Step

	// The version name provided by the user through CI
	TargetVersionName string `yaml:"-"`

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

	configPathChecked bool    `yaml:"-"`
	configPathErrs    []error `yaml:"-"`
}

func (s *Sample) TestSampleSlug(productName, resourceName string) string {
	ret := fmt.Sprintf("%s%s_%sExample", productName, resourceName, google.Camelize(s.Name, "lower"))
	return ret
}

// SequentialGroupTestName returns the exported Go test function name for a
// product-level sequential test group runner.
func SequentialGroupTestName(productName, groupKey string) string {
	return fmt.Sprintf("TestAcc%s%s", productName, groupKey)
}

// SequentialSubtestName returns the subtest map key for this sample within its
// sequential test group runner.
func (s *Sample) SequentialSubtestName(resourceName string) string {
	return fmt.Sprintf("%s_%sExample", resourceName, google.Camelize(s.Name, "lower"))
}

// SequentialTestFuncName returns the unexported per-sample test helper function
// name emitted in the resource's generated test file when this sample belongs
// to a sequential test group.
func (s *Sample) SequentialTestFuncName(productName, resourceName string) string {
	return fmt.Sprintf("testAcc%sTest", s.TestSampleSlug(productName, resourceName))
}

// SequentialFullTestName returns the full `go test` subtest path
// (`TestAcc<Product><Group>/<Resource>_<sample>Example`) for a
// grouped sample, or "" if s.SequentialTestGroup is empty.
func (s *Sample) SequentialFullTestName(productName, resourceName string) string {
	if s.SequentialTestGroup == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", SequentialGroupTestName(productName, s.SequentialTestGroup), s.SequentialSubtestName(resourceName))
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
	if s.SequentialTestGroup != "" {
		if !sequentialTestGroupRegexp.MatchString(s.SequentialTestGroup) {
			es = append(es, fmt.Errorf("invalid `sequential_test_group` %q for sample %q of resource %q: must be UpperCamelCase matching %s", s.SequentialTestGroup, s.Name, rName, sequentialTestGroupRegexp.String()))
		}
		if s.Name != "" && !sequentialSampleNameRegexp.MatchString(s.Name) {
			es = append(es, fmt.Errorf("invalid `name` %q for sample in `sequential_test_group` %q of resource %q: must match %s", s.Name, s.SequentialTestGroup, rName, sequentialSampleNameRegexp.String()))
		}
	}
	for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
		if _, exists := s.ResourceIdVars[k]; exists {
			es = append(es, fmt.Errorf("variable key '%s' cannot exist in both 'vars' and 'resource_id_vars' for sample '%s' of resource '%s'", k, s.Name, rName))
		}
	}
	es = append(es, s.ValidateExternalProviders()...)
	es = append(es, s.configPathErrs...)

	// TestSampleSetUp skips samples and steps above TargetVersionName (e.g.
	// min_version: beta during GA builds), and unit tests may call Validate
	// directly without loading templates; only check sample-level unused
	// variables when every step's template has been loaded (hclLoaded) so
	// variables consumed solely by skipped version-gated steps are not flagged.
	allLoaded := len(s.Steps) > 0
	usedOrReferenced := make(map[string]bool)
	for _, step := range s.Steps {
		es = append(es, step.Validate(rName, s.Name)...)
		if !step.hclLoaded {
			allLoaded = false
			continue
		}
		for k := range step.usedPlaceholders() {
			usedOrReferenced[k] = true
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

	return es
}

func defaultSampleConfigPath(packageName, name string) string {
	return fmt.Sprintf("templates/terraform/samples/services/%s/%s.tf.tmpl", packageName, name)
}

// CheckRedundantConfigPaths inspects sample- and step-level config_path values
// before TestSampleSetUp mutates them via inheritance and defaulting, recording
// validation errors surfaced by Sample.Validate.
func (s *Sample) CheckRedundantConfigPaths(packageName, rName string) {
	if s.configPathChecked {
		return
	}
	s.configPathChecked = true

	hasPkg := packageName != "" && packageName != "." && packageName != "/"
	sampleName := strings.TrimSpace(s.Name)
	sampleConfigRaw := strings.TrimSpace(s.ConfigPath)
	hasSampleConfig := sampleConfigRaw != ""
	sampleConfigClean := ""
	if hasSampleConfig {
		sampleConfigClean = path.Clean(sampleConfigRaw)
	}

	// Sample-level config_path is redundant when it matches the default path for
	// sample.name and no step inheriting it has a different effective name.
	sampleConfigRedundant := false
	if hasSampleConfig && hasPkg && sampleName != "" && sampleConfigClean == defaultSampleConfigPath(packageName, sampleName) {
		neededForRenamedStep := false
		for _, st := range s.Steps {
			stepName := strings.TrimSpace(st.Name)
			if stepName == "" {
				stepName = sampleName
			}
			if strings.TrimSpace(st.ConfigPath) == "" && stepName != sampleName {
				neededForRenamedStep = true
				break
			}
		}
		if !neededForRenamedStep {
			sampleConfigRedundant = true
			s.configPathErrs = append(s.configPathErrs, fmt.Errorf(
				"redundant `config_path` %q for sample %q of resource %q; omit `config_path` when it matches the default template path (unnamed steps inherit `sample.name`)",
				sampleConfigRaw, s.Name, rName,
			))
		}
	}

	for _, st := range s.Steps {
		stepConfigRaw := strings.TrimSpace(st.ConfigPath)
		if stepConfigRaw == "" {
			continue
		}
		stepConfigClean := path.Clean(stepConfigRaw)
		stepName := strings.TrimSpace(st.Name)
		if stepName == "" {
			stepName = sampleName
		}

		if !hasSampleConfig {
			if hasPkg && stepName != "" && stepConfigClean == defaultSampleConfigPath(packageName, stepName) {
				s.configPathErrs = append(s.configPathErrs, fmt.Errorf(
					"redundant `config_path` %q for step %q in sample %q of resource %q; omit `config_path` when it matches the default template path",
					stepConfigRaw, st.Name, s.Name, rName,
				))
			}
			continue
		}

		if stepConfigClean == sampleConfigClean {
			if !sampleConfigRedundant {
				s.configPathErrs = append(s.configPathErrs, fmt.Errorf(
					"redundant `config_path` %q for step %q in sample %q of resource %q; steps inherit `config_path` from the parent sample",
					stepConfigRaw, st.Name, s.Name, rName,
				))
			} else if hasPkg && stepName != "" && stepConfigClean == defaultSampleConfigPath(packageName, stepName) {
				s.configPathErrs = append(s.configPathErrs, fmt.Errorf(
					"redundant `config_path` %q for step %q in sample %q of resource %q; omit `config_path` when it matches the default template path",
					stepConfigRaw, st.Name, s.Name, rName,
				))
			}
		}
	}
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
