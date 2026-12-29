package api_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestResourceMinVersionObj(t *testing.T) {
	t.Parallel()
	p := api.Product{
		Name: "test",
		Versions: []*product.Version{
			&product.Version{
				Name:    "beta",
				BaseUrl: "beta_url",
			},
			&product.Version{
				Name:    "ga",
				BaseUrl: "ga_url",
			},
			&product.Version{
				Name:    "alpha",
				BaseUrl: "alpha_url",
			},
		},
	}

	cases := []struct {
		description string
		obj         api.Resource
		expected    string
	}{
		{
			description: "resource minVersion is empty",
			obj: api.Resource{
				Name:            "test",
				MinVersion:      "",
				ProductMetadata: &p,
			},
			expected: "ga",
		},
		{
			description: "resource minVersion is not empty",
			obj: api.Resource{
				Name:            "test",
				MinVersion:      "beta",
				ProductMetadata: &p,
			},
			expected: "beta",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			versionObj := tc.obj.MinVersionObj()

			if got, want := versionObj.Name, tc.expected; !reflect.DeepEqual(got, want) {
				t.Errorf("expected %v to be %v", got, want)
			}
		})
	}
}

func TestResourceNotInVersion(t *testing.T) {
	t.Parallel()
	p := api.Product{
		Name: "test",
		Versions: []*product.Version{
			&product.Version{
				Name:    "beta",
				BaseUrl: "beta_url",
			},
			&product.Version{
				Name:    "ga",
				BaseUrl: "ga_url",
			},
			&product.Version{
				Name:    "alpha",
				BaseUrl: "alpha_url",
			},
		},
	}

	cases := []struct {
		description string
		obj         api.Resource
		input       *product.Version
		expected    bool
	}{
		{
			description: "ga is in version if MinVersion is empty",
			obj: api.Resource{
				Name:            "test",
				MinVersion:      "",
				ProductMetadata: &p,
			},
			input: &product.Version{
				Name: "ga",
			},
			expected: false,
		},
		{
			description: "ga is not in version if MinVersion is beta",
			obj: api.Resource{
				Name:            "test",
				MinVersion:      "beta",
				ProductMetadata: &p,
			},
			input: &product.Version{
				Name: "ga",
			},
			expected: true,
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			if got, want := tc.obj.NotInVersion(tc.input), tc.expected; !reflect.DeepEqual(got, want) {
				t.Errorf("expected %v to be %v", got, want)
			}
		})
	}
}

func TestResourceServiceVersion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		obj         api.Resource
		expected    string
	}{
		{
			description: "BaseUrl does not start with a version",
			obj: api.Resource{
				BaseUrl: "test",
			},
			expected: "",
		},
		{
			description: "BaseUrl starts with / and does not include a version",
			obj: api.Resource{
				BaseUrl: "/test",
			},
			expected: "",
		},
		{
			description: "BaseUrl starts with a version",
			obj: api.Resource{
				BaseUrl: "v3/test",
			},
			expected: "v3",
		},
		{
			description: "BaseUrl starts with a / followed by version",
			obj: api.Resource{
				BaseUrl: "/v3/test",
			},
			expected: "v3",
		},
		{
			description: "CaiBaseUrl does not start with a version",
			obj: api.Resource{
				BaseUrl:    "apis/serving.knative.dev/v1/namespaces/{{project}}/services",
				CaiBaseUrl: "projects/{{project}}/locations/{{location}}/services",
			},
			expected: "",
		},
		{
			description: "CaiBaseUrl starts with a version",
			obj: api.Resource{
				BaseUrl:    "apis/serving.knative.dev/v1/namespaces/{{project}}/services",
				CaiBaseUrl: "v1/projects/{{project}}/locations/{{location}}/services",
			},
			expected: "v1",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			if got, want := tc.obj.ServiceVersion(), tc.expected; got != want {
				t.Errorf("expected %q to be %q", got, want)
			}
		})
	}
}

func TestProviderDefaultFieldsAreSynthesizedAndDeduplicated(t *testing.T) {
	t.Parallel()

	version := &product.Version{Name: "ga", BaseUrl: "https://example.googleapis.com/v1/"}

	cases := []struct {
		description  string
		obj          api.Resource
		listScope    bool
		expectedName map[string]int
	}{
		{
			description: "identity synthesizes project without duplication",
			obj: api.Resource{
				BaseUrl: "projects/{{project}}/foos",
				Parameters: []*api.Type{
					{Name: "project", Type: "String"},
				},
			},
			expectedName: map[string]int{"project": 1},
		},
		{
			description: "list scope synthesizes missing defaults and deduplicates",
			obj: api.Resource{
				BaseUrl: "projects/{{project}}/zones/{{zone}}/foos",
				Parameters: []*api.Type{
					{Name: "project", Type: "String"},
					{Name: "zone", Type: "String", IgnoreRead: true, Exclude: true},
				},
				ProductMetadata: &api.Product{
					Versions: []*product.Version{version},
					Version:  version,
				},
			},
			listScope:    true,
			expectedName: map[string]int{"project": 1, "zone": 1},
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			var got []*api.Type
			if tc.listScope {
				got = tc.obj.ListScopeProperties()
			} else {
				got = tc.obj.IdentityProperties()
			}

			counts := map[string]int{}
			for _, p := range got {
				counts[p.Name]++
			}

			for name, want := range tc.expectedName {
				if gotCount := counts[name]; gotCount != want {
					t.Fatalf("expected %s exactly %d time(s), got %d", name, want, gotCount)
				}
			}
		})
	}
}

// TestMagicianLocation verifies that the current package is being executed from within
// the RELATIVE_MAGICIAN_LOCATION ("mmv1/") directory structure. This ensures that references
// to files relative to this location will remain valid even if the repository structure
// changes or the source is downloaded without git metadata.
func TestMagicianLocation(t *testing.T) {
	// `go test` and rules_go run tests from the package directory.
	pwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get current working directory: %v", err)
	}
	// Other Bazel test runners start in the runfiles root, where this repository
	// may be nested inside a larger workspace. Resolve the package directory
	// from the test's label there, for example "//mmv1/api:api_test".
	if _, label, ok := strings.Cut(os.Getenv("TEST_TARGET"), "//"); ok {
		pkg, _, _ := strings.Cut(label, ":")
		pkgDir := filepath.Join(pwd, pkg)
		if info, err := os.Stat(pkgDir); err == nil && info.IsDir() {
			pwd = pkgDir
		}
	}

	// Walk up directories until we either:
	// 1. Find the mmv1 directory
	// 2. Hit the root directory
	dir := pwd
	for {
		// Check if we're in the directory containing mmv1
		if _, err := os.Stat(filepath.Join(dir, "mmv1")); err == nil {
			break
		}

		parentDir := filepath.Dir(dir)
		if parentDir == dir {
			t.Fatalf("Could not find mmv1 directory in parent directories of %s", pwd)
		}
		dir = parentDir
	}

	// Check if package is under mmv1
	magicianPath := filepath.Join(dir, api.RELATIVE_MAGICIAN_LOCATION)
	relPath, err := filepath.Rel(magicianPath, pwd)
	if err != nil {
		t.Fatalf("Failed to get relative path: %v", err)
	}
	if strings.HasPrefix(relPath, "..") {
		t.Errorf("Current package is not under %s. Path from magician dir to current dir: %s", api.RELATIVE_MAGICIAN_LOCATION, relPath)
	}
}

func TestHasPostCreateComputedFields(t *testing.T) {
	cases := []struct {
		name, description string
		resource          api.Resource
		want              bool
	}{
		{
			name: "no properties",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
			},
			want: false,
		},
		{
			name: "no computed properties",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name: "resource",
					},
				},
			},
			want: false,
		},
		{
			name: "output-only property",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name:   "field",
						Output: true,
					},
				},
			},
			want: false,
		},
		{
			name: "output-only property in id_format",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name:   "resource",
						Output: true,
					},
				},
			},
			want: true,
		},
		{
			name: "output-only property in id_format with ignore_read",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name:       "resource",
						Output:     true,
						IgnoreRead: true,
					},
				},
			},
			want: false,
		},
		{
			name: "default_from_api property",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name:           "field",
						DefaultFromApi: true,
					},
				},
			},
			want: false,
		},
		{
			name: "default_from_api property in id_format",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name:           "resource",
						DefaultFromApi: true,
					},
				},
			},
			want: true,
		},
		{
			name: "default_from_api property in id_format with ignore_read",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource}}",
				Properties: []*api.Type{
					{
						Name:           "resource",
						DefaultFromApi: true,
						IgnoreRead:     true,
					},
				},
			},
			want: false,
		},
		{
			name: "converts prop.name to snake case",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource_id}}",
				Properties: []*api.Type{
					{
						Name:   "resourceId",
						Output: true,
					},
				},
			},
			want: true,
		},
		{
			name: "includes fields in self link that aren't in id format",
			resource: api.Resource{
				IdFormat: "projects/{{project}}/resource/{{resource_id}}",
				SelfLink: "{{name}}",
				Properties: []*api.Type{
					{
						Name:   "name",
						Output: true,
					},
				},
			},
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tc.resource.HasPostCreateComputedFields()
			if got != tc.want {
				t.Errorf("HasPostCreateComputedFields(%q) returned unexpected value. got %t; want %t.", tc.name, got, tc.want)
			}
		})
	}
}

