package acctest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	tpgprovider "github.com/hashicorp/terraform-provider-google/google/provider"
)

const (
	// EnvAssertOutputFields enables runtime assertions that listed output fields
	// are populated in Terraform state across any acctest.VcrTest run.
	//
	// Format: semicolon- or newline-separated `<selector>:<field1>,<field2>` entries,
	// or `@/path/to/file.json` containing a JSON object `map[string][]string`.
	//
	// Selectors:
	//   - `<resource_type>` (e.g. `google_compute_network_endpoint_group`)
	//   - `data.<data_source_type>` (e.g. `data.google_compute_network_endpoint_group`)
	//   - `<resource_type>.<name>` or `data.<data_source_type>.<name>` (specific address)
	//
	// Field paths use index-free schema dot notation (e.g. `creation_timestamp`,
	// `used_by.reference`, `cdn_policy.signed_url_key_names`). Use `*` to expand to
	// all Computed-only leaf fields on the resource/data source, and append `?zero`
	// to permit SDKv2 numeric/bool zero values (`0` / `false`).
	EnvAssertOutputFields = "TF_ACC_ASSERT_OUTPUT_FIELDS"

	// EnvAssertOutputFieldsRequireResource, when set to "1" or "true", causes tests
	// running with TF_ACC_ASSERT_OUTPUT_FIELDS to fail if a targeted selector was
	// never observed in Terraform state during the test.
	EnvAssertOutputFieldsRequireResource = "TF_ACC_ASSERT_OUTPUT_FIELDS_REQUIRE_RESOURCE"

	// EnvOutputReportDir enables lock-free per-process JSONL reporting of observed
	// output-field statuses into `<dir>/output-fields-<pid>.jsonl`. Raw attribute
	// values are never written to the report.
	EnvOutputReportDir = "TF_ACC_OUTPUT_REPORT_DIR"

	// EnvObserveOutputFields optionally scopes TF_ACC_OUTPUT_REPORT_DIR telemetry to
	// specific selectors and field paths (using the same format as
	// TF_ACC_ASSERT_OUTPUT_FIELDS). When unset, all Computed-only leaf fields on all
	// observed google_* resources and data sources are recorded.
	EnvObserveOutputFields = "TF_ACC_OBSERVE_OUTPUT_FIELDS"
)

// OutputFieldStatus classifies what was observed for an output field in Terraform state.
type OutputFieldStatus string

const (
	// OutputFieldParentAbsent means an enclosing nested block/object was nil or empty,
	// so the nested field could not be evaluated on this instance/step.
	OutputFieldParentAbsent OutputFieldStatus = "PARENT_ABSENT"
	// OutputFieldUnset means the field was nil, empty string, empty list/set, empty map,
	// or an object whose fields were all unset.
	OutputFieldUnset OutputFieldStatus = "UNSET"
	// OutputFieldZeroOrUnset means an SDKv2 numeric or boolean field held its zero value
	// (0 or false), which cannot be distinguished from d.Set(k, nil) in tfjson.State.
	OutputFieldZeroOrUnset OutputFieldStatus = "ZERO_OR_UNSET"
	// OutputFieldPopulated means the field held a non-empty, non-zero value (or any
	// non-nil value on a Plugin Framework resource, where unset attributes remain null).
	OutputFieldPopulated OutputFieldStatus = "POPULATED"
)

func outputFieldStatusRank(s OutputFieldStatus) int {
	switch s {
	case OutputFieldParentAbsent:
		return 1
	case OutputFieldUnset:
		return 2
	case OutputFieldZeroOrUnset:
		return 3
	case OutputFieldPopulated:
		return 4
	default:
		return 0
	}
}

func bestOutputFieldStatus(a, b OutputFieldStatus) OutputFieldStatus {
	if outputFieldStatusRank(b) > outputFieldStatusRank(a) {
		return b
	}
	return a
}

// OutputFieldReportEntry is a single sensitive-safe JSONL record written when
// TF_ACC_OUTPUT_REPORT_DIR is set.
type OutputFieldReportEntry struct {
	TestName     string            `json:"test_name"`
	ResourceType string            `json:"resource_type"`
	Mode         string            `json:"mode"`
	Address      string            `json:"address"`
	FieldPath    string            `json:"field_path"`
	Status       OutputFieldStatus `json:"status"`
	FirstStep    int               `json:"first_step,omitempty"`
	Phase        string            `json:"phase,omitempty"`
	IsSDKv2      bool              `json:"is_sdkv2"`
	TestFailed   bool              `json:"test_failed,omitempty"`
}

// OutputFieldOption configures an AssertOutputFieldsSet or AssertResourceOutputFieldsSet expectation.
type OutputFieldOption func(*outputFieldExpectation)

// AllowZeroValue permits SDKv2 numeric/boolean zero values (0 or false) to satisfy
// an output-field assertion.
func AllowZeroValue() OutputFieldOption {
	return func(e *outputFieldExpectation) {
		e.allowZero = true
	}
}

type outputFieldValueKind uint8

const (
	outputFieldKindUnknown outputFieldValueKind = iota
	outputFieldKindString
	outputFieldKindNumber
	outputFieldKindBool
	outputFieldKindCollection
	outputFieldKindMap
	outputFieldKindObject
)

type outputContainerKind uint8

const (
	outputContainerNone outputContainerKind = iota
	outputContainerListOrSet
	outputContainerSingleObject
	outputContainerMap
)

type outputSchemaNode struct {
	Name          string
	Path          string
	IsComputed    bool
	IsOutputOnly  bool
	IsSensitive   bool
	Kind          outputFieldValueKind
	ContainerKind outputContainerKind
	Children      map[string]*outputSchemaNode
}

type resourceOutputSchema struct {
	Mode         tfjson.ResourceMode
	Type         string
	IsSDKv2      bool
	Root         map[string]*outputSchemaNode
	NodesByPath  map[string]*outputSchemaNode
	OutputLeaves []string
}

type schemaLookupKey struct {
	Mode tfjson.ResourceMode
	Type string
}

type outputSchemaIndex struct {
	schemas map[schemaLookupKey]*resourceOutputSchema
}

func (idx *outputSchemaIndex) get(mode tfjson.ResourceMode, resType string) (*resourceOutputSchema, bool) {
	if idx == nil {
		return nil, false
	}
	s, ok := idx.schemas[schemaLookupKey{Mode: mode, Type: resType}]
	return s, ok
}

