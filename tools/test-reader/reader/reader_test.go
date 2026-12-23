package reader

import (
	"go/ast"
	"go/parser"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadCoveredResourceTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/covered_resource_test.go"})
	if err != nil {
		t.Fatalf("error reading covered resource test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	if len(tests[0].Steps) != 2 {
		t.Fatalf("unexpected number of test steps: %d, expected 2", len(tests[0].Steps))
	}
	if coveredResources, ok := tests[0].Steps[0][ResourceBlock]["covered_resource"]; !ok {
		t.Errorf("did not find covered_resource in %v", tests[0].Steps[0])
	} else if coveredResource, ok := coveredResources["resource"]; !ok {
		t.Errorf("did not find a covered resource in %v", coveredResources)
	} else if expectedResource := (Block{
		"field_four.field_five.field_six": UnresolvedPlaceholder,
		"field_one":                       "\"value-one\"",
		"field_seven":                     UnresolvedPlaceholder,
	}); !reflect.DeepEqual(coveredResource, expectedResource) {
		t.Errorf("found wrong fields in covered resource config: %#v, expected %#v", coveredResource, expectedResource)
	}
}

func TestReadConfigVariableTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/config_variable_test.go"})
	if err != nil {
		t.Fatalf("error reading config variable test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	if len(tests[0].Steps) != 1 {
		t.Fatalf("unexpected number of test steps: %d, expected 1", len(tests[0].Steps))
	}
	if configVariableResources, ok := tests[0].Steps[0][ResourceBlock]["config_variable"]; !ok {
		t.Errorf("did not find config_variable in %v", tests[0].Steps[0])
	} else if configVariableResource, ok := configVariableResources["basic"]; !ok {
		t.Errorf("did not find a resource in %v", configVariableResources)
	} else if expectedResource := (Block{"field_one": "\"value-one\""}); !reflect.DeepEqual(configVariableResource, expectedResource) {
		t.Errorf("found wrong fields in config variable config: %#v, expected %#v", configVariableResource, expectedResource)
	}
}

func TestReadMultipleResourcesTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/multiple_resource_test.go"})
	if err != nil {
		t.Fatalf("error reading multiple resources test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	if expectedSteps := []Step{
		{
			ResourceBlock: {
				"resource_one": {
					"instace_two":  {"field_one": "\"value-one\""},
					"instance_one": {"field_one": "\"value-one\""},
				},
				"resource_two": {
					"instace_one": {"field_one": "\"value-one\""},
					"instace_two": {"field_one": "\"value-one\""},
				},
			},
		},
		{
			ResourceBlock: {
				"resource_one": {
					"instace_two":  {"field_one": "\"value-two\""},
					"instance_one": {"field_one": "\"value-two\""},
				},
				"resource_two": {
					"instace_one": {"field_one": "\"value-two\""},
					"instace_two": {"field_one": "\"value-two\""},
				},
			},
		},
	}; !reflect.DeepEqual(tests[0].Steps, expectedSteps) {
		t.Errorf("found unexpected test steps for multiple resources: %#v, expected %#v", tests[0].Steps, expectedSteps)
	}
}

func TestReadSerialResourceTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/serial_resource_test.go"})
	if err != nil {
		t.Fatalf("error reading serial resource test file: %v", err)
	}
	if len(tests) != 2 {
		t.Fatalf("unexpected number of tests: %d, expected 2", len(tests))
	}
	if expectedTests := []*Test{
		{
			Name: "testAccSerialResource1",
			Steps: []Step{
				{
					ResourceBlock: {
						"serial_resource": {
							"resource": {"field_one": "\"value-one\""},
						},
					},
				},
			},
			PlanChecks: []StepPlanChecks{{}},
		},
		{
			Name: "testAccSerialResource2",
			Steps: []Step{
				{
					ResourceBlock: {
						"serial_resource": {
							"resource": {
								"field_two.field_three": "\"value-two\"",
							},
						},
					},
				},
			},
			PlanChecks: []StepPlanChecks{{}},
		},
	}; !reflect.DeepEqual(tests, expectedTests) {
		t.Errorf("found unexpected serialized tests: %v, expected %v", tests, expectedTests)
	}

}