func TestResourceAddExtraFields(t *testing.T) {
	t.Parallel()

	createTestResource := func(name, pn string) *api.Resource {
		r := &api.Resource{
			Name: name,
			ProductMetadata: &api.Product{
				Name: "testproduct",
			},
		}
		r.ProductMetadata.SetCompiler(pn)
		return r
	}

	createTestType := func(name, typeStr string, options ...func(*api.Type)) *api.Type {
		t := &api.Type{
			Name: name,
			Type: typeStr,
		}
		for _, option := range options {
			option(t)
		}
		if t.ResourceMetadata == nil {
			t.ResourceMetadata = &api.Resource{
				Immutable: false,
			}
		}
		return t
	}

	withWriteOnly := func(writeOnly bool) func(*api.Type) {
		return func(t *api.Type) { t.WriteOnly = writeOnly }
	}
	withRequired := func(required bool) func(*api.Type) {
		return func(t *api.Type) { t.Required = required }
	}
	withDescription := func(desc string) func(*api.Type) {
		return func(t *api.Type) { t.Description = desc }
	}
	withProperties := func(props []*api.Type) func(*api.Type) {
		return func(t *api.Type) { t.Properties = props }
	}

	t.Run("WriteOnly property adds companion fields", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		writeOnlyProp := createTestType("password", "String",
			withWriteOnly(true),
			withRequired(true),
			withDescription("A password field"),
		)

		props := []*api.Type{writeOnlyProp}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 3 {
			t.Errorf("Expected 3 properties after adding WriteOnly fields, got %d", len(result))
		}

		if writeOnlyProp.WriteOnly {
			t.Error("Original WriteOnly property should have WriteOnly set to false after processing")
		}
		if writeOnlyProp.Required {
			t.Error("Original WriteOnly property should have Required set to false after processing")
		}

		var foundWoField, foundVersionField bool
		for _, prop := range result {
			if prop.Name == "passwordWo" {
				foundWoField = true
				if !prop.WriteOnly {
					t.Error("passwordWo field should have WriteOnly=true")
				}
				if prop.Required {
					t.Error("passwordWo field should have Required=false")
				}
				if !prop.IgnoreRead {
					t.Error("passwordWo field should have IgnoreRead=true")
				}
			}
			if prop.Name == "passwordWoVersion" {
				foundVersionField = true
				if !prop.ClientSide {
					t.Error("passwordWoVersion field should have ClientSide=true")
				}
				if prop.Required {
					t.Error("passwordWoVersion field should have Required=false")
				}
			}
		}

		if !foundWoField {
			t.Error("Expected to find passwordWo field")
		}
		if !foundVersionField {
			t.Error("Expected to find passwordWoVersion field")
		}
	})

	t.Run("WriteOnly property doesn't add companion fields for tgc", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraformgoogleconversionnext")
		writeOnlyProp := createTestType("password", "String",
			withWriteOnly(true),
			withRequired(true),
			withDescription("A password field"),
		)

		props := []*api.Type{writeOnlyProp}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 1 {
			t.Errorf("Expected 1 property as WriteOnly fields should not be added, got %d", len(result))
		}

		if writeOnlyProp.WriteOnly {
			t.Error("Original WriteOnly property should have WriteOnly set to false after processing")
		}
	})

	t.Run("KeyValueLabels property adds terraform and effective labels", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		labelsType := &api.Type{
			Name:        "labels",
			Type:        "KeyValueLabels",
			Description: "Resource labels",
		}

		props := []*api.Type{labelsType}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 3 {
			t.Errorf("Expected 3 properties after adding labels fields, got %d", len(result))
		}

		if !labelsType.IgnoreWrite {
			t.Error("Original labels field should have IgnoreWrite=true after processing")
		}
		if !strings.Contains(labelsType.Description, "**Note**") {
			t.Error("Original labels field description should contain note after processing")
		}

		var foundTerraformLabels, foundEffectiveLabels bool
		for _, prop := range result {
			if prop.Name == "terraformLabels" {
				foundTerraformLabels = true
				if prop.Type != "KeyValueTerraformLabels" {
					t.Errorf("terraformLabels should have type KeyValueTerraformLabels, got %s", prop.Type)
				}
			}
			if prop.Name == "effectiveLabels" {
				foundEffectiveLabels = true
				if prop.Type != "KeyValueEffectiveLabels" {
					t.Errorf("effectiveLabels should have type KeyValueEffectiveLabels, got %s", prop.Type)
				}
			}
		}

		if !foundTerraformLabels {
			t.Error("Expected to find terraformLabels field")
		}
		if !foundEffectiveLabels {
			t.Error("Expected to find effectiveLabels field")
		}

		expectedDiff := "tpgresource.SetLabelsDiff"
		if !slices.Contains(resource.CustomDiff, expectedDiff) {
			t.Errorf("Expected CustomDiff to contain %s", expectedDiff)
		}
	})

	t.Run("KeyValueLabels with ExcludeAttributionLabel adds different CustomDiff", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		resource.ExcludeAttributionLabel = true

		labelsType := &api.Type{
			Name: "labels",
			Type: "KeyValueLabels",
		}

		props := []*api.Type{labelsType}
		resource.AddExtraFields(props, nil)

		expectedDiff := "tpgresource.SetLabelsDiffWithoutAttributionLabel"
		if !slices.Contains(resource.CustomDiff, expectedDiff) {
			t.Errorf("Expected CustomDiff to contain %s", expectedDiff)
		}
	})

	t.Run("KeyValueLabels with metadata parent adds metadata CustomDiff", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		parent := &api.Type{Name: "metadata"}

		labelsType := &api.Type{
			Name: "labels",
			Type: "KeyValueLabels",
		}

		props := []*api.Type{labelsType}
		resource.AddExtraFields(props, parent)

		expectedDiff := "tpgresource.SetMetadataLabelsDiff"
		if !slices.Contains(resource.CustomDiff, expectedDiff) {
			t.Errorf("Expected CustomDiff to contain %s", expectedDiff)
		}
	})

	t.Run("KeyValueLabels and KeyValueAnnotations with metadata parent consolidates CustomDiff", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		parent := &api.Type{Name: "metadata"}

		labelsType := &api.Type{
			Name: "labels",
			Type: "KeyValueLabels",
		}
		annotationsType := &api.Type{
			Name: "annotations",
			Type: "KeyValueAnnotations",
		}

		props := []*api.Type{labelsType, annotationsType}
		resource.AddExtraFields(props, parent)

		expectedDiff := "tpgresource.SetMetadataLabelsAndAnnotationsDiff"
		if !slices.Contains(resource.CustomDiff, expectedDiff) {
			t.Errorf("Expected CustomDiff to contain %s, got %v", expectedDiff, resource.CustomDiff)
		}
		if slices.Contains(resource.CustomDiff, "tpgresource.SetMetadataLabelsDiff") ||
			slices.Contains(resource.CustomDiff, "tpgresource.SetMetadataAnnotationsDiff") {
			t.Errorf("Expected individual metadata CustomDiffs to be replaced by consolidated CustomDiff, got %v", resource.CustomDiff)
		}
	})

	t.Run("KeyValueAnnotations property adds effective annotations", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		annotationsType := &api.Type{
			Name:        "annotations",
			Type:        "KeyValueAnnotations",
			Description: "Resource annotations",
		}

		props := []*api.Type{annotationsType}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 2 {
			t.Errorf("Expected 2 properties after adding annotations fields, got %d", len(result))
		}

		if !annotationsType.IgnoreWrite {
			t.Error("Original annotations field should have IgnoreWrite=true after processing")
		}

		var foundEffectiveAnnotations bool
		for _, prop := range result {
			if prop.Name == "effectiveAnnotations" {
				foundEffectiveAnnotations = true
				if prop.Type != "KeyValueEffectiveLabels" {
					t.Errorf("effectiveAnnotations should have type KeyValueEffectiveLabels, got %s", prop.Type)
				}
			}
		}

		if !foundEffectiveAnnotations {
			t.Error("Expected to find effectiveAnnotations field")
		}

		expectedDiff := "tpgresource.SetAnnotationsDiff"
		if !slices.Contains(resource.CustomDiff, expectedDiff) {
			t.Errorf("Expected CustomDiff to contain %s", expectedDiff)
		}
	})

	t.Run("NestedObject with properties processes recursively", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")

		nestedWriteOnly := createTestType("nestedPassword", "String", withWriteOnly(true))
		nestedObject := createTestType("config", "NestedObject", withProperties([]*api.Type{nestedWriteOnly}))

		props := []*api.Type{nestedObject}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 1 {
			t.Errorf("Expected 1 top-level property, got %d", len(result))
		}

		if len(nestedObject.Properties) != 3 {
			t.Errorf("Expected 3 nested properties after recursive processing, got %d", len(nestedObject.Properties))
		}

		if nestedWriteOnly.WriteOnly {
			t.Error("Nested WriteOnly property should have WriteOnly=false after processing")
		}
	})

	t.Run("Empty NestedObject properties are not processed", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		emptyNestedObject := createTestType("config", "NestedObject", withProperties([]*api.Type{}))

		props := []*api.Type{emptyNestedObject}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 1 {
			t.Errorf("Expected 1 property, got %d", len(result))
		}
		if len(emptyNestedObject.Properties) != 0 {
			t.Errorf("Expected 0 nested properties, got %d", len(emptyNestedObject.Properties))
		}
	})

	t.Run("WriteOnly property already ending with Wo is skipped", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		woProperty := createTestType("passwordWo", "String", withWriteOnly(true))

		props := []*api.Type{woProperty}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 1 {
			t.Errorf("Expected 1 property for Wo-suffixed field, got %d", len(result))
		}

		if !woProperty.WriteOnly {
			t.Error("Wo-suffixed property should remain WriteOnly=true")
		}
	})

	t.Run("Regular properties are passed through unchanged", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")
		regularProp := createTestType("name", "String", withRequired(true))

		props := []*api.Type{regularProp}
		result := resource.AddExtraFields(props, nil)

		if len(result) != 1 {
			t.Errorf("Expected 1 property for regular field, got %d", len(result))
		}

		if result[0] != regularProp {
			t.Error("Regular property should be passed through unchanged")
		}
		if !regularProp.Required {
			t.Error("Regular property Required should be unchanged")
		}
	})

	t.Run("Multiple property types processed correctly", func(t *testing.T) {
		t.Parallel()

		resource := createTestResource("testresource", "terraform")

		regularProp := createTestType("name", "String")
		writeOnlyProp := createTestType("password", "String", withWriteOnly(true))
		labelsType := &api.Type{Name: "labels", Type: "KeyValueLabels"}

		props := []*api.Type{regularProp, writeOnlyProp, labelsType}
		result := resource.AddExtraFields(props, nil)

		// Should have: name + password + passwordWo + passwordWoVersion + labels + terraformLabels + effectiveLabels = 7
		if len(result) != 7 {
			t.Errorf("Expected 7 properties total, got %d", len(result))
		}

		names := make(map[string]bool)
		for _, prop := range result {
			names[prop.Name] = true
		}

		expectedNames := []string{"name", "password", "passwordWo", "passwordWoVersion", "labels", "terraformLabels", "effectiveLabels"}
		for _, expected := range expectedNames {
			if !names[expected] {
				t.Errorf("Expected to find property named %s", expected)
			}
		}
	})

	t.Run("WriteOnly inside FlattenObject generates correct constraint paths", func(t *testing.T) {
		t.Parallel()

		// Reproduces the SecretVersion case: secretData is write_only and nested
		// under payload which has flatten_object: true. After AddExtraFields the
		// generated companion fields (secretDataWo, secretDataWoVersion) must
		// produce non-empty ConflictsWith / RequiredWith lists when
		// GetPropertySchemaPathList is called, because GetPropertySchemaPath must
		// search inside FlattenObject nested objects.
		p := &api.Product{Name: "testproduct"}
		p.SetCompiler("terraform")
		resource := createTestResource("testresource", "terraform")

		secretData := &api.Type{Name: "secretData", Type: "String", WriteOnly: true}
		payload := &api.Type{Name: "payload", Type: "NestedObject", FlattenObject: true, Properties: []*api.Type{secretData}}

		resource.Properties = []*api.Type{payload}

		// SetDefault before AddExtraFields wires up ResourceMetadata on all
		// pre-existing properties so that initializeConstraintGroups won't panic.
		resource.SetDefault(p)
		resource.Properties = resource.AddExtraFields(resource.PropertiesWithExcluded(), nil)
		// SetDefault again to wire up ResourceMetadata on newly created companion fields.
		resource.SetDefault(p)

		// payload.Properties should now contain: secretData, secretDataWo, secretDataWoVersion
		if len(payload.Properties) != 3 {
			t.Fatalf("Expected 3 nested properties in payload after AddExtraFields, got %d", len(payload.Properties))
		}

		var woField, versionField *api.Type
		for _, prop := range payload.Properties {
			if prop.Name == "secretDataWo" {
				woField = prop
			}
			if prop.Name == "secretDataWoVersion" {
				versionField = prop
			}
		}
		if woField == nil {
			t.Fatal("Expected to find secretDataWo in payload.Properties")
		}
		if versionField == nil {
			t.Fatal("Expected to find secretDataWoVersion in payload.Properties")
		}

		// secretDataWo must ConflictWith secretData (not empty).
		conflicts := woField.GetPropertySchemaPathList(woField.Conflicting())
		if len(conflicts) == 0 {
			t.Error("secretDataWo.ConflictsWith should not be empty; GetPropertySchemaPath must find secretData inside FlattenObject payload")
		} else if conflicts[0] != "secret_data" {
			t.Errorf("secretDataWo.ConflictsWith[0] = %q, want %q", conflicts[0], "secret_data")
		}

		// secretDataWo must RequireWith secretDataWoVersion (not empty).
		required := woField.GetPropertySchemaPathList(woField.RequiredWithList())
		if len(required) == 0 {
			t.Error("secretDataWo.RequiredWith should not be empty; GetPropertySchemaPath must find secretDataWoVersion inside FlattenObject payload")
		} else if required[0] != "secret_data_wo_version" {
			t.Errorf("secretDataWo.RequiredWith[0] = %q, want %q", required[0], "secret_data_wo_version")
		}

		// secretData must ConflictWith secretDataWo (not empty).
		secretDataConflicts := secretData.GetPropertySchemaPathList(secretData.Conflicting())
		if len(secretDataConflicts) == 0 {
			t.Error("secretData.ConflictsWith should not be empty")
		} else if secretDataConflicts[0] != "secret_data_wo" {
			t.Errorf("secretData.ConflictsWith[0] = %q, want %q", secretDataConflicts[0], "secret_data_wo")
		}
	})
}

