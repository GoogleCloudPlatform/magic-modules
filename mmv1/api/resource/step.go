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
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template" // NOLINT
	"text/template/parse"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"

	"gopkg.in/yaml.v3"
)

const nullVarSentinel = "\x00NULL\x00"
const OmitLineSentinel = "__MMV1_OMIT_LINE__"

var omitAttrLineRegexp = regexp.MustCompile(
	`(?m)^[ \t]*(?:[a-zA-Z0-9_.-]+|"[^"\r\n]+")[ \t]*=[^\r\n]*` + regexp.QuoteMeta(OmitLineSentinel) + `[^\r\n]*(?:\r?\n|$)`,
)

type renderMode int

const (
	renderModeTest renderMode = iota
	renderModeDoc
	renderModeOiCS
)

var nullVarLineRegexp = regexp.MustCompile(`(?m)^[ \t]*[a-zA-Z0-9_-]+[ \t]*=[ \t]*"?` + regexp.QuoteMeta(nullVarSentinel) + `"?[ \t]*\r?\n`)

func replaceNullVarSentinels(hcl string) string {
	hcl = nullVarLineRegexp.ReplaceAllString(hcl, "")
	hcl = strings.ReplaceAll(hcl, `"`+nullVarSentinel+`"`, "null")
	hcl = strings.ReplaceAll(hcl, nullVarSentinel, "null")
	return hcl
}

var hclResourceRegexp = regexp.MustCompile(`(?:resource|data|list|ephemeral) "(?P<resource>google_[^"]+)"`)

// Regular expressions used when rendering sample/step HCL. Compiled once at
// init as they are applied to every step of every sample, several times each.
var (
	trailingBlankLineRegexp = regexp.MustCompile(`\n\n$`)
	regionTagLineRegexp     = regexp.MustCompile(`# \[[a-zA-Z_ ]+\]\n`)
	regionTagTrailingRegexp = regexp.MustCompile(`\n# \[[a-zA-Z_ ]+\]`)
	testPlaceholderRegexp   = regexp.MustCompile(`%\{([^{}]+)\}`)
)

type Step struct {
	Name string `yaml:"name,omitempty"`

	// The path to this step's Terraform config.
	// Defaults to `templates/terraform/samples/{{service}}/{{name}}.tf.erb`
	ConfigPath string `yaml:"config_path,omitempty"`

	// ResourceIdVars is a Hash from template variable names to output variable names.
	// It is used for values that must be unique across test runs (e.g., resource names).
	// In generated tests, the value will be prefixed (e.g., "tf-test-") and have a
	// random suffix appended. In documentation, the value is used verbatim.
	ResourceIdVars map[string]string `yaml:"resource_id_vars,omitempty"`

	// Vars is a Hash from template variable names to output variable names.
	// It is used for values that should be inserted into the template as literal,
	// unmodified strings (e.g., labels, descriptions, or other non-identifier fields).
	// These values are used verbatim in both generated tests and documentation.
	// A value of `null` (or `~` / `"null"`) sets the test context variable to `nil`
	// and omits the attribute line (or renders unquoted HCL `null` when inline) in
	// documentation and OiCS configs.
	Vars StepVars `yaml:"vars,omitempty"`

	// Some variables need to hold special values during tests, and cannot
	// be inferred by Open in Cloud Shell.  For instance, org_id
	// needs to be the correct value during integration tests, or else
	// org tests cannot pass. Other examples include an existing project_id,
	// a zone, a service account name, etc.
	//
	// test_env_vars is a Hash from template variable names to one of the
	// following symbols:
	//  - PROJECT_NAME
	//  - CREDENTIALS
	//  - REGION
	//  - ORG_ID
	//  - ORG_TARGET
	//  - BILLING_ACCT
	//  - MASTER_BILLING_ACCT
	//  - SERVICE_ACCT
	//  - CUST_ID
	//  - IDENTITY_USER
	//  - CHRONICLE_ID
	//  - VMWAREENGINE_PROJECT
	//  - ORG_UNIT_ID
	// This list corresponds to the `get*FromEnv` methods in provider_test.go.
	TestEnvVars map[string]string `yaml:"test_env_vars,omitempty"`

	// Hash to provider custom override values for generating test config
	// If field my-var is set in this hash, it will replace vars[my-var] in
	// tests. i.e. if vars["network"] = "my-vpc", without override:
	//   - doc config will have `network = "my-vpc"`
	//   - tests config will have `"network = my-vpc%{random_suffix}"`
	//     with context
	//       map[string]interface{}{
	//         "random_suffix": acctest.RandString()
	//       }
	//
	// If test_vars_overrides["network"] = "nameOfVpc()"
	//   - doc config will have `network = "my-vpc"`
	//   - tests will replace with `"network = %{network}"` with context
	//       map[string]interface{}{
	//         "network": nameOfVpc
	//         ...
	//       }
	// NOTE: Keys in TestVarsOverrides will apply to a matching key in EITHER Vars or ResourceIdVars.
	TestVarsOverrides map[string]string `yaml:"test_vars_overrides,omitempty"`

	// Hash to provider custom override values for generating oics config
	// See test_vars_overrides for more details
	// NOTE: Keys in OicsVarsOverrides will apply to a matching key in EITHER Vars or ResourceIdVars for OiCS generation.
	OicsVarsOverrides map[string]string `yaml:"oics_vars_overrides,omitempty"`

	// The version name of the test step's version if it's different than the
	// test version, eg. `beta`
	MinVersion string `yaml:"min_version,omitempty"`

	// Extra properties to ignore read on during import.
	// These properties will likely be custom code.
	IgnoreReadExtra []string `yaml:"ignore_read_extra,omitempty"`

	// Whether to skip import tests for this test step
	ExcludeImportTest bool `yaml:"exclude_import_test,omitempty"`

	// Whether to generate docs for this test step (override sample's exclude_basic_doc)
	IncludeStepDoc bool `yaml:"include_step_doc,omitempty"`

	// Lifecycle helpers for shared exhaustive sample templates
	Modify bool     `yaml:"modify,omitempty"`
	Omit   []string `yaml:"omit,omitempty"`
	Keep   []string `yaml:"keep,omitempty"`

	DocumentationHCLText       string            `yaml:"-"`
	TestHCLText                string            `yaml:"-"`
	IamHCLText                 string            `yaml:"-"`
	OicsHCLText                string            `yaml:"-"`
	PrimaryResourceId          string            `yaml:"-"`
	TestContextVars            map[string]string `yaml:"-"`
	StepSlug                   string            `yaml:"-"`
	TargetVersionName          string            `yaml:"-"`
	EffectiveDocVersion        string            `yaml:"-"`
	sampleOmit                 []string          `yaml:"-"`
	sampleKeep                 []string          `yaml:"-"`
	knownTemplateTags          map[string]bool   `yaml:"-"`
	inheritedVars              map[string]bool   `yaml:"-"`
	inheritedResourceIdVars    map[string]bool   `yaml:"-"`
	inheritedTestEnvVars       map[string]bool   `yaml:"-"`
	inheritedTestVarsOverrides map[string]bool   `yaml:"-"`
	inheritedOicsVarsOverrides map[string]bool   `yaml:"-"`
	rawTemplateContent         string            `yaml:"-"`
	templateErrs               []error           `yaml:"-"`
	hclLoaded                  bool
	mode                       renderMode `yaml:"-"`
}

