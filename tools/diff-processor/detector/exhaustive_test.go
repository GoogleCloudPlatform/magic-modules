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

func TestDetectExhaustiveMissingTests_BoolLifecycleAndDirections(t *testing.T) {
	t.Run("initial statuses for bool schema variants", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_example_resource": {
				Fields: map[string]diff.FieldDiff{
					"opt_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
					"req_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Required: true},
					},
					"opt_computed_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Computed: true},
					},
					"default_false_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: false},
					},
					"default_true_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: true},
					},
					"forcenew_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, ForceNew: true},
					},
					"fn_parent": {
						New: &schema.Schema{
							Type:     schema.TypeList,
							Optional: true,
							ForceNew: true,
							MaxItems: 1,
							Elem:     &schema.Resource{},
						},
					},
					"fn_parent.child_bool": {
						// Intentionally omits ForceNew on child to verify ForceNew ancestor propagation.
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
					"output_bool": {
						New: &schema.Schema{Type: schema.TypeBool, Computed: true},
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
		if _, exists := info.Fields["output_bool"]; exists {
			t.Errorf("expected Computed-only output_bool to be skipped")
		}

		for _, fp := range []string{"opt_bool", "req_bool", "opt_computed_bool", "default_false_bool", "default_true_bool", "forcenew_bool", "fn_parent.child_bool"} {
			st := info.Fields[fp]
			if st.Set.Status != StatusMissing || st.Set.MissingDetail != "missing true, false" {
				t.Errorf("%s.Set = %+v, want MISSING (missing true, false)", fp, st.Set)
			}
		}
		for _, fp := range []string{"opt_bool", "req_bool", "opt_computed_bool", "default_false_bool", "default_true_bool"} {
			st := info.Fields[fp]
			if st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
				t.Errorf("%s.Modify = %+v, want MISSING (missing true -> false, false -> true)", fp, st.Modify)
			}
		}
		if mod := info.Fields["forcenew_bool"].Modify; mod.Status != StatusExempt || mod.ExemptCode != "force_new" {
			t.Errorf("forcenew_bool.Modify = %+v, want EXEMPT (force_new)", mod)
		}
		if mod := info.Fields["fn_parent.child_bool"].Modify; mod.Status != StatusExempt || mod.ExemptCode != "force_new" {
			t.Errorf("fn_parent.child_bool.Modify = %+v, want EXEMPT (force_new via ancestor)", mod)
		}
		if unset := info.Fields["req_bool"].Unset; unset.Status != StatusExempt || unset.ExemptCode != "required" {
			t.Errorf("req_bool.Unset = %+v, want EXEMPT (required)", unset)
		}
		if unset := info.Fields["opt_computed_bool"].Unset; unset.Status != StatusExempt || unset.ExemptCode != "optional_computed" {
			t.Errorf("opt_computed_bool.Unset = %+v, want EXEMPT (optional_computed)", unset)
		}
	})

	t.Run("mutable bool requires both states and both update directions", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_example_bool": {
				Fields: map[string]diff.FieldDiff{
					"enabled": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
					"req_flag": {
						New: &schema.Schema{Type: schema.TypeBool, Required: true},
					},
					"api_default_flag": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Computed: true},
					},
					"default_false_flag": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: false},
					},
					"default_true_flag": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: true},
					},
				},
			},
		}

		// Case 1: Only true + null/omitted -> false is never covered (even with Default: false).
		trueOnlyTests := []*reader.Test{
			{
				Name: "TestAccExampleBool_trueOnly",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "true",
									"req_flag":           "true",
									"api_default_flag":   "true",
									"default_false_flag": "true",
									"default_true_flag":  "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "null",
									"req_flag":           "true",
									"api_default_flag":   "true",
									"default_false_flag": "null",
								},
							},
						},
					},
				},
			},
		}
		gotTrueOnly, err := DetectExhaustiveMissingTests(schemaDiff, nil, trueOnlyTests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		infoTrueOnly := gotTrueOnly["google_example_bool"]
		if infoTrueOnly == nil {
			t.Fatalf("expected all bool fields to be incomplete when false is never tested")
		}
		for _, fp := range []string{"enabled", "req_flag", "api_default_flag", "default_false_flag", "default_true_flag"} {
			st := infoTrueOnly.Fields[fp]
			if st.Set.Status != StatusMissing || st.Set.MissingDetail != "missing false" || st.Set.CoveredBy != "true: TestAccExampleBool_trueOnly (step 1)" {
				t.Errorf("%s.Set = %+v, want MISSING (missing false; true: step 1)", fp, st.Set)
			}
			if st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
				t.Errorf("%s.Modify = %+v, want MISSING (both directions)", fp, st.Modify)
			}
		}

		// Case 2: Single-direction updates (enabled: true -> false -> null; default_false_flag: null -> true -> false -> null;
		// req_flag: false -> true) cover SET (both true and false) but still miss the reverse MODIFY direction.
		oneDirectionTests := []*reader.Test{
			{
				Name: "TestAccExampleBool_oneDir",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":           "true",
									"req_flag":          "false",
									"api_default_flag":  "true",
									"default_true_flag": "false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "false",
									"req_flag":           "true",
									"api_default_flag":   "false",
									"default_false_flag": "true",
									"default_true_flag":  "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "null",
									"req_flag":           "true",
									"api_default_flag":   "false",
									"default_false_flag": "false",
									"default_true_flag":  "null",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"req_flag":         "true",
									"api_default_flag": "false",
								},
							},
						},
					},
				},
			},
		}
		gotOneDir, err := DetectExhaustiveMissingTests(schemaDiff, nil, oneDirectionTests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		infoOneDir := gotOneDir["google_example_bool"]
		if infoOneDir == nil {
			t.Fatalf("expected single-direction bool updates to remain incomplete")
		}
		if st := infoOneDir.Fields["enabled"]; st.Set.Status != StatusCovered || st.Unset.Status != StatusCovered ||
			st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing false -> true" ||
			st.Modify.CoveredBy != "true -> false: TestAccExampleBool_oneDir (step 1 -> 2)" {
			t.Errorf("enabled = %+v, want SET/UNSET COVERED and MODIFY missing false -> true", st)
		}
		if st := infoOneDir.Fields["req_flag"]; st.Set.Status != StatusCovered ||
			st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false" ||
			st.Modify.CoveredBy != "false -> true: TestAccExampleBool_oneDir (step 1 -> 2)" {
			t.Errorf("req_flag = %+v, want SET COVERED and MODIFY missing true -> false", st)
		}
		// default_false_flag did unset -> true -> false -> unset: unset -> true must NOT satisfy false -> true!
		if st := infoOneDir.Fields["default_false_flag"]; st.Set.Status != StatusCovered || st.Unset.Status != StatusCovered ||
			st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing false -> true" {
			t.Errorf("default_false_flag = %+v, want unset -> true rejected for false -> true MODIFY", st)
		}

		// Verify Markdown and SuggestedTestNote surface MissingDetail clearly.
		md := FormatExhaustiveMarkdown(gotOneDir)
		if !strings.Contains(md, "MISSING (missing false -> true; true -> false: TestAccExampleBool_oneDir (step 1 -> 2))") {
			t.Errorf("expected markdown to show partial bool MODIFY detail, got:\n%s", md)
		}
		if !strings.Contains(infoOneDir.SuggestedTestNote, "- enabled: missing MODIFY (missing false -> true)") {
			t.Errorf("expected SuggestedTestNote to include missing detail, got:\n%s", infoOneDir.SuggestedTestNote)
		}

		// Case 3: Bidirectional updates (true -> false -> true -> null, false -> true -> false -> null,
		// and 3-step true -> false -> true for UNSET-exempt Required / Optional+Computed) cover everything.
		fullTests := []*reader.Test{
			{
				Name: "TestAccExampleBool_full",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "true",
									"req_flag":           "true",
									"api_default_flag":   "false",
									"default_false_flag": "true",
									"default_true_flag":  "false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "false",
									"req_flag":           "false",
									"api_default_flag":   "true",
									"default_false_flag": "false",
									"default_true_flag":  "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "true",
									"req_flag":           "true",
									"api_default_flag":   "false",
									"default_false_flag": "true",
									"default_true_flag":  "false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "null",
									"req_flag":           "true",
									"api_default_flag":   "false",
									"default_false_flag": "null",
									"default_true_flag":  "null",
								},
							},
						},
					},
				},
			},
		}
		gotFull, err := DetectExhaustiveMissingTests(schemaDiff, nil, fullTests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotFull) != 0 {
			t.Errorf("expected all bool fields covered, got:\n%s", FormatExhaustiveMarkdown(gotFull))
		}

		// Case 4: Directions split across two separate tests also cover MODIFY.
		splitTests := []*reader.Test{
			{
				Name: "TestAccExampleBool_a",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "true",
									"req_flag":           "true",
									"api_default_flag":   "true",
									"default_false_flag": "true",
									"default_true_flag":  "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "false",
									"req_flag":           "false",
									"api_default_flag":   "false",
									"default_false_flag": "false",
									"default_true_flag":  "false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"req_flag":         "false",
									"api_default_flag": "false",
								},
							},
						},
					},
				},
			},
			{
				Name: "TestAccExampleBool_b",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "false",
									"req_flag":           "false",
									"api_default_flag":   "false",
									"default_false_flag": "false",
									"default_true_flag":  "false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_example_bool": {
								"primary": {
									"enabled":            "true",
									"req_flag":           "true",
									"api_default_flag":   "true",
									"default_false_flag": "true",
									"default_true_flag":  "true",
								},
							},
						},
					},
				},
			},
		}
		gotSplit, err := DetectExhaustiveTests(schemaDiff, nil, splitTests, ExhaustiveOptions{IncludeCovered: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		splitInfo := gotSplit["google_example_bool"]
		if splitInfo == nil || len(splitInfo.IncompleteFields) != 0 {
			t.Fatalf("expected split tests to cover both directions, got: %s", FormatExhaustiveMarkdown(gotSplit))
		}
		wantMod := "true -> false: TestAccExampleBool_a (step 1 -> 2); false -> true: TestAccExampleBool_b (step 1 -> 2)"
		if gotMod := splitInfo.Fields["enabled"].Modify.CoveredBy; gotMod != wantMod {
			t.Errorf("enabled.Modify.CoveredBy = %q, want %q", gotMod, wantMod)
		}
	})
}

