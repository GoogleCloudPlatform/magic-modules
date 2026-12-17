package metadata

import (
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/google/go-cmp/cmp"
)

func TestFromResource(t *testing.T) {
	product := &api.Product{
		Name: "Product",
		Version: &product.Version{
			BaseUrl: "https://compute.googleapis.com/beta",
		},
	}
	cases := []struct {
		name         string
		resource     api.Resource
		wantMetadata Metadata
	}{
		{
			name: "empty resource",
			resource: api.Resource{
				DeletionPolicyExclude: true,
			},
			wantMetadata: Metadata{
				Resource:       "google_product_",
				GenerationType: "mmv1",
				ApiServiceName: "compute.googleapis.com",
				ApiVersion:     "beta",
			},
		},
		{
			name: "standard",
			resource: api.Resource{
				Name:           "Test",
				AutogenStatus:  "base64",
				SourceYamlFile: "Test.yaml",
				Properties: []*api.Type{
					{
						Name:    "field",
						ApiName: "field",
					},
				},
			},
			wantMetadata: Metadata{
				Resource:            "google_product_test",
				GenerationType:      "mmv1",
				SourceFile:          "Test.yaml",
				ApiServiceName:      "compute.googleapis.com",
				ApiVersion:          "beta",
				ApiResourceTypeKind: "Test",
				AutogenStatus:       true,
				AutogenVersion:      1,
				Fields: []Field{
					{
						ApiField: "field",
					},
					{
						Field:        "deletion_policy",
						ProviderOnly: true,
					},
				},
			},
		},
		{
			name: "autogen version v2 agent",
			resource: api.Resource{
				Name:           "Test",
				AutogenStatus:  "VGVzdEF1dG9nZW5WMkFnZW50", // base64 of "TestAutogenV2Agent"
				SourceYamlFile: "Test.yaml",
				Properties: []*api.Type{
					{
						Name:    "field",
						ApiName: "field",
					},
				},
			},
			wantMetadata: Metadata{
				Resource:            "google_product_test",
				GenerationType:      "mmv1",
				SourceFile:          "Test.yaml",
				ApiServiceName:      "compute.googleapis.com",
				ApiVersion:          "beta",
				ApiResourceTypeKind: "Test",
				AutogenStatus:       true,
				AutogenVersion:      2,
				Fields: []Field{
					{
						ApiField: "field",
					},
					{
						Field:        "deletion_policy",
						ProviderOnly: true,
					},
				},
			},
		},
		{
			name: "selfLink",
			resource: api.Resource{
				Name:           "Test",
				AutogenStatus:  "base64",
				SourceYamlFile: "Test.yaml",
				Properties: []*api.Type{
					{
						Name:    "field",
						ApiName: "field",
					},
				},
				HasSelfLink: true,
			},
			wantMetadata: Metadata{
				Resource:            "google_product_test",
				GenerationType:      "mmv1",
				SourceFile:          "Test.yaml",
				ApiServiceName:      "compute.googleapis.com",
				ApiVersion:          "beta",
				ApiResourceTypeKind: "Test",
				AutogenStatus:       true,
				AutogenVersion:      1,
				Fields: []Field{
					{
						ApiField: "field",
					},
					{
						ApiField: "selfLink",
					},
					{
						Field:        "deletion_policy",
						ProviderOnly: true,
					},
				},
			},
		},
		{
			name: "extra_metadata_fields with min_version",
			resource: api.Resource{
				Name:                  "Test",
				SourceYamlFile:        "Test.yaml",
				TargetVersionName:     "ga",
				DeletionPolicyExclude: true,
				Properties: []*api.Type{
					{
						Name:    "field",
						ApiName: "field",
					},
				},
				ExtraMetadataFields: []api.ExtraMetadataField{
					{
						ApiField: "nestedRef.projectId",
						Field:    "project",
					},
					{
						Field:        "extra_client_field",
						ProviderOnly: true,
					},
					{
						ApiField:   "betaOnlyField",
						MinVersion: "beta",
					},
					{
						ApiField:   "nightlyOnlyField",
						MinVersion: "nightly",
					},
				},
			},
			wantMetadata: Metadata{
				Resource:            "google_product_test",
				GenerationType:      "mmv1",
				SourceFile:          "Test.yaml",
				ApiServiceName:      "compute.googleapis.com",
				ApiVersion:          "beta",
				ApiResourceTypeKind: "Test",
				Fields: []Field{
					{
						ApiField: "field",
					},
					{
						ApiField: "nestedRef.projectId",
						Field:    "project",
					},
					{
						Field:        "extra_client_field",
						ProviderOnly: true,
					},
				},
			},
		},
		{
			name: "extra_metadata_fields included when target version meets min_version",
			resource: api.Resource{
				Name:                  "Test",
				SourceYamlFile:        "Test.yaml",
				TargetVersionName:     "beta",
				DeletionPolicyExclude: true,
				Properties: []*api.Type{
					{
						Name:    "field",
						ApiName: "field",
					},
				},
				ExtraMetadataFields: []api.ExtraMetadataField{
					{
						ApiField:   "betaOnlyField",
						MinVersion: "beta",
						Json:       true,
					},
				},
			},
			wantMetadata: Metadata{
				Resource:            "google_product_test",
				GenerationType:      "mmv1",
				SourceFile:          "Test.yaml",
				ApiServiceName:      "compute.googleapis.com",
				ApiVersion:          "beta",
				ApiResourceTypeKind: "Test",
				Fields: []Field{
					{
						ApiField: "field",
					},
					{
						ApiField: "betaOnlyField",
						Json:     true,
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.resource.SetDefault(product)

			got := FromResource(tc.resource)
			if diff := cmp.Diff(tc.wantMetadata, got); diff != "" {
				t.Errorf("FromResource() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
