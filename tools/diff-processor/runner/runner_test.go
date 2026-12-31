package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/snapshot"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func mustEncode(t *testing.T, res, ds map[string]*schema.Resource) snapshot.ProviderSnapshot {
	t.Helper()
	snap, err := snapshot.EncodeProvider(res, ds)
	if err != nil {
		t.Fatalf("EncodeProvider: %v", err)
	}
	return snap
}

func statusByName(checks []CheckOutput) map[string]CheckOutput {
	m := make(map[string]CheckOutput, len(checks))
	for _, c := range checks {
		m[c.Name] = c
	}
	return m
}

func TestRunAllCleanNoDiff(t *testing.T) {
	base := mustEncode(t, map[string]*schema.Resource{
		"google_sample": {
			Schema: map[string]*schema.Schema{
				"name": {Type: schema.TypeString, Required: true},
			},
		},
	}, nil)

	checks, err := RunAll(Options{
		Old:             base,
		New:             base,
		NewProviderDir:  t.TempDir(),
		ServicesDir:     t.TempDir(),
		KnownUnreadable: []string{},
	})
	if err != nil {
		t.Fatalf("RunAll: %v", err)
	}
	if len(checks) != 5 {
		t.Fatalf("got %d checks, want 5", len(checks))
	}
	for _, c := range checks {
		if c.Status != "pass" {
			t.Fatalf("check %s = %+v, want pass", c.Name, c)
		}
	}
}

func TestRunAllDetectsBreakingTestsDocsAndUnreadable(t *testing.T) {
	providerDir := t.TempDir()
	servicesDir := filepath.Join(providerDir, "google", "services")
	svcDir := filepath.Join(servicesDir, "sample")
	if err := os.MkdirAll(svcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write an intentionally broken test file so detect-unreadable-tests fires.
	if err := os.WriteFile(filepath.Join(svcDir, "resource_sample_test.go"), []byte("package sample\nfunc TestAccBad( {\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	oldSnap := mustEncode(t, map[string]*schema.Resource{
		"google_sample": {
			Schema: map[string]*schema.Schema{
				"name": {Type: schema.TypeString, Optional: true},
			},
		},
	}, nil)
	newSnap := mustEncode(t, map[string]*schema.Resource{
		"google_sample": {
			Schema: map[string]*schema.Schema{
				"name":  {Type: schema.TypeString, Required: true}, // breaking: optional -> required
				"added": {Type: schema.TypeString, Optional: true}, // missing test + missing doc
			},
		},
	}, nil)

	checks, err := RunAll(Options{
		Old:             oldSnap,
		New:             newSnap,
		NewProviderDir:  providerDir,
		ServicesDir:     servicesDir,
		ChangedServices: []string{"sample"},
		Exhaustive:      true,
		KnownUnreadable: []string{},
	})
	if err != nil {
		t.Fatalf("RunAll: %v", err)
	}

	byName := statusByName(checks)
	if byName["breaking-changes"].Status != "fail" || !strings.Contains(string(byName["breaking-changes"].RawJSON), "optional to required") {
		t.Fatalf("unexpected breaking-changes: %+v", byName["breaking-changes"])
	}
	if byName["detect-missing-tests"].Status != "fail" || !strings.Contains(string(byName["detect-missing-tests"].RawJSON), `"added"`) {
		t.Fatalf("unexpected detect-missing-tests: %+v", byName["detect-missing-tests"])
	}
	if byName["detect-unreadable-tests"].Status != "fail" {
		t.Fatalf("unexpected detect-unreadable-tests: %+v", byName["detect-unreadable-tests"])
	}
	if byName["detect-missing-docs"].Status != "fail" || !strings.Contains(string(byName["detect-missing-docs"].RawJSON), `"added"`) {
		t.Fatalf("unexpected detect-missing-docs: %+v", byName["detect-missing-docs"])
	}
	if byName["detect-missing-identity"].Status != "pass" {
		t.Fatalf("unexpected detect-missing-identity: %+v", byName["detect-missing-identity"])
	}
}
