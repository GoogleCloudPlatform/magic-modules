package acctest

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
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
	"gopkg.in/yaml.v2"
)

//go:embed output_fields_denylist.yaml
var embeddedOutputFieldsDenylist []byte

const (
	// EnvCheckOutputFields enables passive package-level output-field checking
	// inside RunPackageTestMain. Every non-deprecated Computed-only leaf field on
	// every resource/data source owned by the package and observed in passing
	// acceptance tests is checked across the union of tests in the package, minus
	// entries in output_fields_denylist.yaml.
	//
	// Values:
	//   - "1", "true", "error": fail the package if any non-denylisted output field
	//     was never populated across the package's tests.
	//   - "warn": print unpopulated output fields to stderr without failing.
	//   - unset / "0" / "false": disabled (zero overhead).
	EnvCheckOutputFields = "TF_ACC_CHECK_OUTPUT_FIELDS"

	// EnvOutputFieldsDenylist optionally specifies the path to an additional YAML
	// denylist file merged on top of the embedded output_fields_denylist.yaml.
	EnvOutputFieldsDenylist = "TF_ACC_OUTPUT_FIELDS_DENYLIST"

	// EnvOutputReportDir enables lock-free per-package JSONL reporting of observed
	// output-field statuses into `<dir>/output-fields-<pkg>-<pid>.jsonl`. Raw
	// attribute values are never written to the report.
	EnvOutputReportDir = "TF_ACC_OUTPUT_REPORT_DIR"
)

type outputCheckMode uint8

const (
	outputCheckOff outputCheckMode = iota
	outputCheckWarn
	outputCheckError
)

func parseOutputCheckMode(raw string) (outputCheckMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "0", "false", "off":
		return outputCheckOff, nil
	case "warn", "warning":
		return outputCheckWarn, nil
	case "1", "true", "error", "on":
		return outputCheckError, nil
	default:
		return outputCheckOff, fmt.Errorf("invalid %s=%q (expected 1/true/error, warn, or 0/false)", EnvCheckOutputFields, raw)
	}
}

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
	Denylisted   string            `json:"denylisted,omitempty"` // "", "ignore", or "allow_zero"
	FirstStep    int               `json:"first_step,omitempty"`
	Phase        string            `json:"phase,omitempty"`
	IsSDKv2      bool              `json:"is_sdkv2"`
	TestFailed   bool              `json:"test_failed,omitempty"`
}

type denylistAction uint8

const (
	denylistNone denylistAction = iota
	denylistAllowZero
	denylistIgnore
)

func (a denylistAction) String() string {
	switch a {
	case denylistIgnore:
		return "ignore"
	case denylistAllowZero:
		return "allow_zero"
	default:
		return ""
	}
}

type denylistPattern struct {
	prefix    string // non-empty when wildcard ("*" or "block.*")
	exact     string // non-empty for exact field path match
	wildcard  bool
	allowZero bool
}

func (p denylistPattern) matches(fieldPath string) bool {
	if p.wildcard {
		if p.prefix == "" {
			return true
		}
		return fieldPath == p.prefix || strings.HasPrefix(fieldPath, p.prefix+".")
	}
	return fieldPath == p.exact
}

type outputFieldDenylist struct {
	rules map[schemaLookupKey][]denylistPattern
}

func newOutputFieldDenylist() *outputFieldDenylist {
	return &outputFieldDenylist{
		rules: make(map[schemaLookupKey][]denylistPattern),
	}
}

func parseOutputFieldDenylistYAML(data []byte, dest *outputFieldDenylist) error {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	var raw map[string][]string
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return err
	}
	for rawKey, patterns := range raw {
		key, err := parseDenylistResourceKey(rawKey)
		if err != nil {
			return err
		}
		for _, rawPat := range patterns {
			pat, err := parseDenylistPattern(rawPat)
			if err != nil {
				return fmt.Errorf("denylist %q: %w", rawKey, err)
			}
			dest.rules[key] = append(dest.rules[key], pat)
		}
	}
	return nil
}

func parseDenylistResourceKey(raw string) (schemaLookupKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return schemaLookupKey{}, fmt.Errorf("empty resource key in denylist")
	}
	if strings.HasPrefix(raw, "data.") {
		dsType := strings.TrimPrefix(raw, "data.")
		if dsType == "" || strings.Contains(dsType, ".") {
			return schemaLookupKey{}, fmt.Errorf("invalid data source key %q in denylist (expected `data.<data_source_type>`)", raw)
		}
		return schemaLookupKey{Mode: tfjson.DataResourceMode, Type: dsType}, nil
	}
	if strings.Contains(raw, ".") {
		return schemaLookupKey{}, fmt.Errorf("invalid resource key %q in denylist (expected `<resource_type>` or `data.<data_source_type>`)", raw)
	}
	return schemaLookupKey{Mode: tfjson.ManagedResourceMode, Type: raw}, nil
}