func TestDetectExhaustiveMissingTests_BoolForceNewAndNoUpdate(t *testing.T) {
	dummyCRUD := func(d *schema.ResourceData, meta interface{}) error { return nil }

	t.Run("ForceNew bools and ForceNew parent blocks require both true and false", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_fn_bool_res": {
				Fields: map[string]diff.FieldDiff{
					"opt_fn": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, ForceNew: true},
					},
					"req_fn": {
						New: &schema.Schema{Type: schema.TypeBool, Required: true, ForceNew: true},
					},
					"opt_comp_fn": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Computed: true, ForceNew: true},
					},
					"fn_block": {
						New: &schema.Schema{
							Type:     schema.TypeList,
							Optional: true,
							ForceNew: true,
							MaxItems: 1,
							Elem:     &schema.Resource{},
						},
					},
					"fn_block.flag": {
						// Only parent has ForceNew: true; child should inherit force_new & omission unset.
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
				},
			},
		}

		// Only true + basic omission test -> all 4 bools still missing explicit false.
		trueAndBasic := []*reader.Test{
			{
				Name: "TestAccFnBoolRes_basic",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_fn_bool_res": {
								"primary": {
									"req_fn": "true",
								},
							},
						},
					},
				},
			},
			{
				Name: "TestAccFnBoolRes_true",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_fn_bool_res": {
								"primary": {
									"opt_fn":        "true",
									"req_fn":        "true",
									"opt_comp_fn":   "true",
									"fn_block.flag": "true",
								},
							},
						},
					},
				},
			},
		}
		gotMissing, err := DetectExhaustiveMissingTests(schemaDiff, nil, trueAndBasic, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := gotMissing["google_fn_bool_res"]
		if info == nil {
			t.Fatalf("expected ForceNew bools to fail without explicit false")
		}
		wantIncomplete := []string{"fn_block.flag", "opt_comp_fn", "opt_fn", "req_fn"}
		if diffStr := cmp.Diff(wantIncomplete, info.IncompleteFields); diffStr != "" {
			t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
		}
		if st := info.Fields["fn_block.flag"]; st.Modify.Status != StatusExempt || st.Modify.ExemptCode != "force_new" || st.Unset.Status != StatusCovered {
			t.Errorf("fn_block.flag = %+v, want MODIFY EXEMPT(force_new) and UNSET COVERED via omission", st)
		}

		// Adding explicit false test covers all remaining bool SET checks.
		withFalse := append(append([]*reader.Test{}, trueAndBasic...), &reader.Test{
			Name: "TestAccFnBoolRes_false",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_fn_bool_res": {
							"primary": {
								"opt_fn":        "false",
								"req_fn":        "false",
								"opt_comp_fn":   "false",
								"fn_block.flag": "false",
							},
						},
					},
				},
			},
		})
		gotComplete, err := DetectExhaustiveMissingTests(schemaDiff, nil, withFalse, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotComplete) != 0 {
			t.Errorf("expected all ForceNew bools covered once both true and false are tested, got:\n%s", FormatExhaustiveMarkdown(gotComplete))
		}
	})

	t.Run("non-updatable resource still requires both true and false", func(t *testing.T) {
		resourceMap := map[string]*schema.Resource{
			"google_immutable_bool": {
				Create: dummyCRUD,
				Read:   dummyCRUD,
				Delete: dummyCRUD,
			},
		}
		schemaDiff := diff.SchemaDiff{
			"google_immutable_bool": {
				Fields: map[string]diff.FieldDiff{
					"flag": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
				},
			},
		}

		onlyFalseAndOmitted := []*reader.Test{
			{
				Name: "TestAccImmutableBool_basic",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_immutable_bool": {
								"primary": {},
							},
						},
					},
				},
			},
			{
				Name: "TestAccImmutableBool_false",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_immutable_bool": {
								"primary": {
									"flag": "false",
								},
							},
						},
					},
				},
			},
		}
		gotMissing, err := DetectExhaustiveMissingTests(schemaDiff, resourceMap, onlyFalseAndOmitted, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := gotMissing["google_immutable_bool"]
		if info == nil {
			t.Fatalf("expected non-updatable bool to require explicit true as well as false")
		}
		st := info.Fields["flag"]
		if st.Set.Status != StatusMissing || st.Set.MissingDetail != "missing true" {
			t.Errorf("flag.Set = %+v, want MISSING (missing true)", st.Set)
		}
		if st.Modify.Status != StatusExempt || st.Modify.ExemptCode != "resource_not_updatable" {
			t.Errorf("flag.Modify = %+v, want EXEMPT (resource_not_updatable)", st.Modify)
		}
		if st.Unset.Status != StatusCovered {
			t.Errorf("flag.Unset = %+v, want COVERED", st.Unset)
		}

		// Second resource instance with flag = true in same test covers true.
		withTrueInstance := append(append([]*reader.Test{}, onlyFalseAndOmitted...), &reader.Test{
			Name: "TestAccImmutableBool_true",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_immutable_bool": {
							"secondary": {
								"flag": "true",
							},
						},
					},
				},
			},
		})
		gotCovered, err := DetectExhaustiveMissingTests(schemaDiff, resourceMap, withTrueInstance, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotCovered) != 0 {
			t.Errorf("expected non-updatable bool covered once both states tested, got:\n%s", FormatExhaustiveMarkdown(gotCovered))
		}
	})
}