func TestResource_TestDependencies(t *testing.T) {
	cases := []struct {
		name     string
		resource api.Resource
		want     map[string]string
	}{
		{
			name: "empty",
			resource: api.Resource{
				ProductMetadata: &api.Product{Name: "Apigee"},
				Samples: []*resource.Sample{
					{
						Steps: []*resource.Step{
							{
								TestContextVars: map[string]string{},
								TestHCLText:     "",
							},
						},
					},
				},
				Runtime: api.Runtime{
					ResourcePrefixPkgMap: map[string]string{},
				},
			},
			want: map[string]string{},
		},
		{
			name: "no conflict",
			resource: api.Resource{
				ProductMetadata: &api.Product{Name: "Apigee"},
				Samples: []*resource.Sample{
					{
						Steps: []*resource.Step{
							{
								TestContextVars: map[string]string{
									"network": "compute.BootstrapSubnet",
								},
								TestHCLText: "",
							},
						},
					},
					{
						Steps: []*resource.Step{
							{
								TestContextVars: map[string]string{
									"network": "compute.BootstrapSubnet",
								},
								TestHCLText: "",
							},
						},
					},
				},
				Runtime: api.Runtime{
					ResourcePrefixPkgMap: map[string]string{},
				},
			},
			want: map[string]string{
				"services/compute": "",
			},
		},
		{
			name: "underscore vs empty string conflict",
			resource: api.Resource{
				ProductMetadata: &api.Product{Name: "Apigee"},
				Samples: []*resource.Sample{
					{
						Steps: []*resource.Step{
							{
								TestContextVars: map[string]string{
									"network": "compute.BootstrapSubnet",
								},
								TestHCLText: "",
							},
						},
					},
					{
						Steps: []*resource.Step{
							{
								TestContextVars: map[string]string{},
								TestHCLText:     `resource "google_compute_instance"`,
							},
						},
					},
				},
				Runtime: api.Runtime{
					ResourcePrefixPkgMap: map[string]string{
						"google_compute_": "services/compute",
					},
				},
			},
			want: map[string]string{
				"services/compute": "",
			},
		},
		{
			name: "remove current product",
			resource: api.Resource{
				ProductMetadata: &api.Product{Name: "Compute"},
				Samples: []*resource.Sample{
					{
						Steps: []*resource.Step{
							{
								TestContextVars: map[string]string{
									"network": "compute.BootstrapSubnet",
								},
								TestHCLText: "",
							},
						},
					},
				},
				Runtime: api.Runtime{
					ResourcePrefixPkgMap: map[string]string{},
				},
			},
			want: map[string]string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.resource.TestDependencies()
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("TestDependencies() mismatch (-want +got:\n%s", diff)
			}
		})
	}
}

// TestIdentityPropertiesFlattenObject ensures that identifiers nested under a
// property marked with flatten_object (e.g. datasetReference.datasetId ->
// dataset_id) are collapsed and included in the identity schema. Without this,
// importing by resource identity panics because the identifier is missing from
// the generated identity schema.
func TestIdentityPropertiesFlattenObject(t *testing.T) {
	t.Parallel()

	res := &api.Resource{
		Name:            "Dataset",
		BaseUrl:         "projects/{{project}}/datasets",
		ImportFormat:    []string{"projects/{{project}}/datasets/{{dataset_id}}"},
		ProductMetadata: &api.Product{Name: "BigQuery"},
	}
	res.Properties = []*api.Type{
		{
			Name:             "datasetReference",
			Type:             "NestedObject",
			FlattenObject:    true,
			ResourceMetadata: res,
			Properties: []*api.Type{
				{
					Name:     "datasetId",
					Type:     "String",
					Required: true,
				},
			},
		},
	}

	got := make([]string, 0)
	for _, p := range res.IdentityProperties() {
		got = append(got, p.Name)
	}

	if !slices.Contains(got, "datasetId") {
		t.Errorf("expected IdentityProperties to include flattened identifier \"datasetId\", got %v", got)
	}
}

