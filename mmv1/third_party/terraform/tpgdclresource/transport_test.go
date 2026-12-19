package tpgdclresource

import "testing"

func TestGetMTLSEndpoint(t *testing.T) {
	cases := map[string]struct {
		in   string
		want string
	}{
		"regular endpoint": {
			in:   "https://cloudbuild.googleapis.com/v1/",
			want: "https://cloudbuild.mtls.googleapis.com/v1/",
		},
		"already mtls": {
			in:   "https://cloudbuild.mtls.googleapis.com/v1/projects/p/locations/l/workerPools/w?alt=json",
			want: "https://cloudbuild.mtls.googleapis.com/v1/projects/p/locations/l/workerPools/w?alt=json",
		},
		"regional endpoint already mtls": {
			in:   "https://cloudbuild.europe-west3.rep.mtls.googleapis.com/v1/",
			want: "https://cloudbuild.europe-west3.rep.mtls.googleapis.com/v1/",
		},
		"with port": {
			in:   "https://localhost.example:8080/v1/",
			want: "https://localhost.mtls.example:8080/v1/",
		},
		"single label host": {
			in:   "http://localhost/v1/",
			want: "http://localhost.mtls/v1/",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := GetMTLSEndpoint(tc.in)
			if err != nil {
				t.Fatalf("GetMTLSEndpoint(%q) returned error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("GetMTLSEndpoint(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
