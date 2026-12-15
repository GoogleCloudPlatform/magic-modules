// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package geminidataanalytics

import "testing"

func TestRewriteLocationEndpoint(t *testing.T) {
	cases := []struct {
		name           string
		url            string
		location       string
		universeDomain string
		want           string
	}{
		{
			name:           "global location unchanged",
			url:            "https://geminidataanalytics.googleapis.com/v1/projects/p/locations/global/conversations",
			location:       "global",
			universeDomain: "googleapis.com",
			want:           "https://geminidataanalytics.googleapis.com/v1/projects/p/locations/global/conversations",
		},
		{
			name:           "empty location unchanged",
			url:            "https://geminidataanalytics.googleapis.com/v1/projects/p/locations/global/conversations",
			location:       "",
			universeDomain: "googleapis.com",
			want:           "https://geminidataanalytics.googleapis.com/v1/projects/p/locations/global/conversations",
		},
		{
			name:           "regional location uses regional endpoint with default universe domain",
			url:            "https://geminidataanalytics.googleapis.com/v1/projects/p/locations/us-east4/conversations",
			location:       "us-east4",
			universeDomain: "",
			want:           "https://geminidataanalytics-us-east4.googleapis.com/v1/projects/p/locations/us-east4/conversations",
		},
		{
			name:           "regional location on v1beta",
			url:            "https://geminidataanalytics.googleapis.com/v1beta/projects/p/locations/northamerica-northeast1/conversations",
			location:       "northamerica-northeast1",
			universeDomain: "googleapis.com",
			want:           "https://geminidataanalytics-northamerica-northeast1.googleapis.com/v1beta/projects/p/locations/northamerica-northeast1/conversations",
		},
		{
			name:           "mtls regional endpoint rewrites prefix",
			url:            "https://geminidataanalytics.mtls.googleapis.com/v1/projects/p/locations/us-east4/conversations",
			location:       "us-east4",
			universeDomain: "googleapis.com",
			want:           "https://geminidataanalytics-us-east4.mtls.googleapis.com/v1/projects/p/locations/us-east4/conversations",
		},
		{
			name:           "custom universe domain supported",
			url:            "https://geminidataanalytics.apis-tpczero.goog/v1/projects/p/locations/us-east4/conversations",
			location:       "us-east4",
			universeDomain: "apis-tpczero.goog",
			want:           "https://geminidataanalytics-us-east4.apis-tpczero.goog/v1/projects/p/locations/us-east4/conversations",
		},
		{
			name:           "custom REP endpoint override left unchanged",
			url:            "https://geminidataanalytics.europe-west2.rep.googleapis.com/v1/projects/p/locations/europe-west2/conversations",
			location:       "europe-west2",
			universeDomain: "googleapis.com",
			want:           "https://geminidataanalytics.europe-west2.rep.googleapis.com/v1/projects/p/locations/europe-west2/conversations",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RewriteLocationEndpoint(tc.url, tc.location, tc.universeDomain)
			if got != tc.want {
				t.Errorf("RewriteLocationEndpoint(%q, %q, %q) = %q, want %q", tc.url, tc.location, tc.universeDomain, got, tc.want)
			}
		})
	}
}
