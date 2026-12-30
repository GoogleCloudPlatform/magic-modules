package breaking_changes

import (
	"sort"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestRemovingAFieldMessages(t *testing.T) {
	for _, tc := range resourceSchemaRule_RemovingAField_TestCases {
		gotMessages := RemovingAFieldMessages("resource", tc.resourceDiff)

		if len(gotMessages) != len(tc.expectedFields) {
			t.Errorf("RemovingAFieldMessages(%v) got %d messages; want %d", tc.name, len(gotMessages), len(tc.expectedFields))
			continue
		}
		wantFields := tc.expectedFields
		sort.Strings(wantFields)
		sort.Strings(gotMessages)
		for i, field := range wantFields {
			if !strings.Contains(gotMessages[i], field) {
				t.Errorf("RemovingAFieldMessages(%v) got message %q; want field %q", tc.name, gotMessages[i], field)
			}
		}
	}
}

func TestAddingExactlyOneOfMessages(t *testing.T) {
	for _, tc := range resourceSchemaRule_AddingExactlyOneOf_TestCases {
		gotMessages := AddingExactlyOneOfMessages("resource", tc.resourceDiff)
		if len(gotMessages) != len(tc.expectedFields) {
			t.Errorf("AddingExactlyOneOfMessages(%v) got %d messages; want %d", tc.name, len(gotMessages), len(tc.expectedFields))
			continue
		}
		wantFields := tc.expectedFields
		sort.Strings(wantFields)
		sort.Strings(gotMessages)
		for i, field := range wantFields {
			if !strings.Contains(gotMessages[i], field) {
				t.Errorf("AddingExactlyOneOfMessages(%v) got message %q; want field %q", tc.name, gotMessages[i], field)
			}
		}
	}

}

func TestAddingConflictsWithMessages(t *testing.T) {
	for _, tc := range resourceSchemaRule_AddingConflictsWith_TestCases {
		gotMessages := AddingConflictsWithMessages("resource", tc.resourceDiff)
		if len(gotMessages) != len(tc.expectedFields) {
			t.Errorf("AddingConflictsWithMessages(%v) got %d messages (%v); want %d (%v)", tc.name, len(gotMessages), gotMessages, len(tc.expectedFields), tc.expectedFields)
			continue
		}
		wantFields := append([]string(nil), tc.expectedFields...)
		sort.Strings(wantFields)
		sort.Strings(gotMessages)
		for i, field := range wantFields {
			if !strings.Contains(gotMessages[i], field) {
				t.Errorf("AddingConflictsWithMessages(%v) got message %q; want %q", tc.name, gotMessages[i], field)
			}
		}
	}
}

type resourceSchemaTestCase struct {
	name           string
	resourceDiff   diff.ResourceDiff
	expectedFields []string
}

var resourceSchemaRule_RemovingAField_TestCases = []resourceSchemaTestCase{
	{
		name: "control",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": diff.FieldDiff{
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
			},
		},
		expectedFields: []string{},
	},
	{
		name: "adding a field",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": diff.FieldDiff{
					Old: nil,
					New: &schema.Schema{Description: "beep", Optional: true},
				},
			},
		},
		expectedFields: []string{},
	},
	{
		name: "removing a field",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": diff.FieldDiff{
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: nil,
				},
			},
		},
		expectedFields: []string{"field-a"},
	},
	{
		name: "removing multiple fields",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": diff.FieldDiff{
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: nil,
				},
				"field-b": diff.FieldDiff{
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: nil,
				},
			},
		},
		expectedFields: []string{"field-a", "field-b"},
	},
	{
		name: "removing explicit top-level id is not breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"id": diff.FieldDiff{
					Old: &schema.Schema{Type: schema.TypeString, Computed: true},
					New: nil,
				},
			},
		},
		expectedFields: []string{},
	},
	{
		name: "removing nested id is breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"parent.id": diff.FieldDiff{
					Old: &schema.Schema{Type: schema.TypeString, Computed: true},
					New: nil,
				},
			},
		},
		expectedFields: []string{"parent.id"},
	},
}

