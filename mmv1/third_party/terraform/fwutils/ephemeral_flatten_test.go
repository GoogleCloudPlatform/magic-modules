package fwutils

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFlattenEphemeralValue_Transform(t *testing.T) {
	mapping := EphemeralFieldMapping{AttrType: types.StringType, ApiName: "secret", Transform: func(raw interface{}) (interface{}, error) {
		return strings.ToUpper(raw.(string)), nil
	}}
	got, diags := FlattenEphemeralValue("value", mapping)
	if diags.HasError() || !got.Equal(types.StringValue("VALUE")) {
		t.Fatalf("got %#v with diagnostics %v", got, diags)
	}

	mapping.Transform = func(interface{}) (interface{}, error) { return nil, errors.New("secret-value") }
	got, diags = FlattenEphemeralValue("secret-value", mapping)
	if !diags.HasError() || !got.Equal(types.StringNull()) {
		t.Fatalf("expected typed null and transformation diagnostic, got %#v / %v", got, diags)
	}
	if strings.Contains(fmt.Sprint(diags), "secret-value") {
		t.Fatal("diagnostic exposed raw secret or transformation error")
	}
}

func TestFlattenEphemeralValue_NestedTransform(t *testing.T) {
	attrTypes := map[string]attr.Type{"value": types.StringType}
	mapping := EphemeralFieldMapping{
		AttrType: types.ObjectType{AttrTypes: attrTypes},
		Fields: map[string]EphemeralFieldMapping{
			"value": {ApiName: "encoded", AttrType: types.StringType, Transform: func(raw interface{}) (interface{}, error) {
				return strings.ToUpper(raw.(string)), nil
			}},
		},
	}
	got, diags := FlattenEphemeralValue(map[string]interface{}{"encoded": "value"}, mapping)
	if diags.HasError() {
		t.Fatal(diags)
	}
	want, _ := types.ObjectValue(attrTypes, map[string]attr.Value{"value": types.StringValue("VALUE")})
	if !got.Equal(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestFlattenEphemeralValue_RecursiveCollectionTransform(t *testing.T) {
	objectTypes := map[string]attr.Type{"value": types.StringType}
	objectType := types.ObjectType{AttrTypes: objectTypes}
	innerListType := types.ListType{ElemType: objectType}
	mapping := EphemeralFieldMapping{
		AttrType: types.ListType{ElemType: innerListType},
		Element: &EphemeralFieldMapping{
			AttrType: innerListType,
			Element: &EphemeralFieldMapping{
				AttrType: objectType,
				Fields: map[string]EphemeralFieldMapping{
					"value": {ApiName: "encoded", AttrType: types.StringType, Transform: func(raw interface{}) (interface{}, error) {
						return strings.ToUpper(raw.(string)), nil
					}},
				},
			},
		},
	}
	raw := []interface{}{[]interface{}{map[string]interface{}{"encoded": "value"}}}
	got, diags := FlattenEphemeralValue(raw, mapping)
	if diags.HasError() {
		t.Fatal(diags)
	}
	object, _ := types.ObjectValue(objectTypes, map[string]attr.Value{"value": types.StringValue("VALUE")})
	inner, _ := types.ListValue(objectType, []attr.Value{object})
	want, _ := types.ListValue(innerListType, []attr.Value{inner})
	if !got.Equal(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestFlattenEphemeralValue_TransformPanicIsRedacted(t *testing.T) {
	mapping := EphemeralFieldMapping{AttrType: types.StringType, ApiName: "secret", Transform: func(interface{}) (interface{}, error) {
		panic("secret-value")
	}}
	got, diags := FlattenEphemeralValue(nil, mapping)
	if !diags.HasError() || !got.Equal(types.StringNull()) {
		t.Fatalf("expected typed null and diagnostic, got %#v / %v", got, diags)
	}
	if strings.Contains(fmt.Sprint(diags), "secret-value") {
		t.Fatal("panic value was exposed")
	}
}

func TestFlattenEphemeralValue_Scalar(t *testing.T) {
	cases := []struct {
		name     string
		raw      interface{}
		attrType attr.Type
		want     attr.Value
	}{
		{"string", "hello", types.StringType, types.StringValue("hello")},
		{"string nil", nil, types.StringType, types.StringNull()},
		{"bool", true, types.BoolType, types.BoolValue(true)},
		{"int64 from float64", float64(42), types.Int64Type, types.Int64Value(42)},
		{"int64 from string", "42", types.Int64Type, types.Int64Value(42)},
		{"float64", float64(3.5), types.Float64Type, types.Float64Value(3.5)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, diags := FlattenEphemeralValue(tc.raw, EphemeralFieldMapping{AttrType: tc.attrType})
			if diags.HasError() {
				t.Fatalf("unexpected error: %v", diags)
			}
			if !got.Equal(tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFlattenEphemeralValue_InvalidScalar(t *testing.T) {
	cases := []struct {
		name     string
		raw      interface{}
		attrType attr.Type
		want     attr.Value
	}{
		{"string does not coerce number", float64(42), types.StringType, types.StringNull()},
		{"integer rejects fraction", float64(3.5), types.Int64Type, types.Int64Null()},
		{"integer rejects trailing text", "42x", types.Int64Type, types.Int64Null()},
		{"boolean rejects string", "true", types.BoolType, types.BoolNull()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, diags := FlattenEphemeralValue(tc.raw, EphemeralFieldMapping{AttrType: tc.attrType})
			if !diags.HasError() {
				t.Fatal("expected conversion diagnostic")
			}
			if !got.Equal(tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFlattenEphemeralValue_InvalidCollectionShape(t *testing.T) {
	got, diags := FlattenEphemeralValue("not-a-list", EphemeralFieldMapping{AttrType: types.ListType{ElemType: types.StringType}})
	if !diags.HasError() {
		t.Fatal("expected shape diagnostic")
	}
	if !got.Equal(types.ListNull(types.StringType)) {
		t.Errorf("got %#v, want typed null list", got)
	}
}

func TestFlattenEphemeralValue_SingleNestedObject(t *testing.T) {
	// Mirrors the Phase 0 spike shape: effective_intelligence_config { intelligence_config, effective_edition }
	attrTypes := map[string]attr.Type{
		"intelligence_config": types.StringType,
		"effective_edition":   types.StringType,
	}
	mapping := EphemeralFieldMapping{
		AttrType: types.ObjectType{AttrTypes: attrTypes},
		Fields: map[string]EphemeralFieldMapping{
			"intelligence_config": {ApiName: "intelligenceConfig", AttrType: types.StringType},
			"effective_edition":   {ApiName: "effectiveEdition", AttrType: types.StringType},
		},
	}

	raw := map[string]interface{}{
		"intelligenceConfig": "projects/p/locations/global/intelligenceConfig",
		"effectiveEdition":   "STANDARD",
	}

	got, diags := FlattenEphemeralValue(raw, mapping)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	want, diags := types.ObjectValue(attrTypes, map[string]attr.Value{
		"intelligence_config": types.StringValue("projects/p/locations/global/intelligenceConfig"),
		"effective_edition":   types.StringValue("STANDARD"),
	})
	if diags.HasError() {
		t.Fatalf("unexpected error building want value: %v", diags)
	}

	if !got.Equal(want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestFlattenEphemeralValue_ListOfObjects(t *testing.T) {
	elemAttrTypes := map[string]attr.Type{"item_name": types.StringType}
	elemType := types.ObjectType{AttrTypes: elemAttrTypes}
	mapping := EphemeralFieldMapping{
		AttrType: types.ListType{ElemType: elemType},
		Fields: map[string]EphemeralFieldMapping{
			"item_name": {ApiName: "itemName", AttrType: types.StringType},
		},
	}

	raw := []interface{}{
		map[string]interface{}{"itemName": "first"},
		map[string]interface{}{"itemName": "second"},
	}

	got, diags := FlattenEphemeralValue(raw, mapping)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	item1, _ := types.ObjectValue(elemAttrTypes, map[string]attr.Value{"item_name": types.StringValue("first")})
	item2, _ := types.ObjectValue(elemAttrTypes, map[string]attr.Value{"item_name": types.StringValue("second")})
	want, diags := types.ListValue(elemType, []attr.Value{item1, item2})
	if diags.HasError() {
		t.Fatalf("unexpected error building want value: %v", diags)
	}

	if !got.Equal(want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestFlattenEphemeralValue_MapOfObjects(t *testing.T) {
	elemAttrTypes := map[string]attr.Type{"value": types.StringType}
	elemType := types.ObjectType{AttrTypes: elemAttrTypes}
	mapping := EphemeralFieldMapping{
		AttrType: types.MapType{ElemType: elemType},
		Fields: map[string]EphemeralFieldMapping{
			"value": {ApiName: "value", AttrType: types.StringType},
		},
	}

	raw := map[string]interface{}{
		"key1": map[string]interface{}{"value": "map-item-1"},
		"key2": map[string]interface{}{"value": "map-item-2"},
	}

	got, diags := FlattenEphemeralValue(raw, mapping)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	v1, _ := types.ObjectValue(elemAttrTypes, map[string]attr.Value{"value": types.StringValue("map-item-1")})
	v2, _ := types.ObjectValue(elemAttrTypes, map[string]attr.Value{"value": types.StringValue("map-item-2")})
	want, diags := types.MapValue(elemType, map[string]attr.Value{"key1": v1, "key2": v2})
	if diags.HasError() {
		t.Fatalf("unexpected error building want value: %v", diags)
	}

	if !got.Equal(want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestFlattenEphemeralValue_ArbitraryDepthNesting(t *testing.T) {
	// Mirrors the Phase 0 2-level nesting spike: object-in-object, and
	// list-of-object-containing-object.
	innerAttrTypes := map[string]attr.Type{"inner_value": types.StringType}
	innerType := types.ObjectType{AttrTypes: innerAttrTypes}
	outerAttrTypes := map[string]attr.Type{
		"value": types.StringType,
		"inner": innerType,
	}
	outerType := types.ObjectType{AttrTypes: outerAttrTypes}

	innerFields := map[string]EphemeralFieldMapping{
		"inner_value": {ApiName: "innerValue", AttrType: types.StringType},
	}
	outerMapping := EphemeralFieldMapping{
		AttrType: outerType,
		Fields: map[string]EphemeralFieldMapping{
			"value": {ApiName: "value", AttrType: types.StringType},
			"inner": {ApiName: "inner", AttrType: innerType, Fields: innerFields},
		},
	}

	t.Run("object-in-object", func(t *testing.T) {
		raw := map[string]interface{}{
			"value": "outer-val",
			"inner": map[string]interface{}{"innerValue": "inner-val"},
		}
		got, diags := FlattenEphemeralValue(raw, outerMapping)
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}

		innerVal, _ := types.ObjectValue(innerAttrTypes, map[string]attr.Value{"inner_value": types.StringValue("inner-val")})
		want, diags := types.ObjectValue(outerAttrTypes, map[string]attr.Value{
			"value": types.StringValue("outer-val"),
			"inner": innerVal,
		})
		if diags.HasError() {
			t.Fatalf("unexpected error building want value: %v", diags)
		}
		if !got.Equal(want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("list-of-object-containing-object", func(t *testing.T) {
		listMapping := EphemeralFieldMapping{
			AttrType: types.ListType{ElemType: outerType},
			Fields:   outerMapping.Fields,
		}

		raw := []interface{}{
			map[string]interface{}{
				"value": "item1",
				"inner": map[string]interface{}{"innerValue": "item1-inner"},
			},
		}

		got, diags := FlattenEphemeralValue(raw, listMapping)
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}

		item1Inner, _ := types.ObjectValue(innerAttrTypes, map[string]attr.Value{"inner_value": types.StringValue("item1-inner")})
		item1, _ := types.ObjectValue(outerAttrTypes, map[string]attr.Value{
			"value": types.StringValue("item1"),
			"inner": item1Inner,
		})
		want, diags := types.ListValue(outerType, []attr.Value{item1})
		if diags.HasError() {
			t.Fatalf("unexpected error building want value: %v", diags)
		}
		if !got.Equal(want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})
}

func TestFlattenEphemeralValue_NullWhenApiFieldMissing(t *testing.T) {
	// Simulates res["effectiveIntelligenceConfig"] being absent from the API
	// response entirely (raw == nil, since res[missingKey] on a
	// map[string]interface{} returns the zero value).
	attrTypes := map[string]attr.Type{"intelligence_config": types.StringType}
	mapping := EphemeralFieldMapping{
		AttrType: types.ObjectType{AttrTypes: attrTypes},
		Fields: map[string]EphemeralFieldMapping{
			"intelligence_config": {ApiName: "intelligenceConfig", AttrType: types.StringType},
		},
	}

	got, diags := FlattenEphemeralValue(nil, mapping)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	want := types.ObjectNull(attrTypes)
	if !got.Equal(want) {
		t.Errorf("got %#v, want %#v (null object)", got, want)
	}
}
