package mmv1lint

import (
	"strings"
	"testing"
)

func TestProtobufDurationRule(t *testing.T) {
	t.Parallel()

	type wantIssue struct {
		line int
		sub  string
	}
	cases := []struct {
		name   string
		path   string // defaults to mmv1/products/foo/Bar.yaml
		before string
		after  string
		want   []wantIssue
	}{
		{
			name: "flags duration_to_seconds and DurationDiffSuppress without double-flagging description",
			after: `properties:
  - name: expanded
    type: String
    description: A duration in seconds with up to nine fractional digits, ending with 's'.
    custom_expand: templates/terraform/custom_expand/duration_to_seconds.go.tmpl
  - name: scalarDsf
    type: String
    description: A duration in seconds with up to nine fractional digits, ending with 's'.
    diff_suppress_func: 'tpgresource.DurationDiffSuppress'
  - name: arrayDsf
    type: Array
    description: A duration in seconds with up to nine fractional digits, ending with 's'.
    item_type:
      type: String
      diff_suppress_func: tpgresource.DurationDiffSuppress
  - {name: okDuration, type: Duration, description: "A duration in seconds with up to nine fractional digits, ending with 's'."}
  - {name: customDsfOnly, type: String, diff_suppress_func: customDurationDiffSuppress}
`,
			want: []wantIssue{
				{5, "duration_to_seconds.go.tmpl"},
				{9, "omit `diff_suppress_func`"},
				{15, "on `item_type` and omit `diff_suppress_func`"},
			},
		},
		{
			name: "flags writable protobuf-duration descriptions across sections and containers",
			after: `parameters:
  - name: paramTtl
    type: String
    description: A duration in seconds with up to nine fractional digits, ending with 's'.
properties:
  - name: wrapped
    type: String
    description: |
      A duration in seconds
      with up to nine fractional digits, ending with ` + "`s`" + `.
  - name: nineDigitSuffix
    type: String
    description: A decimal number with up to 9 fractional digits, followed by the letter ` + "`s`" + `.
  - name: terminated
    type: String
    description: A duration in seconds terminated by 's'.
  - name: protoRef
    type: String
    description: Formatted as a google.protobuf.Duration value.
  - name: arr
    type: Array
    description: A duration in seconds with up to nine fractional digits, ending with 's'.
    item_type:
      type: String
  - name: mp
    type: Map
    value_type:
      type: NestedObject
      properties:
        - name: nested
          type: String
          description: Must be a protobuf duration.
virtual_fields:
  - name: virt
    type: String
    description: Formatted as the number of seconds followed by 's'.
`,
			want: []wantIssue{
				{3, "`paramTtl`"},
				{7, "`wrapped`"},
				{12, "`nineDigitSuffix`"},
				{15, "`terminated`"},
				{18, "`protoRef`"},
				{24, "`arr`"},
				{31, "`nested`"},
				{35, "`virt`"},
			},
		},
		{
			name: "ignores non-protobuf durations, RFC3339 nanoseconds, and bare duration names",
			after: `properties:
  - {name: createTime, type: String, description: "Timestamp in RFC3339 UTC format, accurate to nanoseconds with up to nine fractional digits."}
  - {name: iso, type: String, description: "Formatted as an XSD dayTimeDuration (ISO 8601 duration format)."}
  - {name: versionRetentionPeriod, type: String, description: "Specified in days, hours, minutes, or seconds. For example, 1d, 24h, 1440m, and 86400s."}
  - {name: interval, type: String, description: "Time interval as an integer string paired with time_unit."}
  - {name: timeout, type: String, description: "Possible values are SHORT, LONG."}
  - {name: ttlSeconds, type: Integer, description: "A duration in seconds with up to nine fractional digits."}
  - {name: pluralName, type: String, description: "Resource name must not end with 's'."}
  - {name: crossSentence, type: String, description: "Measured in seconds. Timestamp has up to nine fractional digits."}
`,
		},
		{
			name: "skips output-only fields and ancestors for description check, and excluded fields",
			after: `properties:
  - {name: ro, type: String, output: true, description: "A duration in seconds with up to nine fractional digits."}
  - name: roParent
    type: NestedObject
    output: true
    properties:
      - {name: child, type: String, description: "A duration in seconds with up to nine fractional digits."}
  - name: roArray
    type: Array
    output: true
    description: A duration in seconds with up to nine fractional digits.
    item_type: {type: String}
  - {name: excluded, type: String, exclude: true, diff_suppress_func: tpgresource.DurationDiffSuppress}
  - name: exclParent
    type: Array
    exclude: true
    item_type:
      type: NestedObject
      properties:
        - {name: child, type: String, custom_expand: templates/terraform/custom_expand/duration_to_seconds.go.tmpl}
`,
		},
		{
			name:  "skips exclude_resource true",
			after: "exclude_resource: true\nproperties:\n  - {name: ttl, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress}\n",
		},
		{
			name:  "skips top-level exclude true",
			after: "exclude: true\nproperties:\n  - {name: ttl, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress}\n",
		},
		{
			name: "diff-scopes legacy fields, allows String to Duration migration, and flags newly added DSF on legacy field",
			before: `properties:
  - {name: legacyDesc, type: String, description: "Old. A duration in seconds with up to nine fractional digits."}
  - {name: legacyDsf, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress}
  - {name: legacyExpand, type: String, custom_expand: templates/terraform/custom_expand/duration_to_seconds.go.tmpl}
  - {name: migrated, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress, description: "A duration in seconds with up to nine fractional digits."}
  - {name: gainedDsf, type: String, description: "A duration in seconds with up to nine fractional digits."}
`,
			after: `properties:
  - {name: legacyDesc, type: String, description: "New. A duration in seconds with up to nine fractional digits."}
  - {name: legacyDsf, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress}
  - {name: legacyExpand, type: String, custom_expand: templates/terraform/custom_expand/duration_to_seconds.go.tmpl}
  - {name: migrated, type: Duration, description: "A duration in seconds with up to nine fractional digits."}
  - name: gainedDsf
    type: String
    description: A duration in seconds with up to nine fractional digits.
    diff_suppress_func: tpgresource.DurationDiffSuppress
`,
			want: []wantIssue{{9, "`gainedDsf`"}},
		},
		{
			name:  "skips product.yaml",
			path:  "mmv1/products/foo/product.yaml",
			after: "properties:\n  - {name: ttl, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress}\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			filePath := tc.path
			if filePath == "" {
				filePath = "mmv1/products/foo/Bar.yaml"
			}
			got, err := checkProtobufDuration([]ChangedFile{{
				Path:   filePath,
				Before: []byte(tc.before),
				After:  []byte(tc.after),
			}})
			if err != nil {
				t.Fatalf("checkProtobufDuration() unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d findings, want %d: %+v", len(got), len(tc.want), got)
			}
			for i, w := range tc.want {
				f := got[i]
				if f.Rule != protobufDurationRuleName || f.LineNum != w.line || !strings.Contains(f.Message, w.sub) {
					t.Errorf("finding[%d] = %+v, want line=%d substr=%q", i, f, w.line, w.sub)
				}
			}
		})
	}
}

func TestProtobufDurationRule_Registered(t *testing.T) {
	t.Parallel()
	got, err := CheckFiles([]ChangedFile{{
		Path:  "mmv1/products/foo/Bar.yaml",
		After: []byte("properties:\n  - {name: ttl, type: String, diff_suppress_func: tpgresource.DurationDiffSuppress}\n"),
	}})
	if err != nil {
		t.Fatalf("CheckFiles() unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Rule != protobufDurationRuleName || got[0].LineNum != 2 {
		t.Fatalf("got %+v, want 1 %s finding on line 2", got, protobufDurationRuleName)
	}
}
