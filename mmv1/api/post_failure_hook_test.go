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

package api_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

var allActionsAsync = &api.Async{Type: "OpAsync", Actions: []string{"create", "update", "delete"}}

func TestResourcePostFailureHooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		async        *api.Async
		productAsync *api.Async
		customCode   resource.CustomCode
		want         map[string]string // "action/source" -> generated function name
	}{
		{
			name:       "deprecated hook without async runs on request",
			customCode: resource.CustomCode{PostCreateFailure: "x.tmpl"},
			want:       map[string]string{"create/request": "PostCreateFailure"},
		},
		{
			name:       "deprecated hook with async runs on operation",
			async:      allActionsAsync,
			customCode: resource.CustomCode{PostUpdateFailure: "x.tmpl"},
			want:       map[string]string{"update/operation": "PostUpdateFailure"},
		},
		{
			name:         "deprecated hook with product-level async runs on operation",
			productAsync: allActionsAsync,
			customCode:   resource.CustomCode{PostDeleteFailure: "x.tmpl"},
			want:         map[string]string{"delete/operation": "PostDeleteFailure"},
		},
		{
			// resource.go.tmpl has no operation call site for an action async
			// doesn't cover, so this hook is never called, as before.
			name:       "deprecated hook with async that excludes the action",
			async:      &api.Async{Type: "OpAsync", Actions: []string{"create"}},
			customCode: resource.CustomCode{PostDeleteFailure: "x.tmpl"},
			want:       map[string]string{"delete/operation": "PostDeleteFailure"},
		},
		{
			name:  "new hooks",
			async: allActionsAsync,
			customCode: resource.CustomCode{
				PostCreateRequestFailure:   "x.tmpl",
				PostCreateOperationFailure: "x.tmpl",
				PostDeleteRequestFailure:   "x.tmpl",
			},
			want: map[string]string{
				"create/request":   "PostCreateRequestFailure",
				"create/operation": "PostCreateOperationFailure",
				"delete/request":   "PostDeleteRequestFailure",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := api.Resource{Async: tc.async, CustomCode: tc.customCode}
			if tc.productAsync != nil {
				r.ProductMetadata = &api.Product{Async: tc.productAsync}
			}
			got := map[string]string{}
			for _, action := range []string{"create", "update", "delete"} {
				for _, source := range []string{"request", "operation"} {
					if h := r.PostFailureHook(action, source); h != nil {
						got[action+"/"+source] = h.FuncName
						if wantLegacy := !strings.Contains(h.Name, source); h.Legacy != wantLegacy {
							t.Errorf("PostFailureHook(%q, %q).Legacy = %v, want %v", action, source, h.Legacy, wantLegacy)
						}
					}
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("PostFailureHook() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResourcePostFailureHooksOrder(t *testing.T) {
	t.Parallel()

	r := api.Resource{
		Async: allActionsAsync,
		CustomCode: resource.CustomCode{
			PostDeleteRequestFailure:   "a.tmpl",
			PostCreateOperationFailure: "b.tmpl",
			PostCreateRequestFailure:   "c.tmpl",
			PostUpdateFailure:          "d.tmpl",
		},
	}
	want := []api.PostFailureHook{
		{Name: "post_create_request_failure", FuncName: "PostCreateRequestFailure", Path: "c.tmpl"},
		{Name: "post_create_operation_failure", FuncName: "PostCreateOperationFailure", Path: "b.tmpl"},
		{Name: "post_update_failure", FuncName: "PostUpdateFailure", Path: "d.tmpl", Legacy: true},
		{Name: "post_delete_request_failure", FuncName: "PostDeleteRequestFailure", Path: "a.tmpl"},
	}
	if diff := cmp.Diff(want, r.PostFailureHooks()); diff != "" {
		t.Errorf("PostFailureHooks() mismatch (-want +got):\n%s", diff)
	}
}

func TestResourceValidatePostFailureHooks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		async      *api.Async
		customCode resource.CustomCode
		wantErr    string
	}{
		{
			name:       "valid",
			async:      allActionsAsync,
			customCode: resource.CustomCode{PostCreateRequestFailure: "x.tmpl", PostCreateOperationFailure: "x.tmpl", PostDeleteFailure: "x.tmpl"},
		},
		{
			name:       "deprecated hook combined with new hook",
			customCode: resource.CustomCode{PostUpdateFailure: "x.tmpl", PostUpdateRequestFailure: "x.tmpl"},
			wantErr:    "`custom_code.post_update_failure` is deprecated and can't be combined",
		},
		{
			name:       "operation hook without async",
			customCode: resource.CustomCode{PostCreateOperationFailure: "x.tmpl"},
			wantErr:    "`custom_code.post_create_operation_failure` requires `async` with the create action",
		},
		{
			name:       "operation hook with async that excludes the action",
			async:      &api.Async{Type: "OpAsync", Actions: []string{"create"}},
			customCode: resource.CustomCode{PostUpdateOperationFailure: "x.tmpl"},
			wantErr:    "`custom_code.post_update_operation_failure` requires `async` with the update action",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := api.Resource{
				Name:        "TestResource",
				Description: "A test resource",
				Exclude:     true,
				CreateVerb:  "POST",
				ReadVerb:    "GET",
				DeleteVerb:  "DELETE",
				UpdateVerb:  "PUT",
				Async:       tc.async,
				CustomCode:  tc.customCode,
			}
			errs := r.Validate()
			if tc.wantErr == "" {
				if len(errs) != 0 {
					t.Errorf("Validate() = %v, want no errors", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.wantErr) {
				t.Errorf("Validate() = %v, want one error containing %q", errs, tc.wantErr)
			}
		})
	}
}