func TestReadTableDrivenTestFile(t *testing.T) {
	// A table-driven test ranges over a map of test cases, not test functions,
	// so it must not be read as a serial test map.
	tests, err := ReadTestFiles([]string{"testdata/service/table_driven_test.go"})
	if err != nil {
		t.Fatalf("error reading table driven test file: %v", err)
	}
	if len(tests) != 0 {
		t.Errorf("unexpected tests read from table driven test file: %v", tests)
	}
}

func TestReadCrossFileTests(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/cross_file_1_test.go", "testdata/service/cross_file_2_test.go"})
	if err != nil {
		t.Fatalf("error reading cross file tests: %v", err)
	}

	expectedTests := []*Test{
		{
			Name: "testAccCrossFile1",
			Steps: []Step{
				{
					ResourceBlock: {
						"serial_resource": {
							"resource": {"field_one": "\"value-one\""},
						},
					},
				},
			},
			PlanChecks: []StepPlanChecks{{}},
		},
		{
			Name: "testAccCrossFile2",
			Steps: []Step{
				{
					ResourceBlock: {
						"serial_resource": {
							"resource": {
								"field_two.field_three": "\"value-two\"",
							},
						},
					},
				},
			},
			PlanChecks: []StepPlanChecks{{}},
		},
	}

	if len(tests) != len(expectedTests) {
		t.Fatalf("unexpected number of tests: %d, expected %d", len(tests), len(expectedTests))
	}

	if !reflect.DeepEqual(tests, expectedTests) {
		t.Errorf("found unexpected cross file tests: %v, expected %v", tests, expectedTests)
	}

}

