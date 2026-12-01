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
	"fmt"
	"strings"
)

// PostFailureHook is a post_*_failure custom code hook, generated as a
// function that is called with the error from a failed request or operation.
type PostFailureHook struct {
	Name     string // custom_code key, such as post_create_request_failure
	FuncName string // generated function name without the resource{{ResourceName}} prefix
	Path     string // custom code template
	// Legacy is true for the deprecated post_*_failure hooks, whose nil return
	// doesn't ignore the error.
	Legacy bool
}

func (r Resource) postFailurePaths(action string) (legacy, request, operation string) {
	cc := r.CustomCode
	switch action {
	case "create":
		return cc.PostCreateFailure, cc.PostCreateRequestFailure, cc.PostCreateOperationFailure
	case "update":
		return cc.PostUpdateFailure, cc.PostUpdateRequestFailure, cc.PostUpdateOperationFailure
	case "delete":
		return cc.PostDeleteFailure, cc.PostDeleteRequestFailure, cc.PostDeleteOperationFailure
	}
	return "", "", ""
}

// async is GetAsync without assuming ProductMetadata is set.
func (r Resource) async() *Async {
	if r.Async != nil || r.ProductMetadata == nil {
		return r.Async
	}
	return r.ProductMetadata.Async
}

// PostFailureHook returns the hook to call when the "request" or "operation"
// for action ("create", "update" or "delete") fails, or nil.
func (r Resource) PostFailureHook(action, source string) *PostFailureHook {
	title := func(s string) string { return strings.ToUpper(s[:1]) + s[1:] }
	legacy, request, operation := r.postFailurePaths(action)
	if legacy != "" {
		// The deprecated hook runs where it always has: on the request error for
		// resources without async, and on the operation error otherwise.
		if (source == "operation") != (r.async() != nil) {
			return nil
		}
		return &PostFailureHook{Name: fmt.Sprintf("post_%s_failure", action), FuncName: fmt.Sprintf("Post%sFailure", title(action)), Path: legacy, Legacy: true}
	}
	path := request
	if source == "operation" {
		path = operation
	}
	if path == "" {
		return nil
	}
	return &PostFailureHook{Name: fmt.Sprintf("post_%s_%s_failure", action, source), FuncName: fmt.Sprintf("Post%s%sFailure", title(action), title(source)), Path: path}
}

// PostFailureHooks returns the configured hooks in the order their functions
// are generated.
func (r Resource) PostFailureHooks() (hooks []PostFailureHook) {
	for _, action := range []string{"create", "update", "delete"} {
		for _, source := range []string{"request", "operation"} {
			if h := r.PostFailureHook(action, source); h != nil {
				hooks = append(hooks, *h)
			}
		}
	}
	return hooks
}

func (r Resource) validatePostFailureHooks() (es []error) {
	for _, action := range []string{"create", "update", "delete"} {
		legacy, request, operation := r.postFailurePaths(action)
		if legacy != "" && (request != "" || operation != "") {
			es = append(es, fmt.Errorf("resource %s: `custom_code.post_%[2]s_failure` is deprecated and can't be combined with `post_%[2]s_request_failure` or `post_%[2]s_operation_failure`", r.Name, action))
		}
		if async := r.async(); operation != "" && (async == nil || !async.Allow(action)) {
			es = append(es, fmt.Errorf("resource %s: `custom_code.post_%[2]s_operation_failure` requires `async` with the %[2]s action", r.Name, action))
		}
	}
	return es
}
