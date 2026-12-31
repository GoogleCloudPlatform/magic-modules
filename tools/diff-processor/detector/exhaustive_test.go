package detector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/GoogleCloudPlatform/magic-modules/tools/test-reader/reader"
	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func TestDetectExhaustiveMissingTests_CoreRecursiveLifecycle(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"description": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"nested": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						MaxItems: 1,
						Elem:     &schema.Resource{},
					},
				},
				"nested.opt_a": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"nested.opt_b": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
			},
		},
	}

	// Step 1: set all fields
	// Step 2: modify mutable fields (description, nested, nested.opt_a, nested.opt_b)
	// Step 3: unset nested.opt_b while nested remains present with nested.opt_a
	// Step 4: unset nested.opt_a while nested remains present as an empty block ("{}")
	// Step 5: unset nested and description
	tests := []*reader.Test{
		{
			Name: "TestAccExample_exhaustive",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":         "\"test-name\"",
								"description":  "\"desc-1\"",
								"nested.opt_a": "\"a-1\"",
								"nested.opt_b": "\"b-1\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":         "\"test-name\"",
								"description":  "\"desc-2\"",
								"nested.opt_a": "\"a-2\"",
								"nested.opt_b": "\"b-2\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":         "\"test-name\"",
								"description":  "\"desc-2\"",
								"nested.opt_a": "\"a-2\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":        "\"test-name\"",
								"description": "\"desc-2\"",
								"nested":      "{}",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name": "\"test-name\"",
							},
						},
					},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected all fields to be exhaustively covered, got incomplete: %s", FormatExhaustiveMarkdown(got))
	}
}

func TestDetectExhaustiveMissingTests_AntiShortcutMultiChildUnset(t *testing.T) {
	// If nested has two optional children (opt_a and opt_b) both present in Step 2,
	// and Step 3 unsets the entire nested block at once without ever unsetting opt_a or opt_b
	// while nested remained present, opt_a and opt_b must be flagged as missing UNSET.
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"nested": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						MaxItems: 1,
						Elem:     &schema.Resource{},
					},
				},
				"nested.opt_a": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"nested.opt_b": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
			},
		},
	}

	tests := []*reader.Test{
		{
			Name: "TestAccExample_shortcut",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"nested.opt_a": "\"a-1\"",
								"nested.opt_b": "\"b-1\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"nested.opt_a": "\"a-2\"",
								"nested.opt_b": "\"b-2\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {},
						},
					},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info, ok := got["google_example_resource"]
	if !ok {
		t.Fatalf("expected google_example_resource to have missing tests")
	}
	wantIncomplete := []string{"nested.opt_a", "nested.opt_b"}
	if diffStr := cmp.Diff(wantIncomplete, info.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	if info.Fields["nested"].Unset.Status != StatusCovered {
		t.Errorf("expected nested UNSET to be COVERED, got %+v", info.Fields["nested"].Unset)
	}
	if info.Fields["nested.opt_a"].Unset.Status != StatusMissing {
		t.Errorf("expected nested.opt_a UNSET to be MISSING, got %+v", info.Fields["nested.opt_a"].Unset)
	}
	if info.Fields["nested.opt_b"].Unset.Status != StatusMissing {
		t.Errorf("expected nested.opt_b UNSET to be MISSING, got %+v", info.Fields["nested.opt_b"].Unset)
	}
}

func TestDetectExhaustiveMissingTests_SingleOptionalChildParentUnset(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"encryption_config": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						MaxItems: 1,
						Elem:     &schema.Resource{},
					},
				},
				"encryption_config.kms_key": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"encryption_config.state": {
					New: &schema.Schema{Type: schema.TypeString, Computed: true},
				},
				"oc_parent": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						Computed: true,
						MaxItems: 1,
						Elem:     &schema.Resource{},
					},
				},
				"oc_parent.opt_child": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"text_format": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						MaxItems: 1,
						Elem:     &schema.Resource{},
					},
				},
				"text_format.delimiter": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, Default: "\n"},
				},
				"timeouts_config": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						MaxItems: 1,
						Elem:     &schema.Resource{},
					},
				},
				"timeouts_config.connect_timeout": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"timeouts_config.read_timeout": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"fn_parent": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						MaxItems: 1,
						ForceNew: true,
						Elem:     &schema.Resource{},
					},
				},
				"fn_parent.fn_sole_child": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
			},
		},
	}

	// Case 1: encryption_config is purely Optional with a single defaultless configurable
	// child (kms_key), so removing encryption_config in Step 4 covers kms_key UNSET.
	// By contrast:
	// - oc_parent is Optional+Computed, so omitting oc_parent retains prior state in SDKv2
	//   rather than unsetting oc_parent.opt_child (which requires `oc_parent {}`);
	// - text_format.delimiter has a schema Default, so `text_format {}` is non-empty in
	//   SDKv2 and required to test reverting delimiter to its default before removing text_format;
	// - timeouts_config has two optional children (connect_timeout and read_timeout), so
	//   removing timeouts_config without swapping to read_timeout leaves connect_timeout UNSET MISSING.
	baseSteps := []reader.Step{
		{
			reader.ResourceBlock: {
				"google_example_resource": {
					"primary": {
						"name":                            "\"test-name\"",
						"encryption_config.kms_key":       "\"k1\"",
						"oc_parent.opt_child":             "\"oc1\"",
						"text_format.delimiter":           "\",\"",
						"timeouts_config.connect_timeout": "\"10s\"",
						"timeouts_config.read_timeout":    "\"30s\"",
						"fn_parent.fn_sole_child":         "\"fn-1\"",
					},
				},
			},
		},
		{
			reader.ResourceBlock: {
				"google_example_resource": {
					"primary": {
						"name":                            "\"test-name\"",
						"encryption_config.kms_key":       "\"k2\"",
						"oc_parent.opt_child":             "\"oc2\"",
						"text_format.delimiter":           "\";\"",
						"timeouts_config.connect_timeout": "\"20s\"",
						"timeouts_config.read_timeout":    "\"60s\"",
						"fn_parent.fn_sole_child":         "\"fn-1\"",
					},
				},
			},
		},
		{
			reader.ResourceBlock: {
				"google_example_resource": {
					"primary": {
						"name":                            "\"test-name\"",
						"encryption_config.kms_key":       "\"k2\"",
						"timeouts_config.connect_timeout": "\"20s\"",
						"fn_parent.fn_sole_child":         "\"fn-1\"",
					},
				},
			},
		},
		{
			reader.ResourceBlock: {
				"google_example_resource": {
					"primary": {
						"name":                    "\"test-name\"",
						"fn_parent.fn_sole_child": "\"fn-1\"",
					},
				},
			},
		},
	}

	basicTest := &reader.Test{
		Name: "TestAccExample_basic",
		Steps: []reader.Step{
			{
				reader.ResourceBlock: {
					"google_example_resource": {
						"primary": {
							"name": "\"test-name\"",
						},
					},
				},
			},
		},
	}

	gotWithoutSwap, err := DetectExhaustiveMissingTests(schemaDiff, nil, []*reader.Test{
		{Name: "TestAccExample_soleChild", Steps: baseSteps},
		basicTest,
	}, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := gotWithoutSwap["google_example_resource"]
	if info == nil {
		t.Fatalf("expected oc_parent.opt_child, text_format.delimiter, and timeouts_config.connect_timeout UNSET to remain MISSING")
	}
	wantIncomplete := []string{
		"oc_parent.opt_child",
		"text_format.delimiter",
		"timeouts_config.connect_timeout",
	}
	if diffStr := cmp.Diff(wantIncomplete, info.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}

	// Case 2: Transitioning Step 2 -> Step 3 via `oc_parent {}` and `text_format {}`
	// (reverting delimiter to its default) and swapping timeouts_config to
	// `{ read_timeout = "60s" }` before removing the blocks covers all three.
	stepsWithSwap := []reader.Step{
		baseSteps[0],
		baseSteps[1],
		{
			reader.ResourceBlock: {
				"google_example_resource": {
					"primary": {
						"name":                            "\"test-name\"",
						"encryption_config.kms_key":       "\"k2\"",
						"oc_parent":                       "{}",
						"text_format":                     "{}",
						"timeouts_config.connect_timeout": "\"20s\"",
						"fn_parent.fn_sole_child":         "\"fn-1\"",
					},
				},
			},
		},
		{
			reader.ResourceBlock: {
				"google_example_resource": {
					"primary": {
						"name":                         "\"test-name\"",
						"timeouts_config.read_timeout": "\"60s\"",
						"fn_parent.fn_sole_child":      "\"fn-1\"",
					},
				},
			},
		},
		baseSteps[3],
	}

	gotCovered, err := DetectExhaustiveMissingTests(schemaDiff, nil, []*reader.Test{
		{Name: "TestAccExample_soleChild", Steps: stepsWithSwap},
		basicTest,
	}, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotCovered) != 0 {
		t.Errorf("expected all fields covered once multi-child block swaps siblings, got:\n%s", FormatExhaustiveMarkdown(gotCovered))
	}
}

func TestDetectExhaustiveMissingTests_CoreExemptions(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"project": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true, ForceNew: true},
				},
				"deletion_policy": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"output_only": {
					New: &schema.Schema{Type: schema.TypeString, Computed: true},
				},
				"req_field": {
					New: &schema.Schema{Type: schema.TypeString, Required: true},
				},
				"force_new_field": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
				"opt_computed_field": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true},
				},
				"opt_block": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						Elem:     &schema.Resource{},
					},
				},
				"opt_block.req_child": {
					New: &schema.Schema{Type: schema.TypeString, Required: true},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, nil, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_example_resource"]
	if info == nil {
		t.Fatalf("expected google_example_resource in results")
	}

	for _, skipped := range []string{"project", "deletion_policy", "output_only"} {
		if _, exists := info.Fields[skipped]; exists {
			t.Errorf("expected field %q to be skipped, but it was present", skipped)
		}
	}

	assertExempt := func(fieldPath string, tr TransitionResult, wantCode string) {
		t.Helper()
		if tr.Status != StatusExempt || tr.ExemptCode != wantCode {
			t.Errorf("%s: got %+v, want EXEMPT (%s)", fieldPath, tr, wantCode)
		}
	}
	assertMissing := func(fieldPath string, tr TransitionResult) {
		t.Helper()
		if tr.Status != StatusMissing {
			t.Errorf("%s: got %+v, want MISSING", fieldPath, tr)
		}
	}

	assertExempt("req_field.Unset", info.Fields["req_field"].Unset, "required")
	assertExempt("force_new_field.Modify", info.Fields["force_new_field"].Modify, "force_new")
	assertMissing("force_new_field.Unset", info.Fields["force_new_field"].Unset)
	assertExempt("opt_computed_field.Unset", info.Fields["opt_computed_field"].Unset, "optional_computed")
	assertMissing("opt_computed_field.Modify", info.Fields["opt_computed_field"].Modify)
	assertExempt("opt_block.req_child.Unset", info.Fields["opt_block.req_child"].Unset, "required_in_parent")
}