// StepVars is a map of template variable names to string values that preserves
// explicit YAML null scalars (`field: null` or `field: ~`) as `"null"` rather
// than decoding them as empty strings (`""`).
type StepVars map[string]string

func (v *StepVars) UnmarshalYAML(value *yaml.Node) error {
	var raw map[string]*string
	if err := value.Decode(&raw); err != nil {
		return err
	}
	if raw == nil {
		*v = nil
		return nil
	}
	out := make(StepVars, len(raw))
	for k, val := range raw {
		if val == nil {
			out[k] = "null"
		} else {
			out[k] = *val
		}
	}
	*v = out
	return nil
}

func (s *Step) TestStepSlug(productName, resourceName string) string {
	slug := s.StepSlug
	if slug == "" {
		slug = s.Name
	}
	return fmt.Sprintf("%s%s_%sExample", productName, resourceName, google.Camelize(slug, "lower"))
}

// TestDependencies returns a map of service names to import aliases that are required
// by this step.
func (s *Step) TestDependencies(resourcePrefixPkgMap map[string]string) map[string]string {
	deps := map[string]string{}
	for _, val := range s.TestContextVars {
		if strings.HasPrefix(val, "compute.") {
			deps["services/compute"] = ""
		}
		if strings.HasPrefix(val, "container.") {
			deps["services/container"] = ""
		}
		if strings.HasPrefix(val, "kms.") {
			deps["services/kms"] = ""
		}
		if strings.HasPrefix(val, "resourcemanager.") {
			deps["services/resourcemanager"] = ""
		}
		if strings.HasPrefix(val, "servicenetworking.") {
			deps["services/servicenetworking"] = ""
		}
		if strings.HasPrefix(val, "tags.") {
			deps["services/tags"] = ""
		}
	}
	matches := hclResourceRegexp.FindAllStringSubmatch(s.TestHCLText, -1)
	resources := map[string]struct{}{}
	for _, m := range matches {
		resources[m[1]] = struct{}{}
	}

	for r, _ := range resources {
		longestPrefix := ""
		for prefix, _ := range resourcePrefixPkgMap {
			if strings.HasPrefix(r, prefix) && len(prefix) > len(longestPrefix) {
				longestPrefix = prefix
			}
		}
		if longestPrefix != "" {
			pkg := resourcePrefixPkgMap[longestPrefix]
			if _, ok := deps[pkg]; !ok {
				deps[pkg] = "_"
			}
		}
	}
	return deps
}

func mergeStringMapWithInherited(sampleMap, stepMap map[string]string) (map[string]string, map[string]bool) {
	if len(sampleMap) == 0 {
		return stepMap, nil
	}
	merged := make(map[string]string, len(sampleMap)+len(stepMap))
	inherited := make(map[string]bool)
	for k, v := range sampleMap {
		merged[k] = v
		if _, inStep := stepMap[k]; !inStep {
			inherited[k] = true
		}
	}
	for k, v := range stepMap {
		merged[k] = v
	}
	return merged, inherited
}

