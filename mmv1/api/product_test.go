package api

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"go.yaml.in/yaml/v3"
)

func TestProductLowestVersion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		obj         Product
		expected    string
	}{
		{
			description: "lowest version is ga",
			obj: Product{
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
			},
			expected: "ga",
		},
		{
			description: "lowest version is ga",
			obj: Product{
				Versions: []*product.Version{
					&product.Version{
						Name:    "beta",
						BaseUrl: "beta_url",
					},
					&product.Version{
						Name:    "alpha",
						BaseUrl: "alpha_url",
					},
				},
			},
			expected: "beta",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			versionObj := tc.obj.lowestVersion()

			if got, want := versionObj.Name, tc.expected; !reflect.DeepEqual(got, want) {
				t.Errorf("expected %v to be %v", got, want)
			}
		})
	}
}

func TestProductVersionObjOrClosest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		obj         Product
		input       string
		expected    string
	}{
		{
			description: "closest version object to ga",
			obj: Product{
				Versions: []*product.Version{
					&product.Version{
						Name:    "beta",
						BaseUrl: "beta_url",
					},
					&product.Version{
						Name:    "ga",
						BaseUrl: "ga_url",
					},
				},
			},
			input:    "ga",
			expected: "ga",
		},
		{
			description: "closest version object to alpha",
			obj: Product{
				Versions: []*product.Version{
					&product.Version{
						Name:    "beta",
						BaseUrl: "beta_url",
					},
					&product.Version{
						Name:    "ga",
						BaseUrl: "ga_url",
					},
				},
			},
			input:    "alpha",
			expected: "beta",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			versionObj := tc.obj.VersionObjOrClosest(tc.input)

			if got, want := versionObj.Name, tc.expected; !reflect.DeepEqual(got, want) {
				t.Errorf("expected %v to be %v", got, want)
			}
		})
	}
}

func TestProductServiceName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		obj         Product
		expected    string
	}{
		{
			description: "standard BaseUrl",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://abc.googleapis.com/beta/",
				},
			},
			expected: "abc.googleapis.com",
		},
		{
			description: "BaseUrl with locational subdomain",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://{{location}}-abc.googleapis.com/ga/",
				},
			},
			expected: "abc.googleapis.com",
		},
		{
			description: "BaseUrl and CaiBaseUrl",
			obj: Product{
				Version: &product.Version{
					BaseUrl:    "https://abc.googleapis.com/ga/",
					CaiBaseUrl: "https://def.googleapis.com/ga/",
				},
			},
			expected: "def.googleapis.com",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			if got, want := tc.obj.ServiceName(), tc.expected; got != want {
				t.Errorf("expected %v to be %v", got, want)
			}
		})
	}
}

func TestProductServiceVersion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		obj         Product
		expected    string
	}{
		{
			description: "standard BaseUrl",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://abc.googleapis.com/v1/",
				},
			},
			expected: "v1",
		},
		{
			description: "BaseUrl without trailing /",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://abc.googleapis.com/v1",
				},
			},
			expected: "v1",
		},
		{
			description: "BaseUrl with version of beta",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://abc.googleapis.com/beta/",
				},
			},
			expected: "beta",
		},
		{
			description: "BaseUrl without valid version",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://abc.googleapis.com/other/",
				},
			},
			expected: "",
		},
		{
			description: "BaseUrl with additional value in path",
			obj: Product{
				Version: &product.Version{
					BaseUrl: "https://abc.googleapis.com/compute/v1/",
				},
			},
			expected: "v1",
		},
		{
			description: "standard BaseUrl",
			obj: Product{
				Version: &product.Version{
					BaseUrl:    "https://{{location}}-abc.googleapis.com/",
					CaiBaseUrl: "https://abc.googleapis.com/v1/",
				},
			},
			expected: "v1",
		},
	}

	for _, tc := range cases {
		tc := tc

		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			if got, want := tc.obj.ServiceVersion(), tc.expected; got != want {
				t.Errorf("expected %v to be %v", got, want)
			}
		})
	}
}

func TestCustomUnmarshalYAMLRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	strictDecode := func(raw string, out interface{}) error {
		dec := yaml.NewDecoder(bytes.NewReader([]byte(raw)))
		dec.KnownFields(true)
		return dec.Decode(out)
	}

	cases := []struct {
		name      string
		raw       string
		newTarget func() interface{}
		wantField string
		wantLine  string
	}{
		{
			name:      "Product",
			raw:       "name: Example\npackagepath: \"\"\n",
			newTarget: func() interface{} { return &Product{} },
			wantField: "packagepath",
			wantLine:  "line 2:",
		},
		{
			name:      "Async nested Operation",
			raw:       "operation:\n  base_url: '{{op_id}}'\n  result:\n    resource_inside_response: false\n",
			newTarget: func() interface{} { return &Async{} },
			wantField: "result",
			wantLine:  "line 3:",
		},
		{
			name:      "IamPolicy",
			raw:       "parent_resource_attribute: id\nmethod_name_suffix: Foo\n",
			newTarget: func() interface{} { return &resource.IamPolicy{} },
			wantField: "method_name_suffix",
			wantLine:  "line 2:",
		},
		{
			name:      "Examples",
			raw:       "name: basic\nnonexistent_example_key: true\n",
			newTarget: func() interface{} { return &resource.Examples{} },
			wantField: "nonexistent_example_key",
			wantLine:  "line 2:",
		},
		{
			name:      "Step",
			raw:       "name: basic\nvars:\n  foo: null\nnonexistent_step_key: true\n",
			newTarget: func() interface{} { return &resource.Step{} },
			wantField: "nonexistent_step_key",
			wantLine:  "line 4:",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := strictDecode(tc.raw, tc.newTarget())
			if err == nil {
				t.Fatalf("expected unknown field %q error on %s, got nil", tc.wantField, tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantField) || !strings.Contains(err.Error(), tc.wantLine) {
				t.Errorf("expected error mentioning %q and %q, got: %v", tc.wantField, tc.wantLine, err)
			}
			if err := yaml.Unmarshal([]byte(tc.raw), tc.newTarget()); err != nil {
				t.Errorf("expected non-strict yaml.Unmarshal to ignore unknown field %q, got: %v", tc.wantField, err)
			}
		})
	}
}