func TestDetectExhaustiveMissingTests_CoreForceNewOmissionUnset(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_updatable_with_forcenew": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"labels": {
					New: &schema.Schema{Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
				},
				"description": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
			},
		},
	}

	// Case 1: Only a _full test exists where optional ForceNew description is always set.
	fullOnlyTests := []*reader.Test{
		{
			Name: "TestAccUpdatableWithForcenew_full",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_updatable_with_forcenew": {
							"primary": {
								"name":        "\"n1\"",
								"labels.env":  "\"dev\"",
								"description": "\"desc\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_updatable_with_forcenew": {
							"primary": {
								"name":        "\"n1\"",
								"labels.env":  "\"prod\"",
								"description": "\"desc\"",
							},
						},
					},
				},
			},
		},
	}

	gotMissing, err := DetectExhaustiveMissingTests(schemaDiff, nil, fullOnlyTests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	infoMissing := gotMissing["google_updatable_with_forcenew"]
	if infoMissing == nil {
		t.Fatalf("expected incomplete fields when optional ForceNew fields are never omitted")
	}
	for _, fp := range []string{"description", "labels"} {
		if infoMissing.Fields[fp].Unset.Status != StatusMissing {
			t.Errorf("expected %s.Unset to be MISSING, got %+v", fp, infoMissing.Fields[fp].Unset)
		}
	}

	// Case 2: Add _basic test omitting ForceNew description -> description UNSET becomes COVERED,
	// while mutable labels still requires an in-place update UNSET step.
	withBasicNoLabelsUnset := append([]*reader.Test{}, fullOnlyTests...)
	withBasicNoLabelsUnset = append(withBasicNoLabelsUnset, &reader.Test{
		Name: "TestAccUpdatableWithForcenew_basic",
		Steps: []reader.Step{
			{
				reader.ResourceBlock: {
					"google_updatable_with_forcenew": {
						"primary": {
							"name": "\"n1\"",
						},
					},
				},
			},
		},
	})

	gotPartial, err := DetectExhaustiveMissingTests(schemaDiff, nil, withBasicNoLabelsUnset, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	infoPartial := gotPartial["google_updatable_with_forcenew"]
	if infoPartial == nil {
		t.Fatalf("expected mutable labels UNSET to still be missing without an in-place unset step")
	}
	if diffStr := cmp.Diff([]string{"labels"}, infoPartial.IncompleteFields); diffStr != "" {
		t.Errorf("expected ONLY mutable labels to remain incomplete (-want +got):\n%s", diffStr)
	}
	if infoPartial.Fields["description"].Unset.CoveredBy != "TestAccUpdatableWithForcenew_basic (step 1)" {
		t.Errorf("expected description.Unset covered by basic test, got %+v", infoPartial.Fields["description"].Unset)
	}

	// Case 3: Add Step 3 unsetting mutable labels in-place -> 0 incomplete fields!
	completeTests := []*reader.Test{
		{
			Name: "TestAccUpdatableWithForcenew_full",
			Steps: append(append([]reader.Step{}, fullOnlyTests[0].Steps...), reader.Step{
				reader.ResourceBlock: {
					"google_updatable_with_forcenew": {
						"primary": {
							"name":        "\"n1\"",
							"description": "\"desc\"",
						},
					},
				},
			}),
		},
		withBasicNoLabelsUnset[1],
	}

	gotComplete, err := DetectExhaustiveMissingTests(schemaDiff, nil, completeTests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotComplete) != 0 {
		t.Errorf("expected 0 incomplete fields once in-place labels UNSET + ForceNew omission step are present, got:\n%s", FormatExhaustiveMarkdown(gotComplete))
	}
}

func TestDetectExhaustiveMissingTests_PlanCheckRequiredForInPlaceUpdates(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_my_widget": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"description": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"labels": {
					New: &schema.Schema{Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
				},
				"immutable_tag": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
			},
		},
	}

	testFile := filepath.Join(t.TempDir(), "resource_my_widget_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccMyWidget_unverifiedAndReplace(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "google_my_widget" "primary" {
  name        = "w1"
  description = "desc-1"
  labels = {
    env = "dev"
  }
}
` + "`" + `,
			},
			{
				// Missing ConfigPlanChecks: cannot verify this was an in-place update.
				Config: ` + "`" + `
resource "google_my_widget" "primary" {
  name        = "w1"
  description = "desc-2"
}
` + "`" + `,
			},
			{
				// Explicit ResourceActionReplace: proves recreation rather than update,
				// though ForceNew immutable_tag SET is still valid on this apply step.
				Config: ` + "`" + `
resource "google_my_widget" "primary" {
  name          = "w2"
  description   = "desc-3"
  immutable_tag = "tag-1"
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_my_widget.primary", plancheck.ResourceActionReplace),
					},
				},
			},
		},
	})
}
`
	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	parsedTests, errs := reader.ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected ReadTestFiles errors: %v", errs)
	}

	gotMissing, err := DetectExhaustiveMissingTests(schemaDiff, nil, parsedTests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := gotMissing["google_my_widget"]
	if info == nil {
		t.Fatalf("expected google_my_widget to have incomplete MODIFY and UNSET without ResourceActionUpdate plancheck")
	}
	if diffStr := cmp.Diff([]string{"description", "labels"}, info.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	if info.Fields["immutable_tag"].Set.Status != StatusCovered || info.Fields["immutable_tag"].Unset.Status != StatusCovered {
		t.Errorf("expected ForceNew immutable_tag SET and omission UNSET to be covered even on unverified/replace steps, got %+v", info.Fields["immutable_tag"])
	}
	wantSkipped := []string{
		"TestAccMyWidget_unverifiedAndReplace (step 1 -> 2: missing plancheck.ResourceActionUpdate on google_my_widget.primary)",
		"TestAccMyWidget_unverifiedAndReplace (step 2 -> 3: plancheck expects ResourceActionReplace on google_my_widget.primary)",
	}
	if diffStr := cmp.Diff(wantSkipped, info.SkippedUpdateSteps); diffStr != "" {
		t.Errorf("SkippedUpdateSteps mismatch (-want +got):\n%s", diffStr)
	}
	md := FormatExhaustiveMarkdown(gotMissing)
	if !strings.Contains(md, "plancheck.ResourceActionUpdate") || !strings.Contains(md, wantSkipped[0]) {
		t.Errorf("expected markdown to surface skipped update steps note, got:\n%s", md)
	}

	// Step 1 -> 2 has ExpectEmptyPlan (rejected for labels MODIFY), while Step 2 -> 3
	// has ResourceActionUpdate (covers description MODIFY + labels UNSET) and Step 3 -> 4
	// has ExpectNoDelete (covers description UNSET).
	emptyPlanTest := &reader.Test{
		Name: "TestAccMyWidget_verifiedUpdate",
		Steps: []reader.Step{
			{
				reader.ResourceBlock: {
					"google_my_widget": {
						"primary": {
							"name":        "\"w1\"",
							"description": "\"d1\"",
							"labels.env":  "\"dev\"",
						},
					},
				},
			},
			{
				reader.ResourceBlock: {
					"google_my_widget": {
						"primary": {
							"name":        "\"w1\"",
							"description": "\"d2\"",
							"labels.env":  "\"prod\"",
						},
					},
				},
			},
			{
				reader.ResourceBlock: {
					"google_my_widget": {
						"primary": {
							"name":        "\"w1\"",
							"description": "\"d3\"",
						},
					},
				},
			},
			{
				reader.ResourceBlock: {
					"google_my_widget": {
						"primary": {
							"name": "\"w1\"",
						},
					},
				},
			},
		},
		PlanChecks: []reader.StepPlanChecks{
			{},
			{ExpectEmptyPlan: true},
			{ResourceActions: map[string]string{"google_my_widget.primary": "ResourceActionUpdate"}},
			{ExpectNoDelete: true},
		},
	}

	gotEmptyPlan, err := DetectExhaustiveMissingTests(schemaDiff, nil, append(append([]*reader.Test{}, parsedTests...), emptyPlanTest), false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	infoEmptyPlan := gotEmptyPlan["google_my_widget"]
	if infoEmptyPlan == nil {
		t.Fatalf("expected labels MODIFY to remain incomplete when step 1 -> 2 has ExpectEmptyPlan")
	}
	if diffStr := cmp.Diff([]string{"labels"}, infoEmptyPlan.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	wantEmptyPlanSkipped := []string{
		"TestAccMyWidget_verifiedUpdate (step 1 -> 2: plancheck expects empty plan)",
	}
	if diffStr := cmp.Diff(wantEmptyPlanSkipped, infoEmptyPlan.SkippedUpdateSteps); diffStr != "" {
		t.Errorf("SkippedUpdateSteps mismatch (-want +got):\n%s", diffStr)
	}

	// Replacing ExpectEmptyPlan with ResourceActionUpdate on Step 2 covers labels MODIFY too.
	verifiedTest := *emptyPlanTest
	verifiedTest.PlanChecks = []reader.StepPlanChecks{
		{},
		{ResourceActions: map[string]string{"google_my_widget.primary": "ResourceActionUpdate"}},
		{ResourceActions: map[string]string{"google_my_widget.primary": "ResourceActionUpdate"}},
		{ExpectNoDelete: true},
	}
	gotCovered, err := DetectExhaustiveMissingTests(schemaDiff, nil, append(append([]*reader.Test{}, parsedTests...), &verifiedTest), false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotCovered) != 0 {
		t.Errorf("expected all fields covered once verified ResourceActionUpdate / ExpectNoDelete steps exist, got:\n%s", FormatExhaustiveMarkdown(gotCovered))
	}
}

func TestDetectExhaustiveMissingTests_NoUpdateResource(t *testing.T) {
	dummyCRUD := func(d *schema.ResourceData, meta interface{}) error { return nil }

	t.Run("hasUpdate classification", func(t *testing.T) {
		// 1. Update == nil -> hasUpdate == false
		noUpdateRes := &schema.Resource{
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Delete: dummyCRUD,
			Schema: map[string]*schema.Schema{
				"field_a": {Type: schema.TypeString, Optional: true, ForceNew: true},
			},
		}
		if hasUpdate(noUpdateRes, noUpdateRes.Schema) {
			t.Errorf("expected resource without Update callback to have hasUpdate=false")
		}

		// 2. Stub Update callback with only ForceNew fields + deletion_policy -> hasUpdate == false
		stubUpdateRes := &schema.Resource{
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Update: dummyCRUD,
			Delete: dummyCRUD,
			Schema: map[string]*schema.Schema{
				"name":            {Type: schema.TypeString, Required: true, ForceNew: true},
				"deletion_policy": {Type: schema.TypeString, Optional: true, Computed: true},
			},
		}
		if hasUpdate(stubUpdateRes, stubUpdateRes.Schema) {
			t.Errorf("expected resource with only ForceNew fields and deletion_policy stub Update to have hasUpdate=false")
		}

		// 2b. Stub Update callback with only ForceNew fields + root labels (ForceNew=false)
		// paired with effective_labels (ForceNew=true) -> hasUpdate == false
		immutableLabelsRes := &schema.Resource{
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Update: dummyCRUD,
			Delete: dummyCRUD,
			Schema: map[string]*schema.Schema{
				"name":             {Type: schema.TypeString, Required: true, ForceNew: true},
				"deletion_policy":  {Type: schema.TypeString, Optional: true, Computed: true},
				"labels":           {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
				"terraform_labels": {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
				"effective_labels": {Type: schema.TypeMap, Computed: true, ForceNew: true, Elem: &schema.Schema{Type: schema.TypeString}},
			},
		}
		if hasUpdate(immutableLabelsRes, immutableLabelsRes.Schema) {
			t.Errorf("expected immutable resource with root labels and ForceNew effective_labels stub Update to have hasUpdate=false")
		}

		// 2c. Updatable resource with mutable root labels (effective_labels ForceNew=false) -> hasUpdate == true
		mutableLabelsRes := &schema.Resource{
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Update: dummyCRUD,
			Delete: dummyCRUD,
			Schema: map[string]*schema.Schema{
				"name":             {Type: schema.TypeString, Required: true, ForceNew: true},
				"labels":           {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
				"effective_labels": {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
			},
		}
		if !hasUpdate(mutableLabelsRes, mutableLabelsRes.Schema) {
			t.Errorf("expected resource with mutable root labels (effective_labels ForceNew=false) to have hasUpdate=true")
		}

		// 2d. Resource with non-ForceNew root labels and no effective_labels -> hasUpdate == true
		plainLabelsRes := &schema.Resource{
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Update: dummyCRUD,
			Delete: dummyCRUD,
			Schema: map[string]*schema.Schema{
				"name":   {Type: schema.TypeString, Required: true, ForceNew: true},
				"labels": {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
			},
		}
		if !hasUpdate(plainLabelsRes, plainLabelsRes.Schema) {
			t.Errorf("expected resource with non-ForceNew labels and no effective_labels to have hasUpdate=true")
		}

		// 3. Updatable singleton with ForceNew scalar + mutable empty nested blocks (`basic {}`) -> hasUpdate == true
		emptyBlockSingletonSchema := map[string]*schema.Schema{
			"region": {Type: schema.TypeString, Optional: true, Computed: true, ForceNew: true},
			"config": {
				Type:     schema.TypeList,
				Required: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"basic": {
							Type:     schema.TypeList,
							Optional: true,
							MaxItems: 1,
							Elem:     &schema.Resource{Schema: map[string]*schema.Schema{}},
						},
					},
				},
			},
			"config.basic": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Elem:     &schema.Resource{Schema: map[string]*schema.Schema{}},
			},
		}
		emptyBlockSingletonRes := &schema.Resource{
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Update: dummyCRUD,
			Delete: dummyCRUD,
		}
		if !hasUpdate(emptyBlockSingletonRes, emptyBlockSingletonSchema) {
			t.Errorf("expected resource with mutable empty nested block to have hasUpdate=true")
		}
	})

	resourceMap := map[string]*schema.Resource{
		"google_immutable_resource": {
			Create: dummyCRUD,
			Read:   dummyCRUD,
			Delete: dummyCRUD,
		},
	}

	schemaDiff := diff.SchemaDiff{
		"google_immutable_resource": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"opt_computed": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true, ForceNew: true},
				},
				"opt_covered": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
				"opt_never_unset": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
			},
		},
	}

	tests := []*reader.Test{
		{
			Name: "TestAccImmutable_full",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_immutable_resource": {
							"primary": {
								"name":            "\"n1\"",
								"opt_computed":    "\"oc1\"",
								"opt_covered":     "\"c1\"",
								"opt_never_unset": "\"nu1\"",
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccImmutable_basic",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_immutable_resource": {
							"primary": {
								"name":            "\"n1\"",
								"opt_never_unset": "\"nu1\"",
							},
						},
					},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, resourceMap, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_immutable_resource"]
	if info == nil {
		t.Fatalf("expected google_immutable_resource to have incomplete fields")
	}

	if diffStr := cmp.Diff([]string{"opt_never_unset"}, info.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	if info.Fields["opt_covered"].Modify.ExemptCode != "resource_not_updatable" {
		t.Errorf("expected opt_covered.Modify exemptCode resource_not_updatable, got %+v", info.Fields["opt_covered"].Modify)
	}
	if info.Fields["opt_covered"].Unset.Status != StatusCovered {
		t.Errorf("expected opt_covered.Unset to be COVERED by basic test, got %+v", info.Fields["opt_covered"].Unset)
	}
	if info.Fields["opt_never_unset"].Unset.Status != StatusMissing {
		t.Errorf("expected opt_never_unset.Unset to be MISSING, got %+v", info.Fields["opt_never_unset"].Unset)
	}
}

func TestDetectExhaustiveMissingTests_IncludeChangedFieldsFlag(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"changed_field": {
					Old: &schema.Schema{Type: schema.TypeString, Optional: true},
					New: &schema.Schema{Type: schema.TypeString, Optional: true, Description: "updated"},
				},
			},
		},
	}

	gotDefault, err := DetectExhaustiveMissingTests(schemaDiff, nil, nil, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotDefault) != 0 {
		t.Errorf("expected 0 missing tests when includeChangedFields=false, got %v", gotDefault)
	}

	gotChanged, err := DetectExhaustiveMissingTests(schemaDiff, nil, nil, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := gotChanged["google_example_resource"]; !ok {
		t.Errorf("expected google_example_resource when includeChangedFields=true")
	}

	md := FormatExhaustiveMarkdown(gotChanged)
	if !strings.Contains(md, "| `changed_field` | Leaf | MISSING | MISSING | MISSING |") {
		t.Errorf("unexpected markdown output:\n%s", md)
	}
}

func TestDetectExhaustiveMissingTests_OwnResourceTestsPreferred(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_my_widget": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"fn_opt": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
				"helper_only_fn": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true, ForceNew: true},
				},
				"untested_opt": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
			},
		},
	}

	// Verify 3-level priority:
	// 1. Own tests ahead of non-own helper tests (even when a helper test has a shorter name).
	// 2. Shorter test name ahead of longer test name within each sub-group
	//    (_full beats alphabetically-earlier _aardvarkLongName; _h beats _alphaLongHelper).
	// 3. Alphabetical tie-breaker at equal length (_full beats _zeta, both len 20).
	tests := []*reader.Test{
		{
			Name: "TestAccAlphaLongHelper_usesWidget",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_my_widget": {
							"helper": {
								"name":           "\"w-helper-long\"",
								"fn_opt":         "\"from-helper-long\"",
								"helper_only_fn": "\"h-long\"",
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccZeta_h",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_my_widget": {
							"helper": {
								"name":           "\"w-helper-short\"",
								"helper_only_fn": "\"h-short\"",
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccMyWidget_aardvarkLongName",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_my_widget": {
							"primary": {
								"name":   "\"w-aardvark\"",
								"fn_opt": "\"v-aardvark\"",
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccMyWidget_zeta",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_my_widget": {
							"primary": {
								"name":   "\"w-zeta\"",
								"fn_opt": "\"v-zeta\"",
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccMyWidget_full",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_my_widget": {
							"primary": {
								"name":   "\"w1\"",
								"fn_opt": "\"v1\"",
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccMyWidget_basic",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_my_widget": {
							"primary": {
								"name": "\"w2\"",
							},
						},
					},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_my_widget"]
	if info == nil {
		t.Fatalf("expected google_my_widget in results (untested_opt is incomplete)")
	}
	if diffStr := cmp.Diff([]string{"untested_opt"}, info.IncompleteFields); diffStr != "" {
		t.Errorf("expected ONLY untested_opt to be incomplete (-want +got):\n%s", diffStr)
	}
	if info.Fields["name"].Set.CoveredBy != "TestAccMyWidget_full (step 1)" {
		t.Errorf("expected name.Set covered by shortest/alphabetical own test TestAccMyWidget_full (step 1), got %+v", info.Fields["name"].Set)
	}
	if info.Fields["fn_opt"].Set.CoveredBy != "TestAccMyWidget_full (step 1)" {
		t.Errorf("expected fn_opt.Set covered by TestAccMyWidget_full (step 1) ahead of longer _aardvarkLongName and equal-length _zeta, got %+v", info.Fields["fn_opt"].Set)
	}
	if info.Fields["fn_opt"].Unset.CoveredBy != "TestAccMyWidget_basic (step 1)" {
		t.Errorf("expected fn_opt.Unset covered by own test TestAccMyWidget_basic (step 1) ahead of shorter helper TestAccZeta_h, got %+v", info.Fields["fn_opt"].Unset)
	}
	if info.Fields["helper_only_fn"].Set.CoveredBy != "TestAccZeta_h (step 1)" {
		t.Errorf("expected helper_only_fn.Set covered by shorter helper test TestAccZeta_h (step 1), got %+v", info.Fields["helper_only_fn"].Set)
	}
}

func TestDetectExhaustiveMissingTests_NullLifecycleUnsetSetChangedUnset(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"name": {
					New: &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true},
				},
				"display_name": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"always_null": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"null_then_set_only": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
			},
		},
	}

	// Step 1: display_name = null (unset)
	// Step 2: display_name = "v1" (set), null_then_set_only = "x" (null -> set must NOT count as MODIFY)
	// Step 3: display_name = "v2" (changed)
	// Step 4: display_name = null (unset via explicit null)
	tests := []*reader.Test{
		{
			Name: "TestAccExample_nullLifecycle",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":               "\"n1\"",
								"display_name":       "null",
								"always_null":        "null",
								"null_then_set_only": "null",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":               "\"n1\"",
								"display_name":       "\"v1\"",
								"always_null":        "null",
								"null_then_set_only": "\"x\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":               "\"n1\"",
								"display_name":       "\"v2\"",
								"always_null":        "null",
								"null_then_set_only": "\"x\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"name":               "\"n1\"",
								"display_name":       "null",
								"always_null":        "null",
								"null_then_set_only": "\"x\"",
							},
						},
					},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_example_resource"]
	if info == nil {
		t.Fatalf("expected incomplete fields for always_null and null_then_set_only")
	}
	if diffStr := cmp.Diff([]string{"always_null", "null_then_set_only"}, info.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	dn := info.Fields["display_name"]
	if dn.Set.CoveredBy != "TestAccExample_nullLifecycle (step 2)" {
		t.Errorf("display_name.Set = %+v, want step 2", dn.Set)
	}
	if dn.Modify.CoveredBy != "TestAccExample_nullLifecycle (step 2 -> 3)" {
		t.Errorf("display_name.Modify = %+v, want step 2 -> 3", dn.Modify)
	}
	if dn.Unset.CoveredBy != "TestAccExample_nullLifecycle (step 3 -> 4)" || dn.Unset.UnsetMode != UnsetModeNull {
		t.Errorf("display_name.Unset = %+v, want step 3 -> 4 unsetMode=null", dn.Unset)
	}
	if info.Fields["always_null"].Set.Status != StatusMissing {
		t.Errorf("always_null.Set = %+v, want MISSING", info.Fields["always_null"].Set)
	}
	if info.Fields["null_then_set_only"].Modify.Status != StatusMissing {
		t.Errorf("null_then_set_only.Modify = %+v, want MISSING (null -> set is not modify)", info.Fields["null_then_set_only"].Modify)
	}
}

func TestDetectExhaustiveMissingTests_SingleValueEnum(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_resource": {
			Fields: map[string]diff.FieldDiff{
				"required_single_enum": {
					New: &schema.Schema{
						Type:         schema.TypeString,
						Required:     true,
						ValidateFunc: validation.StringInSlice([]string{"ONLY_MODE"}, false),
					},
				},
				"default_single_enum": {
					New: &schema.Schema{
						Type:         schema.TypeString,
						Optional:     true,
						Default:      "ONLY_MODE",
						ValidateFunc: validation.StringInSlice([]string{"ONLY_MODE", ""}, false),
					},
				},
				"optional_single_enum": {
					New: &schema.Schema{
						Type:         schema.TypeString,
						Optional:     true,
						ValidateFunc: validation.StringInSlice([]string{"ONLY_MODE", ""}, false),
					},
				},
				"optional_computed_single_enum": {
					New: &schema.Schema{
						Type:         schema.TypeString,
						Optional:     true,
						Computed:     true,
						ValidateFunc: validation.StringInSlice([]string{"ONLY_MODE", ""}, false),
					},
				},
				"multi_enum": {
					New: &schema.Schema{
						Type:         schema.TypeString,
						Optional:     true,
						ValidateFunc: validation.StringInSlice([]string{"MODE_A", "MODE_B", ""}, false),
					},
				},
				"list_of_single_enum": {
					New: &schema.Schema{
						Type:        schema.TypeList,
						Optional:    true,
						Description: `Modes. Possible values: ["ONLY_MODE"]`,
						Elem: &schema.Schema{
							Type:         schema.TypeString,
							ValidateFunc: validation.StringInSlice([]string{"ONLY_MODE"}, false),
						},
					},
				},
				"forcenew_single_enum": {
					New: &schema.Schema{
						Type:         schema.TypeString,
						Optional:     true,
						ForceNew:     true,
						ValidateFunc: validation.StringInSlice([]string{"ONLY_MODE", ""}, false),
					},
				},
			},
		},
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, nil, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_example_resource"]
	if info == nil {
		t.Fatalf("expected google_example_resource in results")
	}

	if gotMod := info.Fields["required_single_enum"].Modify; gotMod.Status != StatusExempt || gotMod.ExemptCode != "single_value_enum" {
		t.Errorf("required_single_enum.Modify = %+v, want EXEMPT (single_value_enum)", gotMod)
	}
	if gotMod := info.Fields["default_single_enum"].Modify; gotMod.Status != StatusExempt || gotMod.ExemptCode != "single_value_enum" {
		t.Errorf("default_single_enum.Modify = %+v, want EXEMPT (single_value_enum)", gotMod)
	}
	if gotUnset := info.Fields["default_single_enum"].Unset; gotUnset.Status != StatusMissing {
		t.Errorf("default_single_enum.Unset = %+v, want MISSING", gotUnset)
	}
	if gotMod := info.Fields["optional_single_enum"].Modify; gotMod.Status != StatusMissing {
		t.Errorf("optional_single_enum.Modify = %+v, want MISSING (unset vs ONLY_MODE are distinct)", gotMod)
	}
	if gotMod := info.Fields["optional_computed_single_enum"].Modify; gotMod.Status != StatusMissing {
		t.Errorf("optional_computed_single_enum.Modify = %+v, want MISSING", gotMod)
	}
	if gotMulti := info.Fields["multi_enum"].Modify; gotMulti.Status != StatusMissing {
		t.Errorf("multi_enum.Modify = %+v, want MISSING", gotMulti)
	}
	if gotList := info.Fields["list_of_single_enum"].Modify; gotList.Status != StatusMissing {
		t.Errorf("list_of_single_enum.Modify = %+v, want MISSING", gotList)
	}
	if gotFN := info.Fields["forcenew_single_enum"].Modify; gotFN.Status != StatusExempt || gotFN.ExemptCode != "force_new" {
		t.Errorf("forcenew_single_enum.Modify = %+v, want EXEMPT (force_new)", gotFN)
	}

	// Verify that an in-place unset -> ONLY_MODE transition satisfies MODIFY on
	// optional 1-value enums (both plain Optional and Optional+Computed), while
	// NOT satisfying MODIFY on multi-value enums.
	tests := []*reader.Test{
		{
			Name: "TestAccExample_singleValueEnumLifecycle",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"required_single_enum": "\"ONLY_MODE\"",
								"default_single_enum":  "\"ONLY_MODE\"",
								"forcenew_single_enum": "\"ONLY_MODE\"",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"required_single_enum":          "\"ONLY_MODE\"",
								"optional_single_enum":          "\"ONLY_MODE\"",
								"optional_computed_single_enum": "\"ONLY_MODE\"",
								"multi_enum":                    "\"MODE_A\"",
								"list_of_single_enum":           "[\"ONLY_MODE\"]",
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_resource": {
							"primary": {
								"required_single_enum":          "\"ONLY_MODE\"",
								"optional_computed_single_enum": "\"ONLY_MODE\"",
							},
						},
					},
				},
			},
		},
	}

	gotAfter, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	afterInfo := gotAfter["google_example_resource"]
	if afterInfo == nil {
		t.Fatalf("expected multi_enum and list_of_single_enum MODIFY to remain MISSING")
	}
	wantIncomplete := []string{"list_of_single_enum", "multi_enum"}
	if diffStr := cmp.Diff(wantIncomplete, afterInfo.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	if gotMod := afterInfo.Fields["optional_single_enum"].Modify; gotMod.Status != StatusCovered || gotMod.CoveredBy != "TestAccExample_singleValueEnumLifecycle (step 1 -> 2)" {
		t.Errorf("optional_single_enum.Modify = %+v, want COVERED (step 1 -> 2)", gotMod)
	}
	if gotMod := afterInfo.Fields["optional_computed_single_enum"].Modify; gotMod.Status != StatusCovered || gotMod.CoveredBy != "TestAccExample_singleValueEnumLifecycle (step 1 -> 2)" {
		t.Errorf("optional_computed_single_enum.Modify = %+v, want COVERED (step 1 -> 2)", gotMod)
	}
}

func TestDetectExhaustiveTests_IncludeCovered(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_example_covered": {
			Fields: map[string]diff.FieldDiff{
				"description": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
			},
		},
		"google_example_output_only": {
			Fields: map[string]diff.FieldDiff{
				"uid": {
					New: &schema.Schema{Type: schema.TypeString, Computed: true},
				},
			},
		},
	}

	tests := []*reader.Test{
		{
			Name: "TestAccExampleCovered_update",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_example_covered": {
							"primary": {
								"description": `"initial"`,
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_covered": {
							"primary": {
								"description": `"updated"`,
							},
						},
					},
				},
				{
					reader.ResourceBlock: {
						"google_example_covered": {
							"primary": {},
						},
					},
				},
			},
		},
	}

	gotDefault, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotDefault) != 0 {
		t.Fatalf("expected empty default result when all target fields are covered, got %+v", gotDefault)
	}

	gotAll, err := DetectExhaustiveTests(schemaDiff, nil, tests, ExhaustiveOptions{IncludeCovered: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, hasOutputOnly := gotAll["google_example_output_only"]; hasOutputOnly {
		t.Errorf("expected resource with no configurable target fields to be omitted")
	}
	info, ok := gotAll["google_example_covered"]
	if !ok {
		t.Fatalf("expected google_example_covered to be returned when IncludeCovered is true")
	}
	if len(info.IncompleteFields) != 0 {
		t.Errorf("expected 0 IncompleteFields, got %v", info.IncompleteFields)
	}
	if info.SuggestedTestNote != "" {
		t.Errorf("expected empty SuggestedTestNote, got %q", info.SuggestedTestNote)
	}
	desc := info.Fields["description"]
	if desc.Set.Status != StatusCovered || desc.Modify.Status != StatusCovered || desc.Unset.Status != StatusCovered {
		t.Errorf("expected SET/MODIFY/UNSET all COVERED, got %+v", desc)
	}
}

func TestDetectExhaustiveMissingTests_EmptySingleItemBlock(t *testing.T) {
	emptyMax1 := func(opt, req, comp, forceNew bool) *schema.Schema {
		return &schema.Schema{
			Type:     schema.TypeList,
			Optional: opt,
			Required: req,
			Computed: comp,
			ForceNew: forceNew,
			MaxItems: 1,
			Elem:     &schema.Resource{Schema: map[string]*schema.Schema{}},
		}
	}
	computedOnlyMax1 := func(opt, req bool) *schema.Schema {
		return &schema.Schema{
			Type:     schema.TypeList,
			Optional: opt,
			Required: req,
			MaxItems: 1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"server_id": {Type: schema.TypeString, Computed: true},
				},
			},
		}
	}
	emptyUnlimited := func(opt, req bool) *schema.Schema {
		return &schema.Schema{
			Type:     schema.TypeList,
			Optional: opt,
			Required: req,
			Elem:     &schema.Resource{Schema: map[string]*schema.Schema{}},
		}
	}

	t.Run("initial modify status and exemptions", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_example_resource": {
				Fields: map[string]diff.FieldDiff{
					"required_empty_block": {
						New: emptyMax1(false, true, false, false),
					},
					"required_computed_only_empty_block": {
						New: computedOnlyMax1(false, true),
					},
					"optional_empty_block": {
						New: emptyMax1(true, false, false, false),
					},
					"opt_computed_empty_block": {
						New: emptyMax1(true, false, true, false),
					},
					"computed_only_empty_block": {
						New: computedOnlyMax1(true, false),
					},
					"forcenew_empty_block": {
						New: emptyMax1(true, false, false, true),
					},
					"unlimited_empty_block": {
						New: emptyUnlimited(true, false),
					},
					"required_unlimited_empty_block": {
						New: emptyUnlimited(false, true),
					},
					"required_non_empty_block": {
						New: &schema.Schema{
							Type:     schema.TypeList,
							Required: true,
							MaxItems: 1,
							Elem:     &schema.Resource{},
						},
					},
					"required_non_empty_block.child": {
						New: &schema.Schema{Type: schema.TypeString, Optional: true},
					},
					"parent": {
						New: &schema.Schema{
							Type:     schema.TypeList,
							Optional: true,
							MaxItems: 1,
							Elem:     &schema.Resource{},
						},
					},
					"parent.required_nested_empty_block": {
						New: emptyMax1(false, true, false, false),
					},
				},
			},
		}

		got, err := DetectExhaustiveMissingTests(schemaDiff, nil, nil, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := got["google_example_resource"]
		if info == nil {
			t.Fatalf("expected google_example_resource in results")
		}

		assertExempt := func(name string, tr TransitionResult, wantCode string) {
			t.Helper()
			if tr.Status != StatusExempt || tr.ExemptCode != wantCode {
				t.Errorf("%s = %+v, want EXEMPT (%s)", name, tr, wantCode)
			}
		}
		assertMissing := func(name string, tr TransitionResult) {
			t.Helper()
			if tr.Status != StatusMissing {
				t.Errorf("%s = %+v, want MISSING", name, tr)
			}
		}

		assertExempt("required_empty_block.Modify", info.Fields["required_empty_block"].Modify, "empty_block")
		assertExempt("required_empty_block.Unset", info.Fields["required_empty_block"].Unset, "required")
		assertExempt("required_computed_only_empty_block.Modify", info.Fields["required_computed_only_empty_block"].Modify, "empty_block")
		assertExempt("parent.required_nested_empty_block.Modify", info.Fields["parent.required_nested_empty_block"].Modify, "empty_block")
		assertExempt("parent.required_nested_empty_block.Unset", info.Fields["parent.required_nested_empty_block"].Unset, "required_in_parent")
		assertExempt("forcenew_empty_block.Modify", info.Fields["forcenew_empty_block"].Modify, "force_new")

		assertMissing("optional_empty_block.Modify", info.Fields["optional_empty_block"].Modify)
		assertMissing("opt_computed_empty_block.Modify", info.Fields["opt_computed_empty_block"].Modify)
		assertExempt("opt_computed_empty_block.Unset", info.Fields["opt_computed_empty_block"].Unset, "optional_computed")
		assertMissing("computed_only_empty_block.Modify", info.Fields["computed_only_empty_block"].Modify)
		assertMissing("unlimited_empty_block.Modify", info.Fields["unlimited_empty_block"].Modify)
		assertMissing("required_unlimited_empty_block.Modify", info.Fields["required_unlimited_empty_block"].Modify)
		assertMissing("required_non_empty_block.Modify", info.Fields["required_non_empty_block"].Modify)
	})

	t.Run("nested optional empty block SET -> UNSET vs SET -> UNSET -> re-SET", func(t *testing.T) {
		// Mirrors google_pubsub_subscription.push_config.pubsub_wrapper.
		pushConfigSchema := &schema.Schema{
			Type:     schema.TypeList,
			Optional: true,
			MaxItems: 1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"push_endpoint":  {Type: schema.TypeString, Required: true},
					"pubsub_wrapper": emptyMax1(true, false, false, false),
				},
			},
		}
		schemaDiff := diff.SchemaDiff{
			"google_pubsub_subscription": {
				FlattenedSchema: diff.FlattenedSchemaRaw{
					New: map[string]*schema.Schema{
						"name":                       {Type: schema.TypeString, Required: true, ForceNew: true},
						"push_config":                pushConfigSchema,
						"push_config.push_endpoint":  {Type: schema.TypeString, Required: true},
						"push_config.pubsub_wrapper": emptyMax1(true, false, false, false),
					},
				},
				Fields: map[string]diff.FieldDiff{
					"push_config.pubsub_wrapper": {
						New: emptyMax1(true, false, false, false),
					},
				},
			},
		}

		updatePlanCheck := reader.StepPlanChecks{
			ResourceActions: map[string]string{"google_pubsub_subscription.example": "ResourceActionUpdate"},
		}
		stepWithWrapper := reader.Step{
			reader.ResourceBlock: {
				"google_pubsub_subscription": {
					"example": {
						"name":                       `"sub"`,
						"push_config.push_endpoint":  `"https://example.com/push"`,
						"push_config.pubsub_wrapper": "{}",
					},
				},
			},
		}
		stepWithoutWrapper := reader.Step{
			reader.ResourceBlock: {
				"google_pubsub_subscription": {
					"example": {
						"name":                      `"sub"`,
						"push_config.push_endpoint": `"https://example.com/push"`,
					},
				},
			},
		}
		stepWithoutParent := reader.Step{
			reader.ResourceBlock: {
				"google_pubsub_subscription": {
					"example": {
						"name": `"sub"`,
					},
				},
			},
		}

		// Case 1: SET -> UNSET only still leaves MODIFY missing.
		setUnsetOnly := []*reader.Test{
			{
				Name:       "TestAccPubsubSubscription_pubsubWrapper",
				Steps:      []reader.Step{stepWithWrapper, stepWithoutWrapper},
				PlanChecks: []reader.StepPlanChecks{{}, updatePlanCheck},
			},
		}
		gotSetUnset, err := DetectExhaustiveMissingTests(schemaDiff, nil, setUnsetOnly, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := gotSetUnset["google_pubsub_subscription"]
		if info == nil {
			t.Fatalf("expected push_config.pubsub_wrapper MODIFY to remain MISSING after SET -> UNSET only")
		}
		st := info.Fields["push_config.pubsub_wrapper"]
		if st.Set.Status != StatusCovered || st.Unset.Status != StatusCovered || st.Modify.Status != StatusMissing {
			t.Errorf("SET -> UNSET status = (Set:%+v, Modify:%+v, Unset:%+v), want Set/Unset COVERED and Modify MISSING", st.Set, st.Modify, st.Unset)
		}

		// Case 2: SET -> UNSET -> re-SET with ResourceActionUpdate covers SET, UNSET, and MODIFY.
		fullLifecycle := []*reader.Test{
			{
				Name:       "TestAccPubsubSubscription_pubsubWrapper",
				Steps:      []reader.Step{stepWithWrapper, stepWithoutWrapper, stepWithWrapper},
				PlanChecks: []reader.StepPlanChecks{{}, updatePlanCheck, updatePlanCheck},
			},
		}
		gotFull, err := DetectExhaustiveMissingTests(schemaDiff, nil, fullLifecycle, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotFull) != 0 {
			t.Errorf("expected push_config.pubsub_wrapper to be fully covered by SET -> UNSET -> re-SET, got:\n%s", FormatExhaustiveMarkdown(gotFull))
		}

		// Case 3: Missing ResourceActionUpdate plancheck on step 2 -> 3 skips MODIFY and surfaces it.
		unverifiedReSet := []*reader.Test{
			{
				Name:       "TestAccPubsubSubscription_pubsubWrapper",
				Steps:      []reader.Step{stepWithWrapper, stepWithoutWrapper, stepWithWrapper},
				PlanChecks: []reader.StepPlanChecks{{}, updatePlanCheck, {}},
			},
		}
		gotUnverified, err := DetectExhaustiveMissingTests(schemaDiff, nil, unverifiedReSet, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		unverifiedInfo := gotUnverified["google_pubsub_subscription"]
		if unverifiedInfo == nil || unverifiedInfo.Fields["push_config.pubsub_wrapper"].Modify.Status != StatusMissing {
			t.Fatalf("expected MODIFY to remain MISSING without ResourceActionUpdate on step 3, got %+v", unverifiedInfo)
		}
		wantSkipped := []string{
			"TestAccPubsubSubscription_pubsubWrapper (step 2 -> 3: missing plancheck.ResourceActionUpdate on google_pubsub_subscription.example)",
		}
		if diffStr := cmp.Diff(wantSkipped, unverifiedInfo.SkippedUpdateSteps); diffStr != "" {
			t.Errorf("SkippedUpdateSteps mismatch (-want +got):\n%s", diffStr)
		}

		// Case 4: Adding multi-child parent from scratch (no push_config -> push_config with pubsub_wrapper)
		// must NOT satisfy MODIFY for push_config.pubsub_wrapper.
		parentAddedFromScratch := []*reader.Test{
			{
				Name:       "TestAccPubsubSubscription_parentAdded",
				Steps:      []reader.Step{stepWithoutParent, stepWithWrapper, stepWithoutWrapper},
				PlanChecks: []reader.StepPlanChecks{{}, updatePlanCheck, updatePlanCheck},
			},
		}
		gotFromScratch, err := DetectExhaustiveMissingTests(schemaDiff, nil, parentAddedFromScratch, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		fromScratchInfo := gotFromScratch["google_pubsub_subscription"]
		if fromScratchInfo == nil || fromScratchInfo.Fields["push_config.pubsub_wrapper"].Modify.Status != StatusMissing {
			t.Errorf("expected MODIFY to remain MISSING when multi-child parent was absent in prev step, got %+v", fromScratchInfo)
		}
	})

	t.Run("non-empty and unlimited blocks do not get absent -> present MODIFY", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_example_resource": {
				Fields: map[string]diff.FieldDiff{
					"required_empty_block": {
						New: emptyMax1(false, true, false, false),
					},
					"opt_computed_empty_block": {
						New: emptyMax1(true, false, true, false),
					},
					"computed_only_empty_block": {
						New: computedOnlyMax1(true, false),
					},
					"unlimited_empty_block": {
						New: emptyUnlimited(true, false),
					},
					"non_empty_block": {
						New: &schema.Schema{
							Type:     schema.TypeList,
							Optional: true,
							MaxItems: 1,
							Elem:     &schema.Resource{},
						},
					},
					"non_empty_block.opt_child": {
						New: &schema.Schema{Type: schema.TypeString, Optional: true},
					},
				},
			},
		}

		tests := []*reader.Test{
			{
				Name: "TestAccExample_emptyBlockBoundaries",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_example_resource": {
								"primary": {
									"required_empty_block": "{}",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_resource": {
								"primary": {
									"required_empty_block":      "{}",
									"opt_computed_empty_block":  "{}",
									"computed_only_empty_block": "{}",
									"unlimited_empty_block":     "{}",
									"non_empty_block.opt_child": `"v1"`,
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_resource": {
								"primary": {
									"required_empty_block":     "{}",
									"opt_computed_empty_block": "{}",
								},
							},
						},
					},
				},
			},
		}

		got, err := DetectExhaustiveMissingTests(schemaDiff, nil, tests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := got["google_example_resource"]
		if info == nil {
			t.Fatalf("expected unlimited_empty_block and non_empty_block to remain incomplete")
		}
		wantIncomplete := []string{"non_empty_block", "non_empty_block.opt_child", "unlimited_empty_block"}
		if diffStr := cmp.Diff(wantIncomplete, info.IncompleteFields); diffStr != "" {
			t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
		}
		if gotMod := info.Fields["opt_computed_empty_block"].Modify; gotMod.Status != StatusCovered || gotMod.CoveredBy != "TestAccExample_emptyBlockBoundaries (step 1 -> 2)" {
			t.Errorf("opt_computed_empty_block.Modify = %+v, want COVERED (step 1 -> 2)", gotMod)
		}
		if gotMod := info.Fields["computed_only_empty_block"].Modify; gotMod.Status != StatusCovered || gotMod.CoveredBy != "TestAccExample_emptyBlockBoundaries (step 1 -> 2)" {
			t.Errorf("computed_only_empty_block.Modify = %+v, want COVERED (step 1 -> 2)", gotMod)
		}
		if gotMod := info.Fields["unlimited_empty_block"].Modify; gotMod.Status != StatusMissing {
			t.Errorf("unlimited_empty_block.Modify = %+v, want MISSING", gotMod)
		}
		if gotMod := info.Fields["non_empty_block"].Modify; gotMod.Status != StatusMissing {
			t.Errorf("non_empty_block.Modify = %+v, want MISSING", gotMod)
		}
	})
}

func boolTest(name, res string, steps ...reader.Block) *reader.Test {
	out := make([]reader.Step, len(steps))
	for i, blk := range steps {
		out[i] = reader.Step{reader.ResourceBlock: {res: {"primary": blk}}}
	}
	return &reader.Test{Name: name, Steps: out}
}

func parseHCLTestFile(t *testing.T, extraImports, body string) []*reader.Test {
	t.Helper()
	src := "package service_test\n\nimport (\n\t\"testing\"\n" + extraImports +
		"\t\"github.com/hashicorp/terraform-plugin-testing/helper/resource\"\n" +
		"\t\"github.com/hashicorp/terraform-plugin-testing/plancheck\"\n" +
		"\t\"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest\"\n)\n\n" + body
	f := filepath.Join(t.TempDir(), "bool_test.go")
	if err := os.WriteFile(f, []byte(src), 0o600); err != nil {
		t.Fatalf("write temp test file: %v", err)
	}
	tests, errs := reader.ReadTestFiles([]string{f})
	if len(errs) > 0 {
		t.Fatalf("ReadTestFiles errors: %v", errs)
	}
	return tests
}

func TestDetectExhaustiveMissingTests_BoolSetAndModify(t *testing.T) {
	const res = "google_example_bool"
	flagTest := func(name string, vals ...string) *reader.Test {
		steps := make([]reader.Block, len(vals))
		for i, v := range vals {
			steps[i] = reader.Block{}
			if v != "" {
				steps[i]["flag"] = v
			}
		}
		return boolTest(name, res, steps...)
	}
	missingBothDirs := TransitionResult{Status: StatusMissing, MissingDetail: "missing true -> false, false -> true"}

	for _, tc := range []struct {
		name         string
		fieldSchema  *schema.Schema
		tests        []*reader.Test
		wantSet      TransitionResult
		wantModify   TransitionResult
		wantComplete bool
		wantMD       string
		wantNote     string
	}{
		{
			name:       "no tests",
			wantSet:    TransitionResult{Status: StatusMissing, MissingDetail: "missing true, false"},
			wantModify: missingBothDirs,
			wantMD:     "| `flag` | Leaf | MISSING (missing true, false) | MISSING (missing true -> false, false -> true) |",
			wantNote:   "- flag: missing SET (missing true, false), MODIFY (missing true -> false, false -> true), UNSET",
		},
		{
			name:        "true and null with Default false",
			fieldSchema: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: false},
			tests:       []*reader.Test{flagTest("T", "true", "null")},
			wantSet:     TransitionResult{Status: StatusMissing, CoveredBy: "true: T (step 1)", MissingDetail: "missing false"},
			wantModify:  missingBothDirs,
			wantMD:      "MISSING (missing false; true: T (step 1))",
			wantNote:    "- flag: missing SET (missing false), MODIFY (missing true -> false, false -> true)",
		},
		{
			name:        "false and omitted with Default true",
			fieldSchema: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: true},
			tests:       []*reader.Test{flagTest("T", "false", "")},
			wantSet:     TransitionResult{Status: StatusMissing, CoveredBy: "false: T (step 1)", MissingDetail: "missing true"},
			wantModify:  missingBothDirs,
		},
		{
			name:        "true to false only rejects unset to true",
			fieldSchema: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: false},
			tests:       []*reader.Test{flagTest("T", "", "true", "false", "null")},
			wantSet:     TransitionResult{Status: StatusCovered, CoveredBy: "true: T (step 2); false: T (step 3)"},
			wantModify:  TransitionResult{Status: StatusMissing, CoveredBy: "true -> false: T (step 2 -> 3)", MissingDetail: "missing false -> true"},
			wantMD:      "MISSING (missing false -> true; true -> false: T (step 2 -> 3))",
			wantNote:    "- flag: missing MODIFY (missing false -> true)",
		},
		{
			name:       "false to true only",
			tests:      []*reader.Test{flagTest("T", "false", "true", "")},
			wantSet:    TransitionResult{Status: StatusCovered, CoveredBy: "true: T (step 2); false: T (step 1)"},
			wantModify: TransitionResult{Status: StatusMissing, CoveredBy: "false -> true: T (step 1 -> 2)", MissingDetail: "missing true -> false"},
		},
		{
			name:       "quoted normalization for SET and no-op for MODIFY",
			tests:      []*reader.Test{flagTest("T1", `"true"`, "true"), flagTest("T2", `"false"`, "false")},
			wantSet:    TransitionResult{Status: StatusCovered, CoveredBy: "true: T1 (step 1); false: T2 (step 1)"},
			wantModify: missingBothDirs,
		},
		{
			name:         "both directions in one test",
			tests:        []*reader.Test{flagTest("T", "true", "false", "true", "null")},
			wantSet:      TransitionResult{Status: StatusCovered, CoveredBy: "true: T (step 1); false: T (step 2)"},
			wantModify:   TransitionResult{Status: StatusCovered, CoveredBy: "true -> false: T (step 1 -> 2); false -> true: T (step 2 -> 3)"},
			wantComplete: true,
		},
		{
			name:         "both directions split across tests",
			tests:        []*reader.Test{flagTest("T1", "true", "false", ""), flagTest("T2", "false", "true")},
			wantSet:      TransitionResult{Status: StatusCovered, CoveredBy: "true: T1 (step 1); false: T1 (step 2)"},
			wantModify:   TransitionResult{Status: StatusCovered, CoveredBy: "true -> false: T1 (step 1 -> 2); false -> true: T2 (step 1 -> 2)"},
			wantComplete: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := tc.fieldSchema
			if fs == nil {
				fs = &schema.Schema{Type: schema.TypeBool, Optional: true}
			}
			sd := diff.SchemaDiff{res: {Fields: map[string]diff.FieldDiff{"flag": {New: fs}}}}
			got, err := DetectExhaustiveTests(sd, nil, tc.tests, ExhaustiveOptions{IncludeCovered: true})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			info := got[res]
			st := info.Fields["flag"]
			if d := cmp.Diff(tc.wantSet, st.Set); d != "" {
				t.Errorf("Set mismatch (-want +got):\n%s", d)
			}
			if d := cmp.Diff(tc.wantModify, st.Modify); d != "" {
				t.Errorf("Modify mismatch (-want +got):\n%s", d)
			}
			if gotComplete := len(info.IncompleteFields) == 0; gotComplete != tc.wantComplete {
				t.Errorf("complete = %v (incomplete=%v), want %v", gotComplete, info.IncompleteFields, tc.wantComplete)
			}
			if tc.wantMD != "" {
				if md := FormatExhaustiveMarkdown(got); !strings.Contains(md, tc.wantMD) {
					t.Errorf("markdown missing %q:\n%s", tc.wantMD, md)
				}
			}
			if tc.wantNote != "" && !strings.Contains(info.SuggestedTestNote, tc.wantNote) {
				t.Errorf("SuggestedTestNote missing %q:\n%s", tc.wantNote, info.SuggestedTestNote)
			}
		})
	}
}

func TestDetectExhaustiveMissingTests_BoolForceNewAndImmutability(t *testing.T) {
	dummyCRUD := func(*schema.ResourceData, interface{}) error { return nil }

	for _, tc := range []struct {
		name, res, firstVal, secondVal, wantMissing, wantExempt string
		rm                                                      map[string]*schema.Resource
		field                                                   *schema.Schema
	}{
		{
			name: "ForceNew bool", res: "google_fn_bool", firstVal: "true", secondVal: "false",
			wantMissing: "missing false", wantExempt: "force_new",
			field: &schema.Schema{Type: schema.TypeBool, Optional: true, ForceNew: true},
		},
		{
			name: "non-updatable resource", res: "google_immutable_bool", firstVal: "false", secondVal: "true",
			wantMissing: "missing true", wantExempt: "resource_not_updatable",
			rm:    map[string]*schema.Resource{"google_immutable_bool": {Create: dummyCRUD, Read: dummyCRUD, Delete: dummyCRUD}},
			field: &schema.Schema{Type: schema.TypeBool, Optional: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd := diff.SchemaDiff{tc.res: {Fields: map[string]diff.FieldDiff{"flag": {New: tc.field}}}}
			tests := []*reader.Test{boolTest("T_omit", tc.res, reader.Block{}), boolTest("T_first", tc.res, reader.Block{"flag": tc.firstVal})}
			got, err := DetectExhaustiveMissingTests(sd, tc.rm, tests, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			st := got[tc.res].Fields["flag"]
			if st.Set.Status != StatusMissing || st.Set.MissingDetail != tc.wantMissing ||
				st.Modify.ExemptCode != tc.wantExempt || st.Unset.Status != StatusCovered {
				t.Errorf("flag = %+v, want SET(%s), MODIFY exempt(%s), UNSET covered", st, tc.wantMissing, tc.wantExempt)
			}
			got, err = DetectExhaustiveMissingTests(sd, tc.rm, append(tests, boolTest("T_second", tc.res, reader.Block{"flag": tc.secondVal})), false)
			if err != nil || len(got) != 0 {
				t.Fatalf("with second state: err=%v, incomplete=%s", err, FormatExhaustiveMarkdown(got))
			}
		})
	}

	t.Run("parent ForceNew without leaf ForceNew does not exempt child MODIFY or grant omission UNSET", func(t *testing.T) {
		// In SDKv2, ForceNew on a parent TypeList/TypeSet block only forces replacement
		// on count changes, not leaf edits; child bools without leaf ForceNew must still
		// require MODIFY and in-place UNSET.
		const res = "google_parent_fn_bool"
		child := &schema.Schema{Type: schema.TypeBool, Optional: true}
		sd := diff.SchemaDiff{res: {
			FlattenedSchema: diff.FlattenedSchemaRaw{New: map[string]*schema.Schema{
				"fn_block":      {Type: schema.TypeList, Optional: true, ForceNew: true, MaxItems: 1, Elem: &schema.Resource{}},
				"fn_block.name": {Type: schema.TypeString, Required: true, ForceNew: true},
				"fn_block.flag": child,
			}},
			Fields: map[string]diff.FieldDiff{"fn_block.flag": {New: child}},
		}}
		tests := []*reader.Test{
			boolTest("T_omit", res, reader.Block{"fn_block.name": `"a"`}),
			boolTest("T_true", res, reader.Block{"fn_block.name": `"a"`, "fn_block.flag": "true"}),
			boolTest("T_false", res, reader.Block{"fn_block.name": `"a"`, "fn_block.flag": "false"}),
		}
		got, err := DetectExhaustiveMissingTests(sd, nil, tests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		st := got[res].Fields["fn_block.flag"]
		if st.Set.Status != StatusCovered ||
			st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" ||
			st.Unset.Status != StatusMissing {
			t.Errorf("fn_block.flag = %+v, want SET covered, MODIFY missing both directions, UNSET missing", st)
		}
	})
}

func TestDetectExhaustiveMissingTests_BoolParsingAndSkippedUpdatesEndToEnd(t *testing.T) {
	const res = "google_bool_e2e"
	optBool := &schema.Schema{Type: schema.TypeBool, Optional: true}
	sd := diff.SchemaDiff{res: {Fields: map[string]diff.FieldDiff{
		"quoted_flag": {New: optBool}, "dynamic_flag": {New: optBool},
		"sprintf_flag": {New: optBool}, "plancheck_flag": {New: optBool},
	}}}

	body := `func TestAccBoolE2e_main(t *testing.T) {
	ctx := map[string]interface{}{"dynamic_flag": acctest.RandString(t, 4), "quoted_flag": "true"}
	acctest.VcrTest(t, resource.TestCase{Steps: []resource.TestStep{
		{Config: testAccBoolE2e_nprintf(ctx) + testAccBoolE2e_sprintf(false)},
		{
			// quoted "true" -> unquoted true is NOT a MODIFY; plancheck_flag covers true -> false.
			Config: "resource \"google_bool_e2e\" \"primary\" {\n  quoted_flag = true\n  dynamic_flag = local.flag\n  plancheck_flag = false\n}\n",
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("google_bool_e2e.primary", plancheck.ResourceActionUpdate),
			}},
		},
		// Unverified false -> true (plancheck_flag) and true -> "false" (quoted_flag) both surface in SkippedUpdateSteps.
		{Config: "resource \"google_bool_e2e\" \"primary\" {\n  quoted_flag = true\n  dynamic_flag = var.some_bool\n  plancheck_flag = true\n}\n"},
		{Config: "resource \"google_bool_e2e\" \"primary\" {\n  quoted_flag = \"false\"\n  dynamic_flag = var.some_bool\n  plancheck_flag = true\n}\n"},
	}})
}
func TestAccBoolE2e_unverifiedT2F(t *testing.T) {
	// Unverified true -> false must NOT surface in SkippedUpdateSteps since main step 1 -> 2 already verified it.
	acctest.VcrTest(t, resource.TestCase{Steps: []resource.TestStep{
		{Config: "resource \"google_bool_e2e\" \"primary\" {\n  plancheck_flag = true\n}\n"},
		{Config: "resource \"google_bool_e2e\" \"primary\" {\n  plancheck_flag = false\n}\n"},
	}})
}
func testAccBoolE2e_nprintf(ctx map[string]interface{}) string {
	return acctest.Nprintf("resource \"google_bool_e2e\" \"primary\" {\n  quoted_flag = \"%{quoted_flag}\"\n  dynamic_flag = %{dynamic_flag}\n  plancheck_flag = true\n}\n", ctx)
}
func testAccBoolE2e_sprintf(flag bool) string {
	return fmt.Sprintf("resource \"google_bool_e2e\" \"secondary\" {\n  sprintf_flag = %t\n}\n", flag)
}
`
	got, err := DetectExhaustiveMissingTests(sd, nil, parseHCLTestFile(t, "\t\"fmt\"\n", body), false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got[res]
	for _, fp := range []string{"dynamic_flag", "sprintf_flag"} {
		if st := info.Fields[fp].Set; st.Status != StatusMissing || st.MissingDetail != "missing true, false" {
			t.Errorf("%s.Set = %+v, want MISSING (missing true, false)", fp, st)
		}
	}
	if st := info.Fields["quoted_flag"]; st.Set.Status != StatusCovered ||
		st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
		t.Errorf("quoted_flag = %+v, want SET covered and MODIFY missing both directions", st)
	}
	if st := info.Fields["plancheck_flag"]; st.Set.Status != StatusCovered ||
		st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing false -> true" {
		t.Errorf("plancheck_flag = %+v, want SET covered and MODIFY missing false -> true", st)
	}
	wantSkipped := []string{
		"TestAccBoolE2e_main (step 2 -> 3: missing plancheck.ResourceActionUpdate on google_bool_e2e.primary)",
		"TestAccBoolE2e_main (step 3 -> 4: missing plancheck.ResourceActionUpdate on google_bool_e2e.primary)",
	}
	if d := cmp.Diff(wantSkipped, info.SkippedUpdateSteps); d != "" {
		t.Errorf("SkippedUpdateSteps mismatch (-want +got):\n%s", d)
	}
}

func TestDetectExhaustiveMissingTests_BoolRepeatedBlocksEndToEnd(t *testing.T) {
	const res = "google_repeated_bool"
	sd := diff.SchemaDiff{res: {Fields: map[string]diff.FieldDiff{
		"items":         {New: &schema.Schema{Type: schema.TypeList, Optional: true, Elem: &schema.Resource{}}},
		"items.name":    {New: &schema.Schema{Type: schema.TypeString, Optional: true}},
		"items.enabled": {New: &schema.Schema{Type: schema.TypeBool, Optional: true}},
	}}}
	parseSteps := func(t *testing.T, steps [2][]string) []*reader.Test {
		t.Helper()
		var b strings.Builder
		b.WriteString("func TestAccRepeated(t *testing.T) {\n\tacctest.VcrTest(t, resource.TestCase{Steps: []resource.TestStep{\n")
		for i, blocks := range steps {
			b.WriteString("\t\t{Config: `resource \"" + res + "\" \"primary\" {\n")
			for _, blk := range blocks {
				b.WriteString("  items {\n    " + blk + "\n  }\n")
			}
			b.WriteString("}\n`")
			if i > 0 {
				b.WriteString(`, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("` + res + `.primary", plancheck.ResourceActionUpdate)}}`)
			}
			b.WriteString("},\n")
		}
		b.WriteString("\t}})\n}\n")
		return parseHCLTestFile(t, "", b.String())
	}
	missingBothDirs := TransitionResult{Status: StatusMissing, MissingDetail: "missing true -> false, false -> true"}

	for _, tc := range []struct {
		name       string
		steps      [2][]string
		wantModify TransitionResult
	}{
		{"omitted block 0 does not shift index 1", [2][]string{{`name = "a"`, "name = \"b\"\nenabled = true"}, {"name = \"a\"\nenabled = false", "name = \"b\"\nenabled = true"}}, missingBothDirs},
		{"swapped omission across blocks", [2][]string{{"enabled = true", `name = "b"`}, {`name = "a"`, "enabled = false"}}, missingBothDirs},
		{"append without element toggle", [2][]string{{"enabled = true"}, {"enabled = true", "enabled = false"}}, missingBothDirs},
		{"toggle index 0 while appending index 1", [2][]string{{"enabled = true"}, {"enabled = false", "enabled = true"}}, TransitionResult{Status: StatusMissing, CoveredBy: "true -> false: TestAccRepeated (step 1 -> 2)", MissingDetail: "missing false -> true"}},
		{"paired index toggle covers both directions", [2][]string{{"enabled = true", "enabled = false"}, {"enabled = false", "enabled = true"}}, TransitionResult{Status: StatusCovered, CoveredBy: "true -> false: TestAccRepeated (step 1 -> 2); false -> true: TestAccRepeated (step 1 -> 2)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DetectExhaustiveTests(sd, nil, parseSteps(t, tc.steps), ExhaustiveOptions{IncludeCovered: true})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			st := got[res].Fields["items.enabled"]
			if st.Set.Status != StatusCovered {
				t.Errorf("items.enabled.Set = %+v, want COVERED", st.Set)
			}
			if d := cmp.Diff(tc.wantModify, st.Modify); d != "" {
				t.Errorf("items.enabled.Modify mismatch (-want +got):\n%s", d)
			}
		})
	}
}

