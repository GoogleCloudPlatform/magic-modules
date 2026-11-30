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

package product

import "testing"

func TestVersionRegionalUrl(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		version      Version
		wantRegional bool
		wantVariable string
	}{
		{
			name:         "global base url only",
			version:      Version{BaseUrl: "https://foo.googleapis.com/v1/"},
			wantRegional: false,
			wantVariable: "",
		},
		{
			name: "rep url",
			version: Version{
				BaseUrl: "https://foo.googleapis.com/v1/",
				RepUrl:  "https://foo.{{region}}.rep.googleapis.com/v1/",
			},
			wantRegional: true,
			wantVariable: "region",
		},
		{
			name:         "locational base url",
			version:      Version{BaseUrl: "https://{{location}}-foo.googleapis.com/v1/"},
			wantRegional: true,
			wantVariable: "location",
		},
		{
			name: "rep url and locational base url",
			version: Version{
				BaseUrl: "https://{{location}}-foo.googleapis.com/v1/",
				RepUrl:  "https://foo.{{location}}.rep.googleapis.com/v1/",
			},
			wantRegional: true,
			wantVariable: "location",
		},
		{
			name:         "url-encoded variables are ignored",
			version:      Version{BaseUrl: "https://foo.googleapis.com/v1/{{%name}}"},
			wantRegional: false,
			wantVariable: "",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.version.HasRegionalUrl(); got != tc.wantRegional {
				t.Errorf("HasRegionalUrl() = %v, want %v", got, tc.wantRegional)
			}
			if got := tc.version.RegionalUrlVariable(); got != tc.wantVariable {
				t.Errorf("RegionalUrlVariable() = %q, want %q", got, tc.wantVariable)
			}
		})
	}
}

func TestVersionNameHelpers(t *testing.T) {
	t.Parallel()

	t.Run("IsValidVersion", func(t *testing.T) {
		t.Parallel()
		for _, v := range ORDER {
			if !IsValidVersion(v) {
				t.Errorf("IsValidVersion(%q) = false, want true", v)
			}
		}
		for _, v := range []string{"", "v1beta1", "GA", "unknown"} {
			if IsValidVersion(v) {
				t.Errorf("IsValidVersion(%q) = true, want false", v)
			}
		}
	})

	t.Run("VersionAtLeast", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			current string
			min     string
			want    bool
			wantErr bool
		}{
			{current: "", min: "ga", want: true},
			{current: "", min: "beta", want: false},
			{current: "ga", min: "ga", want: true},
			{current: "ga", min: "beta", want: false},
			{current: "beta", min: "ga", want: true},
			{current: "beta", min: "beta", want: true},
			{current: "beta", min: "nightly", want: false},
			{current: "private", min: "beta", want: true},
			{current: "private", min: "internal", want: false},
			{current: "internal", min: "private", want: true},
			{current: "ga", min: "", wantErr: true},
			{current: "ga", min: "v1beta1", wantErr: true},
			{current: "bogus", min: "ga", wantErr: true},
		}
		for _, tc := range cases {
			got, err := VersionAtLeast(tc.current, tc.min)
			if tc.wantErr {
				if err == nil {
					t.Errorf("VersionAtLeast(%q, %q) = (%v, nil), want error", tc.current, tc.min, got)
				}
				continue
			}
			if err != nil {
				t.Errorf("VersionAtLeast(%q, %q) unexpected error: %v", tc.current, tc.min, err)
				continue
			}
			if got != tc.want {
				t.Errorf("VersionAtLeast(%q, %q) = %v, want %v", tc.current, tc.min, got, tc.want)
			}
		}
	})

	t.Run("MaxVersion", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			v1, v2, want string
		}{
			{"", "", "ga"},
			{"", "beta", "beta"},
			{"beta", "", "beta"},
			{"ga", "beta", "beta"},
			{"beta", "ga", "beta"},
			{"beta", "nightly", "nightly"},
			{"private", "beta", "private"},
			{"internal", "private", "internal"},
		}
		for _, tc := range cases {
			if got := MaxVersion(tc.v1, tc.v2); got != tc.want {
				t.Errorf("MaxVersion(%q, %q) = %q, want %q", tc.v1, tc.v2, got, tc.want)
			}
		}
	})
}
