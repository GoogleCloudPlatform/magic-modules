package acctest

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	"gopkg.in/yaml.v2"
)

//go:embed output_fields_denylist.yaml
var embeddedOutputFieldsDenylist []byte

const (
	// EnvCheckOutputFields enables passive package-level output-field checks in
	// RunPackageTestMain when TF_ACC is set ("1"/"true"/"error", "warn", or unset/"0"/"false").
	EnvCheckOutputFields = "TF_ACC_CHECK_OUTPUT_FIELDS"

	localOutputFieldsDenylistFile = "output_fields_denylist.yaml"
)

type fieldStatus uint8

const (
	statusUnset fieldStatus = iota
	statusZeroOrUnset
	statusPopulated
)

func (s fieldStatus) String() string {
	return [...]string{"UNSET", "ZERO_OR_UNSET", "POPULATED"}[s]
}

func loadMergedOutputFieldDenylist(productExclusions map[string][]string, localPath string) (map[string][]string, error) {
	dl := map[string][]string{}
	merge := func(src map[string][]string) {
		for k, pats := range src {
			key := strings.TrimSpace(k)
			dl[key] = append(dl[key], pats...)
		}
	}

	var global map[string][]string
	if err := yaml.Unmarshal(embeddedOutputFieldsDenylist, &global); err != nil {
		return nil, fmt.Errorf("embedded output_fields_denylist.yaml: %w", err)
	}
	merge(global)
	merge(productExclusions)

	if localPath != "" {
		data, err := os.ReadFile(localPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s: %w", localPath, err)
		}
		if err == nil {
			var local map[string][]string
			if err := yaml.Unmarshal(data, &local); err != nil {
				return nil, fmt.Errorf("%s: %w", localPath, err)
			}
			merge(local)
		}
	}
	return dl, nil
}

// denylistMatch returns (ignore, allowZero) for field on managed resource resType,
// checking both global/package-wide "*" entries and resource-specific entries.
func denylistMatch(dl map[string][]string, resType, field string) (ignore, allowZero bool) {
	for _, key := range []string{"*", resType} {
		for _, raw := range dl[key] {
			pat, zero := strings.CutSuffix(strings.TrimSpace(raw), "?zero")
			prefix, isPrefix := strings.CutSuffix(pat, ".*")
			if pat != "*" && pat != field && (!isPrefix || prefix == "" || (field != prefix && !strings.HasPrefix(field, prefix+"."))) {
				continue
			}
			if !zero {
				return true, false
			}
			allowZero = true
		}
	}
	return false, allowZero
}

type resourceOutputSchema struct {
	isSDKv2     bool
	leaves      map[string]struct{}
	mapObjPaths map[string]struct{}
}

func loadPackageOutputSchemas(pkgName string) (map[string]*resourceOutputSchema, error) {
	out := map[string]*resourceOutputSchema{}
	products := registry.ResourceProductNames()

	sdkProv := tpgprovider.Provider()
	for name, res := range sdkProv.ResourcesMap {
		if pkgName == "" || resolveSDKOwnerPackage(res, products[name]) == pkgName {
			out[name] = buildSDKOutputSchema(res)
		}
	}

	fwServer := providerserver.NewProtocol6(NewFrameworkTestProvider("", sdkProv))()
	v6Resp, err := fwServer.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		return nil, fmt.Errorf("failed to get Plugin Framework schema: %w", err)
	}
	for name, sch := range v6Resp.ResourceSchemas {
		if pkgName == "" || strings.ToLower(products[name]) == pkgName {
			out[name] = buildV6OutputSchema(sch)
		}
	}
	return out, nil
}

