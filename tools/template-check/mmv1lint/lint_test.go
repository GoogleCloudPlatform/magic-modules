package mmv1lint

import (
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

func TestCheckFiles_EmptyInput(t *testing.T) {
	findings, err := CheckFiles(nil)
	if err != nil {
		t.Fatalf("CheckFiles error: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %+v", findings)
	}
}
