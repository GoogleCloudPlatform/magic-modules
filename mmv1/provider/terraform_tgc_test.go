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

package provider

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestTerraformGoogleConversionAllowlist(t *testing.T) {
	t.Parallel()

	stubFS := fstest.MapFS{
		"templates/tgc/resource_converter.go.tmpl":                         {Data: []byte("package stub\n")},
		"templates/tgc/resource_converter_iam.go.tmpl":                     {Data: []byte("package stub\n")},
		"templates/terraform/iam_policy.go.tmpl":                           {Data: []byte("package stub\n")},
		"templates/terraform/expand_property_method.go.tmpl":               {Data: []byte("")},
		"templates/terraform/expand_resource_ref.tmpl":                     {Data: []byte("")},
		"templates/terraform/schema_property.go.tmpl":                      {Data: []byte("")},
		"templates/terraform/schema_subresource.go.tmpl":                   {Data: []byte("")},
		"templates/terraform/flatten_property_method.go.tmpl":              {Data: []byte("")},
		"templates/tgc_next/tfplan2cai/expand_property_method_tgc.go.tmpl": {Data: []byte("")},
		"templates/tgc_next/cai2hcl/flatten_property_method_tgc.go.tmpl":   {Data: []byte("")},
		"templates/tgc_next/cai2hcl/full_to_relative_path.go.tmpl":         {Data: []byte("")},
	}

	cases := []struct {
		name        string
		productName string
		resName     string
		exclude     bool
		iamPolicy   *resource.IamPolicy
		wantFiles   []string
	}{
		{
			name:        "unregistered resource and iam are skipped",
			productName: "Compute",
			resName:     "UnregisteredThing",
			iamPolicy:   &resource.IamPolicy{},
			wantFiles:   nil,
		},
		{
			name:        "resource-only allowlisted skips iam",
			productName: "Spanner",
			resName:     "Database",
			iamPolicy:   &resource.IamPolicy{},
			wantFiles:   []string{"spanner/spanner_database.go"},
		},
		{
			name:        "iam-only allowlisted skips non-iam resource",
			productName: "Compute",
			resName:     "BackendService",
			iamPolicy:   &resource.IamPolicy{},
			wantFiles: []string{
				"compute/compute_backend_service_iam.go",
				"compute/iam_compute_backend_service.go",
			},
		},
		{
			name:        "resource and iam both allowlisted generates all files",
			productName: "Compute",
			resName:     "Disk",
			iamPolicy:   &resource.IamPolicy{},
			wantFiles: []string{
				"compute/compute_disk.go",
				"compute/compute_disk_iam.go",
				"compute/iam_compute_disk.go",
			},
		},
		{
			name:        "excluded resource still skips non-iam even if allowlisted",
			productName: "Compute",
			resName:     "Disk",
			exclude:     true,
			iamPolicy:   &resource.IamPolicy{},
			wantFiles: []string{
				"compute/compute_disk_iam.go",
				"compute/iam_compute_disk.go",
			},
		},
		{
			name:        "excluded iam policy skips iam even if allowlisted",
			productName: "Compute",
			resName:     "Disk",
			iamPolicy:   &resource.IamPolicy{Exclude: true},
			wantFiles:   []string{"compute/compute_disk.go"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := &api.Resource{
				Name:            tc.resName,
				ExcludeResource: tc.exclude,
				IamPolicy:       tc.iamPolicy,
			}
			prod := &api.Product{
				Name:        tc.productName,
				Versions:    []*product.Version{{Name: "beta"}},
				Objects:     []*api.Resource{res},
				PackagePath: "products/" + tc.productName,
			}
			prod.SetApiName()
			prod.Version = prod.Versions[0]
			res.SetDefault(prod)

			outDir := t.TempDir()
			tgc := NewTerraformGoogleConversion(prod, "beta", time.Now(), stubFS)
			tgc.GenerateObject(*res, outDir, "", true, false)

			servicesDir := filepath.Join(outDir, "converters/google/resources/services")
			var gotFiles []string
			if _, err := os.Stat(servicesDir); err == nil {
				err = filepath.Walk(servicesDir, func(p string, info os.FileInfo, err error) error {
					if err != nil || info.IsDir() {
						return err
					}
					rel, err := filepath.Rel(servicesDir, p)
					if err != nil {
						return err
					}
					gotFiles = append(gotFiles, filepath.ToSlash(rel))
					return nil
				})
				if err != nil {
					t.Fatalf("walk output dir: %v", err)
				}
			}
			slices.Sort(gotFiles)
			slices.Sort(tc.wantFiles)
			if !slices.Equal(gotFiles, tc.wantFiles) {
				t.Errorf("generated files = %v, want %v", gotFiles, tc.wantFiles)
			}
		})
	}
}

