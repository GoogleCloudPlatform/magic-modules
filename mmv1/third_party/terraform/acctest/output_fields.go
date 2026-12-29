package acctest

import (
	"context"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	tpgprovider "github.com/hashicorp/terraform-provider-google/google/provider"
	"github.com/hashicorp/terraform-provider-google/google/registry"
)

// EnvCheckOutputFields enables package-level output-field checks in
// RunPackageTestMain when TF_ACC is set. "warn" logs unset fields;
// "1"/"true"/"error" also fails the package.
const EnvCheckOutputFields = "TF_ACC_CHECK_OUTPUT_FIELDS"

// outputFieldExclusions maps a resource type to path.Match patterns for fields
// that may stay unset. Patterns under "*" apply to every resource; add
// cross-provider exclusions there. Each service package is its own test binary,
// so exclusions added through ExcludeOutputFields only affect that package.
var outputFieldExclusions = map[string][]string{
	"*": {},
}

// ExcludeOutputFields excludes fields such as "state", "block.*", or "*" from
// output-field checks. MMv1 calls it for fields with `ignore_output_check: true`;
// for handwritten resources, call it from init() in a service's *_test.go file.
func ExcludeOutputFields(resourceType string, patterns ...string) {
	outputFieldExclusions[resourceType] = append(outputFieldExclusions[resourceType], patterns...)
}

func isOutputFieldExcluded(resourceType, field string) bool {
	return slices.ContainsFunc(slices.Concat(outputFieldExclusions["*"], outputFieldExclusions[resourceType]), func(pattern string) bool {
		matched, _ := path.Match(pattern, field)
		return matched
	})
}

func parseOutputFieldsMode(raw string) (enabled, warnOnly bool, err error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "0", "false", "off":
		return false, false, nil
	case "warn":
		return true, true, nil
	case "1", "true", "error":
		return true, false, nil
	default:
		return false, false, fmt.Errorf("%s: invalid value %q (expected 1/true/error, warn, or 0/false)", EnvCheckOutputFields, raw)
	}
}

// outputFields is non-nil while output-field checks are enabled.
var outputFields *outputFieldCollector

// outputFieldCollector is a plan check that never fails; it records which fields
// were populated for each managed resource type across a package's tests.
type outputFieldCollector struct {
	mu        sync.Mutex
	populated map[string]map[string]bool // resource type -> field path
}

// RunPackageTestMain runs a service package's tests. When TF_ACC and
// EnvCheckOutputFields are set (and RELEASE_DIFF is not enabled), it then checks
// that every output-only field on the product's tested resources was populated
// by at least one test.
func RunPackageTestMain(m *testing.M, productName string) int {
	if os.Getenv("TF_ACC") == "" || isReleaseDiffEnabled() {
		return m.Run()
	}
	enabled, warnOnly, err := parseOutputFieldsMode(os.Getenv(EnvCheckOutputFields))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !enabled {
		return m.Run()
	}

	c := &outputFieldCollector{populated: map[string]map[string]bool{}}
	outputFields = c
	defer func() { outputFields = nil }()
	if code := m.Run(); code != 0 {
		return code
	}
	if len(c.populated) == 0 {
		return 0
	}
	leavesByResource, err := productOutputLeaves(productName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", EnvCheckOutputFields, err)
		return 1
	}
	report := c.report(leavesByResource)
	if report == "" {
		return 0
	}
	if warnOnly {
		fmt.Fprintf(os.Stderr, "WARN: %s (package %s):\n%s", EnvCheckOutputFields, productName, report)
		return 0
	}
	fmt.Fprintf(os.Stderr, "FAIL: %s (package %s):\n%s", EnvCheckOutputFields, productName, report)
	return 1
}

// observeStep records state after apply (before and after refresh) and after
// RefreshState steps, skipping non-applying and expected-error steps.
func (c *outputFieldCollector) observeStep(s resource.TestStep) resource.TestStep {
	if s.ExpectError != nil || s.PlanOnly || s.Destroy || s.ImportState || s.Query || s.StateStore {
		return s
	}
	if strings.TrimSpace(s.Config) != "" || s.ConfigFile != nil || s.ConfigDirectory != nil {
		s.ConfigPlanChecks.PostApplyPreRefresh = append(slices.Clone(s.ConfigPlanChecks.PostApplyPreRefresh), c)
		s.ConfigPlanChecks.PostApplyPostRefresh = append(slices.Clone(s.ConfigPlanChecks.PostApplyPostRefresh), c)
	} else if s.RefreshState {
		s.RefreshPlanChecks.PostRefresh = append(slices.Clone(s.RefreshPlanChecks.PostRefresh), c)
	}
	return s
}

func (c *outputFieldCollector) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	if req.Plan == nil || req.Plan.PriorState == nil || req.Plan.PriorState.Values == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recordModule(req.Plan.PriorState.Values.RootModule)
}

func (c *outputFieldCollector) recordModule(m *tfjson.StateModule) {
	if m == nil {
		return
	}
	for _, r := range m.Resources {
		if r == nil || r.Mode != tfjson.ManagedResourceMode {
			continue
		}
		if c.populated[r.Type] == nil {
			c.populated[r.Type] = map[string]bool{}
		}
		recordPopulated("", r.AttributeValues, c.populated[r.Type])
	}
	for _, child := range m.ChildModules {
		c.recordModule(child)
	}
}

