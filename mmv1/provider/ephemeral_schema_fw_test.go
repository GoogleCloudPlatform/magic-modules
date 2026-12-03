package provider

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

// Synthetic properties covering every branch (scalar, nested object,
// array-of-object, map-of-object, arbitrary-depth nesting) exercised by both
// the schema and field-mapping ephemeral templates below.
func newEphemeralTestResource() (res *api.Resource, effectiveIntelligenceConfig *api.Type) {
	deepest := &api.Type{Name: "innerValue", Type: "String"}
	innerObject := &api.Type{
		Name:       "inner",
		Type:       "NestedObject",
		Properties: []*api.Type{deepest},
	}

	effectiveIntelligenceConfig = &api.Type{
		Name:   "effectiveIntelligenceConfig",
		Type:   "NestedObject",
		Output: true,
		Properties: []*api.Type{
			{Name: "intelligenceConfig", Type: "String", Output: true},
			{Name: "effectiveEdition", Type: "String", Output: true},
			innerObject,
		},
	}

	props := []*api.Type{
		{Name: "name", Type: "String", Required: true},
		{Name: "editionConfig", Type: "String", DefaultFromApi: true},
		{
			Name:   "updateTime",
			Type:   "String",
			Output: true,
			// Multi-line, matching real MMv1 YAML ("description: |" blocks) —
			// regression test for a real bug where this broke Go string
			// literal syntax when naively interpolated (see
			// ephemeral-resource-generator-phase0-writeup.md's Phase 2 findings).
			Description: "The time at which the resource was last updated.\nMultiple lines, like real YAML descriptions almost always are.",
		},
		effectiveIntelligenceConfig,
		{
			Name:   "items",
			Type:   "Array",
			Output: true,
			ItemType: &api.Type{
				Type: "NestedObject",
				Properties: []*api.Type{
					{Name: "itemName", Type: "String", Output: true},
				},
			},
		},
		{
			Name:     "tags",
			Type:     "Array",
			IsSet:    true,
			Output:   true,
			ItemType: &api.Type{Type: "String"},
		},
		{
			Name:   "labelsLike",
			Type:   "Map",
			Output: true,
			ValueType: &api.Type{
				Type: "NestedObject",
				Properties: []*api.Type{
					{Name: "value", Type: "String", Output: true},
				},
			},
		},
	}

	res = &api.Resource{
		Name:       "TestResource",
		Properties: props,
		Ephemeral:  &resource.Ephemeral{Generate: true},
		// Mirrors storagecontrol/ProjectIntelligenceConfig.yaml's self_link shape:
		// "name" is the only URL identifier, everything else is read-only output.
		SelfLink: "projects/{{name}}/locations/global/intelligenceConfig",
	}
	p := &api.Product{
		Name:        "TestProduct",
		Versions:    []*product.Version{{Name: "ga"}},
		Objects:     []*api.Resource{res},
		PackagePath: "products/testproduct",
	}
	p.Version = p.Versions[0]
	res.SetDefault(p)
	res.ImportPath = ImportPathFromVersion("ga")

	return res, effectiveIntelligenceConfig
}

func TestGenerateEphemeralResourceFile(t *testing.T) {
	res, _ := newEphemeralTestResource()
	out := t.TempDir()
	filePath := filepath.Join(out, "ephemeral_test_resource.go")
	NewTemplateData(out, "ga", os.DirFS("..")).GenerateEphemeralResourceFile(filePath, *res)

	generated, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), filePath, generated, parser.AllErrors); err != nil {
		t.Fatalf("generated ephemeral resource is invalid Go: %v\n%s", err, generated)
	}
	text := string(generated)
	for _, want := range []string{
		"Tags",
		"types.Set",
		"`tfsdk:\"tags\"`",
		`Method:    "GET"`,
		`Name:        "google_test_product_test_resource"`,
		"if p.providerConfig == nil",
		"fwtransport.ReplaceVars(ctx, req, &resp.Diagnostics",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated ephemeral resource missing %q\n%s", want, text)
		}
	}
	for _, unwanted := range []string{`Method:    "POST"`, "CreateUrl", "SettableProperties"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("generated GET resource unexpectedly contains %q", unwanted)
		}
	}
}