func resolveSDKOwnerPackage(res *schema.Resource, fallback string) string {
	if res != nil {
		for _, fn := range []interface{}{res.ReadContext, res.Read, res.CreateContext, res.Create} {
			if v := reflect.ValueOf(fn); v.IsValid() && v.Kind() == reflect.Func && !v.IsNil() {
				if rf := runtime.FuncForPC(v.Pointer()); rf != nil {
					if _, rest, ok := strings.Cut(rf.Name(), "/services/"); ok {
						if pkg, _, ok := strings.Cut(rest, "."); ok && pkg != "" {
							return pkg
						}
					}
				}
			}
		}
	}
	return strings.ToLower(fallback)
}

func buildSDKOutputSchema(res *schema.Resource) *resourceOutputSchema {
	ros := &resourceOutputSchema{isSDKv2: true, leaves: map[string]struct{}{}, mapObjPaths: map[string]struct{}{}}
	if res == nil {
		return ros
	}
	if _, hasID := res.Schema["id"]; !hasID {
		ros.leaves["id"] = struct{}{}
	}
	var walk func(prefix string, fields map[string]*schema.Schema, parentOut bool)
	walk = func(prefix string, fields map[string]*schema.Schema, parentOut bool) {
		for name, s := range fields {
			if s == nil || s.Deprecated != "" {
				continue
			}
			path := joinSchemaPath(prefix, name)
			isOut := (s.Computed && !s.Optional && !s.Required) || parentOut
			if r, ok := s.Elem.(*schema.Resource); ok && len(r.Schema) > 0 {
				if s.Type == schema.TypeMap {
					ros.mapObjPaths[path] = struct{}{}
				}
				walk(path, r.Schema, isOut)
			} else if isOut {
				ros.leaves[path] = struct{}{}
			}
		}
	}
	walk("", res.Schema, false)
	return ros
}

func buildV6OutputSchema(sch *tfprotov6.Schema) *resourceOutputSchema {
	ros := &resourceOutputSchema{leaves: map[string]struct{}{}, mapObjPaths: map[string]struct{}{}}
	if sch == nil || sch.Block == nil {
		return ros
	}
	var walkType func(path string, ty tftypes.Type)
	walkType = func(path string, ty tftypes.Type) {
		var obj tftypes.Object
		var isObj bool
		switch t := ty.(type) {
		case tftypes.Object:
			obj, isObj = t, true
		case tftypes.List:
			obj, isObj = t.ElementType.(tftypes.Object)
		case tftypes.Set:
			obj, isObj = t.ElementType.(tftypes.Object)
		case tftypes.Map:
			if obj, isObj = t.ElementType.(tftypes.Object); isObj {
				ros.mapObjPaths[path] = struct{}{}
			}
		}
		if isObj && len(obj.AttributeTypes) > 0 {
			for k, ct := range obj.AttributeTypes {
				walkType(joinSchemaPath(path, k), ct)
			}
			return
		}
		ros.leaves[path] = struct{}{}
	}
	var walkAttrs func(prefix string, attrs []*tfprotov6.SchemaAttribute, parentOut bool)
	walkAttrs = func(prefix string, attrs []*tfprotov6.SchemaAttribute, parentOut bool) {
		for _, attr := range attrs {
			if attr == nil || attr.Deprecated {
				continue
			}
			path := joinSchemaPath(prefix, attr.Name)
			isOut := (attr.Computed && !attr.Optional && !attr.Required) || parentOut
			if attr.NestedType != nil {
				if attr.NestedType.Nesting == tfprotov6.SchemaObjectNestingModeMap {
					ros.mapObjPaths[path] = struct{}{}
				}
				walkAttrs(path, attr.NestedType.Attributes, isOut)
			} else if isOut {
				walkType(path, attr.Type)
			}
		}
	}
	var walkBlock func(prefix string, block *tfprotov6.SchemaBlock, parentOut bool)
	walkBlock = func(prefix string, block *tfprotov6.SchemaBlock, parentOut bool) {
		walkAttrs(prefix, block.Attributes, parentOut)
		for _, nb := range block.BlockTypes {
			if nb == nil || nb.Block == nil || nb.Block.Deprecated {
				continue
			}
			path := joinSchemaPath(prefix, nb.TypeName)
			if nb.Nesting == tfprotov6.SchemaNestedBlockNestingModeMap {
				ros.mapObjPaths[path] = struct{}{}
			}
			walkBlock(path, nb.Block, parentOut)
		}
	}
	// Top-level Block.Deprecated marks the resource itself; only field and
	// nested-block deprecations exclude individual leaves.
	walkBlock("", sch.Block, false)
	return ros
}

func joinSchemaPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func observeAttrValues(prefix string, val interface{}, ros *resourceOutputSchema, record func(string, fieldStatus)) {
	if val == nil {
		return
	}
	if _, isLeaf := ros.leaves[prefix]; isLeaf {
		record(prefix, classifyLeafValue(val, ros.isSDKv2))
		return
	}
	switch v := val.(type) {
	case []interface{}:
		for _, elem := range v {
			observeAttrValues(prefix, elem, ros, record)
		}
	case map[string]interface{}:
		if _, isMapObj := ros.mapObjPaths[prefix]; isMapObj {
			for _, elem := range v {
				if obj, ok := elem.(map[string]interface{}); ok {
					for k, child := range obj {
						observeAttrValues(joinSchemaPath(prefix, k), child, ros, record)
					}
				}
			}
			return
		}
		for k, child := range v {
			observeAttrValues(joinSchemaPath(prefix, k), child, ros, record)
		}
	}
}

func classifyLeafValue(val interface{}, isSDKv2 bool) fieldStatus {
	switch v := val.(type) {
	case nil:
		return statusUnset
	case string:
		if v != "" {
			return statusPopulated
		}
	case bool:
		if v || !isSDKv2 {
			return statusPopulated
		}
		return statusZeroOrUnset
	case json.Number:
		if f, err := v.Float64(); err == nil && !math.IsNaN(f) {
			if f != 0 || !isSDKv2 {
				return statusPopulated
			}
			return statusZeroOrUnset
		}
	case []interface{}:
		if len(v) > 0 {
			return statusPopulated
		}
	case map[string]interface{}:
		if len(v) > 0 {
			return statusPopulated
		}
	default:
		return statusPopulated
	}
	return statusUnset
}

type packageOutputCollector struct {
	mu       sync.Mutex
	pkgName  string
	schemas  map[string]*resourceOutputSchema
	denylist map[string][]string
	warnOnly bool
	observed map[string]map[string]fieldStatus // resType -> fieldPath -> best status
}

func (c *packageOutputCollector) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	if req.Plan == nil || req.Plan.PriorState == nil || req.Plan.PriorState.Values == nil || req.Plan.PriorState.Values.RootModule == nil {
		return
	}
	var resources []*tfjson.StateResource
	var walk func(*tfjson.StateModule)
	walk = func(m *tfjson.StateModule) {
		resources = append(resources, m.Resources...)
		for _, child := range m.ChildModules {
			if child != nil {
				walk(child)
			}
		}
	}
	walk(req.Plan.PriorState.Values.RootModule)

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, res := range resources {
		if res == nil || res.Mode != tfjson.ManagedResourceMode {
			continue
		}
		ros := c.schemas[res.Type]
		if ros == nil || len(ros.leaves) == 0 {
			continue
		}
		fields := c.observed[res.Type]
		if fields == nil {
			fields = map[string]fieldStatus{}
			c.observed[res.Type] = fields
		}
		observeAttrValues("", res.AttributeValues, ros, func(path string, st fieldStatus) {
			if st > fields[path] {
				fields[path] = st
			}
		})
	}
}

