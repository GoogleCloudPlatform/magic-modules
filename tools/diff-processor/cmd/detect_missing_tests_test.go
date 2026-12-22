package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/detector"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestDetectMissingTestsCmdRun(t *testing.T) {
	sd := diff.SchemaDiff{
		"covered_resource": {
			Fields: map[string]diff.FieldDiff{
				"field_one": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
			},
		},
	}

	t.Run("default-non-exhaustive", func(t *testing.T) {
		var buf bytes.Buffer
		o := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return sd },
			stdout:            &buf,
		}
		if err := o.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got map[string]*detector.MissingTestInfo
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("expected 0 missing tests in non-exhaustive mode, got %v", got)
		}
	})

	t.Run("exhaustive-json", func(t *testing.T) {
		var buf bytes.Buffer
		o := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return sd },
			stdout:            &buf,
			exhaustive:        true,
			format:            "json",
		}
		if err := o.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got map[string]*detector.ExhaustiveMissingTestInfo
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		info, ok := got["covered_resource"]
		if !ok {
			t.Fatalf("expected covered_resource in exhaustive output (missing MODIFY on field_one)")
		}
		if info.Fields["field_one"].Set.Status != detector.StatusCovered {
			t.Errorf("expected field_one SET to be COVERED, got %+v", info.Fields["field_one"].Set)
		}
		if info.Fields["field_one"].Modify.Status != detector.StatusMissing {
			t.Errorf("expected field_one MODIFY to be MISSING, got %+v", info.Fields["field_one"].Modify)
		}
		if info.Fields["field_one"].Unset.Status != detector.StatusCovered {
			t.Errorf("expected field_one UNSET to be COVERED, got %+v", info.Fields["field_one"].Unset)
		}
	})

	t.Run("exhaustive-markdown", func(t *testing.T) {
		var buf bytes.Buffer
		o := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return sd },
			stdout:            &buf,
			exhaustive:        true,
			format:            "markdown",
		}
		if err := o.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "### `covered_resource`") || !strings.Contains(out, "| `field_one` | Leaf |") {
			t.Errorf("unexpected markdown output:\n%s", out)
		}
	})

	t.Run("exhaustive-noupdate-via-resource-map", func(t *testing.T) {
		dummyCRUD := func(d *schema.ResourceData, meta interface{}) error { return nil }
		var buf bytes.Buffer
		o := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return sd },
			resourceMap: func() map[string]*schema.Resource {
				return map[string]*schema.Resource{
					"covered_resource": {
						Create: dummyCRUD,
						Read:   dummyCRUD,
						Delete: dummyCRUD,
					},
				}
			},
			stdout:     &buf,
			exhaustive: true,
			format:     "json",
		}
		if err := o.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got map[string]*detector.ExhaustiveMissingTestInfo
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("expected 0 incomplete fields when covered_resource is NoUpdate (SET + omission UNSET both covered in testdata), got %+v", got)
		}
	})

	t.Run("exhaustive-include-covered-via-resource-map", func(t *testing.T) {
		dummyCRUD := func(d *schema.ResourceData, meta interface{}) error { return nil }
		var buf bytes.Buffer
		o := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return sd },
			resourceMap: func() map[string]*schema.Resource {
				return map[string]*schema.Resource{
					"covered_resource": {
						Create: dummyCRUD,
						Read:   dummyCRUD,
						Delete: dummyCRUD,
					},
				}
			},
			stdout:         &buf,
			exhaustive:     true,
			includeCovered: true,
			format:         "json",
		}
		if err := o.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got map[string]*detector.ExhaustiveMissingTestInfo
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		info, ok := got["covered_resource"]
		if !ok {
			t.Fatalf("expected covered_resource in output when includeCovered is true, got %+v", got)
		}
		if len(info.IncompleteFields) != 0 {
			t.Errorf("expected 0 incomplete fields, got %v", info.IncompleteFields)
		}
		if info.SuggestedTestNote != "" {
			t.Errorf("expected empty SuggestedTestNote for passing resource, got %q", info.SuggestedTestNote)
		}
		if info.Fields["field_one"].Set.Status != detector.StatusCovered {
			t.Errorf("expected field_one SET to be COVERED, got %+v", info.Fields["field_one"].Set)
		}
		if info.Fields["field_one"].Modify.Status != detector.StatusExempt {
			t.Errorf("expected field_one MODIFY to be EXEMPT, got %+v", info.Fields["field_one"].Modify)
		}
		if info.Fields["field_one"].Unset.Status != detector.StatusCovered {
			t.Errorf("expected field_one UNSET to be COVERED, got %+v", info.Fields["field_one"].Unset)
		}
	})

	t.Run("exhaustive-bool-missing-detail-json-and-markdown", func(t *testing.T) {
		boolSD := diff.SchemaDiff{
			"covered_resource": {
				Fields: map[string]diff.FieldDiff{
					"field_seven": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
				},
			},
		}

		var jsonBuf bytes.Buffer
		oJSON := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return boolSD },
			stdout:            &jsonBuf,
			exhaustive:        true,
			format:            "json",
		}
		if err := oJSON.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got map[string]*detector.ExhaustiveMissingTestInfo
		if err := json.Unmarshal(jsonBuf.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal error: %v", err)
		}
		info := got["covered_resource"]
		if info == nil {
			t.Fatalf("expected covered_resource in exhaustive bool output")
		}
		// covered_resource sets field_seven = %{bool}, which test-reader replaces with
		// __unresolved__ (not "true"), so both true and false remain missing.
		if st := info.Fields["field_seven"].Set; st.Status != detector.StatusMissing || st.MissingDetail != "missing true, false" {
			t.Errorf("field_seven.Set = %+v, want MISSING (missing true, false)", st)
		}
		if st := info.Fields["field_seven"].Modify; st.Status != detector.StatusMissing || st.MissingDetail != "missing true -> false, false -> true" {
			t.Errorf("field_seven.Modify = %+v, want MISSING (missing true -> false, false -> true)", st)
		}

		var mdBuf bytes.Buffer
		oMD := &detectMissingTestsOptions{
			computeSchemaDiff: func() diff.SchemaDiff { return boolSD },
			stdout:            &mdBuf,
			exhaustive:        true,
			format:            "markdown",
		}
		if err := oMD.run([]string{"../../test-reader/reader/testdata"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		md := mdBuf.String()
		if !strings.Contains(md, "MISSING (missing true, false)") || !strings.Contains(md, "MISSING (missing true -> false, false -> true)") {
			t.Errorf("unexpected markdown bool output:\n%s", md)
		}
	})
}