func TestReadHelperFunctionCall(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/function_call_test.go"})
	if err != nil {
		t.Fatalf("error reading function call test: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	expectedTest := &Test{
		Name: "TestAccFunctionCallResource",
		Steps: []Step{
			{
				ResourceBlock: TypeLabels{
					"helped_resource": Blocks{
						"primary": Block{
							"field_one": "\"value-one\"",
						},
					},
					"helper_resource": Blocks{
						"default": Block{
							"field_one": "\"value-one\"",
						},
					},
				},
			},
		},
		PlanChecks: []StepPlanChecks{{}},
	}
	if !reflect.DeepEqual(tests[0], expectedTest) {
		t.Errorf("found unexpected tests using helper function: %v, expected %v", tests[0], expectedTest)
	}
}

func TestReadBlockTypesTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/block_types_test.go"})
	if err != nil {
		t.Fatalf("error reading block types test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	if len(tests[0].Steps) != 1 {
		t.Fatalf("unexpected number of test steps: %d, expected 1", len(tests[0].Steps))
	}
	step := tests[0].Steps[0]
	// Blocks with a type and a name label are read regardless of the block
	// type, blocks with any other number of labels are ignored, and each block
	// type gets its own bucket even when they all share a type label.
	if expectedStep := (Step{
		ResourceBlock: {
			"block_types_resource": {"resource": {"field_one": "var.var_one"}},
		},
		DataBlock: {
			"block_types_resource": {"data": {"field_two": "\"value-two\""}},
		},
		EphemeralBlock: {
			"block_types_resource": {"ephemeral": {"field_three": "\"value-three\""}},
		},
		ListBlock: {
			"block_types_resource": {"list_query": {"provider": "google"}},
		},
	}); !reflect.DeepEqual(step, expectedStep) {
		t.Errorf("found unexpected step: %#v, expected %#v", step, expectedStep)
	}
}

func TestReadWholeLineSubstitutionTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/whole_line_substitution_test.go"})
	if err != nil {
		t.Fatalf("error reading whole line substitution test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	if len(tests[0].Steps) != 1 {
		t.Fatalf("unexpected number of test steps: %d, expected 1", len(tests[0].Steps))
	}
	step := tests[0].Steps[0]
	// A substitution alone on its line is dropped, so neither the setup block
	// it would have injected at the top level nor the field it would have
	// injected inside a block body is recorded. Everything else still is.
	if expectedStep := (Step{
		ResourceBlock: {
			"whole_line_substitution": {
				"resource": {
					"field_one":              "\"value-one\"",
					"field_three.field_five": "\"value-five\"",
				},
			},
		},
	}); !reflect.DeepEqual(step, expectedStep) {
		t.Errorf("found unexpected step: %#v, expected %#v", step, expectedStep)
	}
}

func TestReadEscapedPercentTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/escaped_percent_test.go"})
	if err != nil {
		t.Fatalf("error reading escaped percent test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	if len(tests[0].Steps) != 3 {
		t.Fatalf("unexpected number of test steps: %d, expected 3", len(tests[0].Steps))
	}
	expectedSteps := []Step{
		// In a fmt.Sprintf template, an escaped percent sign is read as a
		// single percent sign, including when a verb letter follows it, while
		// a substitution is still replaced.
		{
			ResourceBlock: {
				"escaped_percent": {
					"resource": {
						"field_one":   "parseint(\"ff\", 16) % pow(2, 32)",
						"field_two":   "\"100%\"",
						"field_three": "\"%d\"",
						"field_four":  "\"__unresolved__\"",
					},
				},
			},
		},
		// In an acctest.Nprintf template, "%%" is not an escape, so the
		// substitution after the first percent sign is still replaced with the
		// literal value from the context map while preserving the leading "%".
		{
			ResourceBlock: {
				"escaped_percent": {
					"resource": {
						"field_one": "\"name-%value\"",
					},
				},
			},
		},
		// A key after an escaped percent sign in a fmt.Sprintf template is an
		// acctest.Nprintf substitution once the template is formatted.
		{
			ResourceBlock: {
				"escaped_percent": {
					"resource": {
						"field_one": "\"name-value\"",
						"field_two": "\"__unresolved__\"",
					},
				},
			},
		},
	}
	for i, expectedStep := range expectedSteps {
		if step := tests[0].Steps[i]; !reflect.DeepEqual(step, expectedStep) {
			t.Errorf("found unexpected step %d: %#v, expected %#v", i, step, expectedStep)
		}
	}
}

func TestReadExpectErrorTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/expect_error_test.go"})
	if err != nil {
		t.Fatalf("error reading expect error test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	// Steps with ExpectError, PlanOnly, Destroy, ImportState or RefreshState
	// set are skipped, so only the step that applies cleanly is recorded and
	// fields from the skipped steps are not.
	if len(tests[0].Steps) != 1 {
		t.Fatalf("unexpected number of test steps: %d, expected 1", len(tests[0].Steps))
	}
	step := tests[0].Steps[0]
	if expectedStep := (Step{
		ResourceBlock: {
			"expect_error_resource": {
				"resource": {
					"field_one": "\"value-one\"",
				},
			},
		},
	}); !reflect.DeepEqual(step, expectedStep) {
		t.Errorf("found unexpected step: %#v, expected %#v", step, expectedStep)
	}
}

func TestReadFormattingCallTestFile(t *testing.T) {
	tests, err := ReadTestFiles([]string{"testdata/service/formatting_call_test.go"})
	if err != nil {
		t.Fatalf("error reading formatting call test file: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("unexpected number of tests: %d, expected 1", len(tests))
	}
	// A config is read the same way wherever it is assembled: inline in the
	// step or in a config func, from a literal, a shared base config, a
	// concatenation of the two, or a call to another config func.
	if expectedSteps := []Step{
		{
			ResourceBlock: {
				"formatting_call_inline": {"inline": {"field_two": "\"__unresolved__\""}},
			},
		},
		{
			ResourceBlock: {
				"formatting_call_base":   {"base": {"field_one": "\"value-one\""}},
				"formatting_call_concat": {"concat": {"field_three": "\"__unresolved__\""}},
			},
		},
		{
			// The string passed to the nested config func is a value to
			// interpolate, not a config.
			ResourceBlock: {
				"formatting_call_string_arg": {"string_arg": {"field_four": "\"__unresolved__\""}},
			},
		},
		{
			ResourceBlock: {
				"formatting_call_base":       {"base": {"field_one": "\"value-one\""}},
				"formatting_call_string_arg": {"string_arg": {"field_four": "\"__unresolved__\""}},
			},
		},
		{
			ResourceBlock: {
				"formatting_call_literal": {"literal": {"field_six": "\"value-six\""}},
			},
		},
		{
			// fmt.Sprint has no template: every argument is part of the config,
			// so both the shared base resource in Args[0] and the resource in
			// Args[1] must be recorded.
			ResourceBlock: {
				"formatting_call_base":   {"base": {"field_one": "\"value-one\""}},
				"formatting_call_sprint": {"sprint": {"field_seven": "\"__unresolved__\""}},
			},
		},
	}; !reflect.DeepEqual(tests[0].Steps, expectedSteps) {
		t.Errorf("found unexpected steps: %#v, expected %#v", tests[0].Steps, expectedSteps)
	}
}

func TestReadNonFormattingCallTestFile(t *testing.T) {
	// Only known formatting functions return their first argument's config;
	// calling any other cross-package helper must return a "not a config
	// formatting function" error rather than recording its first argument as
	// coverage. This fixture is written to a temp dir because detector_test.go
	// runs ReadAllTests over testdata/ and fails on any intentional read error.
	testFile := filepath.Join(t.TempDir(), "non_formatting_call_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccNonFormattingCall(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: acctest.EchoResourceConfig(` + "`" + `
resource "non_formatting_call_decoy" "decoy" {
  field_one = "value-one"
}
` + "`" + `, "echo"),
			},
		},
	})
}
`
	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	tests, errs := ReadTestFiles([]string{testFile})
	err, ok := errs["TestAccNonFormattingCall"]
	if !ok {
		t.Fatalf("expected an error for TestAccNonFormattingCall, got %v", errs)
	}
	if !strings.Contains(err.Error(), "is not a config formatting function") {
		t.Errorf("unexpected error %q, expected it to contain %q", err.Error(), "is not a config formatting function")
	}
	if len(tests) != 1 || len(tests[0].Steps) != 1 {
		t.Fatalf("unexpected tests %#v", tests)
	}
	if len(tests[0].Steps[0]) != 0 {
		t.Errorf("expected empty step when config call is not a formatting function, got %#v", tests[0].Steps[0])
	}
}

func TestReadConfigCallExpr(t *testing.T) {
	for _, tc := range []struct {
		name     string
		expr     string
		expected string
		wantErr  string
	}{
		{
			name:     "sprintf-template",
			expr:     "fmt.Sprintf(`resource \"a\" \"b\" {}`, name)",
			expected: "resource \"a\" \"b\" {}",
		},
		{
			name:     "nprintf-template",
			expr:     "acctest.Nprintf(`resource \"a\" \"b\" {}`, context)",
			expected: "resource \"a\" \"b\" {}",
		},
		{
			// Sprint has no template: every argument is part of the config.
			name:     "sprint-concatenation",
			expr:     "fmt.Sprint(`resource \"a\" \"b\" {}`, `resource \"c\" \"d\" {}`)",
			expected: "resource \"a\" \"b\" {}resource \"c\" \"d\" {}",
		},
		{
			// Only a formatting function is known to return its first
			// argument's config. Reading the first argument of anything else
			// would report fields as covered that the test may never apply.
			name:    "non-formatting-call",
			expr:    "acctest.EchoResourceConfig(`resource \"a\" \"b\" {}`, \"echo\")",
			wantErr: "is not a config formatting function",
		},
		{
			name:    "undeclared-config-func",
			expr:    "testAccUndeclared(\"name\")",
			wantErr: "failed to find function declaration testAccUndeclared",
		},
		{
			name:    "formatting-call-without-arguments",
			expr:    "fmt.Sprintf()",
			wantErr: "failed to find a config template in call to fmt.Sprintf",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expr, err := parser.ParseExpr(tc.expr)
			if err != nil {
				t.Fatalf("error parsing %s: %v", tc.expr, err)
			}
			callExpr, ok := expr.(*ast.CallExpr)
			if !ok {
				t.Fatalf("%s is not a call expression", tc.expr)
			}
			configStr, err := readConfigCallExpr(callExpr, map[string]*ast.FuncDecl{}, map[string]*ast.BasicLit{}, nil)
			if tc.wantErr != "" {
				if err == nil {
					t.Errorf("expected an error containing %q reading %s, read %q", tc.wantErr, tc.expr, configStr)
				} else if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("unexpected error %q reading %s, expected it to contain %q", err.Error(), tc.expr, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("error reading %s: %v", tc.expr, err)
			}
			if configStr != tc.expected {
				t.Errorf("read %q from %s, expected %q", configStr, tc.expr, tc.expected)
			}
		})
	}
}

