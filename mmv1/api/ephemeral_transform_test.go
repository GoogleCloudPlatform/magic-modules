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
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestEphemeralCustomFlattenValidation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		generate  bool
		hook      string
		wantError bool
	}{
		{"managed resource only", false, "", false},
		{"missing ephemeral equivalent", true, "", true},
		{"explicit ephemeral transformer", true, "flattenEphemeralValue", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &Resource{Name: "TestResource", ProductMetadata: &Product{Name: "TestProduct"}, Ephemeral: &resource.Ephemeral{Generate: tc.generate}}
			p := &Type{Name: "value", Type: "String", CustomFlatten: "sdk.tmpl", CustomFlattenEphemeral: tc.hook, ResourceMetadata: r}
			errs := p.Validate(r.Name)
			if (len(errs) > 0) != tc.wantError {
				t.Fatalf("errors = %v; want error %v", errs, tc.wantError)
			}
		})
	}
}

func TestEphemeralCustomFlattenValidationIgnoresInputsAndExcludedFields(t *testing.T) {
	r := &Resource{Name: "Action", ExcludeRead: true, CreateUrl: "projects/{{project}}:action", ProductMetadata: &Product{Name: "TestProduct"}, Ephemeral: &resource.Ephemeral{Generate: true}}

	input := &Type{Name: "request", Type: "String", CustomFlatten: "sdk.tmpl"}
	input.SetDefault(r)
	if errs := input.Validate(r.Name); len(errs) != 0 {
		t.Fatalf("action input unexpectedly required response transformer: %v", errs)
	}

	excludedParent := &Type{Name: "excluded", Type: "NestedObject", Exclude: true, Properties: []*Type{{Name: "value", Type: "String", CustomFlatten: "sdk.tmpl"}}}
	excludedParent.SetDefault(r)
	if errs := excludedParent.Properties[0].Validate(r.Name); len(errs) != 0 {
		t.Fatalf("excluded descendant unexpectedly required response transformer: %v", errs)
	}
}
