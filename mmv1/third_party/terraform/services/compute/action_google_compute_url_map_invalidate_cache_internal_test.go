package compute

import (
	"testing"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestParseComputeUrlMapRef(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		urlMap, project string
		wantProject     string
		wantName        string
		wantErr         bool
	}{
		"name only": {
			urlMap:   "my-map",
			wantName: "my-map",
		},
		"name with project attribute": {
			urlMap:      "my-map",
			project:     "p",
			wantProject: "p",
			wantName:    "my-map",
		},
		"global partial URI": {
			urlMap:   "global/urlMaps/my-map",
			wantName: "my-map",
		},
		"project partial URI": {
			urlMap:      "projects/p/global/urlMaps/my-map",
			wantProject: "p",
			wantName:    "my-map",
		},
		"self link with matching project": {
			urlMap:      "https://www.googleapis.com/compute/v1/projects/p/global/urlMaps/my-map",
			project:     "p",
			wantProject: "p",
			wantName:    "my-map",
		},
		"conflicting project": {
			urlMap:  "projects/p/global/urlMaps/my-map",
			project: "other",
			wantErr: true,
		},
		"regional URL map": {
			urlMap:  "projects/p/regions/us-central1/urlMaps/my-map",
			wantErr: true,
		},
		"wrong resource type": {
			urlMap:  "projects/p/global/backendServices/my-service",
			wantErr: true,
		},
		"trailing path segments": {
			urlMap:  "projects/p/global/urlMaps/my-map/extra",
			wantErr: true,
		},
		"self link with a non-default host": {
			urlMap:      "https://compute-myendpoint.p.googleapis.com/compute/v1/projects/p/regions/us-central1/urlMaps/my-map",
			wantProject: "p",
			wantName:    "my-map",
		},
		"self link with compute.googleapis.com host and beta version": {
			urlMap:      "https://compute.googleapis.com/compute/beta/projects/p/global/urlMaps/my-map",
			wantProject: "p",
			wantName:    "my-map",
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := parseComputeUrlMapRef(tc.urlMap, tc.project)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Project != tc.wantProject || got.Name != tc.wantName {
				t.Fatalf("got project %q name %q, want project %q and name %q", got.Project, got.Name, tc.wantProject, tc.wantName)
			}
		})
	}
}

func TestValidateComputeUrlMapInvalidationPath(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		path    string
		wantErr bool
	}{
		"exact path":           {path: "/index.html"},
		"prefix wildcard":      {path: "/images/*"},
		"everything":           {path: "/*"},
		"root":                 {path: "/"},
		"missing leading /":    {path: "images/*", wantErr: true},
		"empty":                {path: "", wantErr: true},
		"query string":         {path: "/index.html?v=2", wantErr: true},
		"fragment":             {path: "/index.html#top", wantErr: true},
		"wildcard not at end":  {path: "/images/*.png", wantErr: true},
		"two wildcards at end": {path: "/images/**", wantErr: true},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := validateComputeUrlMapInvalidationPath(tc.path)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %q", tc.path)
				return
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %s", tc.path, err)
			}
		})
	}
}

func TestComputeUrlMapInvalidateCacheURL(t *testing.T) {
	t.Parallel()

	ref := &computeUrlMapRef{Project: "p", Name: "my-map"}
	const suffix = "projects/p/global/urlMaps/my-map/invalidateCache"

	cases := map[string]struct {
		customEndpoint string
		want           string
	}{
		"default endpoint": {
			want: Product.BaseUrl + suffix,
		},
		"custom endpoint": {
			customEndpoint: "https://compute-myendpoint.p.googleapis.com/compute/v1/",
			want:           "https://compute-myendpoint.p.googleapis.com/compute/v1/" + suffix,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config := &transport_tpg.Config{CustomEndpoints: map[string]string{}}
			if tc.customEndpoint != "" {
				config.CustomEndpoints[Product.CustomEndpointField] = tc.customEndpoint
			}
			if got := computeUrlMapInvalidateCacheURL(config, ref); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