// InheritFromSample merges sample-level defaults into s without overwriting
// keys explicitly specified on s.
func (s *Step) InheritFromSample(sample *Sample) {
	if s.ConfigPath == "" && sample.ConfigPath != "" {
		s.ConfigPath = sample.ConfigPath
	}
	s.ResourceIdVars, s.inheritedResourceIdVars = mergeStringMapWithInherited(sample.ResourceIdVars, s.ResourceIdVars)
	if len(sample.Vars) > 0 {
		merged := make(StepVars, len(sample.Vars)+len(s.Vars))
		inherited := make(map[string]bool)
		for k, v := range sample.Vars {
			merged[k] = v
			if _, inStep := s.Vars[k]; !inStep {
				inherited[k] = true
			}
		}
		for k, v := range s.Vars {
			merged[k] = v
		}
		s.Vars = merged
		s.inheritedVars = inherited
	}
	s.TestEnvVars, s.inheritedTestEnvVars = mergeStringMapWithInherited(sample.TestEnvVars, s.TestEnvVars)
	s.TestVarsOverrides, s.inheritedTestVarsOverrides = mergeStringMapWithInherited(sample.TestVarsOverrides, s.TestVarsOverrides)
	s.OicsVarsOverrides, s.inheritedOicsVarsOverrides = mergeStringMapWithInherited(sample.OicsVarsOverrides, s.OicsVarsOverrides)
	if len(sample.IgnoreReadExtra) > 0 {
		combined := make([]string, 0, len(sample.IgnoreReadExtra)+len(s.IgnoreReadExtra))
		for _, item := range sample.IgnoreReadExtra {
			if !slices.Contains(combined, item) {
				combined = append(combined, item)
			}
		}
		for _, item := range s.IgnoreReadExtra {
			if !slices.Contains(combined, item) {
				combined = append(combined, item)
			}
		}
		s.IgnoreReadExtra = combined
	}
	s.sampleOmit = sample.Omit
	s.sampleKeep = sample.Keep
}

