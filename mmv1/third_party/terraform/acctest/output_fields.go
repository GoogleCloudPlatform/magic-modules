package acctest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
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
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	tpgprovider "github.com/hashicorp/terraform-provider-google/google/provider"
	"github.com/hashicorp/terraform-provider-google/google/registry"
)

const (
	// EnvAssertOutputFields enables package-level runtime assertions (evaluated once
	// at package exit in RunPackageTestMain) that listed output fields are populated
	// in Terraform state across the union of acceptance tests run in the resource's
	// owning package.
	//
	// Format: semicolon- or newline-separated `<selector>:<field1>,<field2>` entries,
	// or `@/path/to/file.json` containing a JSON object `map[string][]string`.
	//
	// Selectors:
	//   - `<resource_type>` (e.g. `google_compute_storage_pool`)
	//   - `data.<data_source_type>` (e.g. `data.google_compute_network_endpoint_group`)
	//   - `<resource_type>.<name>` or `data.<data_source_type>.<name>` (specific address)
	//
	// Field paths use index-free schema dot notation (e.g. `creation_timestamp`,
	// `used_by.reference`, `cdn_policy.signed_url_key_names`). Use `*` to expand to
	// all Computed-only leaf fields on the resource/data source, and append `?zero`
	// to permit SDKv2 numeric/bool zero values (`0` / `false`).
	EnvAssertOutputFields = "TF_ACC_ASSERT_OUTPUT_FIELDS"

	// EnvOutputReportDir enables lock-free per-package JSONL reporting of observed
	// output-field statuses into `<dir>/output-fields-<pkg>-<pid>.jsonl`. Raw
	// attribute values are never written to the report.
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
	Package      string            `json:"package,omitempty"`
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
	OwnerPackage string // Go service package name (e.g. "compute", "provider", "fwprovider")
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
	schemas       map[schemaLookupKey]*resourceOutputSchema
	knownPackages map[string]struct{}
}

func (idx *outputSchemaIndex) get(mode tfjson.ResourceMode, resType string) (*resourceOutputSchema, bool) {
	if idx == nil {
		return nil, false
	}
	s, ok := idx.schemas[schemaLookupKey{Mode: mode, Type: resType}]
	return s, ok
}

func (idx *outputSchemaIndex) isKnownPackage(pkg string) bool {
	if idx == nil || pkg == "" {
		return false
	}
	_, ok := idx.knownPackages[pkg]
	return ok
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
	knownPkgs := map[string]struct{}{
		"provider":   {},
		"fwprovider": {},
	}
	for _, p := range registry.ListProducts() {
		if p.Name != "" {
			knownPkgs[strings.ToLower(p.Name)] = struct{}{}
		}
	}

	idx := &outputSchemaIndex{
		schemas:       make(map[schemaLookupKey]*resourceOutputSchema),
		knownPackages: knownPkgs,
	}

	resProducts := registry.ResourceProductNames()
	dsProducts := registry.DataSourceProductNames()

	// SDKv2 provider schemas (Protocol v5), including test-only data sources exposed by GetSDKProvider.
	sdkProv := tpgprovider.Provider()
	sdkProv.DataSourcesMap["google_provider_config_sdk"] = tpgprovider.DataSourceGoogleProviderConfigSdk()
	v5Resp, err := sdkProv.GRPCProvider().GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	if err != nil {
		return nil, fmt.Errorf("failed to get SDKv2 provider schema: %w", err)
	}
	for resType, sch := range v5Resp.ResourceSchemas {
		owner := resolveSDKOwnerPackage(sdkProv.ResourcesMap[resType], resProducts[resType])
		idx.schemas[schemaLookupKey{Mode: tfjson.ManagedResourceMode, Type: resType}] =
			buildResourceOutputSchemaFromV5(tfjson.ManagedResourceMode, resType, owner, sch, true)
	}
	for dsType, sch := range v5Resp.DataSourceSchemas {
		owner := resolveSDKOwnerPackage(sdkProv.DataSourcesMap[dsType], dsProducts[dsType])
		if dsType == "google_provider_config_sdk" {
			owner = "provider"
		}
		idx.schemas[schemaLookupKey{Mode: tfjson.DataResourceMode, Type: dsType}] =
			buildResourceOutputSchemaFromV5(tfjson.DataResourceMode, dsType, owner, sch, true)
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
		owner := strings.ToLower(resProducts[resType])
		idx.schemas[schemaLookupKey{Mode: tfjson.ManagedResourceMode, Type: resType}] =
			buildResourceOutputSchemaFromV6(tfjson.ManagedResourceMode, resType, owner, sch, false)
	}
	for dsType, sch := range v6Resp.DataSourceSchemas {
		owner := strings.ToLower(dsProducts[dsType])
		if dsType == "google_provider_config_plugin_framework" {
			owner = "fwprovider"
		}
		idx.schemas[schemaLookupKey{Mode: tfjson.DataResourceMode, Type: dsType}] =
			buildResourceOutputSchemaFromV6(tfjson.DataResourceMode, dsType, owner, sch, false)
	}

	return idx, nil
}