var (
	providerOutputSchemaOnce  sync.Once
	providerOutputSchemaCache *outputSchemaIndex
	providerOutputSchemaErr   error
)

func loadProviderOutputSchemas() (*outputSchemaIndex, error) {
	providerOutputSchemaOnce.Do(func() {
		providerOutputSchemaCache, providerOutputSchemaErr = buildProviderOutputSchemas()
	})
	return providerOutputSchemaCache, providerOutputSchemaErr
}

func buildProviderOutputSchemas() (*outputSchemaIndex, error) {
	ctx := context.Background()
	idx := &outputSchemaIndex{
		schemas: make(map[schemaLookupKey]*resourceOutputSchema),
	}

	// SDKv2 provider schemas (Protocol v5), including test-only data sources exposed by GetSDKProvider.
	sdkProv := tpgprovider.Provider()
	sdkProv.DataSourcesMap["google_provider_config_sdk"] = tpgprovider.DataSourceGoogleProviderConfigSdk()
	v5Resp, err := sdkProv.GRPCProvider().GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		return nil, fmt.Errorf("failed to get SDKv2 provider schema: %w", err)
	}
	for resType, sch := range v5Resp.ResourceSchemas {
		idx.schemas[schemaLookupKey{Mode: tfjson.ManagedResourceMode, Type: resType}] =
			buildResourceOutputSchemaFromV5(tfjson.ManagedResourceMode, resType, sch, true)
	}
	for dsType, sch := range v5Resp.DataSourceSchemas {
		idx.schemas[schemaLookupKey{Mode: tfjson.DataResourceMode, Type: dsType}] =
			buildResourceOutputSchemaFromV5(tfjson.DataResourceMode, dsType, sch, true)
	}

	// Plugin Framework provider schemas (Protocol v6 preserves NestedType per-child flags),
	// including test-only data sources exposed by NewFrameworkTestProvider.
	fwProv := NewFrameworkTestProvider("", sdkProv)
	v6Server := providerserver.NewProtocol6(fwProv)()
	v6Resp, err := v6Server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		return nil, fmt.Errorf("failed to get Plugin Framework provider schema: %w", err)
	}
	for resType, sch := range v6Resp.ResourceSchemas {
		idx.schemas[schemaLookupKey{Mode: tfjson.ManagedResourceMode, Type: resType}] =
			buildResourceOutputSchemaFromV6(tfjson.ManagedResourceMode, resType, sch, false)
	}
	for dsType, sch := range v6Resp.DataSourceSchemas {
		idx.schemas[schemaLookupKey{Mode: tfjson.DataResourceMode, Type: dsType}] =
			buildResourceOutputSchemaFromV6(tfjson.DataResourceMode, dsType, sch, false)
	}

	return idx, nil
}

func buildResourceOutputSchemaFromV5(mode tfjson.ResourceMode, resType string, sch *tfprotov5.Schema, isSDKv2 bool) *resourceOutputSchema {
	ros := &resourceOutputSchema{
		Mode:        mode,
		Type:        resType,
		IsSDKv2:     isSDKv2,
		Root:        make(map[string]*outputSchemaNode),
		NodesByPath: make(map[string]*outputSchemaNode),
	}
	if sch == nil || sch.Block == nil {
		return ros
	}
	walkV5Block("", sch.Block, false, false, false, ros.Root, ros.NodesByPath)
	ros.OutputLeaves = collectOutputLeaves(ros.Root)
	return ros
}

func walkV5Block(
	prefix string,
	block *tfprotov5.SchemaBlock,
	parentComputed bool,
	parentOutputOnly bool,
	parentSensitive bool,
	dest map[string]*outputSchemaNode,
	byPath map[string]*outputSchemaNode,
) {
	if block == nil {
		return
	}
	for _, attr := range block.Attributes {
		if attr == nil {
			continue
		}
		path := joinSchemaPath(prefix, attr.Name)
		isComputed := attr.Computed || parentComputed
		isOutputOnly := (attr.Computed && !attr.Optional && !attr.Required) || parentOutputOnly
		isSensitive := attr.Sensitive || parentSensitive

		node := buildNodeFromTFType(attr.Name, path, attr.Type, isComputed, isOutputOnly, isSensitive, byPath)
		dest[attr.Name] = node
		byPath[path] = node
	}
	for _, nb := range block.BlockTypes {
		if nb == nil {
			continue
		}
		path := joinSchemaPath(prefix, nb.TypeName)
		node := &outputSchemaNode{
			Name:          nb.TypeName,
			Path:          path,
			IsComputed:    parentComputed,
			IsOutputOnly:  parentOutputOnly,
			IsSensitive:   parentSensitive,
			Kind:          outputFieldKindObject,
			ContainerKind: v5BlockContainerKind(nb.Nesting),
			Children:      make(map[string]*outputSchemaNode),
		}
		walkV5Block(path, nb.Block, parentComputed, parentOutputOnly, parentSensitive, node.Children, byPath)
		dest[nb.TypeName] = node
		byPath[path] = node
	}
}

func v5BlockContainerKind(nesting tfprotov5.SchemaNestedBlockNestingMode) outputContainerKind {
	switch nesting {
	case tfprotov5.SchemaNestedBlockNestingModeSingle, tfprotov5.SchemaNestedBlockNestingModeGroup:
		return outputContainerSingleObject
	case tfprotov5.SchemaNestedBlockNestingModeMap:
		return outputContainerMap
	default:
		return outputContainerListOrSet
	}
}

func buildResourceOutputSchemaFromV6(mode tfjson.ResourceMode, resType string, sch *tfprotov6.Schema, isSDKv2 bool) *resourceOutputSchema {
	ros := &resourceOutputSchema{
		Mode:        mode,
		Type:        resType,
		IsSDKv2:     isSDKv2,
		Root:        make(map[string]*outputSchemaNode),
		NodesByPath: make(map[string]*outputSchemaNode),
	}
	if sch == nil || sch.Block == nil {
		return ros
	}
	walkV6Block("", sch.Block, false, false, false, ros.Root, ros.NodesByPath)
	ros.OutputLeaves = collectOutputLeaves(ros.Root)
	return ros
}