func TestSamplePrimaryResourceId(t *testing.T) {
	t.Parallel()

	p := &api.Product{
		Name: "test",
		Versions: []*product.Version{
			{
				Name:    "ga",
				BaseUrl: "ga_url",
			},
			{
				Name:    "beta",
				BaseUrl: "beta_url",
			},
		},
	}

	cases := []struct {
		description string
		resource    api.Resource
		expected    string
	}{
		{
			description: "empty samples returns empty string",
			resource: api.Resource{
				Samples:           []*resource.Sample{},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			expected: "",
		},
		{
			description: "samples with higher min_version returns empty string",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{
						PrimaryResourceId: "beta-res",
						MinVersion:        "beta",
					},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			expected: "",
		},
		{
			description: "valid sample returns primary resource id",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{
						PrimaryResourceId: "ga-res",
					},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			expected: "ga-res",
		},
		{
			description: "only the first sample should be used",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{
						PrimaryResourceId: "first-res",
						MinVersion:        "ga",
					},
					{
						PrimaryResourceId: "second-res",
						MinVersion:        "ga",
					},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			expected: "first-res",
		},
		{
			description: "excludetest should be honored using first non-excluded sample",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{
						PrimaryResourceId: "excluded-res",
						ExcludeTest:       true,
					},
					{
						PrimaryResourceId: "included-res",
						ExcludeTest:       false,
					},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			expected: "included-res",
		},
		{
			description: "fallback to first matching excluded sample when all are excluded",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{
						PrimaryResourceId: "excluded-first",
						ExcludeTest:       true,
					},
					{
						PrimaryResourceId: "excluded-second",
						ExcludeTest:       true,
					},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			expected: "excluded-first",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := tc.resource.SamplePrimaryResourceId(); got != tc.expected {
				t.Errorf("SamplePrimaryResourceId() = %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestResourceFirstRunnableTestConfig(t *testing.T) {
	t.Parallel()
	p := &api.Product{
		Name: "test",
		Versions: []*product.Version{
			{Name: "ga", BaseUrl: "ga_url"},
		},
	}
	step := func(name string) *resource.Step {
		return &resource.Step{Name: name}
	}

	cases := []struct {
		description string
		resource    api.Resource
		wantName    string
	}{
		{
			description: "uses first sample without skip_test",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{Name: "skipped", SkipTest: "reason", Steps: []*resource.Step{step("skipped")}},
					{Name: "runnable", Steps: []*resource.Step{step("runnable")}},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			wantName: "runnable",
		},
		{
			description: "empty when every sample has skip_test",
			resource: api.Resource{
				Samples: []*resource.Sample{
					{Name: "skipped", SkipTest: "reason", Steps: []*resource.Step{step("skipped")}},
				},
				ProductMetadata:   p,
				TargetVersionName: "ga",
			},
			wantName: "",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			got := tc.resource.FirstRunnableTestConfig()
			if tc.wantName == "" {
				if got.Sample != nil {
					t.Errorf("got %q, want empty config", got.Sample.Name)
				}
				return
			}
			if got.Sample == nil || got.Sample.Name != tc.wantName {
				t.Errorf("got %v, want %q", got.Sample, tc.wantName)
			}
		})
	}
}

func TestResourceShouldGenerateSweepers(t *testing.T) {
	t.Parallel()
	p := &api.Product{
		Name: "test",
		Version: &product.Version{
			Name:    "ga",
			BaseUrl: "https://example.googleapis.com/v1/",
		},
	}

	cases := []struct {
		description string
		resource    api.Resource
		want        bool
	}{
		{
			description: "standard resource with DELETE verb generates sweeper",
			resource: api.Resource{
				BaseUrl:         "projects/{{project}}/locations/{{location}}/widgets",
				DeleteVerb:      "DELETE",
				ProductMetadata: p,
			},
			want: true,
		},
		{
			description: "resource with pre_delete still generates sweeper",
			resource: api.Resource{
				BaseUrl:    "projects/{{project}}/locations/{{location}}/widgets",
				DeleteVerb: "DELETE",
				CustomCode: resource.CustomCode{
					PreDelete: "templates/terraform/pre_delete/some_pre_delete.go.tmpl",
				},
				ProductMetadata: p,
			},
			want: true,
		},
		{
			description: "resource with non-DELETE delete_verb does not generate sweeper",
			resource: api.Resource{
				BaseUrl:         "projects/{{project}}/policy",
				DeleteVerb:      "PUT",
				ProductMetadata: p,
			},
			want: false,
		},
		{
			description: "resource with exclude_sweeper does not generate sweeper",
			resource: api.Resource{
				BaseUrl:         "projects/{{project}}/locations/{{location}}/widgets",
				DeleteVerb:      "DELETE",
				ExcludeSweeper:  true,
				ProductMetadata: p,
			},
			want: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := tc.resource.ShouldGenerateSweepers(); got != tc.want {
				t.Errorf("ShouldGenerateSweepers() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResourceApiVersion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		resource    api.Resource
		want        string
	}{
		{
			description: "empty ApiVersions returns empty string",
			resource: api.Resource{
				TargetVersionName: "ga",
			},
			want: "",
		},
		{
			description: "exact match for ga",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga": "2026-11-01",
				},
				TargetVersionName: "ga",
			},
			want: "2026-11-01",
		},
		{
			description: "empty TargetVersionName defaults to ga",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga": "2026-11-01",
				},
			},
			want: "2026-11-01",
		},
		{
			description: "beta falls back to ga when only ga is set",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga": "2026-11-01",
				},
				TargetVersionName: "beta",
			},
			want: "2026-11-01",
		},
		{
			description: "nightly uses nightly when both ga and nightly are set",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga":      "2026-11-01",
					"nightly": "2026-11-01-preview",
				},
				TargetVersionName: "nightly",
			},
			want: "2026-11-01-preview",
		},
		{
			description: "beta falls back to ga when ga and nightly are set",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga":      "2026-11-01",
					"nightly": "2026-11-01-preview",
				},
				TargetVersionName: "beta",
			},
			want: "2026-11-01",
		},
		{
			description: "nightly falls back to beta when ga and beta are set",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga":   "2026-05-01",
					"beta": "2026-11-01",
				},
				TargetVersionName: "nightly",
			},
			want: "2026-11-01",
		},
		{
			description: "ga does not use higher version when only nightly is set",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"nightly": "2026-11-01-preview",
				},
				TargetVersionName: "ga",
			},
			want: "",
		},
		{
			description: "empty beta override disables api_version in beta",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga":   "2026-11-01",
					"beta": "",
				},
				TargetVersionName: "beta",
			},
			want: "",
		},
		{
			description: "empty beta override cascades to nightly and private",
			resource: api.Resource{
				ApiVersions: map[string]string{
					"ga":   "2026-11-01",
					"beta": "",
				},
				TargetVersionName: "private",
			},
			want: "",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := tc.resource.ApiVersion(); got != tc.want {
				t.Errorf("ApiVersion() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResourceValidateApiVersions(t *testing.T) {
	t.Parallel()

	baseResource := func(apiVersions map[string]string) api.Resource {
		return api.Resource{
			Name:        "TestResource",
			Description: "A test resource",
			Exclude:     true,
			CreateVerb:  "POST",
			ReadVerb:    "GET",
			DeleteVerb:  "DELETE",
			UpdateVerb:  "PUT",
			ApiVersions: apiVersions,
		}
	}

	t.Run("valid provider versions pass validation", func(t *testing.T) {
		t.Parallel()
		r := baseResource(map[string]string{
			"ga":      "2026-11-01",
			"beta":    "2026-11-01-beta",
			"nightly": "2026-11-01-preview",
		})
		if errs := r.Validate(); len(errs) != 0 {
			t.Errorf("Validate() returned unexpected errors: %v", errs)
		}
	})

	t.Run("invalid provider version fails validation", func(t *testing.T) {
		t.Parallel()
		r := baseResource(map[string]string{
			"v1": "2026-11-01",
		})
		errs := r.Validate()
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), `invalid provider version "v1" in `+"`api_version`") {
			t.Errorf("Validate() = %v, want error containing invalid provider version \"v1\"", errs)
		}
	})
}

func TestResourceValidatePostFailure(t *testing.T) {
	t.Parallel()

	opAsync := &api.Async{Type: "OpAsync", Actions: []string{"create", "update", "delete"}}
	cases := []struct {
		name         string
		async        *api.Async
		productAsync *api.Async
		customCode   resource.CustomCode
		wantErr      bool
	}{
		{name: "post_create_failure with async", async: opAsync, customCode: resource.CustomCode{PostCreateFailure: "x.tmpl"}},
		{name: "post_update_failure with product-level async", productAsync: opAsync, customCode: resource.CustomCode{PostUpdateFailure: "x.tmpl"}},
		{name: "post_delete_failure without async", customCode: resource.CustomCode{PostDeleteFailure: "x.tmpl"}, wantErr: true},
		{name: "post_create_request_failure without async", customCode: resource.CustomCode{PostCreateRequestFailure: "x.tmpl"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := api.Resource{
				Name:            "TestResource",
				Description:     "A test resource",
				Exclude:         true,
				CreateVerb:      "POST",
				ReadVerb:        "GET",
				DeleteVerb:      "DELETE",
				UpdateVerb:      "PUT",
				Async:           tc.async,
				ProductMetadata: &api.Product{Async: tc.productAsync},
				CustomCode:      tc.customCode,
			}
			errs := r.Validate()
			if gotErr := len(errs) == 1 && strings.Contains(errs[0].Error(), "use post_*_request_failure"); gotErr != tc.wantErr || !tc.wantErr && len(errs) != 0 {
				t.Errorf("Validate() = %v, want error: %v", errs, tc.wantErr)
			}
		})
	}
}

