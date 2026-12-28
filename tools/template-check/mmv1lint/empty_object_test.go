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
		name    string
		file    ChangedFile
		want    []wantEmptyObjectFinding
		wantErr bool
	}{
		// --- Check 1: EmptyObject -> NestedObject promotion guard ---
		{
			name: "promotion missing both flags on writable field",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    properties:
      - name: enabled
        type: Boolean
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"promoting `cfg`", "`allow_empty_object: true`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "promotion missing only send_empty_value on writable field",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: true
    properties:
      - name: enabled
        type: Boolean
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"promoting `cfg`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "promotion with explicit allow_empty_object false points to flag line",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: false
    send_empty_value: true
    properties:
      - name: enabled
        type: Boolean
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 5, msgSubstrs: []string{"promoting `cfg`", "`allow_empty_object: true`"}},
			},
		},
		{
			name: "promotion keeping both flags passes (including beta-only child)",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: enabled
        type: Boolean
        min_version: beta
`),
			},
		},
		{
			name: "promotion of output-only field requires only allow_empty_object",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: okCfg
    type: EmptyObject
    output: true
  - name: badCfg
    type: EmptyObject
    output: true
`),
				After: []byte(`name: Bar
properties:
  - name: okCfg
    type: NestedObject
    output: true
    allow_empty_object: true
    properties:
      - name: state
        type: String
  - name: badCfg
    type: NestedObject
    output: true
    properties:
      - name: state
        type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 11, msgSubstrs: []string{"promoting `badCfg`", "must set `allow_empty_object: true` to preserve"}},
			},
		},
		{
			name: "promotion under output-only NestedObject, Array, and Map ancestors omits send_empty_value",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: status
    type: NestedObject
    output: true
    properties:
      - name: ready
        type: EmptyObject
  - name: items
    type: Array
    output: true
    item_type:
      type: NestedObject
      properties:
        - name: marker
          type: EmptyObject
  - name: entries
    type: Map
    output: true
    value_type:
      type: NestedObject
      properties:
        - name: missingAeo
          type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: status
    type: NestedObject
    output: true
    properties:
      - name: ready
        type: NestedObject
        allow_empty_object: true
        properties:
          - name: reason
            type: String
  - name: items
    type: Array
    output: true
    item_type:
      type: NestedObject
      properties:
        - name: marker
          type: NestedObject
          allow_empty_object: true
          properties:
            - name: reason
              type: String
  - name: entries
    type: Map
    output: true
    value_type:
      type: NestedObject
      properties:
        - name: missingAeo
          type: NestedObject
          properties:
            - name: reason
              type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 32, msgSubstrs: []string{"promoting `missingAeo`", "must set `allow_empty_object: true` to preserve"}},
			},
		},
		{
			name: "promotion from output-only to writable requires send_empty_value",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
    output: true
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: true
    properties:
      - name: enabled
        type: Boolean
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"promoting `cfg`", "`send_empty_value: true`"}},
			},
		},

		// --- Check 2: NestedObject -> NestedObject flag-drop guard ---
		{
			name: "flag-drop detects removed and set-to-false flags",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: removedAeo
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: a
        type: String
  - name: removedSev
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: s
        type: String
  - name: flippedBoth
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: b
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: removedAeo
    type: NestedObject
    send_empty_value: true
    properties:
      - name: a
        type: String
  - name: removedSev
    type: NestedObject
    allow_empty_object: true
    properties:
      - name: s
        type: String
  - name: flippedBoth
    type: NestedObject
    allow_empty_object: false
    send_empty_value: false
    properties:
      - name: b
        type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"`removedAeo`", "`allow_empty_object: true`"}},
				{line: 10, msgSubstrs: []string{"`removedSev`", "`send_empty_value: true`"}},
				{line: 17, msgSubstrs: []string{"`flippedBoth`", "`allow_empty_object: true`"}},
				{line: 18, msgSubstrs: []string{"`flippedBoth`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "flag-drop allows dropping send_empty_value when After is output-only or under output ancestor",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: legacyRo
    type: NestedObject
    output: true
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: a
        type: String
  - name: parent
    type: NestedObject
    properties:
      - name: child
        type: NestedObject
        allow_empty_object: true
        send_empty_value: true
        properties:
          - name: b
            type: String
  - name: roDropsAeo
    type: NestedObject
    output: true
    allow_empty_object: true
    properties:
      - name: c
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: legacyRo
    type: NestedObject
    output: true
    allow_empty_object: true
    properties:
      - name: a
        type: String
  - name: parent
    type: NestedObject
    output: true
    properties:
      - name: child
        type: NestedObject
        allow_empty_object: true
        properties:
          - name: b
            type: String
  - name: roDropsAeo
    type: NestedObject
    output: true
    properties:
      - name: c
        type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 21, msgSubstrs: []string{"`roDropsAeo`", "`allow_empty_object: true`"}},
			},
		},
		{
			name: "allows NestedObject to EmptyObject migration, Array cleanup, deleted fields, and removing false",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: migratedRw
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: migratedRo
    type: NestedObject
    output: true
    allow_empty_object: true
    properties: []
  - name: recipients
    type: Array
    allow_empty_object: true
    send_empty_value: true
    item_type:
      type: String
  - name: deleted
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: x
        type: String
  - name: wasFalse
    type: NestedObject
    allow_empty_object: false
    send_empty_value: false
    properties:
      - name: y
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: migratedRw
    type: EmptyObject
  - name: migratedRo
    type: EmptyObject
    output: true
  - name: recipients
    type: Array
    item_type:
      type: String
  - name: wasFalse
    type: NestedObject
    properties:
      - name: y
        type: String
`),
			},
		},
		{
			name: "allows excluded fields, excluded ancestors, and excluded resources",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: direct
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: a
        type: String
  - name: arr
    type: Array
    item_type:
      type: NestedObject
      properties:
        - name: nested
          type: EmptyObject
  - name: mp
    type: Map
    value_type:
      type: NestedObject
      properties:
        - name: nested
          type: NestedObject
          allow_empty_object: true
          properties:
            - name: b
              type: String
`),
				After: []byte(`name: Bar
properties:
  - name: direct
    type: NestedObject
    exclude: true
    properties: []
  - name: arr
    type: Array
    exclude: true
    item_type:
      type: NestedObject
      properties:
        - name: nested
          type: NestedObject
          properties:
            - name: x
              type: String
  - name: mp
    type: Map
    exclude: true
    value_type:
      type: NestedObject
      properties:
        - name: nested
          type: NestedObject
          properties:
            - name: b
              type: String
        - name: brandNewEmpty
          type: NestedObject
          properties: []
`),
			},
		},
		{
			name: "skips resource with exclude_resource true",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: true
    properties:
      - name: a
        type: String
`),
				After: []byte(`name: Bar
exclude_resource: true
properties:
  - name: cfg
    type: NestedObject
    properties: []
`),
			},
		},
		{
			name: "skips resource with top-level exclude true",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				After: []byte(`name: Bar
exclude: true
properties:
  - name: cfg
    type: NestedObject
    properties: []
`),
			},
		},
		{
			name: "un-excluding a field with properties: [] flags it as newly active",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exclude: true
    properties: []
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    properties: []
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 5, msgSubstrs: []string{"`cfg`", "use `type: EmptyObject`"}},
			},
		},

		// --- Check 3: Prefer EmptyObject over raw properties: [] ---
		{
			name: "flags newly added empty NestedObject in parameters, properties, virtual_fields, and nested containers",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				After: []byte(`name: Bar
parameters:
  - name: paramCfg
    type: NestedObject
    properties: []
properties:
  - name: items
    type: Array
    item_type:
      type: NestedObject
      properties: []
  - name: matrix
    type: Array
    item_type:
      type: Array
      item_type:
        type: NestedObject
        properties:
          - name: deepCfg
            type: NestedObject
            properties: []
  - name: dict
    type: Map
    value_type:
      type: NestedObject
      properties: []
  - name: dictWithChild
    type: Map
    value_type:
      type: NestedObject
      properties:
        - name: mapChild
          type: NestedObject
          properties: []
  - name: betaOnlyChild
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: sub
        type: String
        min_version: beta
  - name: allOutputChildren
    type: NestedObject
    properties:
      - name: state
        type: String
        output: true
virtual_fields:
  - name: virtCfg
    type: NestedObject
    properties: []
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 5, msgSubstrs: []string{"`paramCfg`", "use `type: EmptyObject`"}},
				{line: 21, msgSubstrs: []string{"`deepCfg`", "use `type: EmptyObject`"}},
				{line: 34, msgSubstrs: []string{"`mapChild`", "use `type: EmptyObject`"}},
				{line: 52, msgSubstrs: []string{"`virtCfg`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "flags NestedObject newly emptied or changed from another type",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: emptied
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: old
        type: String
  - name: fromString
    type: String
  - name: fromEmptyObject
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: emptied
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: fromString
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: fromEmptyObject
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 7, msgSubstrs: []string{"`emptied`", "use `type: EmptyObject`"}},
				{line: 12, msgSubstrs: []string{"`fromString`", "use `type: EmptyObject`"}},
				{line: 17, msgSubstrs: []string{"`fromEmptyObject`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "ignores pre-existing empty NestedObject when description changes, sibling added, GA-promoted, or file renamed",
			file: ChangedFile{
				// Simulates a renamed file where cmd/git_diff.go loads Before
				// from the old path and sets Path to the new path.
				Path: "mmv1/products/foo/Renamed.yaml",
				Before: []byte(`name: Legacy
properties:
  - name: legacy
    type: NestedObject
    min_version: beta
    description: Old description.
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
				After: []byte(`name: Renamed
properties:
  - name: legacy
    type: NestedObject
    description: Updated description.
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: addedSibling
    type: String
`),
			},
		},

		// --- Check 4: No explicit allow_empty_object / send_empty_value on EmptyObject ---
		{
			name: "flags explicit true and false flags on new or migrated EmptyObject",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: migrated
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
				After: []byte(`name: Bar
properties:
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
  - name: clean
    type: EmptyObject
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 5, msgSubstrs: []string{"`migrated`", "`send_empty_value`"}},
				{line: 8, msgSubstrs: []string{"`newTrue`", "`allow_empty_object`"}},
				{line: 11, msgSubstrs: []string{"`newFalse`", "`allow_empty_object`"}},
				{line: 12, msgSubstrs: []string{"`newFalse`", "`send_empty_value`"}},
			},
		},
		{
			name: "ignores unchanged explicit flag on pre-existing EmptyObject but flags added or changed value",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: unchanged
    type: EmptyObject
    allow_empty_object: true
  - name: flipped
    type: EmptyObject
    allow_empty_object: true
  - name: added
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: unchanged
    type: EmptyObject
    description: touched description only
    allow_empty_object: true
  - name: flipped
    type: EmptyObject
    allow_empty_object: false
  - name: added
    type: EmptyObject
    send_empty_value: false
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 9, msgSubstrs: []string{"`flipped`", "`allow_empty_object`"}},
				{line: 12, msgSubstrs: []string{"`added`", "`send_empty_value`"}},
			},
		},

		// --- Duplicate-name versioned siblings ---
		{
			name: "duplicate-name siblings: unchanged asymmetric ga/beta siblings do not false-positive (even reordered)",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
    exact_version: ga
  - name: cfg
    type: NestedObject
    min_version: beta
    properties:
      - name: x
        type: String
  - name: parent
    type: NestedObject
    exact_version: ga
    properties:
      - name: sub
        type: NestedObject
        allow_empty_object: true
        properties:
          - name: a
            type: String
  - name: parent
    type: NestedObject
    min_version: beta
    properties:
      - name: sub
        type: NestedObject
        properties:
          - name: a
            type: String
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    min_version: beta
    properties:
      - name: x
        type: String
  - name: cfg
    type: EmptyObject
    exact_version: ga
  - name: parent
    type: NestedObject
    exact_version: ga
    properties:
      - name: sub
        type: NestedObject
        allow_empty_object: true
        properties:
          - name: a
            type: String
  - name: parent
    type: NestedObject
    min_version: beta
    properties:
      - name: sub
        type: NestedObject
        properties:
          - name: a
            type: String
  - name: unrelated
    type: String
`),
			},
		},
		{
			name: "duplicate-name siblings: splitting EmptyObject into ga and beta flags beta missing flags",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
    exact_version: ga
  - name: cfg
    type: NestedObject
    min_version: beta
    properties:
      - name: x
        type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 7, msgSubstrs: []string{"promoting `cfg`", "`allow_empty_object: true`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "duplicate-name siblings: collapsing ga EmptyObject and beta NestedObject flags once when missing flags",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
    exact_version: ga
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: x
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    properties:
      - name: x
        type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 4, msgSubstrs: []string{"promoting `cfg`", "`allow_empty_object: true`", "`send_empty_value: true`"}},
			},
		},
		{
			name: "duplicate-name siblings: migrating ga empty to EmptyObject while emptying beta flags beta",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: x
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
    exact_version: ga
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 11, msgSubstrs: []string{"`cfg`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "duplicate-name siblings: dropping flag on beta sibling only flags beta",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    properties:
      - name: x
        type: String
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    properties:
      - name: x
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    properties:
      - name: x
        type: String
  - name: cfg
    type: NestedObject
    min_version: beta
    properties:
      - name: x
        type: String
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 11, msgSubstrs: []string{"`cfg`", "`allow_empty_object: true`"}},
			},
		},
		{
			name: "duplicate-name siblings: collapsing empty ga and non-empty beta into empty flags it",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: x
        type: String
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 7, msgSubstrs: []string{"`cfg`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "duplicate-name siblings: splitting legacy empty NestedObject flags newly added sibling",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
			},
			// unchangedAfterLines aligns the trailing `properties: []` suffix
			// (line 14) to Before, so the inserted middle line (line 8) is flagged.
			want: []wantEmptyObjectFinding{
				{line: 8, msgSubstrs: []string{"`cfg`", "use `type: EmptyObject`"}},
			},
		},
		{
			name: "duplicate-name siblings: adding beta empty sibling next to existing ga empty flags beta",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
				After: []byte(`name: Bar
properties:
  - name: cfg
    type: NestedObject
    exact_version: ga
    allow_empty_object: true
    send_empty_value: true
    properties: []
  - name: cfg
    type: NestedObject
    min_version: beta
    allow_empty_object: true
    send_empty_value: true
    properties: []
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 14, msgSubstrs: []string{"`cfg`", "use `type: EmptyObject`"}},
			},
		},

		// --- YAML syntax: ruby tags, quotes, anchors/merge keys, paths, errors ---
		{
			name: "handles !ruby/object tags and quoted/unquoted strings and bools without false positives",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`---
!ruby/object:Api::Resource
name: Bar
properties:
  - name: 'cfg'
    type: 'NestedObject'
    allow_empty_object: true
    send_empty_value: "true"
    properties:
      - name: a
        type: String
  - name: legacy
    type: "EmptyObject"
    allow_empty_object: true
`),
				After: []byte(`---
!ruby/object:Api::Resource
name: Bar
properties:
  - name: cfg
    type: "NestedObject"
    allow_empty_object: 'true'
    send_empty_value: True
    properties:
      - name: a
        type: String
  - name: 'legacy'
    type: EmptyObject
    allow_empty_object: "true"
`),
			},
		},
		{
			name: "resolves YAML anchors and merge keys with precedence and reports merge line",
			file: ChangedFile{
				Path: "mmv1/products/chronicle/Feed.yaml",
				Before: []byte(`name: Feed
properties:
  - name: kept
    type: NestedObject
    allow_empty_object: true
    send_empty_value: true
    properties:
      - name: a
        type: String
`),
				After: []byte(`name: Feed
x_first: &first
  allow_empty_object: true
x_second: &second
  allow_empty_object: false
  send_empty_value: true
properties:
  - name: kept
    type: NestedObject
    <<: [*first, *second]
    properties:
      - name: a
        type: String
  - name: badEmpty
    type: EmptyObject
    <<: *first
`),
			},
			want: []wantEmptyObjectFinding{
				{line: 16, msgSubstrs: []string{"`badEmpty`", "`allow_empty_object`"}},
			},
		},
		{
			name: "skips product.yaml and non-product YAML paths",
			file: ChangedFile{
				Path: "mmv1/products/foo/product.yaml",
				After: []byte(`name: Foo
properties:
  - name: cfg
    type: NestedObject
    properties: []
`),
			},
		},
		{
			name: "skips YAML outside mmv1/products",
			file: ChangedFile{
				Path: "docs/example.yaml",
				After: []byte(`name: Foo
properties:
  - name: cfg
    type: NestedObject
    properties: []
`),
			},
		},
		{
			name: "skips empty After content",
			file: ChangedFile{
				Path: "mmv1/products/foo/Bar.yaml",
				Before: []byte(`name: Bar
properties:
  - name: cfg
    type: EmptyObject
`),
				After: []byte("   \n"),
			},
		},
		{
			name: "invalid YAML returns an error",
			file: ChangedFile{
				Path:  "mmv1/products/foo/Broken.yaml",
				After: []byte("name: [unterminated\n"),
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkEmptyObject([]ChangedFile{tc.file})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (findings: %+v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("checkEmptyObject() unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d findings, want %d:\n%+v", len(got), len(tc.want), got)
			}
			for i, w := range tc.want {
				f := got[i]
				if f.Rule != emptyObjectRuleName {
					t.Errorf("finding[%d].Rule = %q, want %q", i, f.Rule, emptyObjectRuleName)
				}
				if f.File != tc.file.Path {
					t.Errorf("finding[%d].File = %q, want %q", i, f.File, tc.file.Path)
				}
				if f.LineNum != w.line {
					t.Errorf("finding[%d].LineNum = %d, want %d (msg=%q, line=%q)", i, f.LineNum, w.line, f.Message, f.Line)
				}
				if strings.TrimSpace(f.Line) == "" {
					t.Errorf("finding[%d].Line is empty for line %d", i, f.LineNum)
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

func TestEmptyObjectRule_AllowlistAndRegistration(t *testing.T) {
	const filePath = "mmv1/products/foo/Bar.yaml"
	const key = filePath + ":properties[parent]"
	emptyObjectExcludedFields[key] = true
	t.Cleanup(func() { delete(emptyObjectExcludedFields, key) })

	file := ChangedFile{
		Path: filePath,
		Before: []byte(`name: Bar
properties:
  - name: parent
    type: NestedObject
    allow_empty_object: true
    properties:
      - name: existing
        type: String
`),
		After: []byte(`name: Bar
properties:
  - name: parent
    type: NestedObject
    properties:
      - name: existing
        type: String
      - name: child
        type: NestedObject
        properties: []
`),
	}

	// Run through CheckFiles to verify registration in allRules, and confirm
	// allowlisting a parent field does not suppress findings on its children.
	got, err := CheckFiles([]ChangedFile{file})
	if err != nil {
		t.Fatalf("CheckFiles() unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(got), got)
	}
	if got[0].Rule != emptyObjectRuleName || got[0].LineNum != 10 || !strings.Contains(got[0].Message, "`child`") {
		t.Errorf("unexpected finding: %+v", got[0])
	}
}