var resourceSchemaRule_AddingExactlyOneOf_TestCases = []resourceSchemaTestCase{
	{
		name: "no changes",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
			},
		},
	},
	{
		name: "adding an existing field to exactly-one-of",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b,field-c": {"field-a": {}, "field-b": {}, "field-c": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
				"field-c": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
			},
		},
		expectedFields: []string{"field-c"},
	},
	{
		name: "adding new fields to new exactly-one-of",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: nil,
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: nil,
					New: &schema.Schema{Description: "boop", Optional: true},
				},
			},
		},
		expectedFields: []string{"field-a", "field-b"},
	},
	{
		name: "adding new exactly-one-of with an existing field",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a": {"field-a": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
			},
		},
		expectedFields: []string{"field-a"},
	},
	{
		name: "adding a new field to exactly-one-of",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b,field-c": {"field-a": {}, "field-b": {}, "field-c": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
				"field-c": {
					Old: nil,
					New: &schema.Schema{Description: "woop", Optional: true},
				},
			},
		},
	},
	{
		name: "adding a new field to exactly-one-of while removing an existing field",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-c": {"field-a": {}, "field-c": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
				"field-c": {
					Old: nil,
					New: &schema.Schema{Description: "woop", Optional: true},
				},
			},
		},
		expectedFields: []string{"field-a"},
	},
	{
		name: "switching a field from required to ExactlyOneOf with just that field",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a": {"field-a": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Required: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
			},
		},
	},
	{
		name: "switching a field from ExactlyOneOf with just that field to required",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a": {"field-a": {}},
					},
				},
				New: diff.ResourceFieldSets{},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Required: true},
				},
			},
		},
	},
	{
		name: "adding ExactlyOneOf to an existing required field (removing required) and also one or more newly-introduced fields",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b,field-c": {"field-a": {}, "field-b": {}, "field-c": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Required: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: nil,
					New: &schema.Schema{Description: "boop", Optional: true},
				},
				"field-c": {
					Old: nil,
					New: &schema.Schema{Description: "woop", Optional: true},
				},
			},
		},
	},
	{
		name: "adding ExactlyOneOf to new fields that are all within a newly-added, optional ancestor",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"parent.field-a,parent.field-b": {"parent.field-a": {}, "parent.field-b": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"parent": {
					Old: nil,
					New: &schema.Schema{Description: "parent", Optional: true, Type: schema.TypeList},
				},
				"parent.field-a": {
					Old: nil,
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"parent.field-b": {
					Old: nil,
					New: &schema.Schema{Description: "boop", Optional: true},
				},
			},
		},
	},
	{
		name: "adding ExactlyOneOf to new fields within a new required block nested inside a newly-added, optional ancestor",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"parent.child.field-a,parent.child.field-b": {"parent.child.field-a": {}, "parent.child.field-b": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"parent": {
					Old: nil,
					New: &schema.Schema{Description: "parent", Optional: true, Type: schema.TypeList},
				},
				"parent.child": {
					Old: nil,
					New: &schema.Schema{Description: "child", Required: true, Type: schema.TypeList},
				},
				"parent.child.field-a": {
					Old: nil,
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"parent.child.field-b": {
					Old: nil,
					New: &schema.Schema{Description: "boop", Optional: true},
				},
			},
		},
	},
	{
		name: "adding ExactlyOneOf to existing fields that are all within an existing, optional ancestor",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"parent.field-a,parent.field-b": {"parent.field-a": {}, "parent.field-b": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"parent": {
					Old: &schema.Schema{Description: "parent", Optional: true, Type: schema.TypeList},
					New: &schema.Schema{Description: "parent", Optional: true, Type: schema.TypeList},
				},
				"parent.field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"parent.field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
			},
		},
		expectedFields: []string{"parent.field-a", "parent.field-b"},
	},
	{
		name: "removing some fields from an ExactlyOneOf",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b,field-c": {"field-a": {}, "field-b": {}, "field-c": {}},
					},
				},
				New: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
				"field-c": {
					Old: &schema.Schema{Description: "woop", Optional: true},
					New: &schema.Schema{Description: "woop", Optional: true},
				},
			},
		},
		expectedFields: []string{"field-a", "field-b"},
	},
	{
		name: "removing an entire ExactlyOneOf",
		resourceDiff: diff.ResourceDiff{
			FieldSets: diff.ResourceFieldSetsDiff{
				Old: diff.ResourceFieldSets{
					ExactlyOneOf: map[string]diff.FieldSet{
						"field-a,field-b": {"field-a": {}, "field-b": {}},
					},
				},
				New: diff.ResourceFieldSets{},
			},
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Description: "beep", Optional: true},
					New: &schema.Schema{Description: "beep", Optional: true},
				},
				"field-b": {
					Old: &schema.Schema{Description: "boop", Optional: true},
					New: &schema.Schema{Description: "boop", Optional: true},
				},
			},
		},
	},
}

var resourceSchemaRule_AddingConflictsWith_TestCases = []resourceSchemaTestCase{
	{
		name: "no changes",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Optional: true, ConflictsWith: []string{"field-b"}},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-b"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Optional: true, ConflictsWith: []string{"field-b"}},
					"field-b": {Optional: true},
				},
			},
		},
	},
	{
		name: "adding conflict between two existing optional fields (one side)",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-b"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Optional: true},
					"field-b": {Optional: true},
				},
			},
		},
		expectedFields: []string{"`field-a` and `field-b`"},
	},
	{
		name: "adding conflict between two existing optional fields (mutual, deduplicated)",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-b"}},
				},
				"field-b": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-a"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Optional: true},
					"field-b": {Optional: true},
				},
			},
		},
		expectedFields: []string{"`field-a` and `field-b`"},
	},
	{
		name: "adding conflict with a new field is not breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-c"}},
				},
				"field-c": {
					Old: nil,
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-a"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Optional: true},
				},
			},
		},
	},
	{
		name: "making an existing asymmetric conflict symmetric is not breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-b": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-a"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Optional: true, ConflictsWith: []string{"field-b"}},
					"field-b": {Optional: true},
				},
			},
		},
	},
	{
		name: "adding conflict with computed-only old field is not breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-b"}},
				},
				"field-b": {
					Old: &schema.Schema{Computed: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-a"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Optional: true},
					"field-b": {Computed: true},
				},
			},
		},
	},
	{
		name: "adding conflict with field under computed-only old ancestor is not breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"parent.0.field-b"}},
				},
				"parent.field-b": {
					Old: &schema.Schema{Optional: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-a"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a":        {Optional: true},
					"parent":         {Computed: true},
					"parent.field-b": {Optional: true},
				},
			},
		},
	},
	{
		name: "relaxing required old field to optional with conflict is breaking",
		resourceDiff: diff.ResourceDiff{
			Fields: map[string]diff.FieldDiff{
				"field-a": {
					Old: &schema.Schema{Required: true},
					New: &schema.Schema{Optional: true, ConflictsWith: []string{"field-b"}},
				},
			},
			FlattenedSchema: diff.FlattenedSchemaRaw{
				Old: map[string]*schema.Schema{
					"field-a": {Required: true},
					"field-b": {Optional: true},
				},
			},
		},
		expectedFields: []string{"`field-a` and `field-b`"},
	},
}