func TestFlattenBlock(t *testing.T) {
	for _, tc := range []struct {
		name        string
		unflattened Block
		flattened   Block
	}{
		{
			name:        "empty-resource",
			unflattened: Block{},
			flattened:   Block{},
		},
		{
			name: "no-nested-fields",
			unflattened: Block{
				"a": "b",
				"c": "d",
			},
			flattened: Block{
				"a": "b",
				"c": "d",
			},
		},
		{
			name: "nested-fields",
			unflattened: Block{
				"a": Block{
					"b": Block{
						"c": "d",
					},
				},
				"e": "f",
			},
			flattened: Block{
				"a.b.c": "d",
				"e":     "f",
			},
		},
	} {
		if got := flattenBlock(tc.unflattened, ""); !reflect.DeepEqual(got, tc.flattened) {
			t.Errorf("unexpected result of flattening in test %s, expected %v, got %v", tc.name, tc.flattened, got)
		}
	}
}

func TestReadContextMapSubstitution(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "context_map_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccContextMapSteps(t *testing.T) {
	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"str_field":      "val-one",
		"int_field":      10,
		"bool_field":     false,
		"optional_block": "nested {\n    child = \"c1\"\n  }",
		"random_suffix":  randomSuffix,
	}

	context_1 := map[string]interface{}{
		"str_field":      "val-two",
		"int_field":      20,
		"bool_field":     true,
		"optional_block": "",
		"random_suffix":  randomSuffix,
	}

	context_2 := map[string]interface{}{
		"str_field":      nil,
		"int_field":      nil,
		"bool_field":     "null",
		"optional_block": "",
		"random_suffix":  randomSuffix,
	}

	// All values are non-literal; callee parameter "context" must not inherit
	// Step 0's local "context" variable from the caller.
	context_3 := map[string]interface{}{
		"str_field":     randomSuffix,
		"int_field":     randomSuffix,
		"bool_field":    randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: testAccContextMapConfig(context),
			},
			{
				Config: testAccContextMapConfig(context_1),
			},
			{
				Config: testAccContextMapConfig(context_2),
			},
			{
				Config: testAccContextMapConfig(context_3),
			},
		},
	})
}