func TestProductValidateSequentialTestGroups(t *testing.T) {
	t.Parallel()

	mkRes := func(name string, samples ...*resource.Sample) *Resource {
		return &Resource{Name: name, Samples: samples}
	}
	mkSample := func(name, group string) *resource.Sample {
		return &resource.Sample{Name: name, SequentialTestGroup: group}
	}

	if errs := (*Product)(nil).ValidateSequentialTestGroups(); len(errs) != 0 {
		t.Fatalf("nil Product returned errors: %v", errs)
	}

	cases := []struct {
		name     string
		product  *Product
		wantErrs []string
	}{
		{
			name: "no grouped samples",
			product: &Product{
				Name:    "Foo",
				Objects: []*Resource{mkRes("Bar", mkSample("basic", ""))},
			},
		},
		{
			name: "valid single-resource, cross-resource same-name, distinct groups, and ungrouped",
			product: &Product{
				Name: "Eventarc",
				Objects: []*Resource{
					mkRes("MessageBus", mkSample("basic", "MessageBus"), mkSample("logging", "MessageBus"), mkSample("standalone", "")),
					mkRes("Enrollment", mkSample("basic", "MessageBus"), mkSample("other", "OtherGroup")),
				},
			},
		},
		{
			name: "duplicate subtest name within same group",
			product: &Product{
				Name: "Foo",
				Objects: []*Resource{
					mkRes("Bar", mkSample("foo_1", "MessageBus"), mkSample("foo1", "MessageBus")),
				},
			},
			wantErrs: []string{`sequential_test_group "MessageBus" has duplicate subtest name "Bar_foo1Example"`},
		},
		{
			name: "duplicate helper function across different groups",
			product: &Product{
				Name: "Foo",
				Objects: []*Resource{
					mkRes("Bar", mkSample("foo_1", "GroupA"), mkSample("foo1", "GroupB")),
				},
			},
			wantErrs: []string{`duplicate sequential helper function "testAccFooBar_foo1ExampleTest"`},
		},
		{
			name: "excluded resources and exclude_test samples ignored",
			product: &Product{
				Name: "Foo",
				Objects: []*Resource{
					mkRes("Active", mkSample("foo_1", "MessageBus"), &resource.Sample{Name: "foo1", SequentialTestGroup: "MessageBus", ExcludeTest: true}),
					{Name: "Excluded", Exclude: true, Samples: []*resource.Sample{mkSample("foo_1", "MessageBus"), mkSample("foo1", "MessageBus")}},
					{Name: "IamOnly", ExcludeResource: true, Samples: []*resource.Sample{mkSample("foo_1", "MessageBus"), mkSample("foo1", "MessageBus")}},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			errs := tc.product.ValidateSequentialTestGroups()
			if len(errs) != len(tc.wantErrs) {
				t.Fatalf("ValidateSequentialTestGroups() returned %d error(s) (%v), want %d", len(errs), errs, len(tc.wantErrs))
			}
			for i, want := range tc.wantErrs {
				if !strings.Contains(errs[i].Error(), want) {
					t.Errorf("errs[%d] = %q, want substring %q", i, errs[i].Error(), want)
				}
			}
		})
	}

	t.Run("deterministic error order independent of object slice order", func(t *testing.T) {
		t.Parallel()
		alpha := mkRes("Alpha", mkSample("foo_1", "GroupA"), mkSample("foo1", "GroupA"))
		beta := mkRes("Beta", mkSample("bar_1", "GroupA"), mkSample("bar1", "GroupB"))
		fwd := (&Product{Name: "Foo", Objects: []*Resource{alpha, beta}}).ValidateSequentialTestGroups()
		rev := (&Product{Name: "Foo", Objects: []*Resource{beta, alpha}}).ValidateSequentialTestGroups()
		if len(fwd) != 2 || len(rev) != 2 {
			t.Fatalf("got %d / %d errors, want 2 each", len(fwd), len(rev))
		}
		for i := range fwd {
			if fwd[i].Error() != rev[i].Error() {
				t.Errorf("error[%d] differs across object orders:\nfwd: %s\nrev: %s", i, fwd[i], rev[i])
			}
		}
	})
}

func TestMergeMinVersion(t *testing.T) {
	t.Parallel()

	t.Run("resource gate and min_version preservation", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name            string
			baseMinVersion  string
			overrideMinVer  string
			version         string
			wantMinVersion  string
			wantDescription string
			wantExclude     bool
		}{
			{
				name:            "higher version override skipped on nightly",
				baseMinVersion:  "",
				overrideMinVer:  "internal",
				version:         "nightly",
				wantMinVersion:  "",
				wantDescription: "base",
				wantExclude:     false,
			},
			{
				name:            "higher version override skipped on private",
				baseMinVersion:  "",
				overrideMinVer:  "internal",
				version:         "private",
				wantMinVersion:  "",
				wantDescription: "base",
				wantExclude:     false,
			},
			{
				name:            "partial override preserves empty base min_version",
				baseMinVersion:  "",
				overrideMinVer:  "internal",
				version:         "internal",
				wantMinVersion:  "",
				wantDescription: "override",
				wantExclude:     true,
			},
			{
				name:            "partial override preserves beta base min_version on private",
				baseMinVersion:  "beta",
				overrideMinVer:  "private",
				version:         "private",
				wantMinVersion:  "beta",
				wantDescription: "override",
				wantExclude:     true,
			},
			{
				name:            "override cannot lower beta min_version to ga on beta",
				baseMinVersion:  "beta",
				overrideMinVer:  "ga",
				version:         "beta",
				wantMinVersion:  "beta",
				wantDescription: "override",
				wantExclude:     true,
			},
			{
				name:            "override cannot lower beta min_version to ga on ga",
				baseMinVersion:  "beta",
				overrideMinVer:  "ga",
				version:         "ga",
				wantMinVersion:  "beta",
				wantDescription: "override",
				wantExclude:     true,
			},
			{
				name:            "override cannot lower internal min_version to beta",
				baseMinVersion:  "internal",
				overrideMinVer:  "beta",
				version:         "internal",
				wantMinVersion:  "internal",
				wantDescription: "override",
				wantExclude:     true,
			},
			{
				name:            "empty override min_version merges and preserves base min_version",
				baseMinVersion:  "beta",
				overrideMinVer:  "",
				version:         "beta",
				wantMinVersion:  "beta",
				wantDescription: "override",
				wantExclude:     true,
			},
			{
				name:            "unknown target version skips versioned override",
				baseMinVersion:  "",
				overrideMinVer:  "ga",
				version:         "unknown",
				wantMinVersion:  "",
				wantDescription: "base",
				wantExclude:     false,
			},
			{
				name:            "unknown target version merges unversioned override",
				baseMinVersion:  "beta",
				overrideMinVer:  "",
				version:         "unknown",
				wantMinVersion:  "beta",
				wantDescription: "override",
				wantExclude:     true,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				base := &Resource{
					Name:        "Example",
					MinVersion:  tc.baseMinVersion,
					Description: "base",
				}
				override := Resource{
					MinVersion:  tc.overrideMinVer,
					Description: "override",
					Exclude:     true,
				}

				Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), tc.version)

				if base.MinVersion != tc.wantMinVersion {
					t.Errorf("MinVersion = %q, want %q", base.MinVersion, tc.wantMinVersion)
				}
				if base.Description != tc.wantDescription {
					t.Errorf("Description = %q, want %q", base.Description, tc.wantDescription)
				}
				if base.Exclude != tc.wantExclude {
					t.Errorf("Exclude = %v, want %v", base.Exclude, tc.wantExclude)
				}
			})
		}
	})

	t.Run("skipped override does not overwrite Required", func(t *testing.T) {
		t.Parallel()
		base := &Type{Name: "field", Required: true}
		override := Type{Name: "field", MinVersion: "internal", Required: false}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

		if !base.Required {
			t.Errorf("Required = false, want true when override is gated out")
		}
	})

	t.Run("deep merge preserves matching property and sample min_version and keeps appended min_version", func(t *testing.T) {
		t.Parallel()
		base := &Resource{
			Name: "Example",
			Properties: []*Type{
				{Name: "existing_ga", MinVersion: "", Description: "base"},
				{Name: "existing_beta", MinVersion: "beta", Description: "base"},
				{Name: "gated_prop", MinVersion: "", Description: "base"},
			},
			Samples: []*resource.Sample{
				{
					Name:       "basic",
					MinVersion: "",
					Steps: []*resource.Step{
						{Name: "step1", MinVersion: "beta", ConfigPath: "base.tf"},
					},
				},
			},
		}
		override := Resource{
			MinVersion: "private",
			Properties: []*Type{
				{Name: "existing_ga", MinVersion: "private", Description: "updated"},
				{Name: "existing_beta", MinVersion: "ga", Description: "updated"},
				{Name: "gated_prop", MinVersion: "internal", Description: "updated"},
				{Name: "new_private", MinVersion: "private", Description: "new"},
			},
			Samples: []*resource.Sample{
				{
					Name:       "basic",
					MinVersion: "private",
					SkipTest:   "reason",
					Steps: []*resource.Step{
						{Name: "step1", MinVersion: "private", ConfigPath: "override.tf"},
					},
				},
				{Name: "new_sample", MinVersion: "private"},
			},
			Examples: []*resource.Examples{
				{Name: "new_example", MinVersion: "private"},
			},
		}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

		if base.MinVersion != "" {
			t.Errorf("base.MinVersion = %q, want %q", base.MinVersion, "")
		}

		wantProps := []struct {
			name, minVer, desc string
		}{
			{"existing_ga", "", "updated"},
			{"existing_beta", "beta", "updated"},
			{"gated_prop", "", "base"},
			{"new_private", "private", "new"},
		}
		if len(base.Properties) != len(wantProps) {
			t.Fatalf("len(Properties) = %d, want %d", len(base.Properties), len(wantProps))
		}
		for i, want := range wantProps {
			got := base.Properties[i]
			if got.Name != want.name || got.MinVersion != want.minVer || got.Description != want.desc {
				t.Errorf("Properties[%d] = (%q, %q, %q), want (%q, %q, %q)", i, got.Name, got.MinVersion, got.Description, want.name, want.minVer, want.desc)
			}
		}

		if len(base.Samples) != 2 {
			t.Fatalf("len(Samples) = %d, want 2", len(base.Samples))
		}
		if base.Samples[0].MinVersion != "" || base.Samples[0].SkipTest != "reason" {
			t.Errorf("Samples[0] = (MinVersion=%q, SkipTest=%q), want (%q, %q)", base.Samples[0].MinVersion, base.Samples[0].SkipTest, "", "reason")
		}
		if base.Samples[0].Steps[0].MinVersion != "beta" || base.Samples[0].Steps[0].ConfigPath != "override.tf" {
			t.Errorf("Samples[0].Steps[0] = (MinVersion=%q, ConfigPath=%q), want (%q, %q)", base.Samples[0].Steps[0].MinVersion, base.Samples[0].Steps[0].ConfigPath, "beta", "override.tf")
		}
		if base.Samples[1].Name != "new_sample" || base.Samples[1].MinVersion != "private" {
			t.Errorf("Samples[1] = (%q, %q), want (%q, %q)", base.Samples[1].Name, base.Samples[1].MinVersion, "new_sample", "private")
		}
		if len(base.Examples) != 1 || base.Examples[0].MinVersion != "private" {
			t.Errorf("Examples = %+v, want single example with MinVersion %q", base.Examples, "private")
		}
	})

	t.Run("pointer field recursion preserves min_version", func(t *testing.T) {
		t.Parallel()
		t.Run("ItemType gated when version is lower", func(t *testing.T) {
			t.Parallel()
			base := &Type{
				Name:     "items",
				ItemType: &Type{Type: "String", MinVersion: "", Description: "base"},
			}
			override := Type{
				Name:     "items",
				ItemType: &Type{MinVersion: "private", Description: "updated"},
			}

			Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "nightly")

			if base.ItemType.MinVersion != "" || base.ItemType.Description != "base" {
				t.Errorf("ItemType = (MinVersion=%q, Description=%q), want (%q, %q)", base.ItemType.MinVersion, base.ItemType.Description, "", "base")
			}
		})

		t.Run("ItemType merges while preserving min_version", func(t *testing.T) {
			t.Parallel()
			base := &Type{
				Name:     "items",
				ItemType: &Type{Type: "String", MinVersion: "", Description: "base"},
			}
			override := Type{
				Name:     "items",
				ItemType: &Type{MinVersion: "private", Description: "updated"},
			}

			Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

			if base.ItemType.MinVersion != "" || base.ItemType.Description != "updated" {
				t.Errorf("ItemType = (MinVersion=%q, Description=%q), want (%q, %q)", base.ItemType.MinVersion, base.ItemType.Description, "", "updated")
			}
		})

		t.Run("IamPolicy merges while preserving min_version", func(t *testing.T) {
			t.Parallel()
			base := &Resource{
				Name:      "Example",
				IamPolicy: &resource.IamPolicy{MinVersion: "beta", ParentResourceAttribute: "old"},
			}
			override := Resource{
				IamPolicy: &resource.IamPolicy{MinVersion: "internal", ParentResourceAttribute: "new"},
			}

			Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "internal")

			if base.IamPolicy.MinVersion != "beta" || base.IamPolicy.ParentResourceAttribute != "new" {
				t.Errorf("IamPolicy = (MinVersion=%q, ParentResourceAttribute=%q), want (%q, %q)", base.IamPolicy.MinVersion, base.IamPolicy.ParentResourceAttribute, "beta", "new")
			}
		})

		t.Run("nil IamPolicy in base adopts override with its min_version", func(t *testing.T) {
			t.Parallel()
			base := &Resource{Name: "Example"}
			override := Resource{
				IamPolicy: &resource.IamPolicy{MinVersion: "internal", ParentResourceAttribute: "new"},
			}

			Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "internal")

			if base.IamPolicy == nil || base.IamPolicy.MinVersion != "internal" {
				t.Errorf("IamPolicy = %+v, want non-nil with MinVersion %q", base.IamPolicy, "internal")
			}
		})
	})

	t.Run("unknown non-empty override min_version exits fatally", func(t *testing.T) {
		t.Parallel()
		if os.Getenv("TEST_MERGE_INVALID_MIN_VERSION") == "1" {
			base := &Resource{Name: "Example", Description: "base"}
			override := Resource{MinVersion: "internl", Description: "override"}
			Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "ga")
			return
		}

		cmd := exec.Command(os.Args[0], "-test.run=^TestMergeMinVersion$/^unknown_non-empty_override_min_version_exits_fatally$")
		cmd.Env = append(os.Environ(), "TEST_MERGE_INVALID_MIN_VERSION=1")
		out, err := cmd.CombinedOutput()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.Success() {
			t.Fatalf("expected non-zero exit status, got err=%v, output:\n%s", err, out)
		}
		want := `invalid min_version "internl" on api.Resource override`
		if !strings.Contains(string(out), want) {
			t.Errorf("output = %q, want substring %q", string(out), want)
		}
	})
}