func TestDetectExhaustiveMissingTests_ImmutableRootLabels(t *testing.T) {
	dummyCRUD := func(d *schema.ResourceData, meta interface{}) error { return nil }

	t.Run("immutable resource adding root labels with ForceNew effective_labels", func(t *testing.T) {
		const resName = "google_immutable_labeled"
		resourceMap := map[string]*schema.Resource{
			resName: {
				Create: dummyCRUD,
				Read:   dummyCRUD,
				Update: dummyCRUD, // MMv1 stub Update for deletion_policy/labels/terraform_labels
				Delete: dummyCRUD,
			},
		}
		schemaDiff := diff.SchemaDiff{
			resName: {
				FlattenedSchema: diff.FlattenedSchemaRaw{
					New: map[string]*schema.Schema{
						"name":             {Type: schema.TypeString, Required: true, ForceNew: true},
						"deletion_policy":  {Type: schema.TypeString, Optional: true, Computed: true},
						"labels":           {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
						"terraform_labels": {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
						"effective_labels": {Type: schema.TypeMap, Computed: true, ForceNew: true, Elem: &schema.Schema{Type: schema.TypeString}},
					},
				},
				Fields: map[string]diff.FieldDiff{
					"labels":           {New: &schema.Schema{Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}}},
					"terraform_labels": {New: &schema.Schema{Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}}},
					"effective_labels": {New: &schema.Schema{Type: schema.TypeMap, Computed: true, ForceNew: true, Elem: &schema.Schema{Type: schema.TypeString}}},
				},
			},
		}

		// Covered by SET in _full and omission UNSET in _basic (no ResourceActionUpdate possible).
		coveredTests := []*reader.Test{
			{
				Name: "TestAccImmutableLabeled_full",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							resName: {
								"primary": {
									"name":   `"n1"`,
									"labels": `{"k": "v"}`,
								},
							},
						},
					},
				},
			},
			{
				Name: "TestAccImmutableLabeled_basic",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							resName: {
								"primary": {
									"name": `"n1"`,
								},
							},
						},
					},
				},
			},
		}

		got, err := DetectExhaustiveTests(schemaDiff, resourceMap, coveredTests, ExhaustiveOptions{IncludeCovered: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := got[resName]
		if info == nil {
			t.Fatalf("expected resource info for %s", resName)
		}
		if len(info.IncompleteFields) != 0 {
			t.Errorf("expected no incomplete fields, got %v:\n%s", info.IncompleteFields, FormatExhaustiveMarkdown(got))
		}
		st := info.Fields["labels"]
		if st.Set.Status != StatusCovered {
			t.Errorf("labels.Set = %+v, want COVERED", st.Set)
		}
		if st.Modify.Status != StatusExempt || st.Modify.ExemptCode != "resource_not_updatable" {
			t.Errorf("labels.Modify = %+v, want EXEMPT (resource_not_updatable)", st.Modify)
		}
		if st.Unset.Status != StatusCovered || st.Unset.UnsetMode != UnsetModeOmitted {
			t.Errorf("labels.Unset = %+v, want COVERED (omitted)", st.Unset)
		}

		// Without any test omitting labels, UNSET must still be reported MISSING.
		missingUnset, err := DetectExhaustiveMissingTests(schemaDiff, resourceMap, coveredTests[:1], false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if missingInfo := missingUnset[resName]; missingInfo == nil ||
			missingInfo.Fields["labels"].Unset.Status != StatusMissing ||
			missingInfo.Fields["labels"].Modify.Status != StatusExempt {
			t.Errorf("expected labels UNSET=MISSING and MODIFY=EXEMPT when labels is never omitted, got %+v", missingInfo)
		}
	})

	t.Run("updatable resource with immutable root labels", func(t *testing.T) {
		const resName = "google_updatable_immutable_labels"
		resourceMap := map[string]*schema.Resource{
			resName: {
				Create: dummyCRUD,
				Read:   dummyCRUD,
				Update: dummyCRUD,
				Delete: dummyCRUD,
			},
		}
		schemaDiff := diff.SchemaDiff{
			resName: {
				FlattenedSchema: diff.FlattenedSchemaRaw{
					New: map[string]*schema.Schema{
						"name":             {Type: schema.TypeString, Required: true, ForceNew: true},
						"description":      {Type: schema.TypeString, Optional: true},
						"labels":           {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
						"effective_labels": {Type: schema.TypeMap, Computed: true, ForceNew: true, Elem: &schema.Schema{Type: schema.TypeString}},
					},
				},
				Fields: map[string]diff.FieldDiff{
					"description":      {New: &schema.Schema{Type: schema.TypeString, Optional: true}},
					"labels":           {New: &schema.Schema{Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}}},
					"effective_labels": {New: &schema.Schema{Type: schema.TypeMap, Computed: true, ForceNew: true, Elem: &schema.Schema{Type: schema.TypeString}}},
				},
			},
		}

		tests := []*reader.Test{
			{
				Name: "TestAccUpdatableImmutableLabels_update",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							resName: {
								"primary": {
									"name":        `"n1"`,
									"description": `"d1"`,
									"labels":      `{"k": "v"}`,
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							resName: {
								"primary": {
									"name":        `"n1"`,
									"description": `"d2"`,
									"labels":      `{"k": "v"}`,
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							resName: {
								"primary": {
									"name":   `"n1"`,
									"labels": `{"k": "v"}`,
								},
							},
						},
					},
				},
				PlanChecks: []reader.StepPlanChecks{
					{},
					{ResourceActions: map[string]string{resName + ".primary": "ResourceActionUpdate"}},
					{ResourceActions: map[string]string{resName + ".primary": "ResourceActionUpdate"}},
				},
			},
			{
				Name: "TestAccUpdatableImmutableLabels_basic",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							resName: {
								"primary": {
									"name": `"n1"`,
								},
							},
						},
					},
				},
			},
		}

		got, err := DetectExhaustiveTests(schemaDiff, resourceMap, tests, ExhaustiveOptions{IncludeCovered: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := got[resName]
		if info == nil || len(info.IncompleteFields) != 0 {
			t.Fatalf("expected all fields covered, got:\n%s", FormatExhaustiveMarkdown(got))
		}
		if st := info.Fields["labels"]; st.Modify.Status != StatusExempt || st.Modify.ExemptCode != "force_new" || st.Unset.Status != StatusCovered {
			t.Errorf("labels = %+v, want MODIFY=EXEMPT(force_new) and UNSET=COVERED", st)
		}
		if st := info.Fields["description"]; st.Modify.Status != StatusCovered || st.Unset.Status != StatusCovered {
			t.Errorf("description = %+v, want MODIFY=COVERED and UNSET=COVERED", st)
		}
	})

	t.Run("updatable resource with mutable root labels still requires in-place MODIFY and UNSET", func(t *testing.T) {
		const resName = "google_updatable_mutable_labels"
		resourceMap := map[string]*schema.Resource{
			resName: {
				Create: dummyCRUD,
				Read:   dummyCRUD,
				Update: dummyCRUD,
				Delete: dummyCRUD,
			},
		}
		schemaDiff := diff.SchemaDiff{
			resName: {
				FlattenedSchema: diff.FlattenedSchemaRaw{
					New: map[string]*schema.Schema{
						"name":             {Type: schema.TypeString, Required: true, ForceNew: true},
						"labels":           {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
						"effective_labels": {Type: schema.TypeMap, Computed: true, ForceNew: false, Elem: &schema.Schema{Type: schema.TypeString}},
					},
				},
				Fields: map[string]diff.FieldDiff{
					"labels":           {New: &schema.Schema{Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}}},
					"effective_labels": {New: &schema.Schema{Type: schema.TypeMap, Computed: true, ForceNew: false, Elem: &schema.Schema{Type: schema.TypeString}}},
				},
			},
		}
		tests := []*reader.Test{
			{
				Name: "TestAccMutableLabels_full",
				Steps: []reader.Step{
					{reader.ResourceBlock: {resName: {"primary": {"name": `"n1"`, "labels": `{"k": "v"}`}}}},
				},
			},
			{
				Name: "TestAccMutableLabels_basic",
				Steps: []reader.Step{
					{reader.ResourceBlock: {resName: {"primary": {"name": `"n1"`}}}},
				},
			},
		}

		got, err := DetectExhaustiveMissingTests(schemaDiff, resourceMap, tests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := got[resName]
		if info == nil {
			t.Fatalf("expected mutable labels without in-place MODIFY/UNSET to be flagged incomplete")
		}
		if st := info.Fields["labels"]; st.Set.Status != StatusCovered || st.Modify.Status != StatusMissing || st.Unset.Status != StatusMissing {
			t.Errorf("labels = %+v, want SET=COVERED, MODIFY=MISSING, UNSET=MISSING", st)
		}
	})

	t.Run("nested labels does not inherit root effective_labels ForceNew", func(t *testing.T) {
		const resName = "google_nested_labels"
		resourceMap := map[string]*schema.Resource{
			resName: {
				Create: dummyCRUD,
				Read:   dummyCRUD,
				Update: dummyCRUD,
				Delete: dummyCRUD,
			},
		}
		schemaDiff := diff.SchemaDiff{
			resName: {
				FlattenedSchema: diff.FlattenedSchemaRaw{
					New: map[string]*schema.Schema{
						"name":             {Type: schema.TypeString, Required: true, ForceNew: true},
						"effective_labels": {Type: schema.TypeMap, Computed: true, ForceNew: true, Elem: &schema.Schema{Type: schema.TypeString}},
						"config":           {Type: schema.TypeList, Optional: true, MaxItems: 1, Elem: &schema.Resource{}},
						"config.labels":    {Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}},
					},
				},
				Fields: map[string]diff.FieldDiff{
					"config.labels": {New: &schema.Schema{Type: schema.TypeMap, Optional: true, Elem: &schema.Schema{Type: schema.TypeString}}},
				},
			},
		}
		tests := []*reader.Test{
			{
				Name: "TestAccNestedLabels_full",
				Steps: []reader.Step{
					{reader.ResourceBlock: {resName: {"primary": {"name": `"n1"`, "config.labels": `{"k": "v"}`}}}},
				},
			},
			{
				Name: "TestAccNestedLabels_basic",
				Steps: []reader.Step{
					{reader.ResourceBlock: {resName: {"primary": {"name": `"n1"`, "config": `{}`}}}},
				},
			},
		}

		got, err := DetectExhaustiveMissingTests(schemaDiff, resourceMap, tests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := got[resName]
		if info == nil {
			t.Fatalf("expected nested config.labels without ForceNew to remain incomplete")
		}
		if st := info.Fields["config.labels"]; st.Modify.Status != StatusMissing || st.Unset.Status != StatusMissing {
			t.Errorf("config.labels = %+v, want MODIFY=MISSING and UNSET=MISSING", st)
		}
	})
}
