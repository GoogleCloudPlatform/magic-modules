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

	"github.com/google/go-cmp/cmp"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestResourceResolvePostFailureAliases(t *testing.T) {
	t.Parallel()

	opAsync := &Async{Type: "OpAsync", Actions: []string{"create", "update", "delete"}}
	cases := []struct {
		name         string
		async        *Async
		productAsync *Async
		customCode   resource.CustomCode
		want         resource.CustomCode
		wantErr      string
	}{
		{
			name:       "without async",
			customCode: resource.CustomCode{PostCreateFailure: "x.tmpl"},
			want:       resource.CustomCode{PostCreateRequestFailure: "x.tmpl"},
		},
		{
			name:       "with async",
			async:      opAsync,
			customCode: resource.CustomCode{PostUpdateFailure: "x.tmpl"},
			want:       resource.CustomCode{PostUpdateOperationFailure: "x.tmpl"},
		},
		{
			name:         "with product-level async",
			productAsync: opAsync,
			customCode:   resource.CustomCode{PostDeleteFailure: "x.tmpl"},
			want:         resource.CustomCode{PostDeleteOperationFailure: "x.tmpl"},
		},
		{
			name:       "new hooks are unchanged",
			async:      opAsync,
			customCode: resource.CustomCode{PostCreateRequestFailure: "x.tmpl", PostCreateOperationFailure: "y.tmpl"},
			want:       resource.CustomCode{PostCreateRequestFailure: "x.tmpl", PostCreateOperationFailure: "y.tmpl"},
		},
		{
			name:       "operation hook without async",
			customCode: resource.CustomCode{PostCreateOperationFailure: "x.tmpl"},
			want:       resource.CustomCode{PostCreateOperationFailure: "x.tmpl"},
			wantErr:    "`custom_code.post_create_operation_failure` requires `async`",
		},
		{
			name:       "combined with a new hook",
			customCode: resource.CustomCode{PostUpdateFailure: "x.tmpl", PostUpdateRequestFailure: "y.tmpl"},
			want:       resource.CustomCode{PostUpdateFailure: "x.tmpl", PostUpdateRequestFailure: "y.tmpl"},
			wantErr:    "`custom_code.post_update_failure` is deprecated and can't be combined",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := Resource{Name: "TestResource", Async: tc.async, CustomCode: tc.customCode, ProductMetadata: &Product{Async: tc.productAsync}}
			r.resolvePostFailureAliases()
			if diff := cmp.Diff(tc.want, r.CustomCode); diff != "" {
				t.Errorf("CustomCode after resolvePostFailureAliases() mismatch (-want +got):\n%s", diff)
			}
			errs := r.validatePostFailureHooks()
			if tc.wantErr == "" && len(errs) != 0 || tc.wantErr != "" && (len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.wantErr)) {
				t.Errorf("validatePostFailureHooks() = %v, want error %q", errs, tc.wantErr)
			}
		})
	}
}