func walkV6Block(
	prefix string,
	block *tfprotov6.SchemaBlock,
	parentComputed bool,
	parentOutputOnly bool,
	parentSensitive bool,
	dest map[string]*outputSchemaNode,
	byPath map[string]*outputSchemaNode,
) {
	if block == nil {
		return
	}
	walkV6Attributes(prefix, block.Attributes, parentComputed, parentOutputOnly, parentSensitive, dest, byPath)
	for _, nb := range block.BlockTypes {
		if nb == nil {
			continue
		}
		path := joinSchemaPath(prefix, nb.TypeName)
		node := &outputSchemaNode{
			Name:          nb.TypeName,
			Path:          path,
			IsComputed:    parentComputed,
			IsOutputOnly:  parentOutputOnly,
			IsSensitive:   parentSensitive,
			Kind:          outputFieldKindObject,
			ContainerKind: v6BlockContainerKind(nb.Nesting),
			Children:      make(map[string]*outputSchemaNode),
		}
		walkV6Block(path, nb.Block, parentComputed, parentOutputOnly, parentSensitive, node.Children, byPath)
		dest[nb.TypeName] = node
		byPath[path] = node
	}
}

func walkV6Attributes(
	prefix string,
	attrs []*tfprotov6.SchemaAttribute,
	parentComputed bool,
	parentOutputOnly bool,
	parentSensitive bool,
	dest map[string]*outputSchemaNode,
	byPath map[string]*outputSchemaNode,
) {
	for _, attr := range attrs {
		if attr == nil {
			continue
		}
		path := joinSchemaPath(prefix, attr.Name)
		isComputed := attr.Computed || parentComputed
		isOutputOnly := (attr.Computed && !attr.Optional && !attr.Required) || parentOutputOnly
		isSensitive := attr.Sensitive || parentSensitive

		var node *outputSchemaNode
		if attr.NestedType != nil {
			node = &outputSchemaNode{
				Name:          attr.Name,
				Path:          path,
				IsComputed:    isComputed,
				IsOutputOnly:  isOutputOnly,
				IsSensitive:   isSensitive,
				Kind:          outputFieldKindObject,
				ContainerKind: v6ObjectContainerKind(attr.NestedType.Nesting),
				Children:      make(map[string]*outputSchemaNode),
			}
			walkV6Attributes(path, attr.NestedType.Attributes, isComputed, isOutputOnly, isSensitive, node.Children, byPath)
		} else {
			node = buildNodeFromTFType(attr.Name, path, attr.Type, isComputed, isOutputOnly, isSensitive, byPath)
		}
		dest[attr.Name] = node
		byPath[path] = node
	}
}

func v6BlockContainerKind(nesting tfprotov6.SchemaNestedBlockNestingMode) outputContainerKind {
	switch nesting {
	case tfprotov6.SchemaNestedBlockNestingModeSingle, tfprotov6.SchemaNestedBlockNestingModeGroup:
		return outputContainerSingleObject
	case tfprotov6.SchemaNestedBlockNestingModeMap:
		return outputContainerMap
	default:
		return outputContainerListOrSet
	}
}

func v6ObjectContainerKind(nesting tfprotov6.SchemaObjectNestingMode) outputContainerKind {
	switch nesting {
	case tfprotov6.SchemaObjectNestingModeSingle:
		return outputContainerSingleObject
	case tfprotov6.SchemaObjectNestingModeMap:
		return outputContainerMap
	default:
		return outputContainerListOrSet
	}
}

func buildNodeFromTFType(
	name string,
	path string,
	ty tftypes.Type,
	isComputed bool,
	isOutputOnly bool,
	isSensitive bool,
	byPath map[string]*outputSchemaNode,
) *outputSchemaNode {
	node := &outputSchemaNode{
		Name:         name,
		Path:         path,
		IsComputed:   isComputed,
		IsOutputOnly: isOutputOnly,
		IsSensitive:  isSensitive,
	}
	if ty == nil {
		node.Kind = outputFieldKindUnknown
		return node
	}

	switch t := ty.(type) {
	case tftypes.Object:
		node.Kind = outputFieldKindObject
		node.ContainerKind = outputContainerSingleObject
		node.Children = make(map[string]*outputSchemaNode, len(t.AttributeTypes))
		for childName, childType := range t.AttributeTypes {
			childPath := joinSchemaPath(path, childName)
			childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, byPath)
			node.Children[childName] = childNode
			byPath[childPath] = childNode
		}
	case tftypes.List:
		if obj, ok := t.ElementType.(tftypes.Object); ok {
			node.Kind = outputFieldKindObject
			node.ContainerKind = outputContainerListOrSet
			node.Children = make(map[string]*outputSchemaNode, len(obj.AttributeTypes))
			for childName, childType := range obj.AttributeTypes {
				childPath := joinSchemaPath(path, childName)
				childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, byPath)
				node.Children[childName] = childNode
				byPath[childPath] = childNode
			}
		} else {
			node.Kind = outputFieldKindCollection
		}
	case tftypes.Set:
		if obj, ok := t.ElementType.(tftypes.Object); ok {
			node.Kind = outputFieldKindObject
			node.ContainerKind = outputContainerListOrSet
			node.Children = make(map[string]*outputSchemaNode, len(obj.AttributeTypes))
			for childName, childType := range obj.AttributeTypes {
				childPath := joinSchemaPath(path, childName)
				childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, byPath)
				node.Children[childName] = childNode
				byPath[childPath] = childNode
			}
		} else {
			node.Kind = outputFieldKindCollection
		}
	case tftypes.Map:
		if obj, ok := t.ElementType.(tftypes.Object); ok {
			node.Kind = outputFieldKindObject
			node.ContainerKind = outputContainerMap
			node.Children = make(map[string]*outputSchemaNode, len(obj.AttributeTypes))
			for childName, childType := range obj.AttributeTypes {
				childPath := joinSchemaPath(path, childName)
				childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, byPath)
				node.Children[childName] = childNode
				byPath[childPath] = childNode
			}
		} else {
			node.Kind = outputFieldKindMap
		}
	case tftypes.Tuple:
		node.Kind = outputFieldKindCollection
	default:
		switch {
		case ty.Is(tftypes.String):
			node.Kind = outputFieldKindString
		case ty.Is(tftypes.Number):
			node.Kind = outputFieldKindNumber
		case ty.Is(tftypes.Bool):
			node.Kind = outputFieldKindBool
		default:
			node.Kind = outputFieldKindUnknown
		}
	}
	return node
}

func joinSchemaPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func collectOutputLeaves(nodes map[string]*outputSchemaNode) []string {
	var out []string
	var walk func(m map[string]*outputSchemaNode)
	walk = func(m map[string]*outputSchemaNode) {
		for _, node := range m {
			if len(node.Children) > 0 {
				walk(node.Children)
				continue
			}
			if node.IsOutputOnly {
				out = append(out, node.Path)
			}
		}
	}
	walk(nodes)
	sort.Strings(out)
	return out
}