func parseDenylistPattern(raw string) (denylistPattern, error) {
	orig := strings.TrimSpace(raw)
	if orig == "" {
		return denylistPattern{}, fmt.Errorf("empty field pattern")
	}
	var allowZero bool
	patStr := orig
	if q := strings.Index(orig, "?"); q >= 0 {
		mod := orig[q+1:]
		if mod != "zero" {
			return denylistPattern{}, fmt.Errorf("unsupported modifier %q in %q (supported: ?zero)", mod, orig)
		}
		allowZero = true
		patStr = strings.TrimSpace(orig[:q])
		if patStr == "" {
			return denylistPattern{}, fmt.Errorf("empty pattern before modifier in %q", orig)
		}
	}
	if patStr == "*" {
		return denylistPattern{wildcard: true, allowZero: allowZero}, nil
	}
	if strings.HasSuffix(patStr, ".*") {
		prefix := strings.TrimSuffix(patStr, ".*")
		if prefix == "" || strings.Contains(prefix, "*") {
			return denylistPattern{}, fmt.Errorf("invalid wildcard pattern %q", orig)
		}
		return denylistPattern{wildcard: true, prefix: prefix, allowZero: allowZero}, nil
	}
	if strings.Contains(patStr, "*") {
		return denylistPattern{}, fmt.Errorf("unsupported wildcard placement in %q (only `*` or `<prefix>.*` supported)", orig)
	}
	return denylistPattern{exact: patStr, allowZero: allowZero}, nil
}

func (d *outputFieldDenylist) action(mode tfjson.ResourceMode, resType, fieldPath string) denylistAction {
	if d == nil {
		return denylistNone
	}
	patterns := d.rules[schemaLookupKey{Mode: mode, Type: resType}]
	best := denylistNone
	for _, p := range patterns {
		if !p.matches(fieldPath) {
			continue
		}
		if !p.allowZero {
			return denylistIgnore
		}
		if best < denylistAllowZero {
			best = denylistAllowZero
		}
	}
	return best
}

func loadOutputFieldDenylist(extraPath string) (*outputFieldDenylist, error) {
	dl := newOutputFieldDenylist()
	if err := parseOutputFieldDenylistYAML(embeddedOutputFieldsDenylist, dl); err != nil {
		return nil, fmt.Errorf("failed to parse embedded output_fields_denylist.yaml: %w", err)
	}
	extraPath = strings.TrimSpace(extraPath)
	if extraPath != "" {
		data, err := os.ReadFile(extraPath)
		if err != nil {
			return nil, fmt.Errorf("%s: failed to read %q: %w", EnvOutputFieldsDenylist, extraPath, err)
		}
		if err := parseOutputFieldDenylistYAML(data, dl); err != nil {
			return nil, fmt.Errorf("%s: failed to parse %q: %w", EnvOutputFieldsDenylist, extraPath, err)
		}
	}
	return dl, nil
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
	IsDeprecated  bool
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
	OutputLeaves []string // sorted non-deprecated Computed-only leaf paths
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
	// Pass false for parentDeprecated at the root: top-level Block.Deprecated
	// marks the resource/data source itself (e.g. test-only or legacy resources
	// still under test), whereas only field-level and nested-block deprecations
	// should exclude individual output leaves.
	walkV5Block("", sch.Block, false, false, false, false, ros.Root, ros.NodesByPath)
	ros.OutputLeaves = collectOutputLeaves(ros.Root)
	return ros
}