func testAccContextMapConfig(context map[string]interface{}) string {
	return acctest.Nprintf(` + "`" + `
resource "my_resource" "primary" {
  name       = "tf-test-%{random_suffix}"
  str_field  = "%{str_field}"
  prefixed   = "pfx-%{str_field}"
  int_field  = %{int_field}
  bool_field = %{bool_field}
  %{optional_block}
}
` + "`" + `, context)
}
`
	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	tests, errs := ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors reading context map test file: %v", errs)
	}
	if len(tests) != 1 || len(tests[0].Steps) != 4 {
		t.Fatalf("expected 1 test with 4 steps, got %#v", tests)
	}
	expectedStep0 := Block{
		"name":         "\"tf-test-__unresolved__\"",
		"str_field":    "\"val-one\"",
		"prefixed":     "\"pfx-val-one\"",
		"int_field":    "10",
		"bool_field":   "false",
		"nested.child": "\"c1\"",
	}
	if got0 := tests[0].Steps[0][ResourceBlock]["my_resource"]["primary"]; !reflect.DeepEqual(got0, expectedStep0) {
		t.Errorf("step 0 mismatch: got %#v, expected %#v", got0, expectedStep0)
	}
	expectedStep1 := Block{
		"name":       "\"tf-test-__unresolved__\"",
		"str_field":  "\"val-two\"",
		"prefixed":   "\"pfx-val-two\"",
		"int_field":  "20",
		"bool_field": "true",
	}
	if got1 := tests[0].Steps[1][ResourceBlock]["my_resource"]["primary"]; !reflect.DeepEqual(got1, expectedStep1) {
		t.Errorf("step 1 mismatch: got %#v, expected %#v", got1, expectedStep1)
	}
	expectedStep2 := Block{
		"name":       "\"tf-test-__unresolved__\"",
		"str_field":  "null",
		"prefixed":   "\"pfx-null\"",
		"int_field":  "null",
		"bool_field": "null",
	}
	got2 := tests[0].Steps[2][ResourceBlock]["my_resource"]["primary"]
	if !reflect.DeepEqual(got2, expectedStep2) {
		t.Errorf("step 2 mismatch: got %#v, expected %#v", got2, expectedStep2)
	}
	if !IsNullValue(got2["str_field"]) || IsNullValue(got2["prefixed"]) || !IsNullValue("null\x00null") || IsNullValue("\"a\"\x00null") {
		t.Errorf("unexpected IsNullValue results on step 2: %#v", got2)
	}
	expectedStep3 := Block{
		"name":       "\"tf-test-__unresolved__\"",
		"str_field":  "\"__unresolved__\"",
		"prefixed":   "\"pfx-__unresolved__\"",
		"int_field":  UnresolvedPlaceholder,
		"bool_field": UnresolvedPlaceholder,
	}
	if got3 := tests[0].Steps[3][ResourceBlock]["my_resource"]["primary"]; !reflect.DeepEqual(got3, expectedStep3) {
		t.Errorf("step 3 mismatch: got %#v, expected %#v", got3, expectedStep3)
	}
}

func TestReadContextMapAttributeIdentifier(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "context_map_attr_ident_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccContextMapAttrIdent(t *testing.T) {
	context := map[string]interface{}{
		"network": "network-1",
		"label":   "key1",
	}

	context_1 := map[string]interface{}{
		"network": "network-2",
		"label":   "key2",
	}

	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: testAccContextMapAttrIdentConfig(context),
			},
			{
				Config: testAccContextMapAttrIdentConfig(context_1),
			},
		},
	})
}

func testAccContextMapAttrIdentConfig(context map[string]interface{}) string {
	return acctest.Nprintf(` + "`" + `
resource "my_resource" "primary" {
  network_url = google_compute_network.%{network}.self_link
  api_key_id  = google_apikeys_key.%{label}.uid
  depends_on  = [google_compute_network.%{network}]
}
` + "`" + `, context)
}
`
	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	tests, errs := ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors reading attribute identifier context map test file: %v", errs)
	}
	if len(tests) != 1 || len(tests[0].Steps) != 2 {
		t.Fatalf("expected 1 test with 2 steps, got %#v", tests)
	}
	got0 := tests[0].Steps[0][ResourceBlock]["my_resource"]["primary"]
	if got0["network_url"] != "google_compute_network.network-1.self_link" || got0["api_key_id"] != "google_apikeys_key.key1.uid" {
		t.Errorf("step 0 mismatch: got %#v", got0)
	}
	got1 := tests[0].Steps[1][ResourceBlock]["my_resource"]["primary"]
	if got1["network_url"] != "google_compute_network.network-2.self_link" || got1["api_key_id"] != "google_apikeys_key.key2.uid" {
		t.Errorf("step 1 mismatch: got %#v", got1)
	}
}

