// Copyright 2026 Google Inc.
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

package api

import (
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func newEphemeralValidationResource(action bool) *Resource {
	r := &Resource{
		Name:        "TestResource",
		Description: "A test resource.",
		BaseUrl:     "projects/{{project}}/things",
		SelfLink:    "projects/{{project}}/things/{{name}}",
		Properties: []*Type{
			{Name: "name", Type: "String", Required: true},
			{Name: "value", Type: "String", Output: true},
		},
		Ephemeral: &resource.Ephemeral{Generate: true},
	}
	if action {
		r.ExcludeRead = true
		r.CreateUrl = "projects/{{project}}/things:run"
		r.Properties = []*Type{{Name: "request", Type: "String"}, {Name: "result", Type: "String", Output: true}}
	}
	p := &Product{Name: "TestProduct"}
	r.SetDefault(p)
	return r
}

func TestValidateEphemeralGetShape(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Resource)
		want   string
	}{
		{name: "supported"},
		{name: "create if missing", mutate: func(r *Resource) { r.Ephemeral.CreateIfMissing = true }},
		{name: "create if missing async", mutate: func(r *Resource) {
			r.Ephemeral.CreateIfMissing = true
			r.AutogenAsync = true
		}, want: "asynchronous"},
		{name: "read verb", mutate: func(r *Resource) { r.ReadVerb = "POST" }, want: "read_verb GET"},
		{name: "nested query", mutate: func(r *Resource) { r.NestedQuery = &resource.NestedQuery{} }, want: "nested_query"},
		{name: "query parameters", mutate: func(r *Resource) { r.ReadQueryParams = "view=FULL" }, want: "read_query_params"},
		{name: "custom read", mutate: func(r *Resource) { r.CustomCode.Decoder = "decoder.tmpl" }, want: "custom read code"},
		{name: "escaped URL", mutate: func(r *Resource) { r.SelfLink = "things/{{%name}}" }, want: "escaped URL"},
		{name: "nested flatten object", mutate: func(r *Resource) {
			r.Properties = append(r.Properties, &Type{Name: "outer", Type: "NestedObject", Properties: []*Type{{Name: "inner", Type: "NestedObject", FlattenObject: true}}})
			r.SetDefault(r.ProductMetadata)
		}, want: "flatten_object"},
		{name: "missing ephemeral flattener", mutate: func(r *Resource) { r.Properties[1].CustomFlatten = "sdk.tmpl" }, want: "custom_flatten_ephemeral"},
		{name: "explicit ephemeral flattener", mutate: func(r *Resource) {
			r.Properties[1].CustomFlatten = "sdk.tmpl"
			r.Properties[1].CustomFlattenEphemeral = "flattenEphemeralValue"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newEphemeralValidationResource(false)
			if tc.mutate != nil {
				tc.mutate(r)
			}
			errs := r.ValidateEphemeralShape()
			if tc.name == "missing ephemeral flattener" {
				errs = r.Properties[1].Validate(r.Name)
			}
			assertEphemeralValidation(t, errs, tc.want)
		})
	}
}