func TestMergeEmptyObject(t *testing.T) {
	t.Parallel()

	newProduct := func() *Product {
		return &Product{
			Name: "TestProduct",
			Versions: []*product.Version{
				{Name: "ga", BaseUrl: "ga_url"},
				{Name: "beta", BaseUrl: "beta_url"},
				{Name: "nightly", BaseUrl: "nightly_url"},
				{Name: "private", BaseUrl: "private_url"},
			},
		}
	}

	t.Run("promotes when override omits type and adds properties", func(t *testing.T) {
		t.Parallel()
		base := &Type{Name: "cfg", Type: "EmptyObject"}
		override := Type{
			Name:       "cfg",
			Properties: []*Type{{Name: "enabled", Type: "Boolean"}},
		}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

		if base.Type != "NestedObject" || !base.AllowEmptyObject || !base.SendEmptyValue || len(base.Properties) != 1 {
			t.Fatalf("got (Type=%q, AllowEmptyObject=%t, SendEmptyValue=%t, len(Properties)=%d), want (NestedObject, true, true, 1)",
				base.Type, base.AllowEmptyObject, base.SendEmptyValue, len(base.Properties))
		}
	})

	t.Run("promotes when override sets NestedObject without flags", func(t *testing.T) {
		t.Parallel()
		base := &Type{Name: "cfg", Type: "EmptyObject"}
		override := Type{
			Name:       "cfg",
			Type:       "NestedObject",
			Properties: []*Type{{Name: "mode", Type: "String"}},
		}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

		if base.Type != "NestedObject" || !base.AllowEmptyObject || !base.SendEmptyValue || len(base.Properties) != 1 {
			t.Fatalf("got (Type=%q, AllowEmptyObject=%t, SendEmptyValue=%t, len(Properties)=%d), want (NestedObject, true, true, 1)",
				base.Type, base.AllowEmptyObject, base.SendEmptyValue, len(base.Properties))
		}
	})

	t.Run("promoted child with higher min_version stays valid at lower version", func(t *testing.T) {
		t.Parallel()
		prod := newProduct()
		base := &Resource{
			Name:       "Example",
			Properties: []*Type{{Name: "cfg", Type: "EmptyObject"}},
		}
		override := Resource{
			Properties: []*Type{{
				Name:       "cfg",
				Properties: []*Type{{Name: "extra", Type: "String", MinVersion: "private"}},
			}},
		}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "nightly")
		base.SetDefault(prod)
		base.ExcludeIfNotInVersion(prod.VersionObjOrClosest("nightly"))

		cfg := base.Properties[0]
		if cfg.Type != "NestedObject" || !cfg.AllowEmptyObject || !cfg.SendEmptyValue {
			t.Fatalf("cfg = (Type=%q, AllowEmptyObject=%t, SendEmptyValue=%t), want (NestedObject, true, true)",
				cfg.Type, cfg.AllowEmptyObject, cfg.SendEmptyValue)
		}
		if got := cfg.UserProperties(); len(got) != 0 {
			t.Errorf("cfg.UserProperties() = %v, want empty at nightly", got)
		}
		if errs := cfg.Validate(base.Name); len(errs) != 0 {
			t.Errorf("cfg.Validate() = %v, want no errors", errs)
		}
	})

	t.Run("override gated by higher min_version leaves EmptyObject unchanged", func(t *testing.T) {
		t.Parallel()
		base := &Type{Name: "cfg", Type: "EmptyObject"}
		override := Type{
			Name:       "cfg",
			Type:       "NestedObject",
			MinVersion: "private",
			Properties: []*Type{{Name: "extra", Type: "String"}},
		}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "nightly")

		if base.Type != "EmptyObject" || base.Properties != nil || base.AllowEmptyObject || base.SendEmptyValue {
			t.Fatalf("got %+v, want unchanged EmptyObject", base)
		}
	})

	t.Run("output-only base or override omits send_empty_value", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name           string
			baseOutput     bool
			overrideOutput bool
		}{
			{name: "base output", baseOutput: true},
			{name: "override output", overrideOutput: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				base := &Type{Name: "cfg", Type: "EmptyObject", Output: tc.baseOutput}
				override := Type{
					Name:       "cfg",
					Output:     tc.overrideOutput,
					Properties: []*Type{{Name: "state", Type: "String", Output: true}},
				}

				Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

				if base.Type != "NestedObject" || !base.AllowEmptyObject || base.SendEmptyValue || !base.Output {
					t.Fatalf("got (Type=%q, Output=%t, AllowEmptyObject=%t, SendEmptyValue=%t), want (NestedObject, true, true, false)",
						base.Type, base.Output, base.AllowEmptyObject, base.SendEmptyValue)
				}
			})
		}
	})

	t.Run("promoted under output-only ancestor clears auto send_empty_value only", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name             string
			explicitSend     bool
			wantSendEmptyVal bool
		}{
			{name: "auto-preserved cleared", explicitSend: false, wantSendEmptyVal: false},
			{name: "explicit override kept", explicitSend: true, wantSendEmptyVal: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				prod := newProduct()
				base := &Resource{
					Name: "Example",
					Properties: []*Type{{
						Name:       "parent",
						Type:       "NestedObject",
						Output:     true,
						Properties: []*Type{{Name: "cfg", Type: "EmptyObject"}},
					}},
				}
				override := Resource{
					Properties: []*Type{{
						Name: "parent",
						Properties: []*Type{{
							Name:           "cfg",
							SendEmptyValue: tc.explicitSend,
							Properties:     []*Type{{Name: "state", Type: "String", Output: true}},
						}},
					}},
				}

				Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")
				base.SetDefault(prod)
				base.SetDefault(prod)

				cfg := base.Properties[0].Properties[0]
				if cfg.Type != "NestedObject" || !cfg.AllowEmptyObject || cfg.SendEmptyValue != tc.wantSendEmptyVal {
					t.Fatalf("cfg = (Type=%q, AllowEmptyObject=%t, SendEmptyValue=%t), want (NestedObject, true, %t)",
						cfg.Type, cfg.AllowEmptyObject, cfg.SendEmptyValue, tc.wantSendEmptyVal)
				}
			})
		}
	})

	t.Run("stale override with no properties stays EmptyObject with nil properties", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name     string
			override Type
		}{
			{name: "NestedObject with empty slice", override: Type{Name: "cfg", Type: "NestedObject", Properties: []*Type{}, Description: "updated"}},
			{name: "NestedObject with nil properties", override: Type{Name: "cfg", Type: "NestedObject", Description: "updated"}},
			{name: "omitted type with empty slice", override: Type{Name: "cfg", Properties: []*Type{}, Description: "updated"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				base := &Type{Name: "cfg", Type: "EmptyObject", Description: "base"}
				Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(tc.override), "private")

				if base.Type != "EmptyObject" || base.Properties != nil || base.Description != "updated" {
					t.Fatalf("got (Type=%q, Properties=%#v, Description=%q), want (EmptyObject, nil, updated)",
						base.Type, base.Properties, base.Description)
				}
			})
		}
	})

	t.Run("does not mask invalid non-nil empty properties on base", func(t *testing.T) {
		t.Parallel()
		base := &Type{Name: "cfg", Type: "EmptyObject", Properties: []*Type{}}
		override := Type{Name: "cfg", Description: "updated"}

		Merge(reflect.ValueOf(base).Elem(), reflect.ValueOf(override), "private")

		if base.Type != "EmptyObject" || base.Properties == nil {
			t.Fatalf("got (Type=%q, Properties=%#v), want (EmptyObject, non-nil empty slice)", base.Type, base.Properties)
		}
	})
}
