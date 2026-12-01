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

import "fmt"

type postFailureHooks struct {
	action                     string
	legacy, request, operation *string
}

func (r *Resource) postFailureHooks() []postFailureHooks {
	cc := &r.CustomCode
	return []postFailureHooks{
		{"create", &cc.PostCreateFailure, &cc.PostCreateRequestFailure, &cc.PostCreateOperationFailure},
		{"update", &cc.PostUpdateFailure, &cc.PostUpdateRequestFailure, &cc.PostUpdateOperationFailure},
		{"delete", &cc.PostDeleteFailure, &cc.PostDeleteRequestFailure, &cc.PostDeleteOperationFailure},
	}
}

// resolvePostFailureAliases moves each deprecated post_*_failure hook to where
// it has always run: post_*_request_failure for resources without async, and
// post_*_operation_failure for async resources. A hook that is combined with a
// new hook for the same action is left in place for Validate to reject.
func (r *Resource) resolvePostFailureAliases() {
	for _, h := range r.postFailureHooks() {
		if *h.legacy == "" || *h.request != "" || *h.operation != "" {
			continue
		}
		target := h.request
		if r.GetAsync() != nil {
			target = h.operation
		}
		*target, *h.legacy = *h.legacy, ""
	}
}

func (r *Resource) validatePostFailureHooks() (es []error) {
	for _, h := range r.postFailureHooks() {
		if *h.legacy != "" {
			es = append(es, fmt.Errorf("resource %s: `custom_code.post_%[2]s_failure` is deprecated and can't be combined with `post_%[2]s_request_failure` or `post_%[2]s_operation_failure`", r.Name, h.action))
		}
		if *h.operation != "" && r.GetAsync() == nil {
			es = append(es, fmt.Errorf("resource %s: `custom_code.post_%s_operation_failure` requires `async`", r.Name, h.action))
		}
	}
	return es
}
