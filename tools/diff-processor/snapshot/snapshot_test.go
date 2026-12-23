package snapshot_test

import (
	"bytes"
	"context"
	"go/parser"
	"go/token"
	"reflect"
	"sort"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/breaking_changes"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/detector"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/snapshot"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func roundTrip(t *testing.T, res, ds map[string]*schema.Resource) (map[string]*schema.Resource, map[string]*schema.Resource) {
	t.Helper()
	enc, err := snapshot.EncodeProvider(res, ds)
	if err != nil {
		t.Fatalf("EncodeProvider: %v", err)
	}
	var buf bytes.Buffer
	if err := snapshot.WriteJSON(&buf, enc); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	read, err := snapshot.ReadJSON(&buf)
	if err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	gotRes, gotDS, err := snapshot.DecodeProvider(read)
	if err != nil {
		t.Fatalf("DecodeProvider: %v", err)
	}
	return gotRes, gotDS
}

func TestRoundTripDefaultTypesAndNestedSchemas(t *testing.T) {
	live := map[string]*schema.Resource{
		"google_sample": {
			CreateContext: func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics { return nil },
			ReadContext:   func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics { return nil },
			Schema: map[string]*schema.Schema{
				"def_bool":   {Type: schema.TypeBool, Optional: true, Default: false},
				"def_int":    {Type: schema.TypeInt, Optional: true, Default: 42},
				"def_float":  {Type: schema.TypeFloat, Optional: true, Default: 3.5},
				"def_empty":  {Type: schema.TypeString, Optional: true, Default: ""},
				"def_string": {Type: schema.TypeString, Optional: true, Default: "v1"},
				"str_list": {
					Type:     schema.TypeList,
					Optional: true,
					Elem:     &schema.Schema{Type: schema.TypeString},
				},
				"nested_block": {
					Type:     schema.TypeList,
					Optional: true,
					MaxItems: 1,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"inner": {
								Type:             schema.TypeString,
								Optional:         true,
								DiffSuppressFunc: func(string, string, string, *schema.ResourceData) bool { return true },
							},
						},
					},
				},
			},
		},
	}

	got, _ := roundTrip(t, live, nil)
	// Diff between live and round-tripped must be completely empty!
	if sd := diff.ComputeSchemaDiff(live, got); len(sd) != 0 {
		t.Fatalf("expected empty diff between live and round-tripped schema, got %+v", sd)
	}

	s := got["google_sample"].Schema
	if v, ok := s["def_int"].Default.(int); !ok || v != 42 {
		t.Fatalf("def_int Default = %T(%v), want int(42)", s["def_int"].Default, s["def_int"].Default)
	}
	if v, ok := s["def_bool"].Default.(bool); !ok || v != false {
		t.Fatalf("def_bool Default = %T(%v), want bool(false)", s["def_bool"].Default, s["def_bool"].Default)
	}
	if v, ok := s["def_empty"].Default.(string); !ok || v != "" {
		t.Fatalf("def_empty Default = %T(%v), want string(\"\")", s["def_empty"].Default, s["def_empty"].Default)
	}
}