func TestValidateEphemeralActionShape(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Resource)
		want   string
	}{
		{name: "supported"},
		{name: "create if missing", mutate: func(r *Resource) { r.Ephemeral.CreateIfMissing = true }, want: "readable resource"},
		{name: "missing create URL", mutate: func(r *Resource) { r.CreateUrl = "" }, want: "requires create_url"},
		{name: "autogen async", mutate: func(r *Resource) { r.AutogenAsync = true }, want: "asynchronous"},
		{name: "resource async", mutate: func(r *Resource) { r.Async = &Async{Actions: []string{"create"}} }, want: "asynchronous"},
		{name: "product async", mutate: func(r *Resource) { r.ProductMetadata.Async = &Async{Actions: []string{"create"}} }, want: "asynchronous"},
		{name: "custom create", mutate: func(r *Resource) { r.CustomCode.CustomCreate = "create.tmpl" }, want: "custom create code"},
		{name: "escaped URL", mutate: func(r *Resource) { r.CreateUrl = "things/{{%name}}:run" }, want: "escaped URL"},
		{name: "deep mixed fields", mutate: func(r *Resource) {
			r.Properties = append(r.Properties, &Type{Name: "deep", Type: "Array", ItemType: &Type{Type: "Map", ValueType: &Type{Type: "NestedObject", Properties: []*Type{{Name: "input", Type: "String"}, {Name: "output", Type: "String", Output: true}}}}})
			r.SetDefault(r.ProductMetadata)
		}, want: "mixes input and output"},
		{name: "no writable descendants", mutate: func(r *Resource) {
			r.Properties = append(r.Properties, &Type{Name: "outputs", Type: "NestedObject", Properties: []*Type{{Name: "value", Type: "String", Output: true}}})
			r.SetDefault(r.ProductMetadata)
		}, want: "no writable fields"},
		{name: "flattened action output", mutate: func(r *Resource) { r.Properties[1].FlattenObject = true }, want: "flatten_object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newEphemeralValidationResource(true)
			if tc.mutate != nil {
				tc.mutate(r)
			}
			assertEphemeralValidation(t, r.ValidateEphemeralShape(), tc.want)
		})
	}
}

func TestValidateEphemeralShapeIsNilSafeAndAccumulates(t *testing.T) {
	r := &Resource{Name: "Action", ExcludeRead: true, ReadVerb: "GET", CreateVerb: "POST", Ephemeral: &resource.Ephemeral{Generate: true}}
	errs := r.ValidateEphemeralShape()
	assertEphemeralValidation(t, errs, "requires create_url")

	r = newEphemeralValidationResource(false)
	r.ReadVerb = "POST"
	r.ReadQueryParams = "view=FULL"
	if errs := r.ValidateEphemeralShape(); len(errs) < 2 {
		t.Fatalf("expected accumulated errors, got %v", errs)
	}
}

func TestResourceValidateIncludesEphemeralShape(t *testing.T) {
	r := newEphemeralValidationResource(false)
	r.ReadVerb = "POST"
	errs := r.Validate()
	assertEphemeralValidation(t, errs, "read_verb GET")
}

func TestResourceValidateSkipsExcludedEphemeralShapes(t *testing.T) {
	r := newEphemeralValidationResource(false)
	r.ExcludeResource = true
	r.ReadVerb = "POST"
	if errs := r.ValidateEphemeralShape(); len(errs) == 0 {
		t.Fatal("direct shape validation should still inspect an excluded resource")
	}
	for _, err := range r.Validate() {
		if strings.Contains(err.Error(), "ephemeral resource") {
			t.Fatalf("excluded resource produced ephemeral validation error: %v", err)
		}
	}
}

func TestValidateEphemeralShapeSkipsExcludedNestedFields(t *testing.T) {
	r := newEphemeralValidationResource(true)
	r.Properties = append(r.Properties, &Type{Name: "mixed", Type: "NestedObject", Properties: []*Type{
		{Name: "input", Type: "String"},
		{Name: "output", Type: "String", Output: true, Exclude: true},
	}})
	r.SetDefault(r.ProductMetadata)
	if errs := r.ValidateEphemeralShape(); len(errs) != 0 {
		t.Fatalf("excluded nested field produced validation error: %v", errs)
	}
}

func TestResourceValidateDoesNotDuplicateEphemeralFieldErrors(t *testing.T) {
	r := newEphemeralValidationResource(false)
	r.Properties[1].CustomFlatten = "sdk.tmpl"
	count := 0
	for _, err := range r.Validate() {
		if strings.Contains(err.Error(), "custom_flatten_ephemeral") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("got %d custom flattener errors, want 1", count)
	}
}

func assertEphemeralValidation(t *testing.T, errs []error, want string) {
	t.Helper()
	if want == "" {
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
		return
	}
	for _, err := range errs {
		if strings.Contains(err.Error(), want) {
			return
		}
	}
	t.Fatalf("errors = %v, want message containing %q", errs, want)
}