func TestGenerateActionEphemeralResourceFile(t *testing.T) {
	res, _ := newEphemeralTestResource()
	res.Name = "TestAction"
	res.ExcludeRead = true
	res.CreateVerb = "POST"
	res.CreateUrl = "projects/{{action_id}}/locations/global:testAction"
	res.Properties[0].Name = "actionId"
	res.Properties[0].ApiName = "actionId"
	out := t.TempDir()
	filePath := filepath.Join(out, "ephemeral_test_action.go")
	NewTemplateData(out, "ga", os.DirFS("..")).GenerateEphemeralResourceFile(filePath, *res)

	generated, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), filePath, generated, parser.AllErrors); err != nil {
		t.Fatalf("generated action ephemeral resource is invalid Go: %v\n%s", err, generated)
	}
	text := string(generated)
	for _, want := range []string{
		`Method:    "POST"`,
		`projects/{{action_id}}/locations/global:testAction`,
		`ActionId`,
		`types.String`,
		`tfsdk:"action_id"`,
		`Error executing TestAction`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated action ephemeral resource missing %q\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"SettableProperties", `Method:    "GET"`, "Body:"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("generated action unexpectedly contains %q", unwanted)
		}
	}
}

func TestGenerateCreateIfMissingEphemeralResourceFile(t *testing.T) {
	res, _ := newEphemeralTestResource()
	res.Ephemeral.CreateIfMissing = true
	res.CreateVerb = "POST"
	res.CreateUrl = "projects/{{name}}/locations/global/intelligenceConfigs"
	out := t.TempDir()
	filePath := filepath.Join(out, "ephemeral_test_create_if_missing.go")
	NewTemplateData(out, "ga", os.DirFS("..")).GenerateEphemeralResourceFile(filePath, *res)

	generated, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), filePath, generated, parser.AllErrors); err != nil {
		t.Fatalf("generated create-if-missing ephemeral resource is invalid Go: %v\n%s", err, generated)
	}
	text := string(generated)
	for _, want := range []string{
		`Method:    "GET"`,
		`Method:    "POST"`,
		`fwtransport.GetOrCreate(`,
		`projects/{{name}}/locations/global/intelligenceConfig`,
		`projects/{{name}}/locations/global/intelligenceConfigs`,
		`Error retrieving or creating TestResource`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated create-if-missing resource missing %q\n%s", want, text)
		}
	}
	if got := strings.Count(text, `Method:    "GET"`); got != 1 {
		t.Errorf("generated create-if-missing resource has %d configured GET requests, want 1", got)
	}
}

// Parses the given wrapper template alongside schema_property_ephemeral_fw.go.tmpl.
// Parses/executes directly via text/template rather than TemplateData.GenerateFile,
// because GenerateFile calls glog.Exit (fatal, kills the whole test binary) on
// template errors instead of returning a normal error.
func parseEphemeralTemplate(t *testing.T, wrapper string, extraFiles ...string) *template.Template {
	t.Helper()

	// go test's working directory is this package's directory (mmv1/provider),
	// but template paths are rooted at mmv1/.
	templateFS := os.DirFS("..")
	funcMap := template.FuncMap{
		"TemplatePath": func() string { return "test" },
	}
	for k, v := range google.TemplateFunctions(templateFS) {
		funcMap[k] = v
	}

	tmpl, err := template.New("wrapper").Funcs(funcMap).Parse(wrapper)
	if err == nil {
		tmpl, err = tmpl.ParseFS(templateFS, extraFiles...)
	}
	if err != nil {
		t.Fatalf("template failed to parse: %v", err)
	}
	return tmpl
}

func renderEphemeral(tmpl *template.Template, input any) (string, error) {
	var buf bytes.Buffer
	err := tmpl.ExecuteTemplate(&buf, "wrapper", input)
	return buf.String(), err
}