func walkV5Block(
	prefix string,
	block *tfprotov5.SchemaBlock,
	parentComputed bool,
	parentOutputOnly bool,
	parentSensitive bool,
	parentDeprecated bool,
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
		isDeprecated := attr.Deprecated || parentDeprecated

		node := buildNodeFromTFType(attr.Name, path, attr.Type, isComputed, isOutputOnly, isSensitive, isDeprecated, byPath)
		dest[attr.Name] = node
		byPath[path] = node
	}
	for _, nb := range block.BlockTypes {
		if nb == nil {
			continue
		}
		path := joinSchemaPath(prefix, nb.TypeName)
		isDeprecated := parentDeprecated || (nb.Block != nil && nb.Block.Deprecated)
		node := &outputSchemaNode{
			Name:          nb.TypeName,
			Path:          path,
			IsComputed:    parentComputed,
			IsOutputOnly:  parentOutputOnly,
			IsSensitive:   parentSensitive,
			IsDeprecated:  isDeprecated,
			Kind:          outputFieldKindObject,
			ContainerKind: v5BlockContainerKind(nb.Nesting),
			Children:      make(map[string]*outputSchemaNode),
		}
		walkV5Block(path, nb.Block, parentComputed, parentOutputOnly, parentSensitive, isDeprecated, node.Children, byPath)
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
	// Pass false for parentDeprecated at the root (see buildResourceOutputSchemaFromV5).
	walkV6Block("", sch.Block, false, false, false, false, ros.Root, ros.NodesByPath)
	ros.OutputLeaves = collectOutputLeaves(ros.Root)
	return ros
}