func TestReadEmptyAndRepeatedNestedBlocks(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "empty_and_repeated_blocks_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccEmptyAndRepeatedBlocks(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "my_resource" "primary" {
  empty_config {}
  items {
    name = "first"
  }
  items {
    name = "second"
  }
}
` + "`" + `,
			},
		},
	})
}
`
	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	tests, errs := ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(tests) != 1 || len(tests[0].Steps) != 1 {
		t.Fatalf("expected 1 test with 1 step, got %#v", tests)
	}
	expected := Block{
		"empty_config": "{}",
		"items.name":   "\"first\"\x00\"second\"",
	}
	if got := tests[0].Steps[0][ResourceBlock]["my_resource"]["primary"]; !reflect.DeepEqual(got, expected) {
		t.Errorf("got %#v, expected %#v", got, expected)
	}
}

func TestReadRepeatedNestedBlocksPositionalAlignment(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "repeated_alignment_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

func TestAccRepeatedAlignment(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `
resource "my_resource" "primary" {
  items {
    name = "first"
    nested_empty {}
  }
  items {
    name    = "second"
    enabled = true
    sub {
      flag = false
    }
  }
  items {
    name = "third"
    sub {}
  }
}
` + "`" + `,
			},
		},
	})
}
`
	if err := os.WriteFile(testFile, []byte(src), 0o600); err != nil {
		t.Fatalf("error writing temp test file: %v", err)
	}
	tests, errs := ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(tests) != 1 || len(tests[0].Steps) != 1 {
		t.Fatalf("expected 1 test with 1 step, got %#v", tests)
	}
	expected := Block{
		"items.name":         "\"first\"\x00\"second\"\x00\"third\"",
		"items.enabled":      "null\x00true\x00null",
		"items.nested_empty": "{}",
		"items.sub.flag":     "null\x00false\x00null",
	}
	if got := tests[0].Steps[0][ResourceBlock]["my_resource"]["primary"]; !reflect.DeepEqual(got, expected) {
		t.Errorf("got %#v, expected %#v", got, expected)
	}
}

func TestReadConfigPlanChecks(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "plan_checks_test.go")
	src := `package service_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/acctest"
)