func TestSchemaFieldsEphemeralFWTemplate(t *testing.T) {
	res, effectiveIntelligenceConfig := newEphemeralTestResource()
	tmpl := parseEphemeralTemplate(t, `{{template "SchemaFieldsEphemeralFW" .}}`, "templates/terraform/schema_property_ephemeral_fw.go.tmpl")

	rendered := map[string]string{}
	for _, prop := range res.OrderProperties(res.AllUserProperties()) {
		out, err := renderEphemeral(tmpl, prop)
		if err != nil {
			t.Fatalf("rendering property %q failed: %v", prop.Name, err)
		}
		t.Logf("property %q rendered:\n%s", prop.Name, out)
		rendered[prop.Name] = out
	}

	// "name" is the only self_link URL variable — must be Required. Everything
	// else is Computed-only regardless of its role in the base resource: this
	// is what distinguishes an ephemeral resource's schema from a regular
	// resource's — there's no create/update lifecycle, only a read.
	if !strings.Contains(rendered["name"], "Required: true,") {
		t.Errorf("expected \"name\" (the only URL var) to be Required, got:\n%s", rendered["name"])
	}
	// Regression test: "updateTime" has a multi-line Description, matching real
	// MMv1 YAML. Description must never be emitted at all (see the template's
	// own comment for why) — this used to break Go string literal syntax when
	// naively interpolated, a real bug only caught by generating the actual
	// resource (whose YAML descriptions are multi-line), not by this test suite,
	// since this synthetic property was originally single-line.
	if strings.Contains(rendered["updateTime"], "Description:") {
		t.Errorf("expected no Description field to be emitted at all, got:\n%s", rendered["updateTime"])
	}
	// editionConfig is `default_from_api: true` in the base resource (would be
	// Optional+Computed for a real resource), but it's not a URL var, so for
	// the ephemeral case it must be Computed-only — confirmed against the
	// Phase 0 hand-written spike, which used Computed-only for this exact field.
	if !strings.Contains(rendered["editionConfig"], "Computed: true,") || strings.Contains(rendered["editionConfig"], "Optional: true,") {
		t.Errorf("expected \"editionConfig\" to be Computed-only (not Optional), got:\n%s", rendered["editionConfig"])
	}

	out, err := renderEphemeral(tmpl, effectiveIntelligenceConfig)
	if err != nil {
		t.Fatalf("rendering nested property failed: %v", err)
	}
	for _, want := range []string{
		"schema.ObjectAttribute{",
		"AttributeTypes: map[string]attr.Type{",
		`"intelligence_config": types.StringType`,
		`"inner": types.ObjectType{AttrTypes: map[string]attr.Type{`,
		`"inner_value": types.StringType`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected rendered output to contain %q, got:\n%s", want, out)
		}
	}
	for _, mustNotContain := range []string{"SingleNestedAttribute", "NestedAttributeObject{", "schema.Block"} {
		if strings.Contains(out, mustNotContain) {
			t.Errorf("expected rendered output NOT to contain %q (NestedAttribute/Block are known-broken for ephemeral resources), got:\n%s", mustNotContain, out)
		}
	}
}