func isValidTagName(tag string) bool {
	if tag == "" || tag == "*" || strings.HasPrefix(tag, ".") || strings.HasSuffix(tag, ".") || strings.Contains(tag, "..") {
		return false
	}
	for _, r := range tag {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func matchesAnyTag(pattern string, tags map[string]bool) bool {
	if tags[pattern] {
		return true
	}
	prefix := pattern + "."
	for t := range tags {
		if strings.HasPrefix(t, prefix) {
			return true
		}
	}
	return false
}

// maxMatchSpec returns -1 if no pattern matches u, 0 for "*", and segment count (>=1)
// for exact or dotted-prefix match (p == u || strings.HasPrefix(u, p+".")).
func maxMatchSpec(u string, patterns []string) int {
	best := -1
	for _, p := range patterns {
		if p == "*" {
			if best < 0 {
				best = 0
			}
		} else if p == u || strings.HasPrefix(u, p+".") {
			if spec := strings.Count(p, ".") + 1; spec > best {
				best = spec
			}
		}
	}
	return best
}

// evalLevel returns (decided, keep). Within one level, higher specificity wins,
// and keep wins ties (keepSpec >= omitSpec).
func evalLevel(u string, omit, keep []string) (bool, bool) {
	oSpec := maxMatchSpec(u, omit)
	kSpec := maxMatchSpec(u, keep)
	if oSpec < 0 && kSpec < 0 {
		return false, false
	}
	return true, kSpec >= oSpec
}

func (s *Step) evalDirect(u string) bool {
	if decided, keep := evalLevel(u, s.Omit, s.Keep); decided {
		return keep
	}
	if decided, keep := evalLevel(u, s.sampleOmit, s.sampleKeep); decided {
		return keep
	}
	return true
}

func (s *Step) Has(tag string) (bool, error) {
	if !isValidTagName(tag) {
		return false, fmt.Errorf("invalid tag name %q", tag)
	}
	if s.evalDirect(tag) {
		return true, nil
	}
	prefix := tag + "."
	if s.knownTemplateTags != nil {
		for t := range s.knownTemplateTags {
			if strings.HasPrefix(t, prefix) && s.evalDirect(t) {
				return true, nil
			}
		}
		return false, nil
	}
	for _, patterns := range [][]string{s.Keep, s.sampleKeep} {
		for _, p := range patterns {
			if strings.HasPrefix(p, prefix) && s.evalDirect(p) {
				return true, nil
			}
		}
	}
	return false, nil
}

func formatTemplateVal(v any) string {
	if v == nil {
		return "null"
	}
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	if str, ok := v.(string); ok {
		return str
	}
	return fmt.Sprintf("%v", v)
}

func (s *Step) Val(v1, v2 any) string {
	if s.Modify {
		return formatTemplateVal(v2)
	}
	return formatTemplateVal(v1)
}

func (s *Step) Opt(tag string, vals ...any) (string, error) {
	if len(vals) < 1 || len(vals) > 2 {
		return "", fmt.Errorf("$.Opt(%q) expects 1 or 2 values, got %d", tag, len(vals))
	}
	has, err := s.Has(tag)
	if err != nil {
		return "", err
	}
	if !has {
		return OmitLineSentinel, nil
	}
	if s.Modify && len(vals) == 2 {
		return formatTemplateVal(vals[1]), nil
	}
	return formatTemplateVal(vals[0]), nil
}

func (s *Step) stripOmittedLines(hcl string) string {
	hcl = omitAttrLineRegexp.ReplaceAllString(hcl, "")
	if strings.Contains(hcl, OmitLineSentinel) && len(s.templateErrs) == 0 {
		s.templateErrs = append(s.templateErrs, fmt.Errorf(
			"$.Opt sentinel in %s must appear on a single-line 'attr = ...' assignment; wrap multi-line blocks in {{- if $.Has \"tag\" }}",
			s.ConfigPath,
		))
	}
	return hcl
}

// PruneUnusedInheritedVars drops sample-inherited variables that did not
// survive into s.TestHCLText or s.IamHCLText from s.TestContextVars so steps
// with omitted branches do not emit dead context entries.
func (s *Step) PruneUnusedInheritedVars() {
	if !s.hclLoaded {
		return
	}
	used := s.usedPlaceholders()
	for k := range s.inheritedVars {
		if !used[k] && !s.inheritedTestVarsOverrides[k] {
			if _, explicitOverride := s.TestVarsOverrides[k]; !explicitOverride {
				delete(s.TestContextVars, k)
			}
		}
	}
	for k := range s.inheritedResourceIdVars {
		if !used[k] && !s.inheritedTestVarsOverrides[k] {
			if _, explicitOverride := s.TestVarsOverrides[k]; !explicitOverride {
				delete(s.TestContextVars, k)
			}
		}
	}
	for k := range s.inheritedTestVarsOverrides {
		if !used[k] {
			delete(s.TestContextVars, k)
		}
	}
}

func (s *Step) templateRefsVarKey(k string) bool {
	if s.rawTemplateContent == "" {
		return false
	}
	return strings.Contains(s.rawTemplateContent, `"`+k+`"`) || strings.Contains(s.rawTemplateContent, `.`+k)
}

func (s *Step) VersionAtLeast(minVer string) (bool, error) {
	minIdx := slices.Index(product.ORDER, minVer)
	if minVer == "" || minIdx < 0 {
		return false, fmt.Errorf("invalid version %q in $.VersionAtLeast (valid: %v)", minVer, product.ORDER)
	}
	cmpVer := s.TargetVersionName
	if s.mode == renderModeDoc || s.mode == renderModeOiCS {
		cmpVer = s.EffectiveDocVersion
	}
	if cmpVer == "" {
		cmpVer = "ga"
	}
	return slices.Index(product.ORDER, cmpVer) >= minIdx, nil
}

func stepReceiverMethod(node parse.Node) (string, bool) {
	switch n := node.(type) {
	case *parse.VariableNode:
		if len(n.Ident) == 2 && n.Ident[0] == "$" {
			return n.Ident[1], true
		}
	case *parse.FieldNode:
		if len(n.Ident) == 1 {
			return n.Ident[0], true
		}
	case *parse.ChainNode:
		if len(n.Field) == 1 {
			return n.Field[0], true
		}
	}
	return "", false
}

func (s *Step) collectAndValidateTemplateAST(tmpl *template.Template) error {
	tags := make(map[string]bool)
	visitedTemplates := make(map[string]bool)
	var astErrs []error

	var walk func(node parse.Node)
	walk = func(node parse.Node) {
		if node == nil {
			return
		}
		switch n := node.(type) {
		case *parse.ListNode:
			if n == nil {
				return
			}
			for _, child := range n.Nodes {
				walk(child)
			}
		case *parse.ActionNode:
			if n != nil {
				walk(n.Pipe)
			}
		case *parse.IfNode:
			if n != nil {
				walk(n.Pipe)
				walk(n.List)
				walk(n.ElseList)
			}
		case *parse.WithNode:
			if n != nil {
				walk(n.Pipe)
				walk(n.List)
				walk(n.ElseList)
			}
		case *parse.RangeNode:
			if n != nil {
				walk(n.Pipe)
				walk(n.List)
				walk(n.ElseList)
			}
		case *parse.TemplateNode:
			if n != nil {
				walk(n.Pipe)
				if !visitedTemplates[n.Name] {
					visitedTemplates[n.Name] = true
					if sub := tmpl.Lookup(n.Name); sub != nil && sub.Tree != nil {
						walk(sub.Tree.Root)
					}
				}
			}
		case *parse.ChainNode:
			if n != nil {
				walk(n.Node)
			}
		case *parse.PipeNode:
			if n == nil {
				return
			}
			for cmdIdx, cmd := range n.Cmds {
				if cmd == nil || len(cmd.Args) == 0 {
					continue
				}
				if method, ok := stepReceiverMethod(cmd.Args[0]); ok {
					effectiveArgs := len(cmd.Args) - 1
					if cmdIdx > 0 {
						effectiveArgs++
					}
					switch method {
					case "Has":
						if effectiveArgs != 1 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Has expects 1 argument, got %d", s.ConfigPath, effectiveArgs))
						} else if len(cmd.Args) < 2 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Has tag argument must be a string literal", s.ConfigPath))
						} else if strNode, ok := cmd.Args[1].(*parse.StringNode); !ok {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Has tag argument must be a string literal", s.ConfigPath))
						} else if !isValidTagName(strNode.Text) {
							astErrs = append(astErrs, fmt.Errorf("in %s: invalid tag name %q in $.Has", s.ConfigPath, strNode.Text))
						} else {
							tags[strNode.Text] = true
						}
					case "Opt":
						if effectiveArgs < 2 || effectiveArgs > 3 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Opt expects a tag and 1 or 2 values, got %d arguments", s.ConfigPath, effectiveArgs))
						} else if len(cmd.Args) < 2 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Opt tag argument must be a string literal", s.ConfigPath))
						} else if strNode, ok := cmd.Args[1].(*parse.StringNode); !ok {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Opt tag argument must be a string literal", s.ConfigPath))
						} else if !isValidTagName(strNode.Text) {
							astErrs = append(astErrs, fmt.Errorf("in %s: invalid tag name %q in $.Opt", s.ConfigPath, strNode.Text))
						} else {
							tags[strNode.Text] = true
						}
					case "Val":
						if effectiveArgs != 2 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.Val expects 2 arguments, got %d", s.ConfigPath, effectiveArgs))
						}
					case "VersionAtLeast":
						if effectiveArgs != 1 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.VersionAtLeast expects 1 argument, got %d", s.ConfigPath, effectiveArgs))
						} else if len(cmd.Args) < 2 {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.VersionAtLeast argument must be a string literal", s.ConfigPath))
						} else if strNode, ok := cmd.Args[1].(*parse.StringNode); !ok {
							astErrs = append(astErrs, fmt.Errorf("in %s: $.VersionAtLeast argument must be a string literal", s.ConfigPath))
						} else if strNode.Text == "" || !slices.Contains(product.ORDER, strNode.Text) {
							astErrs = append(astErrs, fmt.Errorf("in %s: invalid version %q in $.VersionAtLeast (valid: %v)", s.ConfigPath, strNode.Text, product.ORDER))
						}
					}
				}
				for _, arg := range cmd.Args {
					walk(arg)
				}
			}
		}
	}

	if tmpl != nil && tmpl.Tree != nil {
		visitedTemplates[tmpl.Name()] = true
		walk(tmpl.Tree.Root)
	}
	s.knownTemplateTags = tags
	return errors.Join(astErrs...)
}