const pkgResourceAddr = "my_resource.pkg"

func TestAccConfigPlanChecks(t *testing.T) {
	localAddr := "my_resource.primary"
	expectUpdate := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(localAddr, plancheck.ResourceActionUpdate),
		},
	}

	acctest.VcrTest(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: ` + "`" + `resource "my_resource" "primary" { field_one = "v1" }` + "`" + `,
			},
			{
				ResourceName: localAddr,
				ImportState:  true,
			},
			{
				Config: ` + "`" + `resource "my_resource" "primary" { field_one = "v2" }` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("my_resource.primary", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction(pkgResourceAddr, plancheck.ResourceActionNoop),
					},
				},
			},
			{
				ConfigPlanChecks: expectUpdate,
				Config:           ` + "`" + `resource "my_resource" "primary" { field_one = "v3" }` + "`" + `,
			},
			{
				Config: ` + "`" + `resource "my_resource" "primary" { field_one = "v4" }` + "`" + `,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(localAddr, plancheck.ResourceActionReplace),
						acctest.ExpectNoDelete(),
						plancheck.ExpectEmptyPlan(),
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
	tests, errs := ReadTestFiles([]string{testFile})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(tests) != 1 || len(tests[0].Steps) != 4 {
		t.Fatalf("expected 1 test with 4 apply steps, got %#v", tests)
	}
	wantPlanChecks := []StepPlanChecks{
		{},
		{
			ResourceActions: map[string]string{
				"my_resource.primary": "ResourceActionUpdate",
				"my_resource.pkg":     "ResourceActionNoop",
			},
		},
		{
			ResourceActions: map[string]string{
				"my_resource.primary": "ResourceActionUpdate",
			},
		},
		{
			ResourceActions: map[string]string{
				"my_resource.primary": "ResourceActionReplace",
			},
			ExpectNoDelete:  true,
			ExpectEmptyPlan: true,
		},
	}
	if !reflect.DeepEqual(tests[0].PlanChecks, wantPlanChecks) {
		t.Errorf("PlanChecks = %#v, want %#v", tests[0].PlanChecks, wantPlanChecks)
	}
}
