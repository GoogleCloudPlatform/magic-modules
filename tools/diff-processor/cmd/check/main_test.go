package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/runner"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/snapshot"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func writeSnap(t *testing.T, dir, name string, res map[string]*schema.Resource) string {
	t.Helper()
	snap, err := snapshot.EncodeProvider(res, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := snapshot.WriteJSON(f, snap); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunCLI(t *testing.T) {
	dir := t.TempDir()
	oldPath := writeSnap(t, dir, "old.json", map[string]*schema.Resource{
		"google_demo": {Schema: map[string]*schema.Schema{"a": {Type: schema.TypeString, Optional: true}}},
	})
	newSamePath := writeSnap(t, dir, "new_same.json", map[string]*schema.Resource{
		"google_demo": {Schema: map[string]*schema.Schema{"a": {Type: schema.TypeString, Optional: true}}},
	})
	newBreakPath := writeSnap(t, dir, "new_break.json", map[string]*schema.Resource{
		"google_demo": {Schema: map[string]*schema.Schema{"a": {Type: schema.TypeString, Required: true}}},
	})

	var out, errBuf bytes.Buffer
	code := runCLI([]string{
		"--old-schema", oldPath,
		"--new-schema", newSamePath,
		"--new-provider-dir", dir,
		"--services-dir", dir,
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("clean run exited %d (stderr: %s)", code, errBuf.String())
	}
	var checks []runner.CheckOutput
	if err := json.Unmarshal(out.Bytes(), &checks); err != nil || len(checks) != 5 {
		t.Fatalf("unexpected output: %s (%v)", out.String(), err)
	}

	out.Reset()
	errBuf.Reset()
	code = runCLI([]string{
		"--old-schema", oldPath,
		"--new-schema", newBreakPath,
		"--new-provider-dir", dir,
		"--services-dir", dir,
	}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("breaking run exited %d, want 1", code)
	}

	if code := runCLI([]string{"--old-schema", oldPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("missing flags exited %d, want 1", code)
	}
}