// evaluateOutputField evaluates a canonical index-free schema path against a
// resource's AttributeValues map from tfjson.State.
func evaluateOutputField(attrs map[string]interface{}, ros *resourceOutputSchema, fieldPath string) OutputFieldStatus {
	if ros == nil || attrs == nil {
		return OutputFieldUnset
	}
	segments := strings.Split(fieldPath, ".")
	rootNode, ok := ros.Root[segments[0]]
	if !ok {
		return OutputFieldUnset
	}
	return evalSchemaPath(attrs[segments[0]], rootNode, segments[1:], ros.IsSDKv2)
}

func evalSchemaPath(current interface{}, node *outputSchemaNode, rest []string, isSDKv2 bool) OutputFieldStatus {
	if node == nil {
		return OutputFieldUnset
	}
	if len(rest) == 0 {
		return evalLeafValue(current, node, isSDKv2)
	}
	childNode, ok := node.Children[rest[0]]
	if !ok {
		return OutputFieldUnset
	}
	if current == nil {
		return OutputFieldParentAbsent
	}

	switch node.ContainerKind {
	case outputContainerListOrSet:
		sl, ok := current.([]interface{})
		if !ok || len(sl) == 0 {
			return OutputFieldParentAbsent
		}
		var best OutputFieldStatus
		for _, elem := range sl {
			elemMap, ok := elem.(map[string]interface{})
			if !ok {
				continue
			}
			st := evalSchemaPath(elemMap[rest[0]], childNode, rest[1:], isSDKv2)
			best = bestOutputFieldStatus(best, st)
			if best == OutputFieldPopulated {
				return OutputFieldPopulated
			}
		}
		if best == "" {
			return OutputFieldParentAbsent
		}
		return best
	case outputContainerSingleObject:
		m, ok := current.(map[string]interface{})
		if !ok || len(m) == 0 {
			return OutputFieldParentAbsent
		}
		return evalSchemaPath(m[rest[0]], childNode, rest[1:], isSDKv2)
	case outputContainerMap:
		m, ok := current.(map[string]interface{})
		if !ok || len(m) == 0 {
			return OutputFieldParentAbsent
		}
		var best OutputFieldStatus
		for _, elem := range m {
			elemMap, ok := elem.(map[string]interface{})
			if !ok {
				continue
			}
			st := evalSchemaPath(elemMap[rest[0]], childNode, rest[1:], isSDKv2)
			best = bestOutputFieldStatus(best, st)
			if best == OutputFieldPopulated {
				return OutputFieldPopulated
			}
		}
		if best == "" {
			return OutputFieldParentAbsent
		}
		return best
	default:
		return OutputFieldUnset
	}
}

func evalLeafValue(val interface{}, node *outputSchemaNode, isSDKv2 bool) OutputFieldStatus {
	if val == nil {
		return OutputFieldUnset
	}
	switch node.Kind {
	case outputFieldKindString:
		if s, ok := val.(string); ok && s != "" {
			return OutputFieldPopulated
		}
		return OutputFieldUnset
	case outputFieldKindNumber:
		isZero, ok := isNumericZero(val)
		if !ok {
			return OutputFieldUnset
		}
		if !isZero || !isSDKv2 {
			return OutputFieldPopulated
		}
		return OutputFieldZeroOrUnset
	case outputFieldKindBool:
		b, ok := val.(bool)
		if !ok {
			return OutputFieldUnset
		}
		if b || !isSDKv2 {
			return OutputFieldPopulated
		}
		return OutputFieldZeroOrUnset
	case outputFieldKindCollection:
		if sl, ok := val.([]interface{}); ok && len(sl) > 0 {
			return OutputFieldPopulated
		}
		return OutputFieldUnset
	case outputFieldKindMap:
		if m, ok := val.(map[string]interface{}); ok && len(m) > 0 {
			return OutputFieldPopulated
		}
		return OutputFieldUnset
	case outputFieldKindObject:
		switch node.ContainerKind {
		case outputContainerListOrSet:
			if sl, ok := val.([]interface{}); ok && len(sl) > 0 {
				return OutputFieldPopulated
			}
			return OutputFieldUnset
		case outputContainerMap:
			if m, ok := val.(map[string]interface{}); ok && len(m) > 0 {
				return OutputFieldPopulated
			}
			return OutputFieldUnset
		case outputContainerSingleObject:
			m, ok := val.(map[string]interface{})
			if !ok {
				return OutputFieldUnset
			}
			if len(node.Children) == 0 {
				return OutputFieldPopulated
			}
			var best OutputFieldStatus
			for childName, childNode := range node.Children {
				st := evalLeafValue(m[childName], childNode, isSDKv2)
				best = bestOutputFieldStatus(best, st)
				if best == OutputFieldPopulated {
					return OutputFieldPopulated
				}
			}
			if best == "" {
				return OutputFieldUnset
			}
			return best
		default:
			return OutputFieldUnset
		}
	default:
		switch v := val.(type) {
		case string:
			if v != "" {
				return OutputFieldPopulated
			}
			return OutputFieldUnset
		case []interface{}:
			if len(v) > 0 {
				return OutputFieldPopulated
			}
			return OutputFieldUnset
		case map[string]interface{}:
			if len(v) > 0 {
				return OutputFieldPopulated
			}
			return OutputFieldUnset
		default:
			return OutputFieldPopulated
		}
	}
}

func isNumericZero(val interface{}) (isZero bool, ok bool) {
	switch n := val.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i == 0, true
		}
		if f, err := n.Float64(); err == nil {
			return f == 0 && !math.IsNaN(f), true
		}
		return false, false
	case float64:
		return n == 0 && !math.IsNaN(n), true
	case float32:
		return n == 0, true
	case int:
		return n == 0, true
	case int64:
		return n == 0, true
	case int32:
		return n == 0, true
	case uint:
		return n == 0, true
	case uint64:
		return n == 0, true
	case uint32:
		return n == 0, true
	default:
		return false, false
	}
}

type outputFieldSelector struct {
	raw     string
	mode    tfjson.ResourceMode
	resType string
	address string // empty when matching any instance of resType
}