func (c *packageOutputCollector) finalize(exitCode int, stderr io.Writer) int {
	if exitCode != 0 {
		return exitCode
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	var buf strings.Builder
	for _, resType := range slices.Sorted(maps.Keys(c.observed)) {
		best := c.observed[resType]
		var missing []string
		for _, leaf := range slices.Sorted(maps.Keys(c.schemas[resType].leaves)) {
			ignore, allowZero := denylistMatch(c.denylist, resType, leaf)
			st := best[leaf]
			if ignore || st == statusPopulated || (allowZero && st == statusZeroOrUnset) {
				continue
			}
			hint := ""
			if st == statusZeroOrUnset {
				hint = fmt.Sprintf(" (SDKv2 0/false; set ignore_output_check: true in MMv1 YAML or add `%s?zero` to output_fields_denylist.yaml if expected)", leaf)
			}
			missing = append(missing, fmt.Sprintf("    - %s: %s%s", leaf, st, hint))
		}
		if len(missing) > 0 {
			fmt.Fprintf(&buf, "  %s:\n%s\n", resType, strings.Join(missing, "\n"))
		}
	}
	if buf.Len() == 0 {
		return 0
	}
	if c.warnOnly {
		fmt.Fprintf(stderr, "WARN: %s (package %s):\n%s", EnvCheckOutputFields, c.pkgName, buf.String())
		return 0
	}
	fmt.Fprintf(stderr, "FAIL: %s (package %s):\n%s", EnvCheckOutputFields, c.pkgName, buf.String())
	return 1
}

var activePackageCollector atomic.Pointer[packageOutputCollector]

// RunPackageTestMain executes a package's tests and, when TF_ACC and
// TF_ACC_CHECK_OUTPUT_FIELDS are set, passively verifies all non-excluded
// Computed-only output fields across managed resources owned by pkgName.
// productExclusions holds MMv1-generated exclusions propagated into the
// package's test_main_generated_test.go; an optional product-local
// output_fields_denylist.yaml in the package directory is also merged.
func RunPackageTestMain(m *testing.M, pkgName string, productExclusions map[string][]string) int {
	if os.Getenv("TF_ACC") == "" {
		return m.Run()
	}
	var warnOnly bool
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvCheckOutputFields))) {
	case "", "0", "false", "off":
		return m.Run()
	case "warn":
		warnOnly = true
	case "1", "true", "error":
	default:
		fmt.Fprintf(os.Stderr, "output-fields: invalid %s=%q (expected 1/true/error, warn, or 0/false)\n", EnvCheckOutputFields, os.Getenv(EnvCheckOutputFields))
		return 1
	}

	schemas, err := loadPackageOutputSchemas(pkgName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: %v\n", err)
		return 1
	}
	dl, err := loadMergedOutputFieldDenylist(productExclusions, localOutputFieldsDenylistFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: %v\n", err)
		return 1
	}

	c := &packageOutputCollector{
		pkgName:  pkgName,
		schemas:  schemas,
		denylist: dl,
		warnOnly: warnOnly,
		observed: map[string]map[string]fieldStatus{},
	}
	activePackageCollector.Store(c)
	defer activePackageCollector.Store(nil)
	return c.finalize(m.Run(), os.Stderr)
}

func extendWithOutputFieldChecks(c resource.TestCase) resource.TestCase {
	collector := activePackageCollector.Load()
	if collector == nil {
		return c
	}
	steps := make([]resource.TestStep, len(c.Steps))
	for i, step := range c.Steps {
		if step.ExpectError == nil && !step.PlanOnly && !step.Destroy && !step.ImportState && !step.Query && !step.StateStore {
			if strings.TrimSpace(step.Config) != "" || step.ConfigFile != nil || step.ConfigDirectory != nil {
				step.ConfigPlanChecks.PostApplyPreRefresh = append(append([]plancheck.PlanCheck(nil), step.ConfigPlanChecks.PostApplyPreRefresh...), collector)
				step.ConfigPlanChecks.PostApplyPostRefresh = append(append([]plancheck.PlanCheck(nil), step.ConfigPlanChecks.PostApplyPostRefresh...), collector)
			} else if step.RefreshState {
				step.RefreshPlanChecks.PostRefresh = append(append([]plancheck.PlanCheck(nil), step.RefreshPlanChecks.PostRefresh...), collector)
			}
		}
		steps[i] = step
	}
	c.Steps = steps
	return c
}