func resolveSDKOwnerPackage(res *schema.Resource, registryProduct string) string {
	if res != nil {
		for _, fn := range []interface{}{res.ReadContext, res.Read, res.CreateContext, res.Create} {
			if pkg := servicePackageFromFunc(fn); pkg != "" {
				return pkg
			}
		}
	}
	return strings.ToLower(registryProduct)
}

func servicePackageFromFunc(fn interface{}) string {
	if fn == nil {
		return ""
	}
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return ""
	}
	rf := runtime.FuncForPC(v.Pointer())
	if rf == nil {
		return ""
	}
	// Example: github.com/hashicorp/terraform-provider-google/google/services/cloudbilling.dataSourceGoogleBillingAccountRead
	name := rf.Name()
	const marker = "/services/"
	idx := strings.Index(name, marker)
	if idx < 0 {
		return ""
	}
	rest := name[idx+len(marker):]
	if dot := strings.Index(rest, "."); dot > 0 {
		return rest[:dot]
	}
	return ""
}

func buildResourceOutputSchemaFromV5(mode tfjson.ResourceMode, resType, ownerPkg string, sch *tfprotov5.Schema, isSDKv2 bool) *resourceOutputSchema {
	ros := &resourceOutputSchema{
		Mode:         mode,
		Type:         resType,
		OwnerPackage: ownerPkg,
		IsSDKv2:      isSDKv2,
		Root:         make(map[string]*outputSchemaNode),
		NodesByPath:  make(map[string]*outputSchemaNode),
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

func buildResourceOutputSchemaFromV6(mode tfjson.ResourceMode, resType, ownerPkg string, sch *tfprotov6.Schema, isSDKv2 bool) *resourceOutputSchema {
	ros := &resourceOutputSchema{
		Mode:         mode,
		Type:         resType,
		OwnerPackage: ownerPkg,
		IsSDKv2:      isSDKv2,
		Root:         make(map[string]*outputSchemaNode),
		NodesByPath:  make(map[string]*outputSchemaNode),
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

	if strings.HasPrefix(raw, "module.") {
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
	selector  outputFieldSelector
	fieldPath string
	allowZero bool
	source    string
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

func parseOutputFieldSpecEnv(rawSpec string, source string, idx *outputSchemaIndex) ([]outputFieldExpectation, error) {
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
		expanded, err := expandAndValidateExpectations(sel, entries[selRaw], source, idx)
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
		fieldPath, allowZero, err := parseOutputFieldPathSpec(rawField)
		if err != nil {
			return nil, fmt.Errorf("%s (%s): %w", source, sel.raw, err)
		}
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
					selector:  sel,
					fieldPath: leaf,
					allowZero: allowZero,
					source:    source,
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
			selector:  sel,
			fieldPath: fieldPath,
			allowZero: allowZero,
			source:    source,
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

type packageObservedResourceKey struct {
	testName string
	mode     tfjson.ResourceMode
	resType  string
	address  string
}

type packageObservedFieldKey struct {
	testName  string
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

// packageOutputCollector accumulates output-field observations across all
// acctest.VcrTest runs in a Go test package process.
type packageOutputCollector struct {
	mu                sync.Mutex
	pkgName           string
	schemaIndex       *outputSchemaIndex
	expectations      []outputFieldExpectation
	reportDir         string
	observeAll        bool
	observeTargets    []outputFieldExpectation
	observedResources map[packageObservedResourceKey]struct{}
	observedFields    map[packageObservedFieldKey]observedFieldRecord
	failedTests       map[string]bool
	skippedTests      map[string]bool
}

func newPackageOutputCollector(pkgName string, idx *outputSchemaIndex) *packageOutputCollector {
	return &packageOutputCollector{
		pkgName:           pkgName,
		schemaIndex:       idx,
		observedResources: make(map[packageObservedResourceKey]struct{}),
		observedFields:    make(map[packageObservedFieldKey]observedFieldRecord),
		failedTests:       make(map[string]bool),
		skippedTests:      make(map[string]bool),
	}
}

func (c *packageOutputCollector) configure(assertRaw, reportDir, observeRaw string, tfAcc bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if tfAcc && strings.TrimSpace(assertRaw) != "" {
		exps, err := parseOutputFieldSpecEnv(assertRaw, EnvAssertOutputFields, c.schemaIndex)
		if err != nil {
			return err
		}
		c.expectations = exps
	}

	reportDir = strings.TrimSpace(reportDir)
	if reportDir != "" {
		c.reportDir = reportDir
		if strings.TrimSpace(observeRaw) == "" {
			c.observeAll = true
		} else {
			obs, err := parseOutputFieldSpecEnv(observeRaw, EnvObserveOutputFields, c.schemaIndex)
			if err != nil {
				return err
			}
			c.observeTargets = obs
		}
	}
	return nil
}

func (c *packageOutputCollector) observeState(testName string, state *tfjson.State, stepNum int, phase string) {
	if state == nil || state.Values == nil || state.Values.RootModule == nil {
		return
	}
	var resources []*tfjson.StateResource
	collectModuleResources(state.Values.RootModule, &resources)
	if len(resources) == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	for _, res := range resources {
		if res == nil || !strings.HasPrefix(res.Type, "google_") {
			continue
		}
		ros, ok := c.schemaIndex.get(res.Mode, res.Type)
		if !ok {
			continue
		}
		c.observedResources[packageObservedResourceKey{
			testName: testName,
			mode:     res.Mode,
			resType:  res.Type,
			address:  res.Address,
		}] = struct{}{}

		for _, fieldPath := range c.fieldsToEvaluateLocked(res, ros) {
			st := evaluateOutputField(res.AttributeValues, ros, fieldPath)
			key := packageObservedFieldKey{
				testName:  testName,
				mode:      res.Mode,
				resType:   res.Type,
				address:   res.Address,
				fieldPath: fieldPath,
			}
			prev, exists := c.observedFields[key]
			if !exists || outputFieldStatusRank(st) > outputFieldStatusRank(prev.status) {
				c.observedFields[key] = observedFieldRecord{
					status:    st,
					firstStep: stepNum,
					phase:     phase,
					isSDKv2:   ros.IsSDKv2,
				}
			}
		}
	}
}

func (c *packageOutputCollector) markTestResult(testName string, failed, skipped bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if failed {
		c.failedTests[testName] = true
	}
	if skipped {
		c.skippedTests[testName] = true
	}
}

func (c *packageOutputCollector) fieldsToEvaluateLocked(res *tfjson.StateResource, ros *resourceOutputSchema) []string {
	fieldSet := make(map[string]struct{})
	if c.observeAll {
		for _, leaf := range ros.OutputLeaves {
			fieldSet[leaf] = struct{}{}
		}
	} else {
		for _, target := range c.observeTargets {
			if target.selector.matches(res) {
				fieldSet[target.fieldPath] = struct{}{}
			}
		}
	}
	for _, exp := range c.expectations {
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

func (c *packageOutputCollector) buildReportEntriesLocked() []OutputFieldReportEntry {
	if c.reportDir == "" || len(c.observedFields) == 0 {
		return nil
	}
	keys := make([]packageObservedFieldKey, 0, len(c.observedFields))
	for k := range c.observedFields {
		if c.skippedTests[k.testName] {
			continue
		}
		if !c.observeAll && len(c.observeTargets) > 0 {
			matched := false
			res := &tfjson.StateResource{Mode: k.mode, Type: k.resType, Address: k.address}
			for _, target := range c.observeTargets {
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
		if keys[i].testName != keys[j].testName {
			return keys[i].testName < keys[j].testName
		}
		if keys[i].address != keys[j].address {
			return keys[i].address < keys[j].address
		}
		return keys[i].fieldPath < keys[j].fieldPath
	})

	entries := make([]OutputFieldReportEntry, 0, len(keys))
	for _, k := range keys {
		rec := c.observedFields[k]
		entries = append(entries, OutputFieldReportEntry{
			Package:      c.pkgName,
			TestName:     k.testName,
			ResourceType: k.resType,
			Mode:         string(k.mode),
			Address:      k.address,
			FieldPath:    k.fieldPath,
			Status:       rec.status,
			FirstStep:    rec.firstStep,
			Phase:        rec.phase,
			IsSDKv2:      rec.isSDKv2,
			TestFailed:   c.failedTests[k.testName],
		})
	}
	return entries
}

// evaluatePackageExpectationsLocked checks every expectation applicable to
// c.pkgName across the union of all passing tests in the package.
func (c *packageOutputCollector) evaluatePackageExpectationsLocked() []string {
	var failures []string
	for _, exp := range c.expectations {
		ros, _ := c.schemaIndex.get(exp.selector.mode, exp.selector.resType)
		ownerPkg := ""
		if ros != nil {
			ownerPkg = ros.OwnerPackage
		}

		// Collect all matching (testName, address) observations across the package.
		matchedTestsSet := make(map[string]struct{})
		var matchedKeys []packageObservedResourceKey
		for resKey := range c.observedResources {
			if c.skippedTests[resKey.testName] || c.failedTests[resKey.testName] {
				continue
			}
			if exp.selector.matches(&tfjson.StateResource{
				Mode:    resKey.mode,
				Type:    resKey.resType,
				Address: resKey.address,
			}) {
				matchedTestsSet[resKey.testName] = struct{}{}
				matchedKeys = append(matchedKeys, resKey)
			}
		}

		// Skip expectations owned by a different known package so multi-package
		// `go test ./google/services/...` runs only enforce each resource in its
		// owning package.
		if c.pkgName != "" && ownerPkg != "" && ownerPkg != c.pkgName && c.schemaIndex.isKnownPackage(ownerPkg) {
			continue
		}

		if len(matchedKeys) == 0 {
			// When this package owns the resource (or no package filter was set),
			// failing on 0 observations catches typos or incomplete -run filters.
			if c.pkgName == "" || ownerPkg == c.pkgName {
				failures = append(failures, fmt.Sprintf(
					"  - %s.%s: no test in package %q observed %q in Terraform state",
					exp.selector.raw, exp.fieldPath, c.pkgName, exp.selector.raw,
				))
			}
			continue
		}

		var best OutputFieldStatus
		for _, resKey := range matchedKeys {
			rec, ok := c.observedFields[packageObservedFieldKey{
				testName:  resKey.testName,
				mode:      resKey.mode,
				resType:   resKey.resType,
				address:   resKey.address,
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
		matchedTests := make([]string, 0, len(matchedTestsSet))
		for tn := range matchedTestsSet {
			matchedTests = append(matchedTests, tn)
		}
		sort.Strings(matchedTests)

		hint := ""
		if best == OutputFieldZeroOrUnset {
			hint = " (SDKv2 numeric/bool zero value is ambiguous with unset; append `?zero` if 0/false is expected)"
		} else if best == OutputFieldParentAbsent {
			hint = " (enclosing nested block was empty/absent across all matching tests)"
		}
		failures = append(failures, fmt.Sprintf(
			"  - %s.%s: not populated across package tests (best status: %s; observed in %d test(s): %s)%s",
			exp.selector.raw, exp.fieldPath, best, len(matchedTests), strings.Join(matchedTests, ", "), hint,
		))
	}
	return failures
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

func writeOutputFieldReport(reportDir, pkgName string, entries []OutputFieldReportEntry) error {
	if len(entries) == 0 {
		return nil
	}
	outputReportFileLock.Lock()
	defer outputReportFileLock.Unlock()

	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return err
	}
	fileName := fmt.Sprintf("output-fields-%d.jsonl", os.Getpid())
	if pkgName != "" {
		fileName = fmt.Sprintf("output-fields-%s-%d.jsonl", pkgName, os.Getpid())
	}
	path := filepath.Join(reportDir, fileName)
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
	collector *packageOutputCollector
	testName  string
	stepNum   int
	phase     string
}

var _ plancheck.PlanCheck = (*outputFieldPlanCheck)(nil)

func (c *outputFieldPlanCheck) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	if req.Plan == nil || req.Plan.PriorState == nil {
		return
	}
	c.collector.observeState(c.testName, req.Plan.PriorState, c.stepNum, c.phase)
}

var (
	activeCollectorLock    sync.Mutex
	activePackageCollector *packageOutputCollector
	managedByTestMain      bool
	outputReportFileLock   sync.Mutex
)

func isOutputFieldTrackingEnabled() bool {
	if strings.TrimSpace(os.Getenv(EnvOutputReportDir)) != "" {
		return true
	}
	if os.Getenv("TF_ACC") != "" && strings.TrimSpace(os.Getenv(EnvAssertOutputFields)) != "" {
		return true
	}
	return false
}

// RunPackageTestMain executes a package's tests and, when TF_ACC_ASSERT_OUTPUT_FIELDS
// or TF_ACC_OUTPUT_REPORT_DIR is set, evaluates package-wide output-field coverage
// across the union of all acceptance tests run in pkgName.
func RunPackageTestMain(m *testing.M, pkgName string) int {
	if !isOutputFieldTrackingEnabled() {
		return m.Run()
	}

	idx, err := loadProviderOutputSchemas()
	if err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: failed to load provider schemas: %v\n", err)
		return 1
	}

	collector := newPackageOutputCollector(pkgName, idx)
	if err := collector.configure(
		os.Getenv(EnvAssertOutputFields),
		os.Getenv(EnvOutputReportDir),
		os.Getenv(EnvObserveOutputFields),
		os.Getenv("TF_ACC") != "",
	); err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: %v\n", err)
		return 1
	}

	activeCollectorLock.Lock()
	activePackageCollector = collector
	managedByTestMain = true
	activeCollectorLock.Unlock()

	defer func() {
		activeCollectorLock.Lock()
		activePackageCollector = nil
		managedByTestMain = false
		activeCollectorLock.Unlock()
	}()

	exitCode := m.Run()
	return finalizePackageOutputCheck(collector, exitCode, os.Stderr)
}

func finalizePackageOutputCheck(collector *packageOutputCollector, exitCode int, stderr io.Writer) int {
	collector.mu.Lock()
	reportDir := collector.reportDir
	pkgName := collector.pkgName
	entries := collector.buildReportEntriesLocked()
	var failures []string
	if exitCode == 0 {
		failures = collector.evaluatePackageExpectationsLocked()
	}
	collector.mu.Unlock()

	if reportDir != "" && len(entries) > 0 {
		if err := writeOutputFieldReport(reportDir, pkgName, entries); err != nil {
			fmt.Fprintf(stderr, "output-fields: failed to write report to %q: %v\n", reportDir, err)
			if exitCode == 0 {
				exitCode = 1
			}
		}
	}

	if exitCode != 0 {
		return exitCode
	}

	if len(failures) > 0 {
		fmt.Fprintf(stderr, "FAIL: %s (package %s):\n%s\n", EnvAssertOutputFields, pkgName, strings.Join(failures, "\n"))
		return 1
	}
	return 0
}

func getOrInitCollectorForVcrTest(t *testing.T) (*packageOutputCollector, bool) {
	t.Helper()
	activeCollectorLock.Lock()
	if managedByTestMain && activePackageCollector != nil {
		c := activePackageCollector
		activeCollectorLock.Unlock()
		return c, true
	}
	activeCollectorLock.Unlock()

	// Fallback when a package does not wire TestMain: create a collector scoped to
	// this test so TF_ACC_OUTPUT_REPORT_DIR still captures telemetry safely under t.Parallel().
	idx, err := loadProviderOutputSchemas()
	if err != nil {
		t.Fatalf("failed to load provider schemas for output-field tracking: %v", err)
	}
	c := newPackageOutputCollector("", idx)
	if err := c.configure(
		os.Getenv(EnvAssertOutputFields),
		os.Getenv(EnvOutputReportDir),
		os.Getenv(EnvObserveOutputFields),
		os.Getenv("TF_ACC") != "",
	); err != nil {
		t.Fatal(err)
	}
	return c, false
}

// extendWithOutputFieldChecks attaches zero-overhead PlanChecks reading
// plan.PriorState on eligible Config and RefreshState steps when package-level
// output-field assertions or reporting are active.
func extendWithOutputFieldChecks(t *testing.T, c resource.TestCase) resource.TestCase {
	t.Helper()
	if !isOutputFieldTrackingEnabled() {
		return c
	}

	collector, hasTestMain := getOrInitCollectorForVcrTest(t)
	testName := t.Name()
	t.Cleanup(func() {
		collector.markTestResult(testName, t.Failed(), t.Skipped())
		if !hasTestMain {
			collector.mu.Lock()
			reportDir := collector.reportDir
			entries := collector.buildReportEntriesLocked()
			collector.mu.Unlock()
			if reportDir != "" && len(entries) > 0 {
				if err := writeOutputFieldReport(reportDir, "", entries); err != nil {
					t.Errorf("failed to write output-field report to %q: %v", reportDir, err)
				}
			}
		}
	})

	updatedSteps := make([]resource.TestStep, len(c.Steps))
	for i, step := range c.Steps {
		if step.ExpectError == nil && !step.PlanOnly && !step.Destroy && !step.ImportState && !step.Query && !step.StateStore {
			stepNum := i + 1
			hasConfig := strings.TrimSpace(step.Config) != "" || step.ConfigFile != nil || step.ConfigDirectory != nil
			if hasConfig {
				pre := make([]plancheck.PlanCheck, len(step.ConfigPlanChecks.PostApplyPreRefresh), len(step.ConfigPlanChecks.PostApplyPreRefresh)+1)
				copy(pre, step.ConfigPlanChecks.PostApplyPreRefresh)
				step.ConfigPlanChecks.PostApplyPreRefresh = append(pre, &outputFieldPlanCheck{
					collector: collector,
					testName:  testName,
					stepNum:   stepNum,
					phase:     "post_apply_pre_refresh",
				})

				post := make([]plancheck.PlanCheck, len(step.ConfigPlanChecks.PostApplyPostRefresh), len(step.ConfigPlanChecks.PostApplyPostRefresh)+1)
				copy(post, step.ConfigPlanChecks.PostApplyPostRefresh)
				step.ConfigPlanChecks.PostApplyPostRefresh = append(post, &outputFieldPlanCheck{
					collector: collector,
					testName:  testName,
					stepNum:   stepNum,
					phase:     "post_apply_post_refresh",
				})
			} else if step.RefreshState {
				postRefresh := make([]plancheck.PlanCheck, len(step.RefreshPlanChecks.PostRefresh), len(step.RefreshPlanChecks.PostRefresh)+1)
				copy(postRefresh, step.RefreshPlanChecks.PostRefresh)
				step.RefreshPlanChecks.PostRefresh = append(postRefresh, &outputFieldPlanCheck{
					collector: collector,
					testName:  testName,
					stepNum:   stepNum,
					phase:     "post_refresh",
				})
			}
		}
		updatedSteps[i] = step
	}
	c.Steps = updatedSteps
	return c
}