func (s outputFieldSelector) matches(res *tfjson.StateResource) bool {
	if res == nil || res.Mode != s.mode || res.Type != s.resType {
		return false
	}
	if s.address == "" {
		return true
	}
	if res.Address == s.address {
		return true
	}
	// If the selector omitted an instance key (e.g. "google_foo.bar"), match
	// count/for_each instances such as "google_foo.bar[0]" or `google_foo.bar["a"]`.
	if !strings.Contains(s.address, "[") && stripResourceInstanceIndex(res.Address) == s.address {
		return true
	}
	return false
}

func stripResourceInstanceIndex(addr string) string {
	idx := strings.LastIndex(addr, "[")
	if idx == -1 {
		return addr
	}
	// Only strip a trailing "[...]" segment on the resource name, not module keys.
	if strings.LastIndex(addr, ".") < idx && strings.HasSuffix(addr, "]") {
		return addr[:idx]
	}
	return addr
}

func parseOutputFieldSelector(raw string) (outputFieldSelector, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return outputFieldSelector{}, errors.New("empty resource selector")
	}

	// Module-qualified address: module.foo.google_bar.baz or module.foo.data.google_bar.baz
	if strings.HasPrefix(raw, "module.") {
		// Find the resource segment after the last module.<name>.
		parts := strings.Split(raw, ".")
		var mode tfjson.ResourceMode
		var resType string
		for i := 0; i < len(parts); i++ {
			if parts[i] == "module" {
				i++ // skip module name
				continue
			}
			if parts[i] == "data" {
				if i+2 >= len(parts) {
					return outputFieldSelector{}, fmt.Errorf("invalid module data source address %q", raw)
				}
				mode = tfjson.DataResourceMode
				resType = parts[i+1]
				break
			}
			if i+1 >= len(parts) {
				return outputFieldSelector{}, fmt.Errorf("invalid module resource address %q", raw)
			}
			mode = tfjson.ManagedResourceMode
			resType = parts[i]
			break
		}
		if resType == "" {
			return outputFieldSelector{}, fmt.Errorf("invalid module resource address %q", raw)
		}
		return outputFieldSelector{
			raw:     raw,
			mode:    mode,
			resType: resType,
			address: raw,
		}, nil
	}

	if strings.HasPrefix(raw, "data.") {
		rest := strings.TrimPrefix(raw, "data.")
		if rest == "" {
			return outputFieldSelector{}, fmt.Errorf("invalid data source selector %q", raw)
		}
		if dot := strings.Index(rest, "."); dot >= 0 {
			resType := rest[:dot]
			name := rest[dot+1:]
			if resType == "" || name == "" {
				return outputFieldSelector{}, fmt.Errorf("invalid data source address %q", raw)
			}
			return outputFieldSelector{
				raw:     raw,
				mode:    tfjson.DataResourceMode,
				resType: resType,
				address: raw,
			}, nil
		}
		return outputFieldSelector{
			raw:     raw,
			mode:    tfjson.DataResourceMode,
			resType: rest,
		}, nil
	}

	if dot := strings.Index(raw, "."); dot >= 0 {
		resType := raw[:dot]
		name := raw[dot+1:]
		if resType == "" || name == "" {
			return outputFieldSelector{}, fmt.Errorf("invalid resource address %q", raw)
		}
		return outputFieldSelector{
			raw:     raw,
			mode:    tfjson.ManagedResourceMode,
			resType: resType,
			address: raw,
		}, nil
	}

	return outputFieldSelector{
		raw:     raw,
		mode:    tfjson.ManagedResourceMode,
		resType: raw,
	}, nil
}

type outputFieldExpectation struct {
	selector        outputFieldSelector
	fieldPath       string
	allowZero       bool
	requireResource bool
	source          string // e.g. "AssertOutputFieldsSet" or EnvAssertOutputFields
}

func parseOutputFieldPathSpec(raw string) (fieldPath string, allowZero bool, err error) {
	orig := strings.TrimSpace(raw)
	if orig == "" {
		return "", false, errors.New("empty field path")
	}
	fieldPath = orig
	if q := strings.Index(orig, "?"); q >= 0 {
		mod := orig[q+1:]
		if mod != "zero" {
			return "", false, fmt.Errorf("unsupported modifier %q in field spec %q (supported: ?zero)", mod, orig)
		}
		allowZero = true
		fieldPath = strings.TrimSpace(orig[:q])
		if fieldPath == "" {
			return "", false, fmt.Errorf("empty field path before modifier in %q", orig)
		}
	}
	return fieldPath, allowZero, nil
}

func parseOutputFieldSpecEnv(rawSpec string, requireResource bool, source string, idx *outputSchemaIndex) ([]outputFieldExpectation, error) {
	rawSpec = strings.TrimSpace(rawSpec)
	if rawSpec == "" {
		return nil, nil
	}

	var entries map[string][]string
	if strings.HasPrefix(rawSpec, "@") {
		filePath := strings.TrimSpace(strings.TrimPrefix(rawSpec, "@"))
		data, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("%s: failed to read %q: %w", source, filePath, err)
		}
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, fmt.Errorf("%s: failed to parse JSON from %q: %w", source, filePath, err)
		}
	} else {
		entries = make(map[string][]string)
		normalized := strings.ReplaceAll(rawSpec, "\n", ";")
		for _, item := range strings.Split(normalized, ";") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			colon := strings.Index(item, ":")
			if colon <= 0 || colon == len(item)-1 {
				return nil, fmt.Errorf("%s: invalid entry %q (expected `<selector>:<field1>,<field2>`)", source, item)
			}
			sel := strings.TrimSpace(item[:colon])
			fieldsRaw := item[colon+1:]
			for _, f := range strings.Split(fieldsRaw, ",") {
				f = strings.TrimSpace(f)
				if f == "" {
					continue
				}
				entries[sel] = append(entries[sel], f)
			}
		}
	}

	selectorKeys := make([]string, 0, len(entries))
	for k := range entries {
		selectorKeys = append(selectorKeys, k)
	}
	sort.Strings(selectorKeys)

	var out []outputFieldExpectation
	for _, selRaw := range selectorKeys {
		sel, err := parseOutputFieldSelector(selRaw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", source, err)
		}
		expanded, err := expandAndValidateExpectations(sel, entries[selRaw], false, requireResource, source, idx)
		if err != nil {
			return nil, err
		}
		out = append(out, expanded...)
	}
	return out, nil
}