func TestResourceVersionedUrl(t *testing.T) {
	t.Parallel()

	prod := func(verName, verUrl, versionedUrl string) *api.Product {
		return &api.Product{
			Name:         "Compute",
			VersionedUrl: versionedUrl,
			Version: &product.Version{
				Name:    verName,
				BaseUrl: verUrl,
			},
		}
	}

	cases := []struct {
		description string
		resource    api.Resource
		wantUseVer  bool
		wantBaseUrl string
		wantSelfUrl string
		wantListUrl string
		wantDelUrl  string
	}{
		{
			description: "resource without api_version uses version BaseUrl in beta",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/addresses",
				TargetVersionName: "beta",
				ProductMetadata:   prod("beta", "https://compute.googleapis.com/compute/beta/", "https://compute.googleapis.com/compute/v1/"),
			},
			wantUseVer:  false,
			wantBaseUrl: "https://compute.googleapis.com/compute/beta/",
			wantSelfUrl: "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/addresses/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/addresses",
			wantDelUrl:  "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/addresses/{{name}}",
		},
		{
			description: "resource with ga api_version uses VersionedUrl in ga",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/addresses",
				TargetVersionName: "ga",
				ApiVersions:       map[string]string{"ga": "2026-11-01"},
				ProductMetadata:   prod("ga", "https://compute.googleapis.com/compute/v1/", "https://compute.googleapis.com/compute/v1/"),
			},
			wantUseVer:  true,
			wantBaseUrl: "https://compute.googleapis.com/compute/v1/",
			wantSelfUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses",
			wantDelUrl:  "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
		},
		{
			description: "resource with ga api_version uses VersionedUrl in beta",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/addresses",
				TargetVersionName: "beta",
				ApiVersions:       map[string]string{"ga": "2026-11-01"},
				ProductMetadata:   prod("beta", "https://compute.googleapis.com/compute/beta/", "https://compute.googleapis.com/compute/v1/"),
			},
			wantUseVer:  true,
			wantBaseUrl: "https://compute.googleapis.com/compute/v1/",
			wantSelfUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses",
			wantDelUrl:  "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
		},
		{
			description: "resource with ga api_version uses VersionedUrl in nightly",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/addresses",
				TargetVersionName: "nightly",
				ApiVersions:       map[string]string{"ga": "2026-11-01"},
				ProductMetadata:   prod("nightly", "https://compute.googleapis.com/compute/alpha/", "https://compute.googleapis.com/compute/v1/"),
			},
			wantUseVer:  true,
			wantBaseUrl: "https://compute.googleapis.com/compute/v1/",
			wantSelfUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses",
			wantDelUrl:  "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
		},
		{
			description: "resource with ga api_version uses VersionedUrl in private and internal",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/addresses",
				TargetVersionName: "internal",
				ApiVersions:       map[string]string{"ga": "2026-11-01"},
				ProductMetadata:   prod("internal", "https://compute.googleapis.com/compute/alpha/", "https://compute.googleapis.com/compute/v1/"),
			},
			wantUseVer:  true,
			wantBaseUrl: "https://compute.googleapis.com/compute/v1/",
			wantSelfUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses",
			wantDelUrl:  "https://compute.googleapis.com/compute/v1/projects/{{project}}/global/addresses/{{name}}",
		},
		{
			description: "resource with beta empty opt-out uses version BaseUrl in beta",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/urlMaps",
				TargetVersionName: "beta",
				ApiVersions:       map[string]string{"ga": "2026-11-01", "beta": ""},
				ProductMetadata:   prod("beta", "https://compute.googleapis.com/compute/beta/", "https://compute.googleapis.com/compute/v1/"),
			},
			wantUseVer:  false,
			wantBaseUrl: "https://compute.googleapis.com/compute/beta/",
			wantSelfUrl: "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/urlMaps/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/urlMaps",
			wantDelUrl:  "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/urlMaps/{{name}}",
		},
		{
			description: "resource with api_version falls back to version BaseUrl when product VersionedUrl is unset",
			resource: api.Resource{
				BaseUrl:           "projects/{{project}}/global/addresses",
				TargetVersionName: "beta",
				ApiVersions:       map[string]string{"ga": "2026-11-01"},
				ProductMetadata:   prod("beta", "https://compute.googleapis.com/compute/beta/", ""),
			},
			wantUseVer:  true,
			wantBaseUrl: "https://compute.googleapis.com/compute/beta/",
			wantSelfUrl: "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/addresses/{{name}}",
			wantListUrl: "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/addresses",
			wantDelUrl:  "https://compute.googleapis.com/compute/beta/projects/{{project}}/global/addresses/{{name}}",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := tc.resource.UseVersionedUrl(); got != tc.wantUseVer {
				t.Errorf("UseVersionedUrl() = %v, want %v", got, tc.wantUseVer)
			}
			if got := tc.resource.ProductBaseUrl(); got != tc.wantBaseUrl {
				t.Errorf("ProductBaseUrl() = %q, want %q", got, tc.wantBaseUrl)
			}
			if got := tc.resource.SelfLinkUrl(); got != tc.wantSelfUrl {
				t.Errorf("SelfLinkUrl() = %q, want %q", got, tc.wantSelfUrl)
			}
			if got := tc.resource.ListUrlTemplate(); got != tc.wantListUrl {
				t.Errorf("ListUrlTemplate() = %q, want %q", got, tc.wantListUrl)
			}
			if got := tc.resource.DeleteUrlTemplate(); got != tc.wantDelUrl {
				t.Errorf("DeleteUrlTemplate() = %q, want %q", got, tc.wantDelUrl)
			}
		})
	}
}