func (s *Step) usedPlaceholders() map[string]bool {
	used := make(map[string]bool)
	for _, match := range testPlaceholderRegexp.FindAllStringSubmatch(s.TestHCLText, -1) {
		used[match[1]] = true
	}
	for _, match := range testPlaceholderRegexp.FindAllStringSubmatch(s.IamHCLText, -1) {
		used[match[1]] = true
	}
	return used
}

func isQuoteWrapped(value string) bool {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) < 2 {
		return false
	}
	quote := trimmed[0]
	if (quote != '"' && quote != '\'') || trimmed[len(trimmed)-1] != quote {
		return false
	}
	inner := trimmed[1 : len(trimmed)-1]
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' {
			if i+1 >= len(inner) {
				return false
			}
			i++
			continue
		}
		if inner[i] == quote {
			return false
		}
	}
	return true
}

func (s *Step) Validate(rName, sName string) (es []error) {
	for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
		if _, exists := s.ResourceIdVars[k]; exists {
			es = append(es, fmt.Errorf("variable key '%s' cannot exist in both 'vars' and 'resource_id_vars' for step '%s' in sample '%s' of resource '%s'", k, s.Name, sName, rName))
		}
	}
	if s.Name == "" && sName == "" {
		es = append(es, fmt.Errorf("missing `name` for one step in test sample %s in resource %s", sName, rName))
	}
	for _, p := range s.Omit {
		if p != "*" && !isValidTagName(p) {
			es = append(es, fmt.Errorf("invalid tag pattern %q in 'omit' for step %q in sample %q of resource %q", p, s.Name, sName, rName))
		}
	}
	for _, p := range s.Keep {
		if p != "*" && !isValidTagName(p) {
			es = append(es, fmt.Errorf("invalid tag pattern %q in 'keep' for step %q in sample %q of resource %q", p, s.Name, sName, rName))
		}
	}
	es = append(es, s.templateErrs...)

	for _, check := range []struct {
		field string
		vals  map[string]string
	}{
		{field: "vars", vals: s.Vars},
		{field: "resource_id_vars", vals: s.ResourceIdVars},
		{field: "oics_vars_overrides", vals: s.OicsVarsOverrides},
	} {
		for _, k := range slices.Sorted(maps.Keys(check.vals)) {
			if v := check.vals[k]; isQuoteWrapped(v) {
				es = append(es, fmt.Errorf("variable %q in '%s' has quote-wrapped value %q for step %q in sample %q of resource %q; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes", k, check.field, v, s.Name, sName, rName))
			}
		}
	}

	for _, k := range slices.Sorted(maps.Keys(s.OicsVarsOverrides)) {
		_, inVars := s.Vars[k]
		_, inResourceIdVars := s.ResourceIdVars[k]
		if !inVars && !inResourceIdVars {
			es = append(es, fmt.Errorf("unused variable %q in 'oics_vars_overrides' (not defined in 'vars' or 'resource_id_vars') for step %q in sample %q of resource %q", k, s.Name, sName, rName))
		}
	}

	// TestSampleSetUp skips steps above TargetVersionName (e.g. min_version: beta
	// during GA builds), whereas Validate runs on all steps; skip unloaded steps.
	if s.hclLoaded {
		for _, p := range s.Omit {
			if p != "*" && isValidTagName(p) && !matchesAnyTag(p, s.knownTemplateTags) {
				es = append(es, fmt.Errorf("unknown tag %q in 'omit' for step %q in sample %q of resource %q (known tags in %s: %v)", p, s.Name, sName, rName, s.ConfigPath, slices.Sorted(maps.Keys(s.knownTemplateTags))))
			}
		}
		for _, p := range s.Keep {
			if p != "*" && isValidTagName(p) && !matchesAnyTag(p, s.knownTemplateTags) {
				es = append(es, fmt.Errorf("unknown tag %q in 'keep' for step %q in sample %q of resource %q (known tags in %s: %v)", p, s.Name, sName, rName, s.ConfigPath, slices.Sorted(maps.Keys(s.knownTemplateTags))))
			}
		}
		used := s.usedPlaceholders()
		for _, k := range slices.Sorted(maps.Keys(s.Vars)) {
			if !used[k] && !s.inheritedVars[k] {
				es = append(es, fmt.Errorf("unused variable %q in 'vars' for step %q in sample %q of resource %q", k, s.Name, sName, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.ResourceIdVars)) {
			if !used[k] && !s.inheritedResourceIdVars[k] {
				es = append(es, fmt.Errorf("unused variable %q in 'resource_id_vars' for step %q in sample %q of resource %q", k, s.Name, sName, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.TestEnvVars)) {
			if !used[k] && !s.inheritedTestEnvVars[k] {
				es = append(es, fmt.Errorf("unused variable %q in 'test_env_vars' for step %q in sample %q of resource %q", k, s.Name, sName, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.TestVarsOverrides)) {
			if !used[k] && !s.inheritedTestVarsOverrides[k] {
				es = append(es, fmt.Errorf("unused variable %q in 'test_vars_overrides' for step %q in sample %q of resource %q", k, s.Name, sName, rName))
			}
		}
		for _, k := range slices.Sorted(maps.Keys(s.OicsVarsOverrides)) {
			_, inVars := s.Vars[k]
			_, inResourceIdVars := s.ResourceIdVars[k]
			if (inVars || inResourceIdVars) && !used[k] && !s.inheritedOicsVarsOverrides[k] {
				es = append(es, fmt.Errorf("unused variable %q in 'oics_vars_overrides' for step %q in sample %q of resource %q", k, s.Name, sName, rName))
			}
		}
	}

	return es
}

// Executes step configuration templates for documentation and tests
func (s *Step) SetHCLText(sysfs fs.FS) {
	originalResourceIdVars := s.ResourceIdVars
	originalVars := s.Vars
	originalTestEnvVars := s.TestEnvVars
	docTestEnvVars := make(map[string]string)
	docs_defaults := map[string]string{
		"PROJECT_NAME":         "my-project-name",
		"PROJECT_NUMBER":       "1111111111111",
		"CREDENTIALS":          "my/credentials/filename.json",
		"REGION":               "us-west1",
		"ORG_ID":               "123456789",
		"ORG_DOMAIN":           "example.com",
		"ORG_TARGET":           "123456789",
		"BILLING_ACCT":         "000000-0000000-0000000-000000",
		"MASTER_BILLING_ACCT":  "000000-0000000-0000000-000000",
		"SERVICE_ACCT":         "my@service-account.com",
		"CUST_ID":              "A01b123xz",
		"IDENTITY_USER":        "cloud_identity_user",
		"PAP_DESCRIPTION":      "description",
		"CHRONICLE_ID":         "00000000-0000-0000-0000-000000000000",
		"VMWAREENGINE_PROJECT": "my-vmwareengine-project",
		"ORG_UNIT_ID":          "03abcxyz",
	}

	// Apply doc defaults to test_env_vars from YAML
	for key := range s.TestEnvVars {
		docTestEnvVars[key] = docs_defaults[s.TestEnvVars[key]]
	}
	docVars := make(map[string]string, len(originalVars))
	for key, value := range originalVars {
		if value == "null" {
			docVars[key] = nullVarSentinel
		} else {
			docVars[key] = value
		}
	}
	s.Vars = docVars
	s.TestEnvVars = docTestEnvVars
	s.mode = renderModeDoc
	docHCL, err := s.ExecuteTemplate(sysfs)
	if err != nil {
		s.templateErrs = append(s.templateErrs, err)
		s.ResourceIdVars = originalResourceIdVars
		s.Vars = originalVars
		s.TestEnvVars = originalTestEnvVars
		return
	}
	docHCL = s.stripOmittedLines(docHCL)
	s.DocumentationHCLText = replaceNullVarSentinels(docHCL)
	s.DocumentationHCLText = trailingBlankLineRegexp.ReplaceAllString(s.DocumentationHCLText, "\n")

	// Remove region tags
	re1 := regionTagLineRegexp
	re2 := regionTagTrailingRegexp
	s.DocumentationHCLText = re1.ReplaceAllString(s.DocumentationHCLText, "")
	s.DocumentationHCLText = re2.ReplaceAllString(s.DocumentationHCLText, "")

	testResourceIdVars := make(map[string]string)
	testVars := make(map[string]string)
	testTestEnvVars := make(map[string]string)
	testContextVars := make(map[string]string)
	// Override resource_id_vars to inject test values into configs - will have
	//   - "a-example-var-value%{random_suffix}""
	//   - "%{my_var}" for overrides that have custom Golang values
	for key, value := range originalResourceIdVars {
		var newVal string
		if strings.Contains(value, "_") {
			newVal = fmt.Sprintf("tf_test_%s", value)
		} else {
			newVal = fmt.Sprintf("tf-test-%s", value)
		}
		// Random suffix is 10 characters and standard name length <= 64
		if len(newVal) > 54 {
			newVal = newVal[:54]
		}
		testResourceIdVars[key] = fmt.Sprintf("%%{%s}", key)
		testContextVars[key] = fmt.Sprintf("\"%s\"+randomSuffix", newVal)
	}

	for key, value := range originalVars {
		testVars[key] = fmt.Sprintf("%%{%s}", key)
		if value == "null" {
			testContextVars[key] = "nil"
		} else if _, err := strconv.ParseBool(value); err == nil {
			testContextVars[key] = value
		} else if _, err := strconv.ParseInt(value, 10, 64); err == nil {
			testContextVars[key] = value
		} else {
			testContextVars[key] = fmt.Sprintf("%#v", value)
		}
	}

	// Apply overrides from YAML
	for key, value := range s.TestVarsOverrides {
		testContextVars[key] = fmt.Sprintf("%s", value)
	}

	for key := range originalTestEnvVars {
		testTestEnvVars[key] = fmt.Sprintf("%%{%s}", key)
	}

	s.ResourceIdVars = testResourceIdVars
	s.TestEnvVars = testTestEnvVars
	s.Vars = testVars
	s.TestContextVars = testContextVars
	s.mode = renderModeTest
	testHCL, err := s.ExecuteTemplate(sysfs)
	if err != nil {
		s.templateErrs = append(s.templateErrs, err)
		s.ResourceIdVars = originalResourceIdVars
		s.Vars = originalVars
		s.TestEnvVars = originalTestEnvVars
		return
	}
	testHCL = s.stripOmittedLines(testHCL)
	s.TestHCLText = trailingBlankLineRegexp.ReplaceAllString(testHCL, "\n")
	// Remove region tags
	s.TestHCLText = re1.ReplaceAllString(s.TestHCLText, "")
	s.TestHCLText = re2.ReplaceAllString(s.TestHCLText, "")
	s.TestHCLText = SubstituteTestPaths(s.TestHCLText)
	s.hclLoaded = true

	// Reset the step
	s.ResourceIdVars = originalResourceIdVars
	s.Vars = originalVars
	s.TestEnvVars = originalTestEnvVars
}

func indirectInterface(v reflect.Value) reflect.Value {
	if v.Kind() == reflect.Interface {
		return v.Elem()
	}
	return v
}

// strictIndex mirrors text/template's built-in index function, except that
// indexing a missing key on a map returns an explicit error instead of a zero
// value (which text/template's built-in index returns even with missingkey=error).
func strictIndex(item reflect.Value, indexes ...reflect.Value) (reflect.Value, error) {
	item = indirectInterface(item)
	if !item.IsValid() {
		return reflect.Value{}, fmt.Errorf("index of untyped nil")
	}
	for _, idx := range indexes {
		item = indirectInterface(item)
		for item.Kind() == reflect.Pointer {
			if item.IsNil() {
				return reflect.Value{}, fmt.Errorf("index of nil pointer")
			}
			item = item.Elem()
		}
		switch item.Kind() {
		case reflect.Array, reflect.Slice, reflect.String:
			idx = indirectInterface(idx)
			var x int
			switch idx.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				x = int(idx.Int())
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
				x = int(idx.Uint())
			default:
				return reflect.Value{}, fmt.Errorf("cannot index slice/array with type %s", idx.Type())
			}
			if x < 0 || x >= item.Len() {
				return reflect.Value{}, fmt.Errorf("index out of range: %d", x)
			}
			item = item.Index(x)
		case reflect.Map:
			idx = indirectInterface(idx)
			var key reflect.Value
			if !idx.IsValid() {
				key = reflect.Zero(item.Type().Key())
			} else if idx.Type().AssignableTo(item.Type().Key()) {
				key = idx
			} else if idx.Type().ConvertibleTo(item.Type().Key()) {
				key = idx.Convert(item.Type().Key())
			} else {
				return reflect.Value{}, fmt.Errorf("value of type %s is not assignable to type %s", idx.Type(), item.Type().Key())
			}
			if item.IsNil() {
				return reflect.Value{}, fmt.Errorf("map has no entry for key %q", fmt.Sprint(key.Interface()))
			}
			elem := item.MapIndex(key)
			if !elem.IsValid() {
				return reflect.Value{}, fmt.Errorf("map has no entry for key %q", fmt.Sprint(key.Interface()))
			}
			item = elem
		default:
			return reflect.Value{}, fmt.Errorf("can't index item of type %s", item.Type())
		}
	}
	return item, nil
}

func (s *Step) ExecuteTemplate(sysfs fs.FS) (string, error) {
	templateContent, err := fs.ReadFile(sysfs, s.ConfigPath)
	if err != nil {
		return "", err
	}

	fileContentString := string(templateContent)
	s.rawTemplateContent = fileContentString
	templateFileName := filepath.Base(s.ConfigPath)

	funcs := google.TemplateFunctions(sysfs)
	funcs["index"] = strictIndex

	tmpl, err := template.New(templateFileName).Option("missingkey=error").Funcs(funcs).Parse(fileContentString)
	if err != nil {
		return "", fmt.Errorf("parsing sample template %s: %w", s.ConfigPath, err)
	}
	if err := s.collectAndValidateTemplateAST(tmpl); err != nil {
		return "", err
	}

	contents := bytes.Buffer{}
	if err = tmpl.ExecuteTemplate(&contents, templateFileName, s); err != nil {
		return "", fmt.Errorf("executing sample template %s: %w", s.ConfigPath, err)
	}

	rs := contents.String()

	if !strings.HasSuffix(rs, "\n") {
		rs = fmt.Sprintf("%s\n", rs)
	}

	return rs, nil
}

func (s *Step) OiCSLink() string {
	v := url.Values{}
	v.Add("cloudshell_git_repo", "https://github.com/terraform-google-modules/docs-examples.git")
	v.Add("cloudshell_working_dir", s.Name)
	v.Add("cloudshell_image", "gcr.io/cloudshell-images/cloudshell:latest")
	v.Add("open_in_editor", "main.tf")
	v.Add("cloudshell_print", "./motd")
	v.Add("cloudshell_tutorial", "./tutorial.md")
	u := url.URL{
		Scheme:   "https",
		Host:     "console.cloud.google.com",
		Path:     "/cloudshell/open",
		RawQuery: v.Encode(),
	}
	return u.String()
}

func SubstituteExamplePaths(config string) string {
	config = strings.ReplaceAll(config, "../static/img/header-logo.png", "../static/header-logo.png")
	config = strings.ReplaceAll(config, "path/to/private.key", "../static/ssl_cert/test.key")
	config = strings.ReplaceAll(config, "path/to/id_rsa.pub", "../static/ssh_rsa.pub")
	config = strings.ReplaceAll(config, "path/to/certificate.crt", "../static/ssl_cert/test.crt")
	return config
}

func SubstituteTestPaths(config string) string {
	config = strings.ReplaceAll(config, "../static/img/header-logo.png", "test-fixtures/header-logo.png")
	config = strings.ReplaceAll(config, "path/to/private.key", "test-fixtures/test.key")
	config = strings.ReplaceAll(config, "path/to/certificate.crt", "test-fixtures/test.crt")
	config = strings.ReplaceAll(config, "path/to/index.zip", "%{zip_path}")
	config = strings.ReplaceAll(config, "verified-domain.com", "tf-test-domain%{random_suffix}.gcp.tfacc.hashicorptest.com")
	config = strings.ReplaceAll(config, "path/to/id_rsa.pub", "test-fixtures/ssh_rsa.pub")
	return config
}

// Executes step configuration templates for documentation and tests
func (s *Step) SetOiCSHCLText(sysfs fs.FS) {
	originalResourceIdVars := s.ResourceIdVars
	originalVars := s.Vars

	// // Remove region tags
	re1 := regionTagLineRegexp
	re2 := regionTagTrailingRegexp

	testResourceIdVars := make(map[string]string)
	testVars := make(map[string]string)
	for key, value := range originalResourceIdVars {
		testResourceIdVars[key] = fmt.Sprintf("%s-${local.name_suffix}", value)
	}

	for key, value := range originalVars {
		if value == "null" {
			testVars[key] = nullVarSentinel
		} else {
			testVars[key] = value
		}
	}

	// Apply overrides from YAML
	for key, value := range s.OicsVarsOverrides {
		testResourceIdVars[key] = value
		if value == "null" {
			testVars[key] = nullVarSentinel
		} else {
			testVars[key] = value
		}
	}

	s.ResourceIdVars = testResourceIdVars
	s.Vars = testVars
	s.mode = renderModeOiCS
	oicsHCL, err := s.ExecuteTemplate(sysfs)
	if err != nil {
		log.Fatal(err)
	}
	oicsHCL = s.stripOmittedLines(oicsHCL)
	if len(s.templateErrs) > 0 {
		log.Fatal(errors.Join(s.templateErrs...))
	}
	s.OicsHCLText = replaceNullVarSentinels(oicsHCL)
	s.OicsHCLText = trailingBlankLineRegexp.ReplaceAllString(s.OicsHCLText, "\n")

	// Remove region tags
	s.OicsHCLText = re1.ReplaceAllString(s.OicsHCLText, "")
	s.OicsHCLText = re2.ReplaceAllString(s.OicsHCLText, "")
	s.OicsHCLText = SubstituteExamplePaths(s.OicsHCLText)

	// Reset the step
	s.ResourceIdVars = originalResourceIdVars
	s.Vars = originalVars
}

func (s *Step) ShouldGenerateDoc(index int, sample *Sample) bool {
	return s.IncludeStepDoc || (index == 0 && !sample.ExcludeBasicDoc)
}