func expandAndValidateExpectations(
	sel outputFieldSelector,
	fieldSpecs []string,
	defaultAllowZero bool,
	requireResource bool,
	source string,
	idx *outputSchemaIndex,
) ([]outputFieldExpectation, error) {
	if len(fieldSpecs) == 0 {
		return nil, fmt.Errorf("%s: no field paths specified for %q", source, sel.raw)
	}
	ros, ok := idx.get(sel.mode, sel.resType)
	if !ok {
		kind := "resource"
		if sel.mode == tfjson.DataResourceMode {
			kind = "data source"
		}
		return nil, fmt.Errorf("%s: unknown %s type %q", source, kind, sel.resType)
	}

	var out []outputFieldExpectation
	seen := make(map[string]bool)
	for _, rawField := range fieldSpecs {
		fieldPath, allowZeroMod, err := parseOutputFieldPathSpec(rawField)
		if err != nil {
			return nil, fmt.Errorf("%s (%s): %w", source, sel.raw, err)
		}
		allowZero := defaultAllowZero || allowZeroMod
		if fieldPath == "*" {
			if len(ros.OutputLeaves) == 0 {
				return nil, fmt.Errorf("%s (%s): resource has no Computed-only output fields", source, sel.raw)
			}
			for _, leaf := range ros.OutputLeaves {
				if seen[leaf] {
					continue
				}
				seen[leaf] = true
				out = append(out, outputFieldExpectation{
					selector:        sel,
					fieldPath:       leaf,
					allowZero:       allowZero,
					requireResource: requireResource,
					source:          source,
				})
			}
			continue
		}

		node, ok := ros.NodesByPath[fieldPath]
		if !ok {
			return nil, fmt.Errorf("%s (%s): field %q not found in schema of %q%s", source, sel.raw, fieldPath, sel.resType, fieldPathIndexHint(fieldPath))
		}
		if !node.IsComputed {
			return nil, fmt.Errorf("%s (%s): field %q on %q is not Computed in schema", source, sel.raw, fieldPath, sel.resType)
		}
		if seen[fieldPath] {
			continue
		}
		seen[fieldPath] = true
		out = append(out, outputFieldExpectation{
			selector:        sel,
			fieldPath:       fieldPath,
			allowZero:       allowZero,
			requireResource: requireResource,
			source:          source,
		})
	}
	return out, nil
}

func fieldPathIndexHint(fieldPath string) string {
	for _, seg := range strings.Split(fieldPath, ".") {
		if seg == "#" || seg == "%" {
			return " (use index-free schema path without `.#` or `.%`)"
		}
		if _, err := strconv.Atoi(seg); err == nil {
			return " (use index-free schema path without numeric indices, e.g. `block.field` instead of `block.0.field`)"
		}
	}
	return ""
}

type observedFieldKey struct {
	mode      tfjson.ResourceMode
	resType   string
	address   string
	fieldPath string
}

type observedFieldRecord struct {
	status    OutputFieldStatus
	firstStep int
	phase     string
	isSDKv2   bool
}

type observedResourceKey struct {
	mode    tfjson.ResourceMode
	resType string
	address string
}

type outputFieldSession struct {
	mu                sync.Mutex
	testName          string
	schemaIndex       *outputSchemaIndex
	expectations      []outputFieldExpectation
	envInitialized    bool
	reportDir         string
	observeAll        bool
	observeTargets    []outputFieldExpectation // non-empty when EnvObserveOutputFields is set
	observedResources map[observedResourceKey]struct{}
	observedFields    map[observedFieldKey]observedFieldRecord
}

var (
	outputFieldSessionsLock sync.RWMutex
	outputFieldSessions     = make(map[string]*outputFieldSession)
	outputReportFileLock    sync.Mutex
)

func getOutputFieldSession(testName string) *outputFieldSession {
	outputFieldSessionsLock.RLock()
	s := outputFieldSessions[testName]
	outputFieldSessionsLock.RUnlock()
	return s
}

func getOrCreateOutputFieldSession(t *testing.T, idx *outputSchemaIndex) *outputFieldSession {
	t.Helper()
	testName := t.Name()
	outputFieldSessionsLock.Lock()
	if s, ok := outputFieldSessions[testName]; ok {
		outputFieldSessionsLock.Unlock()
		return s
	}
	s := &outputFieldSession{
		testName:          testName,
		schemaIndex:       idx,
		observedResources: make(map[observedResourceKey]struct{}),
		observedFields:    make(map[observedFieldKey]observedFieldRecord),
	}
	outputFieldSessions[testName] = s
	outputFieldSessionsLock.Unlock()

	t.Cleanup(func() {
		outputFieldSessionsLock.Lock()
		delete(outputFieldSessions, testName)
		outputFieldSessionsLock.Unlock()
		s.finalize(t)
	})
	return s
}

func (s *outputFieldSession) initFromEnv() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.envInitialized {
		return nil
	}
	s.envInitialized = true

	if rawAssert := strings.TrimSpace(os.Getenv(EnvAssertOutputFields)); rawAssert != "" {
		reqRes := isEnvTruthy(os.Getenv(EnvAssertOutputFieldsRequireResource))
		exps, err := parseOutputFieldSpecEnv(rawAssert, reqRes, EnvAssertOutputFields, s.schemaIndex)
		if err != nil {
			return err
		}
		s.expectations = append(s.expectations, exps...)
	}

	if reportDir := strings.TrimSpace(os.Getenv(EnvOutputReportDir)); reportDir != "" {
		s.reportDir = reportDir
		rawObserve := strings.TrimSpace(os.Getenv(EnvObserveOutputFields))
		if rawObserve == "" {
			s.observeAll = true
		} else {
			obsExps, err := parseOutputFieldSpecEnv(rawObserve, false, EnvObserveOutputFields, s.schemaIndex)
			if err != nil {
				return err
			}
			s.observeTargets = obsExps
		}
	}
	return nil
}

func isEnvTruthy(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true" || v == "yes"
}

func (s *outputFieldSession) observeState(state *tfjson.State, stepNum int, phase string) {
	if state == nil || state.Values == nil || state.Values.RootModule == nil {
		return
	}
	var resources []*tfjson.StateResource
	collectModuleResources(state.Values.RootModule, &resources)
	if len(resources) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, res := range resources {
		if res == nil || !strings.HasPrefix(res.Type, "google_") {
			continue
		}
		ros, ok := s.schemaIndex.get(res.Mode, res.Type)
		if !ok {
			continue
		}
		s.observedResources[observedResourceKey{
			mode:    res.Mode,
			resType: res.Type,
			address: res.Address,
		}] = struct{}{}

		fieldsToEval := s.fieldsToEvaluateLocked(res, ros)
		for _, fieldPath := range fieldsToEval {
			st := evaluateOutputField(res.AttributeValues, ros, fieldPath)
			key := observedFieldKey{
				mode:      res.Mode,
				resType:   res.Type,
				address:   res.Address,
				fieldPath: fieldPath,
			}
			prev, exists := s.observedFields[key]
			if !exists || outputFieldStatusRank(st) > outputFieldStatusRank(prev.status) {
				s.observedFields[key] = observedFieldRecord{
					status:    st,
					firstStep: stepNum,
					phase:     phase,
					isSDKv2:   ros.IsSDKv2,
				}
			}
		}
	}
}