func TestFieldMappingEphemeralFWTemplate(t *testing.T) {
	res, effectiveIntelligenceConfig := newEphemeralTestResource()
	tmpl := parseEphemeralTemplate(t, `{{template "FieldMappingEphemeralFW" .}}`, "templates/terraform/schema_property_ephemeral_fw.go.tmpl")

	for _, prop := range res.OrderProperties(res.AllUserProperties()) {
		out, err := renderEphemeral(tmpl, prop)
		if err != nil {
			t.Fatalf("rendering property %q failed: %v", prop.Name, err)
		}
		t.Logf("property %q rendered:\n%s", prop.Name, out)
	}

	out, err := renderEphemeral(tmpl, effectiveIntelligenceConfig)
	if err != nil {
		t.Fatalf("rendering nested property failed: %v", err)
	}
	for _, want := range []string{
		`fwutils.EphemeralFieldMapping{`,
		`ApiName: "effectiveIntelligenceConfig"`,
		`AttrType: types.ObjectType{AttrTypes: map[string]attr.Type{`,
		`Fields: map[string]fwutils.EphemeralFieldMapping{`,
		`"intelligence_config": fwutils.EphemeralFieldMapping{`,
		`ApiName: "intelligenceConfig"`,
		`"inner": fwutils.EphemeralFieldMapping{`,
		`ApiName: "inner"`,
		`"inner_value": fwutils.EphemeralFieldMapping{`,
		`ApiName: "innerValue"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected rendered output to contain %q, got:\n%s", want, out)
		}
	}
}

func TestValidateGetEphemeralResource(t *testing.T) {
	base := func() api.Resource {
		res, _ := newEphemeralTestResource()
		return *res
	}

	cases := []struct {
		name   string
		mutate func(*api.Resource)
		want   string
	}{
		{name: "supported"},
		{name: "create if missing", mutate: func(r *api.Resource) {
			r.Ephemeral.CreateIfMissing = true
			r.CreateUrl = "projects/{{name}}/locations/global/intelligenceConfigs"
			for _, property := range r.Properties[1:] {
				property.Output = true
				property.DefaultFromApi = false
			}
		}},
		{name: "create if missing with derived create URI", mutate: func(r *api.Resource) {
			r.Ephemeral.CreateIfMissing = true
			r.CreateUrl = ""
			r.BaseUrl = "projects/{{name}}/locations/global/intelligenceConfigs"
			for _, property := range r.Properties[1:] {
				property.Output = true
				property.DefaultFromApi = false
			}
		}},
		{name: "create if missing without create URI", mutate: func(r *api.Resource) {
			r.Ephemeral.CreateIfMissing = true
			r.CreateUrl = ""
			r.BaseUrl = ""
		}, want: "create URI"},
		{name: "create if missing async", mutate: func(r *api.Resource) {
			r.Ephemeral.CreateIfMissing = true
			r.CreateUrl = "projects/{{name}}/locations/global/intelligenceConfigs"
			r.AutogenAsync = true
		}, want: "asynchronous"},
		{name: "non GET read", mutate: func(r *api.Resource) { r.ReadVerb = "POST" }, want: "GET is required"},
		{name: "nested query", mutate: func(r *api.Resource) { r.NestedQuery = &resource.NestedQuery{} }, want: "nested_query"},
		{name: "read query parameters", mutate: func(r *api.Resource) { r.ReadQueryParams = "view=FULL" }, want: "read_query_params"},
		{name: "custom decoder", mutate: func(r *api.Resource) { r.CustomCode.Decoder = "decoder.tmpl" }, want: "custom read code"},
		{name: "escaped URL", mutate: func(r *api.Resource) { r.SelfLink = "projects/{{%name}}" }, want: "escaped URL"},
		{name: "flatten object", mutate: func(r *api.Resource) { r.Properties[0].FlattenObject = true }, want: "flatten_object"},
		{name: "nested flatten object", mutate: func(r *api.Resource) { r.Properties[3].Properties[0].FlattenObject = true }, want: "flatten_object"},
		{name: "custom flattener", mutate: func(r *api.Resource) { r.Properties[0].CustomFlatten = "flatten.tmpl" }, want: "custom_flatten"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := base()
			if tc.mutate != nil {
				tc.mutate(&r)
			}
			err := validateEphemeralResource(r)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestValidateActionEphemeralResource(t *testing.T) {
	base := func() api.Resource {
		res, _ := newEphemeralTestResource()
		res.ExcludeRead = true
		res.CreateUrl = "projects/{{name}}/locations/global:testAction"
		res.CreateVerb = "POST"
		for _, property := range res.Properties[1:] {
			property.Output = true
			property.DefaultFromApi = false
		}
		return *res
	}

	cases := []struct {
		name   string
		mutate func(*api.Resource)
		want   string
	}{
		{name: "supported"},
		{name: "create if missing", mutate: func(r *api.Resource) { r.Ephemeral.CreateIfMissing = true }, want: "readable resource"},
		{name: "missing create URL", mutate: func(r *api.Resource) { r.CreateUrl = "" }, want: "create_url"},
		{name: "async", mutate: func(r *api.Resource) { r.AutogenAsync = true }, want: "asynchronous"},
		{name: "configured async", mutate: func(r *api.Resource) { r.Async = &api.Async{Actions: []string{"create"}} }, want: "asynchronous"},
		{name: "inherited async", mutate: func(r *api.Resource) { r.ProductMetadata.Async = &api.Async{Actions: []string{"create"}} }, want: "asynchronous"},
		{name: "custom create", mutate: func(r *api.Resource) { r.CustomCode.CustomCreate = "create.tmpl" }, want: "custom create code"},
		{name: "custom encoder", mutate: func(r *api.Resource) { r.CustomCode.Encoder = "encoder.tmpl" }, want: "custom create code"},
		{name: "custom decoder", mutate: func(r *api.Resource) { r.CustomCode.Decoder = "decoder.tmpl" }, want: "custom create code"},
		{name: "body input", mutate: func(r *api.Resource) { r.Properties[1].Output = false; r.Properties[1].Required = true }, want: "request body input"},
		{name: "labels body input", mutate: func(r *api.Resource) { r.Properties[1].Type = "KeyValueLabels"; r.Properties[1].Output = false }, want: "request body input"},
		{name: "escaped URL", mutate: func(r *api.Resource) { r.CreateUrl = "projects/{{%name}}:testAction" }, want: "escaped URL"},
		{name: "flatten object", mutate: func(r *api.Resource) { r.Properties[0].FlattenObject = true }, want: "flatten_object"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := base()
			if tc.mutate != nil {
				tc.mutate(&r)
			}
			err := validateEphemeralResource(r)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}
