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
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/registry"
)

// EnvCheckOutputFields enables package-level output-field checks in
// RunPackageTestMain. "warn" logs unset fields; "1" also fails the package.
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

// outputFields is non-nil while output-field checks are enabled.
var outputFields *outputFieldCollector

// outputFieldCollector is a plan check that never fails; it records which fields
// were populated for each managed resource type across a package's tests.
type outputFieldCollector struct {
	mu        sync.Mutex
	populated map[string]map[string]bool // resource type -> field path
}

// RunPackageTestMain runs a service package's tests. When EnvCheckOutputFields
// is set, it then checks that every output-only field on the product's tested
// resources was populated by at least one test.
func RunPackageTestMain(m *testing.M, productName string) int {
	mode := os.Getenv(EnvCheckOutputFields)
	if mode == "" || mode == "0" || mode == "false" {
		return m.Run()
	}

	outputFields = &outputFieldCollector{populated: map[string]map[string]bool{}}
	if code := m.Run(); code != 0 {
		return code
	}
	schemas, err := productResourceSchemas(productName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", EnvCheckOutputFields, err)
		return 1
	}
	report := outputFields.report(schemas)
	if report == "" {
		return 0
	}
	if mode == "warn" {
		fmt.Fprintf(os.Stderr, "WARN: %s (package %s):\n%s", EnvCheckOutputFields, productName, report)
		return 0
	}
	fmt.Fprintf(os.Stderr, "FAIL: %s (package %s):\n%s", EnvCheckOutputFields, productName, report)
	return 1
}

// observeStep records state after apply, both before and after refresh, and
// after RefreshState steps.
func (c *outputFieldCollector) observeStep(s resource.TestStep) resource.TestStep {
	if s.Config != "" {
		s.ConfigPlanChecks.PostApplyPreRefresh = append(slices.Clone(s.ConfigPlanChecks.PostApplyPreRefresh), c)
		s.ConfigPlanChecks.PostApplyPostRefresh = append(slices.Clone(s.ConfigPlanChecks.PostApplyPostRefresh), c)
	}
	if s.RefreshState {
		s.RefreshPlanChecks.PostRefresh = append(slices.Clone(s.RefreshPlanChecks.PostRefresh), c)
	}
	return s
}

func (c *outputFieldCollector) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	if req.Plan.PriorState == nil || req.Plan.PriorState.Values == nil {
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
		if r.Mode != tfjson.ManagedResourceMode {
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

// report lists the unset output fields of each tested resource in schemas.
func (c *outputFieldCollector) report(schemas map[string]*tfprotov5.Schema) string {
	var lines []string
	for resourceType, populated := range c.populated {
		schema, ok := schemas[resourceType]
		if !ok {
			continue
		}
		var unset []string
		for _, field := range outputLeaves("", schema.Block) {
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

func productResourceSchemas(productName string) (map[string]*tfprotov5.Schema, error) {
	ctx := context.Background()
	newServer, err := MuxedProviders("")
	if err != nil {
		return nil, err
	}
	resp, err := newServer().GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		return nil, err
	}
	schemas := map[string]*tfprotov5.Schema{}
	for name, schema := range resp.ResourceSchemas {
		if strings.EqualFold(registry.ResourceProductName(name), productName) {
			schemas[name] = schema
		}
	}
	return schemas, nil
}

// outputLeaves returns the paths of non-deprecated output-only fields.
func outputLeaves(prefix string, block *tfprotov5.SchemaBlock) []string {
	var leaves []string
	for _, attr := range block.Attributes {
		if attr.Computed && !attr.Optional && !attr.Deprecated {
			leaves = append(leaves, typeLeaves(prefix+attr.Name, attr.Type)...)
		}
	}
	for _, nested := range block.BlockTypes {
		if !nested.Block.Deprecated {
			leaves = append(leaves, outputLeaves(prefix+nested.TypeName+".", nested.Block)...)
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
	// SDKv2 state can't distinguish an unset boolean or number from false or 0.
	if ty.Is(tftypes.Bool) || ty.Is(tftypes.Number) {
		return nil
	}
	return []string{field}
}
