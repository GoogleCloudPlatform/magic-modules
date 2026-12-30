package loader_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/loader"
)

func TestValidateAllProducts(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}
	candidates := []string{filepath.Dir(wd)}
	if srcdir, ws := os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"); srcdir != "" && ws != "" {
		candidates = append(candidates, filepath.Join(srcdir, ws, "mmv1"))
	}
	mmv1Dir := candidates[0]
	found := false
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "products")); err == nil {
			mmv1Dir = dir
			found = true
			break
		}
	}
	if !found {
		t.Skipf("products directory not found at %s (sandboxed test run)", mmv1Dir)
	}

	ofs, err := google.NewOverlayFS("", mmv1Dir)
	if err != nil {
		t.Fatalf("NewOverlayFS failed: %v", err)
	}
	wrappedFS := loader.NewVarsReplacingFS(ofs)

	for _, version := range []string{"ga", "beta", "internal"} {
		t.Run(version, func(t *testing.T) {
			l := loader.NewLoader(loader.Config{
				Version:        version,
				BaseDirectory:  mmv1Dir,
				Sysfs:          wrappedFS,
				CompilerTarget: "terraform",
			})
			l.LoadProducts()
			if err := l.AddExtraFields(); err != nil {
				t.Fatalf("AddExtraFields failed: %v", err)
			}

			for _, err := range l.ValidateErrors() {
				t.Error(err)
			}
		})
	}
}

func TestLoaderValidateSequentialTestGroups(t *testing.T) {
	t.Parallel()

	t.Run("beta resource collision and sample error surface under ga", func(t *testing.T) {
		t.Parallel()
		tmpDir := t.TempDir()
		files := map[string]string{
			"products/foo/product.yaml":                              "name: Foo\ndisplay_name: Foo\nversions:\n  - name: ga\n    base_url: https://foo.googleapis.com/v1/\n  - name: beta\n    base_url: https://foo.googleapis.com/v1beta1/\nscopes:\n  - https://www.googleapis.com/auth/cloud-platform\n",
			"products/foo/Alpha.yaml":                                "name: Alpha\ndescription: Alpha\nbase_url: projects/{{project}}/alphas\nproperties:\n  - name: name\n    type: String\n    description: Name\nsamples:\n  - name: basic\n    primary_resource_id: alpha\n    sequential_test_group: SharedGroup\n  - name: bad\n    primary_resource_id: alpha\n    sequential_test_group: Bad-Key\n",
			"products/foo/Beta.yaml":                                 "name: Beta\ndescription: Beta\nmin_version: beta\nbase_url: projects/{{project}}/betas\nproperties:\n  - name: name\n    type: String\n    description: Name\nsamples:\n  - name: foo_1\n    primary_resource_id: beta\n    sequential_test_group: SharedGroup\n  - name: foo1\n    primary_resource_id: beta\n    sequential_test_group: SharedGroup\n",
			"templates/terraform/samples/services/foo/basic.tf.tmpl": "resource \"google_foo_alpha\" \"{{$.PrimaryResourceId}}\" {}\n",
			"templates/terraform/samples/services/foo/bad.tf.tmpl":   "resource \"google_foo_alpha\" \"{{$.PrimaryResourceId}}\" {}\n",
			"templates/terraform/samples/services/foo/foo_1.tf.tmpl": "resource \"google_foo_beta\" \"{{$.PrimaryResourceId}}\" {}\n",
			"templates/terraform/samples/services/foo/foo1.tf.tmpl":  "resource \"google_foo_beta\" \"{{$.PrimaryResourceId}}\" {}\n",
		}
		for rel, content := range files {
			full := filepath.Join(tmpDir, rel)
			if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}

		ofs, err := google.NewOverlayFS("", tmpDir)
		if err != nil {
			t.Fatal(err)
		}
		l := loader.NewLoader(loader.Config{
			Version:       "ga",
			BaseDirectory: tmpDir,
			Sysfs:         loader.NewVarsReplacingFS(ofs),
		})
		l.LoadProducts()
		errs := l.ValidateErrors()
		if len(errs) != 2 {
			t.Fatalf("ValidateErrors() returned %d error(s) (%v), want 2", len(errs), errs)
		}
		if !strings.HasPrefix(errs[0].Error(), "products/foo:") || !strings.Contains(errs[0].Error(), "Beta_foo1Example") {
			t.Errorf("errs[0] = %q, want products/foo collision error", errs[0])
		}
		if !strings.HasPrefix(errs[1].Error(), "products/foo/Alpha.yaml:") || !strings.Contains(errs[1].Error(), "invalid `sequential_test_group`") {
			t.Errorf("errs[1] = %q, want products/foo/Alpha.yaml sample error", errs[1])
		}
	})

	t.Run("ValidateErrors before LoadProducts returns error", func(t *testing.T) {
		t.Parallel()
		l := &loader.Loader{}
		if errs := l.ValidateErrors(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "products have not been loaded") {
			t.Errorf("ValidateErrors() = %v, want unloaded products error", errs)
		}
	})
}