func TestDetectExhaustiveMissingTests_BoolNestedAndRepeatedBlocks(t *testing.T) {
	t.Run("repeated blocks reject append-without-toggle and detect paired toggles", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_repeated_bool": {
				Fields: map[string]diff.FieldDiff{
					"items": {
						New: &schema.Schema{
							Type:     schema.TypeList,
							Optional: true,
							Elem:     &schema.Resource{},
						},
					},
					"items.enabled": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
				},
			},
		}

		// Case 1: Pure append-only ([true] -> [true, false]) and null-swap ([true, null] -> [null, true])
		// cover SET (true and false) but must NOT cover either MODIFY direction.
		noToggleTests := []*reader.Test{
			{
				Name: "TestAccRepeatedBool_noToggle",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "true\x00false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "true\x00null",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "null\x00true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {},
							},
						},
					},
				},
			},
		}
		gotNoToggle, err := DetectExhaustiveMissingTests(schemaDiff, nil, noToggleTests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info := gotNoToggle["google_repeated_bool"]
		if info == nil {
			t.Fatalf("expected items.enabled MODIFY to fail without an element-level toggle")
		}
		if st := info.Fields["items.enabled"]; st.Set.Status != StatusCovered ||
			st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
			t.Errorf("items.enabled = %+v, want SET COVERED and MODIFY missing both directions", st)
		}

		// Case 2: Index-1 toggle ([true, true] -> [true, false]) covers true -> false only,
		// leaving false -> true missing.
		oneDirRepeatedTests := []*reader.Test{
			{
				Name: "TestAccRepeatedBool_oneDir",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "true\x00true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "true\x00false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {},
							},
						},
					},
				},
			},
		}
		gotOneDirRepeated, err := DetectExhaustiveMissingTests(schemaDiff, nil, oneDirRepeatedTests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if st := gotOneDirRepeated["google_repeated_bool"].Fields["items.enabled"]; st.Set.Status != StatusCovered ||
			st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing false -> true" {
			t.Errorf("one-dir repeated items.enabled = %+v, want SET COVERED and MODIFY missing false -> true", st)
		}

		// Case 3: Paired toggle ([true, false] -> [false, true] -> unset) covers both directions in one step.
		pairedToggleTests := []*reader.Test{
			{
				Name: "TestAccRepeatedBool_pairedToggle",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "true\x00false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {
									"items.enabled": "false\x00true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_repeated_bool": {
								"primary": {},
							},
						},
					},
				},
			},
		}
		gotPaired, err := DetectExhaustiveMissingTests(schemaDiff, nil, pairedToggleTests, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotPaired) != 0 {
			t.Errorf("expected paired repeated-block toggle to cover everything, got:\n%s", FormatExhaustiveMarkdown(gotPaired))
		}
	})

	t.Run("single-child nested bool parent omission shortcut respects schema Default", func(t *testing.T) {
		schemaDiff := diff.SchemaDiff{
			"google_nested_bool": {
				Fields: map[string]diff.FieldDiff{
					"defaultless_block": {
						New: &schema.Schema{Type: schema.TypeList, Optional: true, MaxItems: 1, Elem: &schema.Resource{}},
					},
					"defaultless_block.enabled": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true},
					},
					"defaulted_block": {
						New: &schema.Schema{Type: schema.TypeList, Optional: true, MaxItems: 1, Elem: &schema.Resource{}},
					},
					"defaulted_block.enabled": {
						New: &schema.Schema{Type: schema.TypeBool, Optional: true, Default: false},
					},
				},
			},
		}

		tests := []*reader.Test{
			{
				Name: "TestAccNestedBool_parentOmit",
				Steps: []reader.Step{
					{
						reader.ResourceBlock: {
							"google_nested_bool": {
								"primary": {
									"defaultless_block.enabled": "true",
									"defaulted_block.enabled":   "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_nested_bool": {
								"primary": {
									"defaultless_block.enabled": "false",
									"defaulted_block.enabled":   "false",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_nested_bool": {
								"primary": {
									"defaultless_block.enabled": "true",
									"defaulted_block.enabled":   "true",
								},
							},
						},
					},
					{
						reader.ResourceBlock: {
							"google_nested_bool": {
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
		info := got["google_nested_bool"]
		if info == nil {
			t.Fatalf("expected defaulted_block.enabled UNSET to remain MISSING when parent omitted directly")
		}
		if diffStr := cmp.Diff([]string{"defaulted_block.enabled"}, info.IncompleteFields); diffStr != "" {
			t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
		}
		if info.Fields["defaultless_block.enabled"].Unset.Status != StatusCovered {
			t.Errorf("expected defaultless_block.enabled UNSET covered via single-child parent omission, got %+v", info.Fields["defaultless_block.enabled"].Unset)
		}
	})
}

func TestDetectExhaustiveMissingTests_BoolParsingAndPlanChecksEndToEnd(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_bool_e2e": {
			Fields: map[string]diff.FieldDiff{
				"quoted_flag": {
					New: &schema.Schema{Type: schema.TypeBool, Optional: true},
				},
				"dynamic_flag": {
					New: &schema.Schema{Type: schema.TypeBool, Optional: true},
				},
				"sprintf_flag": {
					New: &schema.Schema{Type: schema.TypeBool, Optional: true},
				},
				"skipped_step_flag": {
					New: &schema.Schema{Type: schema.TypeBool, Optional: true},
				},
				"plancheck_flag": {
					New: &schema.Schema{Type: schema.TypeBool, Optional: true},
				},
			},
		},
	}

	testFile := filepath.Join(t.TempDir(), "resource_bool_e2e_test.go")
	src := `package service_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccBoolE2e_main(t *testing.T) {
	dynVal := acctest.RandString(t, 4)

	ctx1 := map[string]interface{}{
		"dynamic_flag": dynVal,
		"quoted_flag":  "true",
	}

	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: testAccBoolE2e_nprintf(ctx1) + testAccBoolE2e_sprintf(false),
			},
			{
				// quoted "true" -> unquoted true must NOT count as MODIFY;
				// plancheck_flag does true -> false WITH ResourceActionUpdate.
				Config: ` + "`" + `
resource "google_bool_e2e" "primary" {
  quoted_flag       = true
  dynamic_flag      = local.flag
  skipped_step_flag = true
  plancheck_flag    = false
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_bool_e2e.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				// plancheck_flag does false -> true WITHOUT ResourceActionUpdate (must be surfaced in SkippedUpdateSteps).
				Config: ` + "`" + `
resource "google_bool_e2e" "primary" {
  quoted_flag       = "false"
  dynamic_flag      = var.some_bool
  skipped_step_flag = true
  plancheck_flag    = true
}
` + "`" + `,
			},
			{
				// ExpectError / PlanOnly steps with false must be ignored completely.
				Config: ` + "`" + `
resource "google_bool_e2e" "primary" {
  skipped_step_flag = false
  plancheck_flag    = false
}
` + "`" + `,
				ExpectError: regexp.MustCompile("err"),
			},
			{
				Config: ` + "`" + `
resource "google_bool_e2e" "primary" {
  skipped_step_flag = false
}
` + "`" + `,
				PlanOnly: true,
			},
			{
				ResourceName:      "google_bool_e2e.primary",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccBoolE2e_unverifiedT2F(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "google_bool_e2e" "primary" {
  plancheck_flag = true
}
` + "`" + `,
			},
			{
				// Unverified true -> false; should NOT appear in SkippedUpdateSteps because
				// TestAccBoolE2e_main (step 1 -> 2) already verified true -> false.
				Config: ` + "`" + `
resource "google_bool_e2e" "primary" {
  plancheck_flag = false
}
` + "`" + `,
			},
		},
	})
}

func testAccBoolE2e_nprintf(context map[string]interface{}) string {
	return acctest.Nprintf(` + "`" + `
resource "google_bool_e2e" "primary" {
  quoted_flag       = "%{quoted_flag}"
  dynamic_flag      = %{dynamic_flag}
  skipped_step_flag = true
  plancheck_flag    = true
}
` + "`" + `, context)
}

func testAccBoolE2e_sprintf(flag bool) string {
	return fmt.Sprintf(` + "`" + `
resource "google_bool_e2e" "secondary" {
  sprintf_flag = %t
}
` + "`" + `, flag)
}
`

	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	parsedTests, errs := reader.ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected ReadTestFiles errors: %v", errs)
	}

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, parsedTests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_bool_e2e"]
	if info == nil {
		t.Fatalf("expected google_bool_e2e to have incomplete fields")
	}

	// dynamic_flag (unresolved Nprintf, local.flag, var.some_bool) and sprintf_flag (%t -> __unresolved__)
	// must NOT have true or false covered.
	for _, fp := range []string{"dynamic_flag", "sprintf_flag"} {
		st := info.Fields[fp]
		if st.Set.Status != StatusMissing || st.Set.MissingDetail != "missing true, false" {
			t.Errorf("%s.Set = %+v, want MISSING (missing true, false)", fp, st.Set)
		}
	}

	// quoted_flag had "true" (step 1) -> true (step 2, verified) -> "false" (step 3, unverified):
	// SET is covered (both true and false via quoted/unquoted), MODIFY is missing both directions
	// ("true" -> true is NOT a modify; true -> "false" lacked plancheck).
	if st := info.Fields["quoted_flag"]; st.Set.Status != StatusCovered ||
		st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
		t.Errorf("quoted_flag = %+v, want SET COVERED and MODIFY missing both directions", st)
	}

	// skipped_step_flag only had false in ExpectError/PlanOnly steps -> missing false!
	if st := info.Fields["skipped_step_flag"]; st.Set.Status != StatusMissing || st.Set.MissingDetail != "missing false" {
		t.Errorf("skipped_step_flag.Set = %+v, want MISSING (missing false)", st.Set)
	}

	// plancheck_flag had verified true -> false (step 1 -> 2), unverified false -> true (step 2 -> 3),
	// and unverified true -> false in TestAccBoolE2e_unverifiedT2F.
	// SkippedUpdateSteps must include step 2 -> 3 (missing false -> true + quoted_flag true -> false)
	// and must NOT include TestAccBoolE2e_unverifiedT2F (whose true -> false is already covered!).
	if st := info.Fields["plancheck_flag"]; st.Set.Status != StatusCovered ||
		st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing false -> true" {
		t.Errorf("plancheck_flag = %+v, want SET COVERED and MODIFY missing false -> true", st)
	}
	wantSkipped := []string{
		"TestAccBoolE2e_main (step 2 -> 3: missing plancheck.ResourceActionUpdate on google_bool_e2e.primary)",
	}
	if diffStr := cmp.Diff(wantSkipped, info.SkippedUpdateSteps); diffStr != "" {
		t.Errorf("SkippedUpdateSteps mismatch (-want +got):\n%s", diffStr)
	}
}

func TestDetectExhaustiveMissingTests_BoolRepeatedBlocksEndToEnd(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_repeated_e2e": {
			Fields: map[string]diff.FieldDiff{
				"items": {
					New: &schema.Schema{
						Type:     schema.TypeList,
						Optional: true,
						Elem:     &schema.Resource{},
					},
				},
				"items.name": {
					New: &schema.Schema{Type: schema.TypeString, Optional: true},
				},
				"items.enabled": {
					New: &schema.Schema{Type: schema.TypeBool, Optional: true},
				},
			},
		},
	}

	parseTest := func(t *testing.T, src string) []*reader.Test {
		t.Helper()
		f := filepath.Join(t.TempDir(), "repeated_e2e_test.go")
		if err := os.WriteFile(f, []byte(src), 0o600); err != nil {
			t.Fatalf("error writing temp test file: %v", err)
		}
		tests, errs := reader.ReadTestFiles([]string{f})
		if len(errs) > 0 {
			t.Fatalf("unexpected ReadTestFiles errors: %v", errs)
		}
		return tests
	}

	t.Run("omitted attribute in block 0 does not shift index 1 into false MODIFY", func(t *testing.T) {
		src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccRepeatedE2e_omitBlock0(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "google_repeated_e2e" "primary" {
  items {
    name = "a"
  }
  items {
    name    = "b"
    enabled = true
  }
}
` + "`" + `,
			},
			{
				Config: ` + "`" + `
resource "google_repeated_e2e" "primary" {
  items {
    name    = "a"
    enabled = false
  }
  items {
    name    = "b"
    enabled = true
  }
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_repeated_e2e.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}
`
		got, err := DetectExhaustiveMissingTests(schemaDiff, nil, parseTest(t, src), false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		st := got["google_repeated_e2e"].Fields["items.enabled"]
		if st.Set.Status != StatusCovered {
			t.Errorf("items.enabled.Set = %+v, want COVERED", st.Set)
		}
		if st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
			t.Errorf("items.enabled.Modify = %+v, want MISSING (missing true -> false, false -> true)", st.Modify)
		}
	})

	t.Run("swapped omission across blocks does not count as MODIFY", func(t *testing.T) {
		src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccRepeatedE2e_swappedOmission(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "google_repeated_e2e" "primary" {
  items {
    enabled = true
  }
  items {
    name = "b"
  }
}
` + "`" + `,
			},
			{
				Config: ` + "`" + `
resource "google_repeated_e2e" "primary" {
  items {
    name = "a"
  }
  items {
    enabled = false
  }
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_repeated_e2e.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}
`
		got, err := DetectExhaustiveMissingTests(schemaDiff, nil, parseTest(t, src), false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		st := got["google_repeated_e2e"].Fields["items.enabled"]
		if st.Set.Status != StatusCovered {
			t.Errorf("items.enabled.Set = %+v, want COVERED", st.Set)
		}
		if st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
			t.Errorf("items.enabled.Modify = %+v, want MISSING (missing true -> false, false -> true)", st.Modify)
		}
	})

	t.Run("toggling index 0 while appending index 1 covers true -> false only", func(t *testing.T) {
		src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccRepeatedE2e_toggle0Append1(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "google_repeated_e2e" "primary" {
  items {
    name    = "a"
    enabled = true
  }
}
` + "`" + `,
			},
			{
				Config: ` + "`" + `
resource "google_repeated_e2e" "primary" {
  items {
    name    = "a"
    enabled = false
  }
  items {
    name    = "b"
    enabled = true
  }
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_repeated_e2e.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}
`
		got, err := DetectExhaustiveMissingTests(schemaDiff, nil, parseTest(t, src), false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		st := got["google_repeated_e2e"].Fields["items.enabled"]
		if st.Set.Status != StatusCovered {
			t.Errorf("items.enabled.Set = %+v, want COVERED", st.Set)
		}
		if st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing false -> true" ||
			st.Modify.CoveredBy != "true -> false: TestAccRepeatedE2e_toggle0Append1 (step 1 -> 2)" {
			t.Errorf("items.enabled.Modify = %+v, want MISSING (missing false -> true; true -> false: step 1 -> 2)", st.Modify)
		}
	})
}

func TestDetectExhaustiveMissingTests_BoolExistingForceNewParentInFlattenedSchema(t *testing.T) {
	// existing_fn_block is NOT in Fields (it already existed in Old), only in FlattenedSchema.New.
	// Adding new_flag (without ForceNew: true on itself) under existing_fn_block must still
	// inherit force_new for MODIFY and omission UNSET, while requiring both true and false for SET.
	parentSchema := &schema.Schema{
		Type:     schema.TypeList,
		Optional: true,
		ForceNew: true,
		MaxItems: 1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"existing_name": {Type: schema.TypeString, Required: true},
				"new_flag":      {Type: schema.TypeBool, Optional: true},
			},
		},
	}
	childSchema := &schema.Schema{Type: schema.TypeBool, Optional: true}
	schemaDiff := diff.SchemaDiff{
		"google_existing_fn_parent": {
			FlattenedSchema: diff.FlattenedSchemaRaw{
				New: map[string]*schema.Schema{
					"name":                            {Type: schema.TypeString, Required: true},
					"existing_fn_block":               parentSchema,
					"existing_fn_block.existing_name": {Type: schema.TypeString, Required: true},
					"existing_fn_block.new_flag":      childSchema,
				},
			},
			Fields: map[string]diff.FieldDiff{
				"existing_fn_block.new_flag": {
					New: childSchema,
				},
			},
		},
	}

	testsTrueAndOmit := []*reader.Test{
		{
			Name: "TestAccExistingFnParent_basic",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_existing_fn_parent": {
							"primary": {
								"name":                            `"n1"`,
								"existing_fn_block.existing_name": `"e1"`,
							},
						},
					},
				},
			},
		},
		{
			Name: "TestAccExistingFnParent_true",
			Steps: []reader.Step{
				{
					reader.ResourceBlock: {
						"google_existing_fn_parent": {
							"primary": {
								"name":                            `"n1"`,
								"existing_fn_block.existing_name": `"e1"`,
								"existing_fn_block.new_flag":      "true",
							},
						},
					},
				},
			},
		},
	}

	gotMissing, err := DetectExhaustiveMissingTests(schemaDiff, nil, testsTrueAndOmit, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := gotMissing["google_existing_fn_parent"]
	if info == nil {
		t.Fatalf("expected existing_fn_block.new_flag to be missing explicit false")
	}
	st := info.Fields["existing_fn_block.new_flag"]
	if st.Modify.Status != StatusExempt || st.Modify.ExemptCode != "force_new" {
		t.Errorf("new_flag.Modify = %+v, want EXEMPT (force_new)", st.Modify)
	}
	if st.Unset.Status != StatusCovered || st.Unset.CoveredBy != "TestAccExistingFnParent_basic (step 1)" {
		t.Errorf("new_flag.Unset = %+v, want COVERED via omission in basic test", st.Unset)
	}
	if st.Set.Status != StatusMissing || st.Set.MissingDetail != "missing false" {
		t.Errorf("new_flag.Set = %+v, want MISSING (missing false)", st.Set)
	}

	testsComplete := append(append([]*reader.Test{}, testsTrueAndOmit...), &reader.Test{
		Name: "TestAccExistingFnParent_false",
		Steps: []reader.Step{
			{
				reader.ResourceBlock: {
					"google_existing_fn_parent": {
						"primary": {
							"name":                            `"n1"`,
							"existing_fn_block.existing_name": `"e1"`,
							"existing_fn_block.new_flag":      "false",
						},
					},
				},
			},
		},
	})
	gotComplete, err := DetectExhaustiveMissingTests(schemaDiff, nil, testsComplete, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotComplete) != 0 {
		t.Errorf("expected existing_fn_block.new_flag fully covered once false added, got:\n%s", FormatExhaustiveMarkdown(gotComplete))
	}
}

func TestDetectExhaustiveMissingTests_BoolPlanChecksAndInstanceIsolation(t *testing.T) {
	schemaDiff := diff.SchemaDiff{
		"google_bool_pc": {
			Fields: map[string]diff.FieldDiff{
				"flag_nodelete": {
					New: &schema.Schema{Type: schema.TypeBool, Required: true},
				},
				"flag_replace": {
					New: &schema.Schema{Type: schema.TypeBool, Required: true},
				},
				"flag_isolated": {
					New: &schema.Schema{Type: schema.TypeBool, Required: true},
				},
			},
		},
	}

	testFile := filepath.Join(t.TempDir(), "bool_plancheck_isolation_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccBoolPc_checks(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "google_bool_pc" "a" {
  flag_nodelete = true
  flag_replace  = true
  flag_isolated = true
}
` + "`" + `,
			},
			{
				// ExpectNoDelete covers flag_nodelete true -> false;
				// b is a separate resource instance so a(true) -> b(false) must NOT cover flag_isolated MODIFY.
				Config: ` + "`" + `
resource "google_bool_pc" "a" {
  flag_nodelete = false
  flag_replace  = true
  flag_isolated = true
}
resource "google_bool_pc" "b" {
  flag_nodelete = true
  flag_replace  = true
  flag_isolated = false
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						acctest.ExpectNoDelete(),
					},
				},
			},
			{
				// ExpectNoDelete covers flag_nodelete false -> true.
				Config: ` + "`" + `
resource "google_bool_pc" "a" {
  flag_nodelete = true
  flag_replace  = true
  flag_isolated = true
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						acctest.ExpectNoDelete(),
					},
				},
			},
			{
				// ResourceActionReplace must be rejected for flag_replace MODIFY while still covering SET(false).
				Config: ` + "`" + `
resource "google_bool_pc" "a" {
  flag_nodelete = true
  flag_replace  = false
  flag_isolated = true
}
` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_bool_pc.a", plancheck.ResourceActionReplace),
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

	got, err := DetectExhaustiveMissingTests(schemaDiff, nil, parsedTests, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	info := got["google_bool_pc"]
	if info == nil {
		t.Fatalf("expected flag_replace and flag_isolated to remain incomplete")
	}
	if diffStr := cmp.Diff([]string{"flag_isolated", "flag_replace"}, info.IncompleteFields); diffStr != "" {
		t.Errorf("IncompleteFields mismatch (-want +got):\n%s", diffStr)
	}
	if st := info.Fields["flag_nodelete"]; st.Set.Status != StatusCovered || st.Modify.Status != StatusCovered {
		t.Errorf("flag_nodelete = %+v, want SET and MODIFY COVERED via ExpectNoDelete", st)
	}
	if st := info.Fields["flag_replace"]; st.Set.Status != StatusCovered ||
		st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
		t.Errorf("flag_replace = %+v, want SET COVERED and MODIFY MISSING (ResourceActionReplace rejected)", st)
	}
	if st := info.Fields["flag_isolated"]; st.Set.Status != StatusCovered ||
		st.Modify.Status != StatusMissing || st.Modify.MissingDetail != "missing true -> false, false -> true" {
		t.Errorf("flag_isolated = %+v, want SET COVERED and MODIFY MISSING (separate instances do not cross-pollinate)", st)
	}
	wantSkipped := []string{
		"TestAccBoolPc_checks (step 3 -> 4: plancheck expects ResourceActionReplace on google_bool_pc.a)",
	}
	if diffStr := cmp.Diff(wantSkipped, info.SkippedUpdateSteps); diffStr != "" {
		t.Errorf("SkippedUpdateSteps mismatch (-want +got):\n%s", diffStr)
	}
}
