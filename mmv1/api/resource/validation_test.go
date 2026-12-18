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

package resource_test

import (
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestValidationValidate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		v         resource.Validation
		fieldType string
		wantErr   string
	}{
		{
			name:      "empty",
			v:         resource.Validation{},
			fieldType: "String",
		},
		{
			name:      "function only on Integer",
			v:         resource.Validation{Function: "validation.IntAtLeast(1)"},
			fieldType: "Integer",
		},
		{
			name:      "valid regex on String",
			v:         resource.Validation{Regex: "^[a-z]+$"},
			fieldType: "String",
		},
		{
			name:      "valid regex on ResourceRef",
			v:         resource.Validation{Regex: "^projects/[^/]+$"},
			fieldType: "ResourceRef",
		},
		{
			name:      "valid regex with empty field type",
			v:         resource.Validation{Regex: "^[a-z]+$"},
			fieldType: "",
		},
		{
			name:      "both function and regex",
			v:         resource.Validation{Function: "fn", Regex: "^[a-z]+$"},
			fieldType: "String",
			wantErr:   "cannot set both validation.function and validation.regex",
		},
		{
			name:      "regex on unsupported field type",
			v:         resource.Validation{Regex: "^[0-9]+$"},
			fieldType: "Integer",
			wantErr:   "only supported on String and ResourceRef fields (got Integer)",
		},
		{
			name:      "invalid regex syntax",
			v:         resource.Validation{Regex: "[unclosed"},
			fieldType: "String",
			wantErr:   "invalid validation.regex",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			errs := tc.v.Validate("MyResource", "my_field", tc.fieldType)
			if tc.wantErr == "" {
				if len(errs) != 0 {
					t.Fatalf("Validate() = %v, want no errors", errs)
				}
				return
			}
			if len(errs) == 0 || !strings.Contains(errs[0].Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want error containing %q", errs, tc.wantErr)
			}
		})
	}
}
