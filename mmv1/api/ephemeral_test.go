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
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestShouldGenerateEphemeralResource(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		resource    api.Resource
		expected    bool
	}{
		{
			description: "no ephemeral_experimental block returns false",
			resource:    api.Resource{},
			expected:    false,
		},
		{
			description: "ephemeral_experimental present but generate false returns false",
			resource:    api.Resource{Ephemeral: &resource.Ephemeral{Generate: false}},
			expected:    false,
		},
		{
			description: "ephemeral_experimental with generate true returns true",
			resource:    api.Resource{Ephemeral: &resource.Ephemeral{Generate: true}},
			expected:    true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := tc.resource.ShouldGenerateEphemeralResource(); got != tc.expected {
				t.Errorf("ShouldGenerateEphemeralResource() = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestShouldGenerateEphemeralResourceTests(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		resource    api.Resource
		expected    bool
	}{
		{
			description: "no ephemeral_experimental block returns false",
			resource:    api.Resource{},
			expected:    false,
		},
		{
			description: "generate false returns false",
			resource:    api.Resource{Ephemeral: &resource.Ephemeral{Generate: false}},
			expected:    false,
		},
		{
			description: "exclude_test true returns false",
			resource:    api.Resource{Ephemeral: &resource.Ephemeral{Generate: true, ExcludeTest: true}},
			expected:    false,
		},
		{
			description: "exclude_test false returns true",
			resource:    api.Resource{Ephemeral: &resource.Ephemeral{Generate: true, ExcludeTest: false}},
			expected:    true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := tc.resource.ShouldGenerateEphemeralResourceTests(); got != tc.expected {
				t.Errorf("ShouldGenerateEphemeralResourceTests() = %v, want %v", got, tc.expected)
			}
		})
	}
}
