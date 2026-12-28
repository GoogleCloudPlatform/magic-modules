package mmv1lint

import (
	"strings"
	"testing"
)

type wantEmptyObjectFinding struct {
	line       int
	msgSubstrs []string
}

func TestEmptyObjectRule(t *testing.T) {
	tests := []struct {
		name   string
		path   string // defaults to mmv1/products/foo/Bar.yaml
		before string
		after  string
		want   []wantEmptyObjectFinding
	}{
		{
			name: "promotion of writable fields",
			before: `properties:
  - {name: missingBoth, type: EmptyObject}
  - {name: missingSev, type: EmptyObject}
  - {name: falseAeo, type: EmptyObject}
  - {name: quotedAeo, type: EmptyObject}
  - {name: roToRw, type: EmptyObject, output: true}
  - {name: okBetaChild, type: EmptyObject}
`,
			after: `properties:
  - name: missingBoth
    type: NestedObject
    properties: [{name: a, type: String}]
  - name: missingSev
    type: NestedObject
    allow_empty_object: true
    properties: [{name: a, type: String}]
  - name: falseAeo
    type: NestedObject
    allow_empty_object: false
    send_empty_value: true
    properties: [{name: a, type: String}]
  - name: quotedAeo
    type: NestedObject
    allow_empty_object: 'true'
    send_empty_value: true
    properties: [{name: a, type: String}]
  - name: roToRw
    type: NestedObject
    allow_empty_object: true
    properties: [{name: a, type: String}]
  - name: okBetaChild
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: [{name: a, type: String, min_version: beta}]
`,
			want: []wantEmptyObjectFinding{
				{line: 3, msgSubstrs: []string{"promoting `missingBoth`", "`allow_empty_object: true`", "`send_empty_value: true`"}},
				{line: 6, msgSubstrs: []string{"promoting `missingSev`", "`send_empty_value: true`"}},
				{line: 11, msgSubstrs: []string{"promoting `falseAeo`", "`allow_empty_object: true`"}},
				{line: 16, msgSubstrs: []string{"promoting `quotedAeo`", "`allow_empty_object: true`"}},
				{line: 20, msgSubstrs: []string{"promoting `roToRw`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "promotion of output-only fields and under output-only ancestors",
			before: `properties:
  - {name: okRo, type: EmptyObject, output: true}
  - {name: badRo, type: EmptyObject, output: true}
  - name: status
    type: NestedObject
    output: true
    properties: [{name: ready, type: EmptyObject}]
  - name: items
    type: Array
    output: true
    item_type:
      type: NestedObject
      properties: [{name: marker, type: EmptyObject}]
  - name: entries
    type: Map
    output: true
    value_type:
      type: NestedObject
      properties: [{name: missingAeo, type: EmptyObject}]
`,
			after: `properties:
  - name: okRo
    type: NestedObject
    output: true
    allow_empty_object: true
    properties: [{name: s, type: String}]
  - name: badRo
    type: NestedObject
    output: true
    properties: [{name: s, type: String}]
  - name: status
    type: NestedObject
    output: true
    properties:
      - {name: ready, type: NestedObject, allow_empty_object: true, properties: [{name: s, type: String}]}
  - name: items
    type: Array
    output: true
    item_type:
      type: NestedObject
      properties:
        - {name: marker, type: NestedObject, allow_empty_object: true, properties: [{name: s, type: String}]}
  - name: entries
    type: Map
    output: true
    value_type:
      type: NestedObject
      properties:
        - name: missingAeo
          type: NestedObject
          properties: [{name: s, type: String}]
`,
			want: []wantEmptyObjectFinding{
				{line: 8, msgSubstrs: []string{"promoting `badRo`", "must set `allow_empty_object: true` to preserve"}},
				{line: 30, msgSubstrs: []string{"promoting `missingAeo`", "must set `allow_empty_object: true` to preserve"}},
			},
		},
		{
			name: "flag-drop detects removed and set-to-false flags",
			before: `properties:
  - {name: removedAeo, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: a, type: String}]}
  - {name: removedSev, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: a, type: String}]}
  - {name: flippedBoth, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: a, type: String}]}
`,
			after: `properties:
  - name: removedAeo
    type: NestedObject
    send_empty_value: true
    properties: [{name: a, type: String}]
  - name: removedSev
    type: NestedObject
    allow_empty_object: true
    properties: [{name: a, type: String}]
  - name: flippedBoth
    type: NestedObject
    allow_empty_object: false
    send_empty_value: false
    properties: [{name: a, type: String}]
`,
			want: []wantEmptyObjectFinding{
				{line: 3, msgSubstrs: []string{"`removedAeo`", "`allow_empty_object: true`"}},
				{line: 7, msgSubstrs: []string{"`removedSev`", "`send_empty_value: true`"}},
				{line: 12, msgSubstrs: []string{"`flippedBoth`", "`allow_empty_object: true`"}},
				{line: 13, msgSubstrs: []string{"`flippedBoth`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "flag-drop allows dropping send_empty_value when output-only or under output ancestor",
			before: `properties:
  - {name: legacyRo, type: NestedObject, output: true, allow_empty_object: true, send_empty_value: true, properties: [{name: a, type: String}]}
  - name: parent
    type: NestedObject
    properties:
      - {name: child, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: b, type: String}]}
  - {name: roDropsAeo, type: NestedObject, output: true, allow_empty_object: true, properties: [{name: c, type: String}]}
`,
			after: `properties:
  - {name: legacyRo, type: NestedObject, output: true, allow_empty_object: true, properties: [{name: a, type: String}]}
  - name: parent
    type: NestedObject
    output: true
    properties:
      - {name: child, type: NestedObject, allow_empty_object: true, properties: [{name: b, type: String}]}
  - name: roDropsAeo
    type: NestedObject
    output: true
    properties: [{name: c, type: String}]
`,
			want: []wantEmptyObjectFinding{
				{line: 9, msgSubstrs: []string{"`roDropsAeo`", "`allow_empty_object: true`"}},
			},
		},
		{
			name: "allows migration, Array cleanup, send_empty_value without allow_empty_object, deletion, and removing false",
			before: `properties:
  - {name: migratedRw, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: []}
  - {name: migratedRo, type: NestedObject, output: true, allow_empty_object: true, properties: []}
  - {name: recipients, type: Array, allow_empty_object: true, send_empty_value: true, item_type: {type: String}}
  - {name: sevOnly, type: NestedObject, send_empty_value: true, properties: [{name: a, type: String}]}
  - {name: deleted, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: x, type: String}]}
  - {name: wasFalse, type: NestedObject, allow_empty_object: false, send_empty_value: false, properties: [{name: y, type: String}]}
`,
			after: `properties:
  - {name: migratedRw, type: EmptyObject}
  - {name: migratedRo, type: EmptyObject, output: true}
  - {name: recipients, type: Array, item_type: {type: String}}
  - {name: sevOnly, type: NestedObject, properties: [{name: a, type: String}]}
  - {name: wasFalse, type: NestedObject, properties: [{name: y, type: String}]}
`,
		},
		{
			name: "skips excluded fields and excluded ancestors",
			before: `properties:
  - {name: direct, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: a, type: String}]}
  - name: arr
    type: Array
    item_type:
      type: NestedObject
      properties: [{name: nested, type: EmptyObject}]
`,
			after: `properties:
  - {name: direct, type: NestedObject, exclude: true, properties: []}
  - name: arr
    type: Array
    exclude: true
    item_type:
      type: NestedObject
      properties:
        - {name: nested, type: NestedObject, properties: [{name: x, type: String}]}
        - {name: brandNew, type: NestedObject, properties: []}
`,
		},
		{
			name:   "skips resource with exclude_resource true",
			before: "properties:\n  - {name: cfg, type: NestedObject, allow_empty_object: true, properties: [{name: a, type: String}]}\n",
			after:  "exclude_resource: true\nproperties:\n  - {name: cfg, type: NestedObject, properties: []}\n",
		},
		{
			name:  "skips resource with top-level exclude true",
			after: "exclude: true\nproperties:\n  - {name: cfg, type: NestedObject, properties: []}\n",
		},
		{
			name:   "un-excluding a field with properties: [] flags it",
			before: "properties:\n  - {name: cfg, type: NestedObject, exclude: true, properties: []}\n",
			after: `properties:
  - name: cfg
    type: NestedObject
    properties: []
`,
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"`cfg`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "flags new direct empty NestedObject across sections and skips item_type/value_type",
			after: `parameters:
  - name: paramCfg
    type: NestedObject
    properties: []
properties:
  - {name: items, type: Array, item_type: {type: NestedObject, properties: []}}
  - name: itemsWithChild
    type: Array
    item_type:
      type: NestedObject
      properties:
        - name: arrChild
          type: NestedObject
          properties: []
  - {name: dict, type: Map, value_type: {type: NestedObject, properties: []}}
  - name: dictWithChild
    type: Map
    value_type:
      type: NestedObject
      properties:
        - name: mapChild
          type: NestedObject
          properties: []
  - {name: betaOnlyChild, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: sub, type: String, min_version: beta}]}
virtual_fields:
  - name: virtCfg
    type: NestedObject
    properties: []
`,
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"`paramCfg`", "use `type: EmptyObject`"}},
				{line: 14, msgSubstrs: []string{"`arrChild`", "use `type: EmptyObject`"}},
				{line: 23, msgSubstrs: []string{"`mapChild`", "use `type: EmptyObject`"}},
				{line: 28, msgSubstrs: []string{"`virtCfg`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "flags NestedObject newly emptied or changed from EmptyObject",
			before: `properties:
  - {name: emptied, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: [{name: old, type: String}]}
  - {name: fromEmpty, type: EmptyObject}
`,
			after: `properties:
  - name: emptied
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: fromEmpty
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
`,
			want: []wantEmptyObjectFinding{
				{line: 6, msgSubstrs: []string{"`emptied`", "use `type: EmptyObject`"}},
				{line: 11, msgSubstrs: []string{"`fromEmpty`", "use `type: EmptyObject`"}},
			},
		},
		{
			// Simulates a renamed file where cmd/git_diff.go loads Before from
			// the old path and sets Path to the new path.
			name: "ignores pre-existing empty NestedObject on edit, GA promotion, and rename",
			path: "mmv1/products/foo/Renamed.yaml",
			before: `name: Legacy
properties:
  - {name: legacy, type: NestedObject, min_version: beta, description: Old., allow_empty_object: true, send_empty_value: true, properties: []}
`,
			after: `name: Renamed
properties:
  - {name: legacy, type: NestedObject, description: Updated., allow_empty_object: true, send_empty_value: true, properties: []}
  - {name: addedSibling, type: String}
`,
		},
		{
			name:   "flags explicit allow_empty_object and send_empty_value on EmptyObject",
			before: "properties:\n  - {name: migrated, type: NestedObject, allow_empty_object: true, send_empty_value: true, properties: []}\n",
			after: `properties:
  - name: migrated
    type: EmptyObject
    send_empty_value: true
  - name: newTrue
    type: EmptyObject
    allow_empty_object: true
  - name: newFalse
    type: EmptyObject
    allow_empty_object: false
    send_empty_value: false
  - {name: clean, type: EmptyObject}
`,
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"`migrated`", "`send_empty_value`"}},
				{line: 7, msgSubstrs: []string{"`newTrue`", "`allow_empty_object`"}},
				{line: 10, msgSubstrs: []string{"`newFalse`", "`allow_empty_object`"}},
				{line: 11, msgSubstrs: []string{"`newFalse`", "`send_empty_value`"}},
			},
		},
		{
			name: "duplicate-name siblings: disjoint and unknown versions do not overlap",
			before: `properties:
  - {name: cfg, type: EmptyObject, exact_version: ga}
  - {name: cfg, type: NestedObject, min_version: beta, properties: [{name: x, type: String}]}
  - {name: parent, type: NestedObject, exact_version: ga, properties: [{name: sub, type: NestedObject, allow_empty_object: true, properties: [{name: a, type: String}]}]}
  - {name: parent, type: NestedObject, min_version: beta, properties: [{name: sub, type: NestedObject, properties: [{name: a, type: String}]}]}
  - {name: unk, type: EmptyObject, exact_version: future}
`,
			after: `properties:
  - {name: cfg, type: NestedObject, min_version: beta, properties: [{name: x, type: String}]}
  - {name: cfg, type: EmptyObject, exact_version: ga}
  - {name: parent, type: NestedObject, exact_version: ga, properties: [{name: sub, type: NestedObject, allow_empty_object: true, properties: [{name: a, type: String}]}]}
  - {name: parent, type: NestedObject, min_version: beta, properties: [{name: sub, type: NestedObject, properties: [{name: a, type: String}]}]}
  - {name: unk, type: NestedObject, exact_version: ga, properties: [{name: x, type: String}]}
  - {name: unk, type: NestedObject, exact_version: other, properties: [{name: x, type: String}]}
`,
		},
		{
			name: "duplicate-name siblings: splitting and collapsing overlapping versions",
			before: `properties:
  - {name: split, type: EmptyObject}
  - {name: collapse, type: EmptyObject, exact_version: ga}
  - {name: collapse, type: NestedObject, min_version: beta, allow_empty_object: true, send_empty_value: true, properties: [{name: x, type: String}]}
`,
			after: `properties:
  - {name: split, type: EmptyObject, exact_version: ga}
  - name: split
    type: NestedObject
    min_version: beta
    properties: [{name: x, type: String}]
  - name: collapse
    type: NestedObject
    properties: [{name: x, type: String}]
`,
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"promoting `split`", "`allow_empty_object: true`", "`send_empty_value: true`"}},
				{line: 8, msgSubstrs: []string{"promoting `collapse`", "`allow_empty_object: true`", "`send_empty_value: true`"}},
			},
		},
		{
			name:  "skips product.yaml",
			path:  "mmv1/products/foo/product.yaml",
			after: "properties:\n  - {name: cfg, type: NestedObject, properties: []}\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filePath := tc.path
			if filePath == "" {
				filePath = "mmv1/products/foo/Bar.yaml"
			}
			got, err := checkEmptyObject([]ChangedFile{{
				Path:   filePath,
				Before: []byte(tc.before),
				After:  []byte(tc.after),
			}})
			if err != nil {
				t.Fatalf("checkEmptyObject() unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d findings, want %d:\n%+v", len(got), len(tc.want), got)
			}
			for i, w := range tc.want {
				f := got[i]
				if f.Rule != emptyObjectRuleName || f.File != filePath || f.LineNum != w.line || strings.TrimSpace(f.Line) == "" {
					t.Errorf("finding[%d] = %+v, want rule=%q file=%q line=%d non-empty Line", i, f, emptyObjectRuleName, filePath, w.line)
				}
				for _, sub := range w.msgSubstrs {
					if !strings.Contains(f.Message, sub) {
						t.Errorf("finding[%d].Message = %q, want substring %q", i, f.Message, sub)
					}
				}
			}
		})
	}
}

func TestEmptyObjectRule_Registered(t *testing.T) {
	got, err := CheckFiles([]ChangedFile{{
		Path:  "mmv1/products/foo/Bar.yaml",
		After: []byte("properties:\n  - {name: cfg, type: NestedObject, properties: []}\n"),
	}})
	if err != nil {
		t.Fatalf("CheckFiles() unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Rule != emptyObjectRuleName || got[0].LineNum != 2 {
		t.Fatalf("got %+v, want 1 %s finding on line 2", got, emptyObjectRuleName)
	}
}
