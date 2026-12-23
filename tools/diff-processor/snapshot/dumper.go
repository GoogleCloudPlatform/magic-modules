package snapshot

import "fmt"

// DumperSource returns a self-contained Go main source file that can be built
// from a provider directory with `go build -mod=readonly -trimpath -o <bin> <file>`
// without mutating the provider tree. When executed, it writes a FormatVersion
// ProviderSnapshot JSON payload to stdout.
func DumperSource(realPkg, pkgDir string) string {
	return fmt.Sprintf(dumperTemplate, realPkg, pkgDir, FormatVersion)
}

const dumperTemplate = `package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	provider "%s/%s/provider"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	formatVersion = %d
	enumProbeKey  = "__diff_processor_enum_probe__"
	enumProbeVal  = "\x00__diff_processor_enum_probe__\x00"
	enumErrStart  = "expected " + enumProbeKey + " to be one of ["
	enumErrEnd    = "], got " + enumProbeVal
)

type providerSnapshot struct {
	SchemaVersion int                          ` + "`json:\"schema_version\"`" + `
	Resources     map[string]*resourceSnapshot ` + "`json:\"resources\"`" + `
	DataSources   map[string]*resourceSnapshot ` + "`json:\"data_sources\"`" + `
}

type resourceSnapshot struct {
	Schema    map[string]*schemaSnapshot ` + "`json:\"schema,omitempty\"`" + `
	HasCreate bool                       ` + "`json:\"has_create,omitempty\"`" + `
	HasRead   bool                       ` + "`json:\"has_read,omitempty\"`" + `
	HasUpdate bool                       ` + "`json:\"has_update,omitempty\"`" + `
}

type defaultValue struct {
	Kind   string  ` + "`json:\"kind\"`" + `
	Bool   bool    ` + "`json:\"bool,omitempty\"`" + `
	Int    int     ` + "`json:\"int,omitempty\"`" + `
	Float  float64 ` + "`json:\"float,omitempty\"`" + `
	String string  ` + "`json:\"string,omitempty\"`" + `
}

type schemaSnapshot struct {
	Type                  int               ` + "`json:\"type\"`" + `
	ConfigMode            int               ` + "`json:\"config_mode,omitempty\"`" + `
	Required              bool              ` + "`json:\"required,omitempty\"`" + `
	Optional              bool              ` + "`json:\"optional,omitempty\"`" + `
	Computed              bool              ` + "`json:\"computed,omitempty\"`" + `
	ForceNew              bool              ` + "`json:\"force_new,omitempty\"`" + `
	DiffSuppressOnRefresh bool              ` + "`json:\"diff_suppress_on_refresh,omitempty\"`" + `
	Default               *defaultValue     ` + "`json:\"default,omitempty\"`" + `
	Description           string            ` + "`json:\"description,omitempty\"`" + `
	InputDefault          string            ` + "`json:\"input_default,omitempty\"`" + `
	MaxItems              int               ` + "`json:\"max_items,omitempty\"`" + `
	MinItems              int               ` + "`json:\"min_items,omitempty\"`" + `
	Deprecated            string            ` + "`json:\"deprecated,omitempty\"`" + `
	Sensitive             bool              ` + "`json:\"sensitive,omitempty\"`" + `
	ConflictsWith         []string          ` + "`json:\"conflicts_with,omitempty\"`" + `
	ExactlyOneOf          []string          ` + "`json:\"exactly_one_of,omitempty\"`" + `
	AtLeastOneOf          []string          ` + "`json:\"at_least_one_of,omitempty\"`" + `
	RequiredWith          []string          ` + "`json:\"required_with,omitempty\"`" + `
	ElemResource          *resourceSnapshot ` + "`json:\"elem_resource,omitempty\"`" + `
	ElemSchema            *schemaSnapshot   ` + "`json:\"elem_schema,omitempty\"`" + `
	HasDiffSuppressFunc   bool              ` + "`json:\"has_diff_suppress_func,omitempty\"`" + `
	HasDefaultFunc        bool              ` + "`json:\"has_default_func,omitempty\"`" + `
	HasStateFunc          bool              ` + "`json:\"has_state_func,omitempty\"`" + `
	HasSet                bool              ` + "`json:\"has_set,omitempty\"`" + `
	HasValidateFunc       bool              ` + "`json:\"has_validate_func,omitempty\"`" + `
	HasValidateDiagFunc   bool              ` + "`json:\"has_validate_diag_func,omitempty\"`" + `
	SingleValueEnum       bool              ` + "`json:\"single_value_enum,omitempty\"`" + `
}

func main() {
	res, err := encodeResourceMap(provider.ResourceMap())
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode resources: %%v\n", err)
		os.Exit(1)
	}
	ds, err := encodeResourceMap(provider.DatasourceMap())
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode data sources: %%v\n", err)
		os.Exit(1)
	}
	bw := bufio.NewWriterSize(os.Stdout, 1<<20)
	if err := json.NewEncoder(bw).Encode(providerSnapshot{
		SchemaVersion: formatVersion,
		Resources:     res,
		DataSources:   ds,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "encode json: %%v\n", err)
		os.Exit(1)
	}
	if err := bw.Flush(); err != nil {
		fmt.Fprintf(os.Stderr, "flush stdout: %%v\n", err)
		os.Exit(1)
	}
}

func encodeResourceMap(in map[string]*schema.Resource) (map[string]*resourceSnapshot, error) {
	out := make(map[string]*resourceSnapshot, len(in))
	for name, r := range in {
		rs, err := encodeResource(r)
		if err != nil {
			return nil, fmt.Errorf("%%s: %%w", name, err)
		}
		out[name] = rs
	}
	return out, nil
}

func encodeResource(r *schema.Resource) (*resourceSnapshot, error) {
	if r == nil {
		return nil, nil
	}
	out := &resourceSnapshot{
		HasCreate: r.Create != nil || r.CreateContext != nil,
		HasRead:   r.Read != nil || r.ReadContext != nil,
		HasUpdate: r.Update != nil || r.UpdateContext != nil,
	}
	if len(r.Schema) > 0 {
		out.Schema = make(map[string]*schemaSnapshot, len(r.Schema))
		for k, s := range r.Schema {
			ss, err := encodeSchema(s)
			if err != nil {
				return nil, fmt.Errorf("field %%s: %%w", k, err)
			}
			out.Schema[k] = ss
		}
	}
	return out, nil
}

func encodeSchema(s *schema.Schema) (*schemaSnapshot, error) {
	if s == nil {
		return nil, nil
	}
	def, err := encodeDefault(s.Default)
	if err != nil {
		return nil, err
	}
	out := &schemaSnapshot{
		Type:                  int(s.Type),
		ConfigMode:            int(s.ConfigMode),
		Required:              s.Required,
		Optional:              s.Optional,
		Computed:              s.Computed,
		ForceNew:              s.ForceNew,
		DiffSuppressOnRefresh: s.DiffSuppressOnRefresh,
		Default:               def,
		Description:           s.Description,
		InputDefault:          s.InputDefault,
		MaxItems:              s.MaxItems,
		MinItems:              s.MinItems,
		Deprecated:            s.Deprecated,
		Sensitive:             s.Sensitive,
		ConflictsWith:         s.ConflictsWith,
		ExactlyOneOf:          s.ExactlyOneOf,
		AtLeastOneOf:          s.AtLeastOneOf,
		RequiredWith:          s.RequiredWith,
		HasDiffSuppressFunc:   s.DiffSuppressFunc != nil,
		HasDefaultFunc:        s.DefaultFunc != nil,
		HasStateFunc:          s.StateFunc != nil,
		HasSet:                s.Set != nil,
		HasValidateFunc:       s.ValidateFunc != nil,
		HasValidateDiagFunc:   s.ValidateDiagFunc != nil,
		SingleValueEnum:       probeSingleValueEnum(s),
	}
	switch elem := s.Elem.(type) {
	case nil:
	case *schema.Resource:
		er, err := encodeResource(elem)
		if err != nil {
			return nil, err
		}
		out.ElemResource = er
	case *schema.Schema:
		es, err := encodeSchema(elem)
		if err != nil {
			return nil, err
		}
		out.ElemSchema = es
	default:
		return nil, fmt.Errorf("unsupported schema Elem type %%T", s.Elem)
	}
	return out, nil
}

func encodeDefault(v any) (*defaultValue, error) {
	if v == nil {
		return nil, nil
	}
	switch val := v.(type) {
	case bool:
		return &defaultValue{Kind: "bool", Bool: val}, nil
	case int:
		return &defaultValue{Kind: "int", Int: val}, nil
	case int64:
		return &defaultValue{Kind: "int", Int: int(val)}, nil
	case float64:
		return &defaultValue{Kind: "float64", Float: val}, nil
	case string:
		return &defaultValue{Kind: "string", String: val}, nil
	default:
		return nil, fmt.Errorf("unsupported schema Default type %%T", v)
	}
}

func probeSingleValueEnum(field *schema.Schema) (ok bool) {
	if field == nil || field.Type != schema.TypeString || field.ValidateFunc == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, errs := field.ValidateFunc(enumProbeVal, enumProbeKey)
	if len(errs) != 1 || errs[0] == nil {
		return false
	}
	inner, hasPrefix := strings.CutPrefix(errs[0].Error(), enumErrStart)
	if !hasPrefix {
		return false
	}
	inner, hasSuffix := strings.CutSuffix(inner, enumErrEnd)
	if !hasSuffix {
		return false
	}
	nonEmpty := 0
	rest := strings.TrimSpace(inner)
	for rest != "" {
		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			return false
		}
		val, err := strconv.Unquote(quoted)
		if err != nil {
			return false
		}
		if val != "" {
			nonEmpty++
		}
		rest = strings.TrimSpace(rest[len(quoted):])
	}
	return nonEmpty == 1
}
`