func TestTerraformGoogleConversionApiVersionConst(t *testing.T) {
	t.Parallel()

	fsys := os.DirFS("..")
	cases := []struct {
		name        string
		productName string
		resName     string
		iamPolicy   *resource.IamPolicy
		wantDeclIn  string
	}{
		{
			name:        "resource-only allowlisted with non-allowlisted iam declares const in converter",
			productName: "Spanner",
			resName:     "Database",
			iamPolicy:   &resource.IamPolicy{ParentResourceAttribute: "database"},
			wantDeclIn:  "spanner/spanner_database.go",
		},
		{
			name:        "resource-only allowlisted without iam declares const in converter",
			productName: "Compute",
			resName:     "VpnTunnel",
			wantDeclIn:  "compute/compute_vpn_tunnel.go",
		},
		{
			name:        "resource and iam both allowlisted declares const only in iam policy",
			productName: "Compute",
			resName:     "Snapshot",
			iamPolicy:   &resource.IamPolicy{ParentResourceAttribute: "name"},
			wantDeclIn:  "compute/iam_compute_snapshot.go",
		},
		{
			name:        "iam-only allowlisted declares const in iam policy",
			productName: "Compute",
			resName:     "BackendBucket",
			iamPolicy:   &resource.IamPolicy{ParentResourceAttribute: "name"},
			wantDeclIn:  "compute/iam_compute_backend_bucket.go",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := &api.Resource{
				Name:        tc.resName,
				BaseUrl:     "projects/{{project}}/global/things",
				SelfLink:    "projects/{{project}}/global/things/{{name}}",
				IdFormat:    "projects/{{project}}/global/things/{{name}}",
				ApiVersions: map[string]string{"ga": "2026-11-01"},
				IamPolicy:   tc.iamPolicy,
			}
			prod := &api.Product{
				Name:        tc.productName,
				Versions:    []*product.Version{{Name: "beta", BaseUrl: "https://example.googleapis.com/v1/"}},
				Objects:     []*api.Resource{res},
				PackagePath: "products/" + strings.ToLower(tc.productName),
				Compiler:    "terraformgoogleconversion-codegen",
			}
			prod.SetApiName()
			prod.Version = prod.Versions[0]
			res.SetDefault(prod)

			outDir := t.TempDir()
			tgc := NewTerraformGoogleConversion(prod, "beta", time.Now(), fsys)
			tgc.GenerateObject(*res, outDir, "", true, false)

			decl := "const " + res.ResourceName() + "ApiVersion = \"2026-11-01\""
			servicesDir := filepath.Join(outDir, "converters/google/resources/services")
			var declFiles []string
			err := filepath.Walk(servicesDir, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return err
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if strings.Contains(string(data), decl) {
					rel, err := filepath.Rel(servicesDir, p)
					if err != nil {
						return err
					}
					declFiles = append(declFiles, filepath.ToSlash(rel))
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walk output dir: %v", err)
			}
			want := []string{tc.wantDeclIn}
			if !slices.Equal(declFiles, want) {
				t.Errorf("files declaring %q = %v, want %v", decl, declFiles, want)
			}
		})
	}
}
