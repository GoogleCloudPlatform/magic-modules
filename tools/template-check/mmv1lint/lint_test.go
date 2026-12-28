package mmv1lint

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestCollectPathspecs_DeduplicatesInOrder(t *testing.T) {
	rules := []Rule{
		{Name: "r1", Pathspecs: []string{"mmv1/products/*.yaml"}},
		{Name: "r2", Pathspecs: []string{"mmv1/products/*.yaml", "mmv1/templates/terraform/*.tmpl"}},
	}
	got := collectPathspecs(rules)
	want := []string{
		"mmv1/products/*.yaml",
		"mmv1/templates/terraform/*.tmpl",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("collectPathspecs mismatch (-want +got):\n%s", diff)
	}
}

func TestRunRules(t *testing.T) {
	files := []ChangedFile{
		{
			Path:   "mmv1/products/foo/Bar.yaml",
			Before: []byte("name: Bar\n"),
			After:  []byte("name: Bar\nbad: true\n"),
		},
	}
	dummy := Rule{
		Name: "dummy",
		Check: func(files []ChangedFile) ([]Finding, error) {
			return []Finding{
				{
					Rule:    "dummy",
					File:    files[0].Path,
					LineNum: 2,
					Line:    "bad: true",
					Message: "bad line",
				},
			}, nil
		},
	}

	got, err := runRules([]Rule{dummy}, files)
	if err != nil {
		t.Fatalf("runRules error: %v", err)
	}
	want := []Finding{
		{
			Rule:    "dummy",
			File:    "mmv1/products/foo/Bar.yaml",
			LineNum: 2,
			Line:    "bad: true",
			Message: "bad line",
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("runRules mismatch (-want +got):\n%s", diff)
	}

	wantErr := errors.New("parse error")
	failing := Rule{
		Name: "failing",
		Check: func([]ChangedFile) ([]Finding, error) {
			return nil, wantErr
		},
	}
	if _, err := runRules([]Rule{failing}, files); !errors.Is(err, wantErr) {
		t.Errorf("runRules error = %v, want %v", err, wantErr)
	}
}

func TestCheckFiles_EmptyInput(t *testing.T) {
	findings, err := CheckFiles(nil)
	if err != nil {
		t.Fatalf("CheckFiles error: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %+v", findings)
	}
}