func TestParityBreakingChangesAndExhaustiveRules(t *testing.T) {
	noopCRUD := func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics { return nil }
	oldLive := map[string]*schema.Resource{
		"google_widget": {
			CreateContext: noopCRUD,
			ReadContext:   noopCRUD,
			UpdateContext: noopCRUD,
			Schema: map[string]*schema.Schema{
				"keep": {
					Type:             schema.TypeString,
					Optional:         true,
					Default:          "a",
					DiffSuppressFunc: func(string, string, string, *schema.ResourceData) bool { return false },
				},
				"removed": {Type: schema.TypeString, Optional: true},
			},
		},
		"google_immutable": {
			CreateContext: noopCRUD,
			ReadContext:   noopCRUD,
			Schema: map[string]*schema.Schema{
				"name": {Type: schema.TypeString, Required: true},
			},
		},
	}
	newLive := map[string]*schema.Resource{
		"google_widget": {
			CreateContext: noopCRUD,
			ReadContext:   noopCRUD,
			UpdateContext: noopCRUD,
			Schema: map[string]*schema.Schema{
				"keep": {
					Type:     schema.TypeString,
					Optional: true,
					Default:  "b", // default changed + lost DiffSuppressFunc
				},
				"single_enum": {
					Type:         schema.TypeString,
					Required:     true,
					ValidateFunc: validation.StringInSlice([]string{"ONLY_ONE"}, false),
				},
				"two_enum": {
					Type:         schema.TypeString,
					Required:     true,
					ValidateFunc: validation.StringInSlice([]string{"A", "B"}, false),
				},
			},
		},
		"google_immutable": {
			CreateContext: noopCRUD,
			ReadContext:   noopCRUD,
			Schema: map[string]*schema.Schema{
				"name":  {Type: schema.TypeString, Required: true},
				"extra": {Type: schema.TypeString, Optional: true},
			},
		},
	}

	oldRT, _ := roundTrip(t, oldLive, nil)
	newRT, _ := roundTrip(t, newLive, nil)

	liveDiff := diff.ComputeSchemaDiff(oldLive, newLive)
	rtDiff := diff.ComputeSchemaDiff(oldRT, newRT)

	liveBC := breaking_changes.ComputeBreakingChanges(liveDiff)
	rtBC := breaking_changes.ComputeBreakingChanges(rtDiff)
	sort.Slice(liveBC, func(i, j int) bool { return liveBC[i].Message < liveBC[j].Message })
	sort.Slice(rtBC, func(i, j int) bool { return rtBC[i].Message < rtBC[j].Message })
	if !reflect.DeepEqual(liveBC, rtBC) {
		t.Fatalf("breaking changes mismatch:\nlive=%+v\nrt  =%+v", liveBC, rtBC)
	}

	opts := detector.ExhaustiveOptions{IncludeCovered: true}
	liveEx, err := detector.DetectExhaustiveTests(liveDiff, newLive, nil, opts)
	if err != nil {
		t.Fatalf("live DetectExhaustiveTests: %v", err)
	}
	rtEx, err := detector.DetectExhaustiveTests(rtDiff, newRT, nil, opts)
	if err != nil {
		t.Fatalf("rt DetectExhaustiveTests: %v", err)
	}
	if !reflect.DeepEqual(liveEx, rtEx) {
		t.Fatalf("exhaustive test mismatch:\nlive=%+v\nrt  =%+v", liveEx, rtEx)
	}

	// Verify single_enum got single_value_enum exemption while two_enum remained MISSING.
	if got := rtEx["google_widget"].Fields["single_enum"].Modify; got.Status != detector.StatusExempt || got.ExemptCode != "single_value_enum" {
		t.Fatalf("single_enum Modify = %+v, want exempt/single_value_enum", got)
	}
	if got := rtEx["google_widget"].Fields["two_enum"].Modify; got.Status != detector.StatusMissing {
		t.Fatalf("two_enum Modify = %+v, want MISSING", got)
	}
	// Verify non-updatable resource got resource_not_updatable exemption.
	if got := rtEx["google_immutable"].Fields["extra"].Modify; got.Status != detector.StatusExempt || got.ExemptCode != "resource_not_updatable" {
		t.Fatalf("immutable extra Modify = %+v, want exempt/resource_not_updatable", got)
	}
}

func TestDumperSourceParsesAsValidGo(t *testing.T) {
	for _, tc := range [][2]string{
		{"github.com/hashicorp/terraform-provider-google", "google"},
		{"github.com/hashicorp/terraform-provider-google-beta", "google-beta"},
	} {
		src := snapshot.DumperSource(tc[0], tc[1])
		fset := token.NewFileSet()
		if _, err := parser.ParseFile(fset, "dump.go", src, parser.AllErrors); err != nil {
			t.Fatalf("DumperSource(%s, %s) failed to parse: %v", tc[0], tc[1], err)
		}
	}
}
