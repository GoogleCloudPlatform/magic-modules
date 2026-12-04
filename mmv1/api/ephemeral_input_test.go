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

func TestEphemeralActionInputValidation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		property  Type
		wantError bool
	}{
		{"plain string", Type{Name: "value", Type: "String"}, false},
		{"scalar default", Type{Name: "value", Type: "String", DefaultValue: "3600s"}, false},
		{"SDK expansion", Type{Name: "value", Type: "String", CustomExpand: "sdk.tmpl"}, true},
		{"JsonValue", Type{Name: "value", Type: "JsonValue"}, true},
		{"SDK validation", Type{Name: "value", Type: "String", Validation: resource.Validation{Function: "validation.StringIsNotEmpty"}}, true},
		{"cross-field constraints", Type{Name: "value", Type: "String", Conflicts: []string{"other"}}, true},
		{"item validation function", Type{Name: "value", Type: "Array", ItemType: &Type{Type: "String"}, ItemValidation: resource.Validation{Function: "validation.StringIsNotEmpty"}}, true},
		{"nested default", Type{Name: "value", Type: "String", DefaultValue: "default", ParentMetadata: &Type{Name: "parent"}}, true},
		{"URL default", Type{Name: "project", Type: "String", DefaultValue: "default-project"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.property
			createURL := "projects/{{project}}:action"
			if p.Name == "project" {
				createURL = "projects/{{project}}:action"
			}
			metadata := &Resource{
				Name:        "Action",
				ExcludeRead: true,
				CreateUrl:   createURL,
				Ephemeral:   &resource.Ephemeral{Generate: true},
				ProductMetadata: &Product{
					Name: "TestProduct",
				},
			}
			p.SetDefault(metadata)
			errs := p.Validate("Action")
			if (len(errs) > 0) != tc.wantError {
				t.Fatalf("errors = %v; want error %v", errs, tc.wantError)
			}
		})
	}
}