// recordPopulated marks the path of every non-empty value. List elements share
// their list's path.
func recordPopulated(field string, val any, populated map[string]bool) {
	switch v := val.(type) {
	case nil:
		return
	case string:
		if v == "" {
			return
		}
	case []any:
		if len(v) == 0 {
			return
		}
		for _, elem := range v {
			recordPopulated(field, elem, populated)
		}
	case map[string]any:
		if len(v) == 0 {
			return
		}
		for name, child := range v {
			recordPopulated(strings.TrimPrefix(field+"."+name, "."), child, populated)
		}
	}
	populated[field] = true
}

// report lists the unset output fields of each tested resource in leavesByResource.
func (c *outputFieldCollector) report(leavesByResource map[string][]string) string {
	var lines []string
	for resourceType, populated := range c.populated {
		leaves, ok := leavesByResource[resourceType]
		if !ok {
			continue
		}
		var unset []string
		for _, field := range leaves {
			if !populated[field] && !isOutputFieldExcluded(resourceType, field) {
				unset = append(unset, fmt.Sprintf("    - %s: UNSET\n", field))
			}
		}
		if len(unset) > 0 {
			slices.Sort(unset)
			lines = append(lines, fmt.Sprintf("  %s:\n%s", resourceType, strings.Join(unset, "")))
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "")
}

// productOutputLeaves returns non-deprecated output-only leaf paths for every
// managed resource owned by productName. SDKv2 and Plugin Framework schemas are
// walked directly because protocol v5 drops per-field Deprecated flags inside
// Computed-only nested objects.
func productOutputLeaves(productName string) (map[string][]string, error) {
	out := map[string][]string{}
	sdkProv := tpgprovider.Provider()
	for name, res := range sdkProv.ResourcesMap {
		if strings.EqualFold(registry.ResourceProductName(name), productName) {
			out[name] = sdkOutputLeaves("", res.Schema, false)
		}
	}
	fwServer := providerserver.NewProtocol6(NewFrameworkTestProvider("", sdkProv))()
	resp, err := fwServer.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		return nil, err
	}
	for name, sch := range resp.ResourceSchemas {
		if strings.EqualFold(registry.ResourceProductName(name), productName) {
			out[name] = v6BlockLeaves("", sch.Block, false)
		}
	}
	return out, nil
}

func sdkOutputLeaves(prefix string, fields map[string]*schema.Schema, parentOut bool) []string {
	var leaves []string
	for name, s := range fields {
		if s == nil || s.Deprecated != "" {
			continue
		}
		field := prefix + name
		isOut := parentOut || (s.Computed && !s.Optional && !s.Required)
		if r, ok := s.Elem.(*schema.Resource); ok && len(r.Schema) > 0 {
			leaves = append(leaves, sdkOutputLeaves(field+".", r.Schema, isOut)...)
			continue
		}
		// SDKv2 state can't distinguish an unset boolean or number from false or 0.
		if isOut && s.Type != schema.TypeBool && s.Type != schema.TypeInt && s.Type != schema.TypeFloat {
			leaves = append(leaves, field)
		}
	}
	return leaves
}

func v6BlockLeaves(prefix string, block *tfprotov6.SchemaBlock, parentOut bool) []string {
	if block == nil {
		return nil
	}
	leaves := v6AttrLeaves(prefix, block.Attributes, parentOut)
	for _, nested := range block.BlockTypes {
		if nested.Block != nil && !nested.Block.Deprecated {
			leaves = append(leaves, v6BlockLeaves(prefix+nested.TypeName+".", nested.Block, parentOut)...)
		}
	}
	return leaves
}

func v6AttrLeaves(prefix string, attrs []*tfprotov6.SchemaAttribute, parentOut bool) []string {
	var leaves []string
	for _, attr := range attrs {
		if attr.Deprecated {
			continue
		}
		field := prefix + attr.Name
		isOut := parentOut || (attr.Computed && !attr.Optional && !attr.Required)
		if attr.NestedType != nil {
			leaves = append(leaves, v6AttrLeaves(field+".", attr.NestedType.Attributes, isOut)...)
		} else if isOut {
			leaves = append(leaves, typeLeaves(field, attr.Type)...)
		}
	}
	return leaves
}

func typeLeaves(field string, ty tftypes.Type) []string {
	elem := ty
	switch t := ty.(type) {
	case tftypes.List:
		elem = t.ElementType
	case tftypes.Set:
		elem = t.ElementType
	}
	if obj, ok := elem.(tftypes.Object); ok && len(obj.AttributeTypes) > 0 {
		var leaves []string
		for name, attrType := range obj.AttributeTypes {
			leaves = append(leaves, typeLeaves(field+"."+name, attrType)...)
		}
		return leaves
	}
	// SDKv2/proto3 state can't distinguish an unset boolean or number from false or 0.
	if ty != nil && (ty.Is(tftypes.Bool) || ty.Is(tftypes.Number)) {
		return nil
	}
	return []string{field}
}