func walkV6Block(
	prefix string,
	block *tfprotov6.SchemaBlock,
	parentComputed bool,
	parentOutputOnly bool,
	parentSensitive bool,
	parentDeprecated bool,
	dest map[string]*outputSchemaNode,
	byPath map[string]*outputSchemaNode,
) {
	if block == nil {
		return
	}
	walkV6Attributes(prefix, block.Attributes, parentComputed, parentOutputOnly, parentSensitive, parentDeprecated, dest, byPath)
	for _, nb := range block.BlockTypes {
		if nb == nil {
			continue
		}
		path := joinSchemaPath(prefix, nb.TypeName)
		isDeprecated := parentDeprecated || (nb.Block != nil && nb.Block.Deprecated)
		node := &outputSchemaNode{
			Name:          nb.TypeName,
			Path:          path,
			IsComputed:    parentComputed,
			IsOutputOnly:  parentOutputOnly,
			IsSensitive:   parentSensitive,
			IsDeprecated:  isDeprecated,
			Kind:          outputFieldKindObject,
			ContainerKind: v6BlockContainerKind(nb.Nesting),
			Children:      make(map[string]*outputSchemaNode),
		}
		walkV6Block(path, nb.Block, parentComputed, parentOutputOnly, parentSensitive, isDeprecated, node.Children, byPath)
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
	parentDeprecated bool,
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
		isDeprecated := attr.Deprecated || parentDeprecated

		var node *outputSchemaNode
		if attr.NestedType != nil {
			node = &outputSchemaNode{
				Name:          attr.Name,
				Path:          path,
				IsComputed:    isComputed,
				IsOutputOnly:  isOutputOnly,
				IsSensitive:   isSensitive,
				IsDeprecated:  isDeprecated,
				Kind:          outputFieldKindObject,
				ContainerKind: v6ObjectContainerKind(attr.NestedType.Nesting),
				Children:      make(map[string]*outputSchemaNode),
			}
			walkV6Attributes(path, attr.NestedType.Attributes, isComputed, isOutputOnly, isSensitive, isDeprecated, node.Children, byPath)
		} else {
			node = buildNodeFromTFType(attr.Name, path, attr.Type, isComputed, isOutputOnly, isSensitive, isDeprecated, byPath)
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
	isDeprecated bool,
	byPath map[string]*outputSchemaNode,
) *outputSchemaNode {
	node := &outputSchemaNode{
		Name:         name,
		Path:         path,
		IsComputed:   isComputed,
		IsOutputOnly: isOutputOnly,
		IsSensitive:  isSensitive,
		IsDeprecated: isDeprecated,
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
			childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, isDeprecated, byPath)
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
				childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, isDeprecated, byPath)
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
				childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, isDeprecated, byPath)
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
				childNode := buildNodeFromTFType(childName, childPath, childType, isComputed, isOutputOnly, isSensitive, isDeprecated, byPath)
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
			if node.IsDeprecated {
				continue
			}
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

// packageOutputCollector accumulates passive output-field observations across
// all acctest.VcrTest runs in a Go test package process.
type packageOutputCollector struct {
	mu                sync.Mutex
	pkgName           string
	schemaIndex       *outputSchemaIndex
	denylist          *outputFieldDenylist
	checkMode         outputCheckMode
	reportDir         string
	observedResources map[packageObservedResourceKey]struct{}
	observedFields    map[packageObservedFieldKey]observedFieldRecord
	failedTests       map[string]bool
	skippedTests      map[string]bool
}

func newPackageOutputCollector(pkgName string, idx *outputSchemaIndex, dl *outputFieldDenylist, mode outputCheckMode, reportDir string) *packageOutputCollector {
	return &packageOutputCollector{
		pkgName:           pkgName,
		schemaIndex:       idx,
		denylist:          dl,
		checkMode:         mode,
		reportDir:         strings.TrimSpace(reportDir),
		observedResources: make(map[packageObservedResourceKey]struct{}),
		observedFields:    make(map[packageObservedFieldKey]observedFieldRecord),
		failedTests:       make(map[string]bool),
		skippedTests:      make(map[string]bool),
	}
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

		for _, fieldPath := range ros.OutputLeaves {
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

func (c *packageOutputCollector) buildReportEntriesLocked() []OutputFieldReportEntry {
	if c.reportDir == "" || len(c.observedFields) == 0 {
		return nil
	}
	keys := make([]packageObservedFieldKey, 0, len(c.observedFields))
	for k := range c.observedFields {
		if c.skippedTests[k.testName] {
			continue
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
			Denylisted:   c.denylist.action(k.mode, k.resType, k.fieldPath).String(),
			FirstStep:    rec.firstStep,
			Phase:        rec.phase,
			IsSDKv2:      rec.isSDKv2,
			TestFailed:   c.failedTests[k.testName],
		})
	}
	return entries
}

type resourceFailureReport struct {
	displayName string
	tests       []string
	fields      []string
}

// evaluatePassivePackageLocked checks every non-denylisted Computed-only leaf
// output field on every resource/data source owned by c.pkgName that was
// observed in at least one passing test in this package.
func (c *packageOutputCollector) evaluatePassivePackageLocked() []resourceFailureReport {
	if c.checkMode == outputCheckOff {
		return nil
	}

	// Group passing observations by (mode, resType).
	observedByType := make(map[schemaLookupKey][]packageObservedResourceKey)
	testsByType := make(map[schemaLookupKey]map[string]struct{})
	for resKey := range c.observedResources {
		if c.skippedTests[resKey.testName] || c.failedTests[resKey.testName] {
			continue
		}
		tk := schemaLookupKey{Mode: resKey.mode, Type: resKey.resType}
		observedByType[tk] = append(observedByType[tk], resKey)
		if testsByType[tk] == nil {
			testsByType[tk] = make(map[string]struct{})
		}
		testsByType[tk][resKey.testName] = struct{}{}
	}

	typeKeys := make([]schemaLookupKey, 0, len(observedByType))
	for tk := range observedByType {
		typeKeys = append(typeKeys, tk)
	}
	sort.Slice(typeKeys, func(i, j int) bool {
		if typeKeys[i].Mode != typeKeys[j].Mode {
			return typeKeys[i].Mode < typeKeys[j].Mode
		}
		return typeKeys[i].Type < typeKeys[j].Type
	})

	var reports []resourceFailureReport
	for _, tk := range typeKeys {
		ros, ok := c.schemaIndex.get(tk.Mode, tk.Type)
		if !ok || len(ros.OutputLeaves) == 0 {
			continue
		}
		// Only enforce on resources owned by this package (ignore helper
		// dependency resources from other packages such as google_compute_network
		// used inside cloudrunv2 tests).
		if c.pkgName != "" && ros.OwnerPackage != "" && ros.OwnerPackage != c.pkgName && c.schemaIndex.isKnownPackage(ros.OwnerPackage) {
			continue
		}

		resKeys := observedByType[tk]
		var missing []string
		for _, leaf := range ros.OutputLeaves {
			dlAction := c.denylist.action(tk.Mode, tk.Type, leaf)
			if dlAction == denylistIgnore {
				continue
			}

			var best OutputFieldStatus
			for _, resKey := range resKeys {
				rec, ok := c.observedFields[packageObservedFieldKey{
					testName:  resKey.testName,
					mode:      resKey.mode,
					resType:   resKey.resType,
					address:   resKey.address,
					fieldPath: leaf,
				}]
				if ok {
					best = bestOutputFieldStatus(best, rec.status)
				}
			}

			if best == OutputFieldPopulated || (dlAction == denylistAllowZero && best == OutputFieldZeroOrUnset) {
				continue
			}
			if best == "" {
				best = OutputFieldUnset
			}

			hint := ""
			if best == OutputFieldZeroOrUnset {
				hint = fmt.Sprintf(" (SDKv2 0/false is ambiguous with unset; add `%s?zero` to output_fields_denylist.yaml if 0/false is expected)", leaf)
			} else if best == OutputFieldParentAbsent {
				hint = " (enclosing nested block was empty/absent across all tests in package)"
			}
			missing = append(missing, fmt.Sprintf("    - %s: %s%s", leaf, best, hint))
		}

		if len(missing) > 0 {
			display := tk.Type
			if tk.Mode == tfjson.DataResourceMode {
				display = "data." + tk.Type
			}
			tests := make([]string, 0, len(testsByType[tk]))
			for tn := range testsByType[tk] {
				tests = append(tests, tn)
			}
			sort.Strings(tests)
			reports = append(reports, resourceFailureReport{
				displayName: display,
				tests:       tests,
				fields:      missing,
			})
		}
	}
	return reports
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

func resolveOutputTrackingConfig() (outputCheckMode, string, error) {
	if os.Getenv("TF_ACC") == "" {
		return outputCheckOff, "", nil
	}
	reportDir := strings.TrimSpace(os.Getenv(EnvOutputReportDir))
	mode, err := parseOutputCheckMode(os.Getenv(EnvCheckOutputFields))
	if err != nil {
		return outputCheckOff, reportDir, err
	}
	return mode, reportDir, nil
}

// RunPackageTestMain executes a package's tests and, when TF_ACC_CHECK_OUTPUT_FIELDS
// or TF_ACC_OUTPUT_REPORT_DIR is set, passively verifies all non-denylisted
// Computed-only output fields across the union of acceptance tests run in pkgName.
func RunPackageTestMain(m *testing.M, pkgName string) int {
	mode, reportDir, err := resolveOutputTrackingConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: %v\n", err)
		return 1
	}
	if mode == outputCheckOff && reportDir == "" {
		return m.Run()
	}

	idx, err := loadProviderOutputSchemas()
	if err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: failed to load provider schemas: %v\n", err)
		return 1
	}
	dl, err := loadOutputFieldDenylist(os.Getenv(EnvOutputFieldsDenylist))
	if err != nil {
		fmt.Fprintf(os.Stderr, "output-fields: %v\n", err)
		return 1
	}

	collector := newPackageOutputCollector(pkgName, idx, dl, mode, reportDir)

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
	checkMode := collector.checkMode
	entries := collector.buildReportEntriesLocked()
	var reports []resourceFailureReport
	if exitCode == 0 {
		reports = collector.evaluatePassivePackageLocked()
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

	if exitCode != 0 || len(reports) == 0 {
		return exitCode
	}

	prefix := "FAIL"
	if checkMode == outputCheckWarn {
		prefix = "WARN"
	}
	fmt.Fprintf(stderr, "%s: %s (package %s):\n", prefix, EnvCheckOutputFields, pkgName)
	for _, r := range reports {
		fmt.Fprintf(stderr, "  %s (observed in %d test(s): %s):\n%s\n",
			r.displayName, len(r.tests), strings.Join(r.tests, ", "), strings.Join(r.fields, "\n"))
	}
	if checkMode == outputCheckWarn {
		return 0
	}
	return 1
}

func getOrInitCollectorForVcrTest(t *testing.T, mode outputCheckMode, reportDir string) (*packageOutputCollector, bool) {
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
	dl, err := loadOutputFieldDenylist(os.Getenv(EnvOutputFieldsDenylist))
	if err != nil {
		t.Fatal(err)
	}
	return newPackageOutputCollector("", idx, dl, mode, reportDir), false
}

// extendWithOutputFieldChecks attaches zero-overhead PlanChecks reading
// plan.PriorState on eligible Config and RefreshState steps when passive
// output-field checking or reporting is active.
func extendWithOutputFieldChecks(t *testing.T, c resource.TestCase) resource.TestCase {
	t.Helper()
	mode, reportDir, err := resolveOutputTrackingConfig()
	if err != nil {
		t.Fatal(err)
	}
	if mode == outputCheckOff && reportDir == "" {
		return c
	}

	collector, hasTestMain := getOrInitCollectorForVcrTest(t, mode, reportDir)
	testName := t.Name()
	t.Cleanup(func() {
		collector.markTestResult(testName, t.Failed(), t.Skipped())
		if !hasTestMain {
			collector.mu.Lock()
			rDir := collector.reportDir
			entries := collector.buildReportEntriesLocked()
			collector.mu.Unlock()
			if rDir != "" && len(entries) > 0 {
				if err := writeOutputFieldReport(rDir, "", entries); err != nil {
					t.Errorf("failed to write output-field report to %q: %v", rDir, err)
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