func TestMergeApiVersions(t *testing.T) {
	t.Parallel()

	t.Run("merges override map into existing map", func(t *testing.T) {
		t.Parallel()
		base := &api.Resource{
			Name: "UrlMap",
			ApiVersions: map[string]string{
				"ga": "2026-11-01",
			},
		}
		override := api.Resource{
			ApiVersions: map[string]string{
				"nightly": "2026-11-01-preview",
			},
		}

		api.Merge(reflect.ValueOf(base), reflect.ValueOf(override), "nightly")

		want := map[string]string{
			"ga":      "2026-11-01",
			"nightly": "2026-11-01-preview",
		}
		if diff := cmp.Diff(want, base.ApiVersions); diff != "" {
			t.Errorf("Merge() ApiVersions mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("sets map when base map is nil", func(t *testing.T) {
		t.Parallel()
		base := &api.Resource{
			Name: "UrlMap",
		}
		override := api.Resource{
			ApiVersions: map[string]string{
				"nightly": "2026-11-01-preview",
			},
		}

		api.Merge(reflect.ValueOf(base), reflect.ValueOf(override), "nightly")

		want := map[string]string{
			"nightly": "2026-11-01-preview",
		}
		if diff := cmp.Diff(want, base.ApiVersions); diff != "" {
			t.Errorf("Merge() ApiVersions mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestMergeCustomCode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		base     resource.CustomCode
		override resource.CustomCode
		want     resource.CustomCode
	}{
		{
			name: "keeps base hooks that the override does not set",
			base: resource.CustomCode{
				Constants:  "templates/terraform/constants/dataplex_datascan.go.tmpl",
				TgcDecoder: "templates/tgc_next/decoders/dataplex_datascan.go.tmpl",
			},
			override: resource.CustomCode{
				Encoder: "encoders/dataplex_datascan.go.tmpl",
			},
			want: resource.CustomCode{
				Constants:  "templates/terraform/constants/dataplex_datascan.go.tmpl",
				Encoder:    "encoders/dataplex_datascan.go.tmpl",
				TgcDecoder: "templates/tgc_next/decoders/dataplex_datascan.go.tmpl",
			},
		},
		{
			name: "override replaces a hook set in both",
			base: resource.CustomCode{
				Encoder: "templates/terraform/encoders/dataplex_datascan.go.tmpl",
			},
			override: resource.CustomCode{
				Encoder: "encoders/dataplex_datascan.go.tmpl",
			},
			want: resource.CustomCode{
				Encoder: "encoders/dataplex_datascan.go.tmpl",
			},
		},
		{
			name: "sets hooks when base has no custom_code",
			override: resource.CustomCode{
				UpdateEncoder: "encoders/dataplex_datascan_update.go.tmpl",
			},
			want: resource.CustomCode{
				UpdateEncoder: "encoders/dataplex_datascan_update.go.tmpl",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			base := &api.Resource{
				Name:       "Datascan",
				CustomCode: tc.base,
			}
			override := api.Resource{
				CustomCode: tc.override,
			}

			api.Merge(reflect.ValueOf(base), reflect.ValueOf(override), "nightly")

			if diff := cmp.Diff(tc.want, base.CustomCode); diff != "" {
				t.Errorf("Merge() CustomCode mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResource_TestSampleSetUp_ContentAwareSlugDedup(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/terraform/samples/services/pubsub/shared.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  name = "{{index $.Vars "label"}}"
}
`),
		},
		"templates/terraform/samples/services/pubsub/alt.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  name   = "static"
  labels = { mode = "alt" }
}
`),
		},
	}

	p := &api.Product{
		Name: "Pubsub",
		Versions: []*product.Version{
			{Name: "ga"},
			{Name: "beta"},
		},
	}
	r := api.Resource{
		Name:              "Topic",
		ProductMetadata:   p,
		SourceYamlFile:    "products/pubsub/Topic.yaml",
		TargetVersionName: "ga",
		Samples: []*resource.Sample{
			{
				Name:              "topic_docs_only",
				PrimaryResourceId: "primary",
				ExcludeTest:       true,
				Steps: []*resource.Step{
					{
						Name:       "shared",
						ConfigPath: "templates/terraform/samples/services/pubsub/shared.tf.tmpl",
						Vars:       resource.StepVars{"label": "docs"},
					},
				},
			},
			{
				Name:              "topic_update",
				PrimaryResourceId: "primary",
				Steps: []*resource.Step{
					{
						Name:       "shared",
						ConfigPath: "templates/terraform/samples/services/pubsub/shared.tf.tmpl",
						Vars:       resource.StepVars{"label": "v1"},
					},
					{
						// Identical TestHCLText ("%{label}") -> reuses single NewConfigFunc & StepSlug
						Name:       "shared",
						ConfigPath: "templates/terraform/samples/services/pubsub/shared.tf.tmpl",
						Vars:       resource.StepVars{"label": "v2"},
					},
					{
						// Same step.Name ("shared") but distinct TestHCLText -> disambiguated slug
						Name:       "shared",
						ConfigPath: "templates/terraform/samples/services/pubsub/alt.tf.tmpl",
					},
				},
			},
		},
	}

	r.TestSampleSetUp(sysfs)

	if len(r.Samples[0].NewConfigFuncs) != 0 {
		t.Fatalf("ExcludeTest sample NewConfigFuncs len = %d, want 0", len(r.Samples[0].NewConfigFuncs))
	}
	if len(r.Samples[1].NewConfigFuncs) != 2 {
		t.Fatalf("topic_update NewConfigFuncs len = %d, want 2", len(r.Samples[1].NewConfigFuncs))
	}
	if got := r.Samples[1].Steps[0].StepSlug; got != "shared" {
		t.Errorf("step 0 StepSlug = %q, want %q", got, "shared")
	}
	if got := r.Samples[1].Steps[1].StepSlug; got != "shared" {
		t.Errorf("step 1 StepSlug = %q, want %q (reused)", got, "shared")
	}
	if got := r.Samples[1].Steps[2].StepSlug; got != "topic_update_step3" {
		t.Errorf("step 2 StepSlug = %q, want %q", got, "topic_update_step3")
	}
}

func TestResource_FirstTestConfig_StepMinVersion(t *testing.T) {
	t.Parallel()

	p := &api.Product{
		Name: "Pubsub",
		Versions: []*product.Version{
			{Name: "ga"},
			{Name: "beta"},
		},
	}
	betaOnlyStep := &resource.Step{Name: "beta_step", MinVersion: "beta"}
	gaFallbackStep := &resource.Step{Name: "ga_step"}
	secondSampleStep := &resource.Step{Name: "second_ga_step"}

	r := api.Resource{
		Name:              "Topic",
		ProductMetadata:   p,
		TargetVersionName: "ga",
		Samples: []*resource.Sample{
			{
				Name:              "all_beta_steps",
				TargetVersionName: "ga",
				Steps:             []*resource.Step{{Name: "only_beta", MinVersion: "beta"}},
			},
			{
				Name:              "mixed_steps",
				TargetVersionName: "ga",
				Steps:             []*resource.Step{betaOnlyStep, gaFallbackStep},
			},
			{
				Name:              "second_sample",
				TargetVersionName: "ga",
				Steps:             []*resource.Step{secondSampleStep},
			},
		},
	}

	if got := r.FirstTestConfig().Step; got != gaFallbackStep {
		t.Errorf("FirstTestConfig().Step = %+v, want gaFallbackStep", got)
	}
	if got := r.FirstRunnableTestConfig().Step; got != gaFallbackStep {
		t.Errorf("FirstRunnableTestConfig().Step = %+v, want gaFallbackStep", got)
	}
	testSamples := r.TestSamples()
	if len(testSamples) != 2 || testSamples[0].Name != "mixed_steps" {
		t.Errorf("TestSamples() = %v, want 2 samples starting with mixed_steps", testSamples)
	}
}

func TestResourceValidateInternalRefs(t *testing.T) {
	// TODO: Remove this skip when the resource-level internal Google reference
	// validation in Resource.Validate is re-enabled.
	t.Skip("resource-level internal Google reference validation is temporarily disabled in Resource.Validate")
	t.Parallel()

	baseResource := func() api.Resource {
		return api.Resource{
			Name:        "TestResource",
			Description: "A public resource description. See https://cloud.google.com/docs.",
			Exclude:     true,
			CreateVerb:  "POST",
			ReadVerb:    "GET",
			DeleteVerb:  "DELETE",
			UpdateVerb:  "PUT",
			References: resource.ReferenceLinks{
				Api:    "https://cloud.google.com/service/docs/reference/rest",
				Guides: map[string]string{"Official Documentation": "https://cloud.google.com/service/docs"},
			},
			Docs: resource.Docs{
				Note: "Public note referencing https://go.dev/doc and https://beyondcorp.googleapis.com/v1/.",
			},
		}
	}

	cases := []struct {
		name      string
		mutate    func(*api.Resource)
		wantError string
	}{
		{
			name:   "valid public resource passes",
			mutate: func(*api.Resource) {},
		},
		{
			name:      "corp.google.com in description",
			mutate:    func(r *api.Resource) { r.Description = "See https://corp.google.com/internal." },
			wantError: `resource TestResource ` + "`description`" + ` must not contain internal Google reference "corp.google.com"`,
		},
		{
			name:      "goto.google.com in references.api",
			mutate:    func(r *api.Resource) { r.References.Api = "https://goto.google.com/api-ref" },
			wantError: `resource TestResource ` + "`references.api`" + ` must not contain internal Google reference "goto.google.com"`,
		},
		{
			name:      "corp.google.com in references.guides value",
			mutate:    func(r *api.Resource) { r.References.Guides["Internal Guide"] = "https://g3doc.corp.google.com/guide" },
			wantError: `resource TestResource ` + "`references.guides[\"Internal Guide\"]`" + ` must not contain internal Google reference "corp.google.com"`,
		},
		{
			name:      "https://go/ in references.guides key",
			mutate:    func(r *api.Resource) { r.References.Guides["See https://go/guide"] = "https://cloud.google.com/docs" },
			wantError: `resource TestResource ` + "`references.guides[\"See https://go/guide\"]`" + ` must not contain internal Google reference "go/"`,
		},
		{
			name:      "bare go/ link in description",
			mutate:    func(r *api.Resource) { r.Description = "See go/cloud-ai-gcp-pool for details." },
			wantError: `resource TestResource ` + "`description`" + ` must not contain internal Google reference "go/"`,
		},
		{
			name:      "b/ bug link in docs.note",
			mutate:    func(r *api.Resource) { r.Docs.Note = "Tracked in b/360405077." },
			wantError: `resource TestResource ` + "`docs.note`" + ` must not contain internal Google reference "b/"`,
		},
		{
			name:      "google3/ in docs.note",
			mutate:    func(r *api.Resource) { r.Docs.Note = "See google3/cloud/foo/README.md" },
			wantError: `resource TestResource ` + "`docs.note`" + ` must not contain internal Google reference "google3/"`,
		},
		{
			name:      "//depot/ in docs.warning",
			mutate:    func(r *api.Resource) { r.Docs.Warning = "See //depot/google3/cloud/foo.proto" },
			wantError: `resource TestResource ` + "`docs.warning`" + ` must not contain internal Google reference "//depot/"`,
		},
		{
			name:      "case-insensitive GOTO.GOOGLE.COM in deprecation_message",
			mutate:    func(r *api.Resource) { r.DeprecationMessage = "See HTTPS://GOTO.GOOGLE.COM/sunset." },
			wantError: `resource TestResource ` + "`deprecation_message`" + ` must not contain internal Google reference "goto.google.com"`,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := baseResource()
			tc.mutate(&r)

			errs := r.Validate()
			if tc.wantError == "" {
				if len(errs) != 0 {
					t.Fatalf("expected no errors, got: %v", errs)
				}
				return
			}
			for _, err := range errs {
				if strings.Contains(err.Error(), tc.wantError) {
					return
				}
			}
			t.Fatalf("expected error containing %q, got: %v", tc.wantError, errs)
		})
	}
}

func TestResource_TestSampleSetUp_ZeroStepShorthandAndBetaValidateUnderGA(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/terraform/samples/services/pubsub/topic_basic.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  name = "{{index $.ResourceIdVars "topic_id"}}"
}
`),
		},
		"templates/iam_body.tf.tmpl": &fstest.MapFile{
			Data: []byte(`topic = google_pubsub_topic.primary.name`),
		},
	}

	p := &api.Product{
		Name:     "Pubsub",
		Versions: []*product.Version{{Name: "ga"}, {Name: "beta"}},
	}
	r := api.Resource{
		Name:              "Topic",
		Description:       "desc",
		Exclude:           true,
		CreateVerb:        "POST",
		ReadVerb:          "GET",
		DeleteVerb:        "DELETE",
		UpdateVerb:        "PUT",
		ProductMetadata:   p,
		SourceYamlFile:    "products/pubsub/Topic.yaml",
		TargetVersionName: "ga",
		IamPolicy: &resource.IamPolicy{
			SampleConfigBody:   "templates/iam_body.tf.tmpl",
			FetchIamPolicyVerb: "GET",
			SetIamPolicyVerb:   "POST",
		},
		Samples: []*resource.Sample{
			{
				// 0-step shorthand on first sample must populate Steps[0] BEFORE FirstTestConfig()
				Name:              "topic_basic",
				PrimaryResourceId: "primary",
				ResourceIdVars:    map[string]string{"topic_id": "my-topic"},
			},
			{
				// Beta-only sample with unnamed step must still pass Validate() under TargetVersionName="ga"
				Name:              "topic_beta",
				PrimaryResourceId: "primary",
				MinVersion:        "beta",
				Steps:             []*resource.Step{{}},
			},
		},
	}

	r.TestSampleSetUp(sysfs)

	if len(r.Samples[0].Steps) != 1 || r.Samples[0].Steps[0].Name != "topic_basic" {
		t.Fatalf("0-step shorthand failed: got %+v", r.Samples[0].Steps)
	}
	if r.FirstTestConfig().Step != r.Samples[0].Steps[0] {
		t.Errorf("FirstTestConfig().Step did not resolve to expanded 0-step sample")
	}
	if r.Samples[0].Steps[0].IamHCLText == "" {
		t.Errorf("expected IamHCLText to be populated on expanded 0-step first sample")
	}
	if errs := r.Validate(); len(errs) != 0 {
		t.Errorf("Validate() under GA returned unexpected errors: %v", errs)
	}
}

func TestResourceValidateTimeouts(t *testing.T) {
	baseResource := func(immutable bool) *api.Resource {
		r := &api.Resource{
			Name:        "Widget",
			Description: "A widget.",
			CreateVerb:  "POST",
			ReadVerb:    "GET",
			UpdateVerb:  "PATCH",
			DeleteVerb:  "DELETE",
			Immutable:   immutable,
			Properties: []*api.Type{
				{Name: "displayName", Type: "String"},
			},
		}
		p := &api.Product{Name: "Test", Versions: []*product.Version{{Name: "ga"}}}
		p.Version = p.Versions[0]
		r.SetDefault(p)
		return r
	}

	t.Run("missing update_minutes on updatable resource fails", func(t *testing.T) {
		r := baseResource(false)
		r.Timeouts = &api.Timeouts{InsertMinutes: 20, DeleteMinutes: 20}
		errs := r.Validate()
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), "timeouts.update_minutes") {
			t.Errorf("got %v, want timeouts.update_minutes error", errs)
		}
	})

	t.Run("missing update_minutes on immutable resource passes", func(t *testing.T) {
		r := baseResource(true)
		r.Timeouts = &api.Timeouts{InsertMinutes: 60, DeleteMinutes: 20}
		if errs := r.Validate(); len(errs) != 0 {
			t.Errorf("unexpected errors: %v", errs)
		}
	})

	t.Run("missing delete_minutes on async.operation.timeouts fails", func(t *testing.T) {
		r := baseResource(true)
		r.Async = &api.Async{
			Type: "OpAsync",
			Operation: &api.Operation{
				Timeouts: &api.Timeouts{InsertMinutes: 120},
			},
		}
		errs := r.Validate()
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), "async.operation.timeouts.delete_minutes") {
			t.Errorf("got %v, want async.operation.timeouts.delete_minutes error", errs)
		}
	})
}

func TestResourceDatasourceFields(t *testing.T) {
	t.Parallel()

	p := &api.Product{
		Name: "VertexAI",
		Version: &product.Version{
			Name:    "beta",
			BaseUrl: "https://{{region}}-aiplatform.googleapis.com/v1beta1/",
		},
	}

	cases := []struct {
		name         string
		resource     api.Resource
		wantRequired []string
		wantOptional []string
	}{
		{
			name: "id_format and product/resource URL fields",
			resource: api.Resource{
				Name:            "ProjectPublisherModelConfig",
				ProductMetadata: p,
				BaseUrl:         "projects/{{project}}",
				SelfLink:        "projects/{{project}}:fetchPublisherModelConfig",
				IdFormat:        "projects/{{project}}",
			},
			wantRequired: []string{},
			wantOptional: []string{"project", "region"},
		},
		{
			name: "adds project and required fields from resource URLs when omitted from id_format",
			resource: api.Resource{
				Name:            "ShortId",
				ProductMetadata: p,
				BaseUrl:         "projects/{{project}}/locations/{{location}}/things",
				SelfLink:        "projects/{{project}}/locations/{{location}}/things/{{thing_id}}",
				IdFormat:        "{{name}}",
			},
			wantRequired: []string{"name", "location", "thing_id"},
			wantOptional: []string{"region", "project"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tc.wantRequired, tc.resource.DatasourceRequiredFields(), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("DatasourceRequiredFields() mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantOptional, tc.resource.DatasourceOptionalFields(), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("DatasourceOptionalFields() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResourceValidateListResource(t *testing.T) {
	baseResource := func() *api.Resource {
		r := &api.Resource{
			Name:        "Widget",
			Description: "A widget.",
			CreateVerb:  "POST",
			ReadVerb:    "GET",
			UpdateVerb:  "PATCH",
			DeleteVerb:  "DELETE",
			Properties: []*api.Type{
				{Name: "displayName", Type: "String"},
			},
			Timeouts: api.NewTimeouts(),
		}
		p := &api.Product{Name: "Test", Versions: []*product.Version{{Name: "ga"}}}
		p.Version = p.Versions[0]
		r.SetDefault(p)
		return r
	}

	t.Run("generate_list_resource with exclude_identity_generation fails", func(t *testing.T) {
		r := baseResource()
		r.GenerateListResource = true
		r.ExcludeIdentityGeneration = true
		errs := r.Validate()
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), "exclude_identity_generation") {
			t.Errorf("got %v, want exclude_identity_generation error", errs)
		}
	})

	t.Run("generate_list_resource with exclude_read fails", func(t *testing.T) {
		r := baseResource()
		r.GenerateListResource = true
		r.ExcludeRead = true
		errs := r.Validate()
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), "exclude_read") {
			t.Errorf("got %v, want exclude_read error", errs)
		}
	})
}

func TestResourceExtraMetadataFields(t *testing.T) {
	t.Parallel()

	baseResource := func(fields []api.ExtraMetadataField) *api.Resource {
		r := &api.Resource{
			Name:        "Widget",
			Description: "A widget.",
			Exclude:     true,
			CreateVerb:  "POST",
			ReadVerb:    "GET",
			UpdateVerb:  "PUT",
			DeleteVerb:  "DELETE",
			ProductMetadata: &api.Product{
				Name: "Test",
				Version: &product.Version{
					Name:    "ga",
					BaseUrl: "https://example.googleapis.com/v1/",
				},
			},
			ExtraMetadataFields: fields,
		}
		return r
	}

	validationCases := []struct {
		name    string
		fields  []api.ExtraMetadataField
		wantErr string
	}{
		{
			name: "valid mapped project field",
			fields: []api.ExtraMetadataField{
				{ApiField: "ref.projectId", Field: "project"},
			},
		},
		{
			name: "valid provider_only field",
			fields: []api.ExtraMetadataField{
				{Field: "client_flag", ProviderOnly: true, MinVersion: "beta"},
			},
		},
		{
			name: "valid inferred field name",
			fields: []api.ExtraMetadataField{
				{ApiField: "nested.someField", Json: true},
			},
		},
		{
			name:    "missing api_field and field",
			fields:  []api.ExtraMetadataField{{}},
			wantErr: "must set at least one of `api_field` or `field`",
		},
		{
			name: "provider_only with api_field",
			fields: []api.ExtraMetadataField{
				{ApiField: "foo", Field: "foo", ProviderOnly: true},
			},
			wantErr: "cannot set `api_field` when `provider_only` is true",
		},
		{
			name: "provider_only with json",
			fields: []api.ExtraMetadataField{
				{Field: "client_flag", ProviderOnly: true, Json: true},
			},
			wantErr: "cannot set `json` when `provider_only` is true",
		},
		{
			name: "underscore in api_field",
			fields: []api.ExtraMetadataField{
				{ApiField: "foo_bar"},
			},
			wantErr: "cannot contain '_' characters",
		},
		{
			name: "redundant field matching underscore(api_field)",
			fields: []api.ExtraMetadataField{
				{ApiField: "fooBar", Field: "foo_bar"},
			},
			wantErr: "must be omitted because it can be inferred from `api_field`",
		},
		{
			name: "redundant nested field matching underscore(api_field)",
			fields: []api.ExtraMetadataField{
				{ApiField: "nested.fooBar", Field: "nested.foo_bar"},
			},
			wantErr: "must be omitted because it can be inferred from `api_field`",
		},
		{
			name: "invalid min_version",
			fields: []api.ExtraMetadataField{
				{ApiField: "foo", MinVersion: "v1"},
			},
			wantErr: "invalid `min_version`",
		},
	}

	for _, tc := range validationCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			errs := baseResource(tc.fields).Validate()
			if tc.wantErr == "" {
				if len(errs) != 0 {
					t.Fatalf("Validate() = %v, want no errors", errs)
				}
				return
			}
			if len(errs) == 0 || !strings.Contains(errs[0].Error(), tc.wantErr) {
				t.Errorf("Validate() = %v, want error containing %q", errs, tc.wantErr)
			}
		})
	}
}

func TestResource_TestSampleSetUp_RedundantConfigPath(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/terraform/samples/services/pubsub/topic_basic.tf.tmpl": &fstest.MapFile{
			Data: []byte("resource \"google_pubsub_topic\" \"{{$.PrimaryResourceId}}\" {}\n"),
		},
	}

	p := &api.Product{
		Name:     "Pubsub",
		Versions: []*product.Version{{Name: "ga"}},
	}
	p.Version = p.Versions[0]

	baseResource := func(samples []*resource.Sample) *api.Resource {
		r := &api.Resource{
			Name:              "Topic",
			Description:       "A Pub/Sub topic.",
			BaseUrl:           "projects/{{project}}/topics",
			ProductMetadata:   p,
			SourceYamlFile:    "products/pubsub/Topic.yaml",
			TargetVersionName: "ga",
			Properties: []*api.Type{
				{Name: "name", Type: "String", Description: "Topic name."},
			},
			Samples: samples,
		}
		r.SetDefault(p)
		r.TestSampleSetUp(sysfs)
		return r
	}

	t.Run("rejects redundant sample config_path via TestSampleSetUp and Validate", func(t *testing.T) {
		t.Parallel()
		r := baseResource([]*resource.Sample{
			{
				Name:              "topic_basic",
				PrimaryResourceId: "primary",
				ConfigPath:        "templates/terraform/samples/services/pubsub/topic_basic.tf.tmpl",
				Steps:             []*resource.Step{{}},
			},
		})
		errs := r.Validate()
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "redundant `config_path`") {
			t.Fatalf("Validate() = %v, want 1 redundant config_path error", errs)
		}
	})

	t.Run("accepts omitted default config_path", func(t *testing.T) {
		t.Parallel()
		r := baseResource([]*resource.Sample{
			{
				Name:              "topic_basic",
				PrimaryResourceId: "primary",
				Steps:             []*resource.Step{{}},
			},
		})
		if errs := r.Validate(); len(errs) != 0 {
			t.Fatalf("Validate() = %v, want no errors", errs)
		}
	})

	t.Run("accepts sample config_path inherited by differently named step", func(t *testing.T) {
		t.Parallel()
		r := baseResource([]*resource.Sample{
			{
				Name:              "topic_basic",
				PrimaryResourceId: "primary",
				ConfigPath:        "templates/terraform/samples/services/pubsub/topic_basic.tf.tmpl",
				Steps: []*resource.Step{
					{Name: "topic_basic"},
					{Name: "topic_basic_update"},
				},
			},
		})
		if errs := r.Validate(); len(errs) != 0 {
			t.Fatalf("Validate() = %v, want no errors", errs)
		}
	})
}

func TestResourceIgnoreOutputCheckFields(t *testing.T) {
	t.Parallel()

	p := &api.Product{
		Name: "Example",
		Versions: []*product.Version{
			{Name: "ga", BaseUrl: "https://example.googleapis.com/v1/"},
			{Name: "beta", BaseUrl: "https://example.googleapis.com/v1beta1/"},
		},
	}
	newResource := func(ver string) api.Resource {
		r := api.Resource{
			Name:              "Widget",
			TargetVersionName: ver,
			Properties: []*api.Type{
				{Name: "createTime", Type: "String", Output: true},
				{Name: "destroyTime", Type: "String", Output: true, IgnoreOutputCheck: true},
				{Name: "betaOnly", Type: "String", Output: true, MinVersion: "beta", IgnoreOutputCheck: true},
				{Name: "removedField", Type: "String", Output: true, RemovedMessage: "gone", IgnoreOutputCheck: true},
				{Name: "status", Type: "Array", Output: true, IgnoreOutputCheck: true, ItemType: &api.Type{
					Type:       "NestedObject",
					Properties: []*api.Type{{Name: "message", Type: "String", Output: true}},
				}},
				{Name: "config", Type: "NestedObject", Properties: []*api.Type{
					{Name: "state", Type: "String", Output: true, IgnoreOutputCheck: true},
				}},
				{Name: "flattened", Type: "NestedObject", Output: true, FlattenObject: true, IgnoreOutputCheck: true, Properties: []*api.Type{
					{Name: "innerLeaf", Type: "String", Output: true},
				}},
			},
		}
		r.SetDefault(p)
		r.ExcludeIfNotInVersion(p.VersionObjOrClosest(ver))
		return r
	}

	ga := newResource("ga")
	wantGA := []string{"destroy_time", "status.*", "config.state", "inner_leaf"}
	if got := ga.IgnoreOutputCheckFields(); !reflect.DeepEqual(got, wantGA) {
		t.Errorf("GA IgnoreOutputCheckFields() = %v, want %v", got, wantGA)
	}
	beta := newResource("beta")
	wantBeta := []string{"destroy_time", "beta_only", "status.*", "config.state", "inner_leaf"}
	if got := beta.IgnoreOutputCheckFields(); !reflect.DeepEqual(got, wantBeta) {
		t.Errorf("Beta IgnoreOutputCheckFields() = %v, want %v", got, wantBeta)
	}

	notOutput := api.Type{Name: "description", Type: "String", IgnoreOutputCheck: true, ResourceMetadata: &ga}
	if errs := notOutput.Validate("Widget"); len(errs) != 1 || !strings.Contains(errs[0].Error(), "ignore_output_check") {
		t.Errorf("Validate() = %v, want an ignore_output_check error", errs)
	}
}

func TestResourceIgnoreReadPropertiesVolatile(t *testing.T) {
	t.Parallel()

	versionedProps := func() []*api.Type {
		return []*api.Type{
			{Name: "gaVolatile", Type: "String", Output: true, Volatile: true},
			{Name: "betaVolatile", Type: "String", Output: true, Volatile: true, MinVersion: "beta"},
			{Name: "excludedVolatile", Type: "String", Output: true, Volatile: true, Exclude: true},
			{Name: "status", Type: "NestedObject", Output: true, Properties: []*api.Type{
				{Name: "betaState", Type: "String", Output: true, Volatile: true, MinVersion: "beta"},
			}},
		}
	}

	cases := []struct {
		name            string
		version         string
		params          []*api.Type
		props           []*api.Type
		ignoreReadExtra []string
		want            []string
	}{
		{
			name:   "top-level, nested, flattened, container, and parameter paths",
			params: []*api.Type{{Name: "serverRevision", Type: "String", Output: true, Volatile: true}},
			props: []*api.Type{
				{Name: "etag", Type: "Fingerprint", Volatile: true},
				{Name: "createTime", Type: "String", Output: true},
				{Name: "conditions", Type: "Array", Output: true, Volatile: true, ItemType: &api.Type{Type: "String", Output: true}},
				{Name: "status", Type: "NestedObject", Output: true, Properties: []*api.Type{
					{Name: "state", Type: "String", Output: true, Volatile: true},
					{Name: "errorResult", Type: "NestedObject", Output: true, Volatile: true, Properties: []*api.Type{{Name: "message", Type: "String", Output: true}}},
				}},
				{Name: "dashboardUserData", Type: "NestedObject", FlattenObject: true, Properties: []*api.Type{
					{Name: "lastViewedTime", Type: "String", Output: true, Volatile: true},
				}},
			},
			ignoreReadExtra: []string{"manual_extra"},
			want:            []string{"conditions", "etag", "last_viewed_time", "manual_extra", "server_revision", "status.0.error_result", "status.0.state"},
		},
		{
			name:    "GA excludes beta and excluded volatile fields",
			version: "ga",
			props:   versionedProps(),
			want:    []string{"ga_volatile"},
		},
		{
			name:    "beta includes beta volatile fields and skips excluded",
			version: "beta",
			props:   versionedProps(),
			want:    []string{"beta_volatile", "ga_volatile", "status.0.beta_state"},
		},
		{
			name:            "deduplicates volatile overlap with ignore_read_extra",
			props:           []*api.Type{{Name: "etag", Type: "String", Output: true, Volatile: true}, {Name: "secret", Type: "String", IgnoreRead: true}},
			ignoreReadExtra: []string{"etag", "custom_field"},
			want:            []string{"custom_field", "etag", "secret"},
		},
		{
			name:            "preserves pre-existing duplicates when no fields are volatile",
			props:           []*api.Type{{Name: "password", Type: "String", IgnoreRead: true}},
			ignoreReadExtra: []string{"password", "other"},
			want:            []string{"other", "password", "password"},
		},
		{
			name:  "handles nil NestedObject properties safely",
			props: []*api.Type{{Name: "etag", Type: "String", Output: true, Volatile: true}, {Name: "emptyObj", Type: "NestedObject"}},
			want:  []string{"etag"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &api.Product{
				Name:     "TestProduct",
				Versions: []*product.Version{{Name: "ga", BaseUrl: "ga_url"}, {Name: "beta", BaseUrl: "beta_url"}},
			}
			r := &api.Resource{Name: "Widget", ProductMetadata: p, Parameters: tc.params, Properties: tc.props}
			r.SetDefault(p)
			if tc.version != "" {
				r.ExcludeIfNotInVersion(p.VersionObjOrClosest(tc.version))
			}
			if diff := cmp.Diff(tc.want, r.IgnoreReadProperties(&resource.Step{IgnoreReadExtra: tc.ignoreReadExtra})); diff != "" {
				t.Errorf("IgnoreReadProperties() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResourceValidateVolatileIgnoreReadExtra(t *testing.T) {
	t.Parallel()

	volatileStatus := func() []*api.Type {
		return []*api.Type{
			{Name: "status", Type: "NestedObject", Output: true, Volatile: true, Properties: []*api.Type{{Name: "state", Type: "String", Output: true}}},
			{Name: "statusDetail", Type: "String"},
		}
	}
	stepSample := func(extra ...string) []*resource.Sample {
		return []*resource.Sample{{
			Name: "widget_basic", PrimaryResourceId: "default",
			Steps: []*resource.Step{{Name: "widget_basic", IgnoreReadExtra: extra}},
		}}
	}
	betaCase := func() ([]*api.Type, []*resource.Sample) {
		return []*api.Type{{Name: "name", Type: "String"}, {Name: "reconciling", Type: "Boolean", Output: true, Volatile: true, MinVersion: "beta"}},
			[]*resource.Sample{{Name: "widget_beta", PrimaryResourceId: "default", MinVersion: "beta", Steps: []*resource.Step{{Name: "widget_beta", IgnoreReadExtra: []string{"reconciling"}}}}}
	}
	betaPropsGA, betaSamplesGA := betaCase()
	betaPropsBeta, betaSamplesBeta := betaCase()

	cases := []struct {
		name          string
		version       string
		props         []*api.Type
		virtualFields []*api.Type
		samples       []*resource.Sample
		wantErr       string
	}{
		{
			name:    "step-level exact match rejected",
			version: "ga",
			props:   []*api.Type{{Name: "etag", Type: "String", Output: true, Volatile: true}},
			samples: stepSample("etag", "custom_field"),
			wantErr: `ignore_read_extra entry "etag" on step "widget_basic"`,
		},
		{
			name:    "sample-level exact match rejected once after step inheritance",
			version: "ga",
			props:   []*api.Type{{Name: "etag", Type: "String", Output: true, Volatile: true}},
			samples: []*resource.Sample{{
				Name: "widget_shared", PrimaryResourceId: "default", IgnoreReadExtra: []string{"etag"},
				Steps: []*resource.Step{{Name: "step_one"}, {Name: "step_two"}},
			}},
			wantErr: `ignore_read_extra entry "etag" on sample "widget_shared"`,
		},
		{
			name:    "descendant under volatile NestedObject rejected",
			version: "ga",
			props:   volatileStatus(),
			samples: stepSample("status.0.state"),
			wantErr: `ignore_read_extra entry "status.0.state"`,
		},
		{
			name:    "descendant under nested volatile Array rejected",
			version: "ga",
			props: []*api.Type{{
				Name: "status", Type: "NestedObject", Output: true,
				Properties: []*api.Type{{
					Name: "errors", Type: "Array", Output: true, Volatile: true,
					ItemType: &api.Type{Type: "NestedObject", Output: true, Properties: []*api.Type{{Name: "message", Type: "String", Output: true}}},
				}},
			}},
			samples: stepSample("status.0.errors.0.message"),
			wantErr: `field "status.0.errors" is already marked volatile: true`,
		},
		{
			name:    "bare-prefix sibling allowed",
			version: "ga",
			props:   volatileStatus(),
			samples: stepSample("status_detail"),
		},
		{
			name:    "beta volatile and beta sample allowed in GA",
			version: "ga",
			props:   betaPropsGA,
			samples: betaSamplesGA,
		},
		{
			name:    "beta volatile and beta sample rejected in beta",
			version: "beta",
			props:   betaPropsBeta,
			samples: betaSamplesBeta,
			wantErr: `ignore_read_extra entry "reconciling"`,
		},
		{
			name:    "different PrimaryResourceType allowed",
			version: "ga",
			props:   []*api.Type{{Name: "etag", Type: "String", Output: true, Volatile: true}},
			samples: []*resource.Sample{{
				Name: "other_sample", PrimaryResourceId: "default", PrimaryResourceType: "google_other_resource",
				Steps: []*resource.Step{{Name: "other_sample", IgnoreReadExtra: []string{"etag"}}},
			}},
		},
		{
			name:          "volatile on virtual_fields rejected",
			version:       "ga",
			props:         []*api.Type{{Name: "name", Type: "String"}},
			virtualFields: []*api.Type{{Name: "secret", Type: "String", Output: true, Volatile: true}},
			wantErr:       "cannot set volatile with client_side or url_param_only",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &api.Product{
				Name:     "TestProduct",
				Versions: []*product.Version{{Name: "ga", BaseUrl: "ga_url"}, {Name: "beta", BaseUrl: "beta_url"}},
			}
			for _, s := range tc.samples {
				for _, st := range s.Steps {
					st.InheritFromSample(s)
				}
			}
			r := &api.Resource{
				Name: "Widget", Description: "A widget.", BaseUrl: "projects/{{project}}/widgets",
				ProductMetadata: p, TargetVersionName: tc.version,
				Properties: tc.props, VirtualFields: tc.virtualFields, Samples: tc.samples,
			}
			r.SetDefault(p)
			r.ExcludeIfNotInVersion(p.VersionObjOrClosest(tc.version))

			errs := r.Validate()
			if tc.wantErr == "" {
				if len(errs) != 0 {
					t.Fatalf("Validate() = %v, want no errors", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want 1 error containing %q", errs, tc.wantErr)
			}
		})
	}
}