func (s *outputFieldSession) fieldsToEvaluateLocked(res *tfjson.StateResource, ros *resourceOutputSchema) []string {
	fieldSet := make(map[string]struct{})
	if s.observeAll {
		for _, leaf := range ros.OutputLeaves {
			fieldSet[leaf] = struct{}{}
		}
	} else {
		for _, target := range s.observeTargets {
			if target.selector.matches(res) {
				fieldSet[target.fieldPath] = struct{}{}
			}
		}
	}
	for _, exp := range s.expectations {
		if exp.selector.matches(res) {
			fieldSet[exp.fieldPath] = struct{}{}
		}
	}
	if len(fieldSet) == 0 {
		return nil
	}
	out := make([]string, 0, len(fieldSet))
	for f := range fieldSet {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func collectModuleResources(mod *tfjson.StateModule, out *[]*tfjson.StateResource) {
	if mod == nil {
		return
	}
	*out = append(*out, mod.Resources...)
	for _, child := range mod.ChildModules {
		collectModuleResources(child, out)
	}
}

func (s *outputFieldSession) finalize(t *testing.T) {
	if t.Skipped() {
		return
	}

	s.mu.Lock()
	reportDir := s.reportDir
	entries := s.buildReportEntriesLocked(t.Failed())
	var failures []string
	if !t.Failed() {
		failures = s.evaluateExpectationsLocked()
	}
	s.mu.Unlock()

	if reportDir != "" && len(entries) > 0 {
		if err := appendOutputFieldReport(reportDir, entries); err != nil {
			t.Errorf("failed to write output-field report to %q: %v", reportDir, err)
		}
	}

	for _, msg := range failures {
		t.Error(msg)
	}
}

func (s *outputFieldSession) buildReportEntriesLocked(testFailed bool) []OutputFieldReportEntry {
	if s.reportDir == "" || len(s.observedFields) == 0 {
		return nil
	}
	keys := make([]observedFieldKey, 0, len(s.observedFields))
	for k := range s.observedFields {
		// When TF_ACC_OBSERVE_OUTPUT_FIELDS is set, limit report entries to observed targets.
		if !s.observeAll && len(s.observeTargets) > 0 {
			matched := false
			res := &tfjson.StateResource{Mode: k.mode, Type: k.resType, Address: k.address}
			for _, target := range s.observeTargets {
				if target.fieldPath == k.fieldPath && target.selector.matches(res) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].address != keys[j].address {
			return keys[i].address < keys[j].address
		}
		return keys[i].fieldPath < keys[j].fieldPath
	})

	entries := make([]OutputFieldReportEntry, 0, len(keys))
	for _, k := range keys {
		rec := s.observedFields[k]
		entries = append(entries, OutputFieldReportEntry{
			TestName:     s.testName,
			ResourceType: k.resType,
			Mode:         string(k.mode),
			Address:      k.address,
			FieldPath:    k.fieldPath,
			Status:       rec.status,
			FirstStep:    rec.firstStep,
			Phase:        rec.phase,
			IsSDKv2:      rec.isSDKv2,
			TestFailed:   testFailed,
		})
	}
	return entries
}

func (s *outputFieldSession) evaluateExpectationsLocked() []string {
	var failures []string
	for _, exp := range s.expectations {
		var matchedAddresses []string
		for resKey := range s.observedResources {
			if exp.selector.matches(&tfjson.StateResource{
				Mode:    resKey.mode,
				Type:    resKey.resType,
				Address: resKey.address,
			}) {
				matchedAddresses = append(matchedAddresses, resKey.address)
			}
		}
		sort.Strings(matchedAddresses)

		if len(matchedAddresses) == 0 {
			if exp.requireResource {
				failures = append(failures, fmt.Sprintf(
					"%s: expected output field %q on %q to be set in state, but no matching resource was observed in any applied step",
					exp.source, exp.fieldPath, exp.selector.raw,
				))
			}
			continue
		}

		var best OutputFieldStatus
		for _, addr := range matchedAddresses {
			rec, ok := s.observedFields[observedFieldKey{
				mode:      exp.selector.mode,
				resType:   exp.selector.resType,
				address:   addr,
				fieldPath: exp.fieldPath,
			}]
			if ok {
				best = bestOutputFieldStatus(best, rec.status)
			}
		}

		if best == OutputFieldPopulated || (exp.allowZero && best == OutputFieldZeroOrUnset) {
			continue
		}

		if best == "" {
			best = OutputFieldUnset
		}
		hint := ""
		if best == OutputFieldZeroOrUnset {
			hint = " (SDKv2 numeric/bool zero value is ambiguous with unset; pass acctest.AllowZeroValue() or append `?zero` if 0/false is expected)"
		} else if best == OutputFieldParentAbsent {
			hint = " (enclosing nested block was empty/absent in all steps)"
		}
		failures = append(failures, fmt.Sprintf(
			"%s: output field %q on %q (matched %s) was not populated in state across any step (best status: %s)%s",
			exp.source, exp.fieldPath, exp.selector.raw, strings.Join(matchedAddresses, ", "), best, hint,
		))
	}
	return failures
}

func appendOutputFieldReport(reportDir string, entries []OutputFieldReportEntry) error {
	outputReportFileLock.Lock()
	defer outputReportFileLock.Unlock()

	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(reportDir, fmt.Sprintf("output-fields-%d.jsonl", os.Getpid()))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	for _, entry := range entries {
		if err := enc.Encode(entry); err != nil {
			return err
		}
	}
	return nil
}

type outputFieldPlanCheck struct {
	session *outputFieldSession
	stepNum int
	phase   string
}

var _ plancheck.PlanCheck = (*outputFieldPlanCheck)(nil)

func (c *outputFieldPlanCheck) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	if req.Plan == nil || req.Plan.PriorState == nil {
		return
	}
	c.session.observeState(req.Plan.PriorState, c.stepNum, c.phase)
}

func isOutputFieldTrackingEnabled(testName string) bool {
	if getOutputFieldSession(testName) != nil {
		return true
	}
	if strings.TrimSpace(os.Getenv(EnvAssertOutputFields)) != "" {
		return true
	}
	if strings.TrimSpace(os.Getenv(EnvOutputReportDir)) != "" {
		return true
	}
	return false
}

// extendWithOutputFieldChecks attaches zero-overhead PlanChecks reading
// plan.PriorState on eligible Config and RefreshState steps when output-field
// assertions or reporting are active for t.
func extendWithOutputFieldChecks(t *testing.T, c resource.TestCase) resource.TestCase {
	t.Helper()
	if !isOutputFieldTrackingEnabled(t.Name()) {
		return c
	}

	idx, err := loadProviderOutputSchemas()
	if err != nil {
		t.Fatalf("failed to load provider schemas for output-field checking: %v", err)
	}
	session := getOrCreateOutputFieldSession(t, idx)
	if err := session.initFromEnv(); err != nil {
		t.Fatal(err)
	}

	updatedSteps := make([]resource.TestStep, len(c.Steps))
	for i, step := range c.Steps {
		if step.ExpectError == nil && !step.PlanOnly && !step.Destroy && !step.ImportState && !step.Query && !step.StateStore {
			stepNum := i + 1
			hasConfig := strings.TrimSpace(step.Config) != "" || step.ConfigFile != nil || step.ConfigDirectory != nil
			if hasConfig {
				pre := make([]plancheck.PlanCheck, len(step.ConfigPlanChecks.PostApplyPreRefresh), len(step.ConfigPlanChecks.PostApplyPreRefresh)+1)
				copy(pre, step.ConfigPlanChecks.PostApplyPreRefresh)
				step.ConfigPlanChecks.PostApplyPreRefresh = append(pre, &outputFieldPlanCheck{
					session: session,
					stepNum: stepNum,
					phase:   "post_apply_pre_refresh",
				})

				post := make([]plancheck.PlanCheck, len(step.ConfigPlanChecks.PostApplyPostRefresh), len(step.ConfigPlanChecks.PostApplyPostRefresh)+1)
				copy(post, step.ConfigPlanChecks.PostApplyPostRefresh)
				step.ConfigPlanChecks.PostApplyPostRefresh = append(post, &outputFieldPlanCheck{
					session: session,
					stepNum: stepNum,
					phase:   "post_apply_post_refresh",
				})
			} else if step.RefreshState {
				postRefresh := make([]plancheck.PlanCheck, len(step.RefreshPlanChecks.PostRefresh), len(step.RefreshPlanChecks.PostRefresh)+1)
				copy(postRefresh, step.RefreshPlanChecks.PostRefresh)
				step.RefreshPlanChecks.PostRefresh = append(postRefresh, &outputFieldPlanCheck{
					session: session,
					stepNum: stepNum,
					phase:   "post_refresh",
				})
			}
		}
		updatedSteps[i] = step
	}
	c.Steps = updatedSteps
	return c
}

// AssertOutputFieldsSet registers a test-scoped assertion that every listed
// Computed field path (in index-free schema dot notation, e.g. "creation_timestamp"
// or "used_by.reference") is populated in Terraform state on at least one instance
// of resourceType (prefix with "data." for data sources) during t.
//
// Call before acctest.VcrTest(t, ...). Verified in t.Cleanup unless t failed or
// was skipped.
func AssertOutputFieldsSet(t *testing.T, resourceType string, fieldPaths ...string) {
	t.Helper()
	AssertOutputFieldsSetWithOptions(t, resourceType, fieldPaths)
}

// AssertOutputFieldsSetWithOptions is like AssertOutputFieldsSet with additional
// OutputFieldOption modifiers such as AllowZeroValue().
func AssertOutputFieldsSetWithOptions(t *testing.T, resourceType string, fieldPaths []string, opts ...OutputFieldOption) {
	t.Helper()
	registerOutputFieldAssertion(t, resourceType, false, fieldPaths, opts...)
}

// AssertResourceOutputFieldsSet registers a test-scoped assertion scoped to a
// specific Terraform resource or data source address (e.g.
// "google_compute_storage_pool.default" or "data.google_compute_network_endpoint_group.default").
//
// Call before acctest.VcrTest(t, ...). Verified in t.Cleanup unless t failed or
// was skipped.
func AssertResourceOutputFieldsSet(t *testing.T, resourceAddr string, fieldPaths ...string) {
	t.Helper()
	AssertResourceOutputFieldsSetWithOptions(t, resourceAddr, fieldPaths)
}

// AssertResourceOutputFieldsSetWithOptions is like AssertResourceOutputFieldsSet
// with additional OutputFieldOption modifiers such as AllowZeroValue().
func AssertResourceOutputFieldsSetWithOptions(t *testing.T, resourceAddr string, fieldPaths []string, opts ...OutputFieldOption) {
	t.Helper()
	registerOutputFieldAssertion(t, resourceAddr, true, fieldPaths, opts...)
}

func registerOutputFieldAssertion(t *testing.T, rawSelector string, requireAddress bool, fieldPaths []string, opts ...OutputFieldOption) {
	t.Helper()
	source := "AssertOutputFieldsSet"
	if requireAddress {
		source = "AssertResourceOutputFieldsSet"
	}

	sel, err := parseOutputFieldSelector(rawSelector)
	if err != nil {
		t.Fatalf("%s: %v", source, err)
	}
	if requireAddress && sel.address == "" {
		t.Fatalf("%s: expected a resource address (e.g. \"google_foo.bar\"), got type-only selector %q", source, rawSelector)
	}
	if !requireAddress && sel.address != "" {
		t.Fatalf("%s: expected a resource type (e.g. \"google_foo\" or \"data.google_foo\"), got address %q (use AssertResourceOutputFieldsSet)", source, rawSelector)
	}

	idx, err := loadProviderOutputSchemas()
	if err != nil {
		t.Fatalf("%s: failed to load provider schemas: %v", source, err)
	}

	var defaultExp outputFieldExpectation
	for _, opt := range opts {
		if opt != nil {
			opt(&defaultExp)
		}
	}

	exps, err := expandAndValidateExpectations(sel, fieldPaths, defaultExp.allowZero, true, source, idx)
	if err != nil {
		t.Fatal(err)
	}

	session := getOrCreateOutputFieldSession(t, idx)
	session.mu.Lock()
	session.expectations = append(session.expectations, exps...)
	session.mu.Unlock()
}
