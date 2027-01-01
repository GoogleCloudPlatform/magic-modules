package bigtable

import (
	"testing"

	"cloud.google.com/go/bigtable"
)

func TestUnitBigtableTable_FlattenColumnFamily(t *testing.T) {
	cases := []struct {
		name         string
		family       bigtable.FamilyInfo
		wantHasType  bool
		wantTypeJSON string
	}{
		{
			name: "nil value type omitted",
			family: bigtable.FamilyInfo{
				Name:      "cf-nil",
				ValueType: nil,
			},
			wantHasType: false,
		},
		{
			name: "proto nil value type omitted",
			family: bigtable.FamilyInfo{
				Name:      "cf-proto-nil",
				ValueType: bigtable.ProtoToType(nil),
			},
			wantHasType: false,
		},
		{
			name: "unspecified value type omitted",
			family: bigtable.FamilyInfo{
				Name:      "cf-unspecified",
				ValueType: bigtable.TypeUnspecified{},
			},
			wantHasType: false,
		},
		{
			name: "aggregate type marshalled",
			family: bigtable.FamilyInfo{
				Name: "cf-agg",
				ValueType: bigtable.AggregateType{
					Input:      bigtable.Int64Type{Encoding: bigtable.BigEndianBytesEncoding{}},
					Aggregator: bigtable.SumAggregator{},
				},
			},
			wantHasType:  true,
			wantTypeJSON: `{"aggregateType":{"inputType":{"int64Type":{"encoding":{"bigEndianBytes":{}}}},"sum":{}}}`,
		},
		{
			name: "string utf8Bytes type marshalled",
			family: bigtable.FamilyInfo{
				Name: "cf-string",
				ValueType: bigtable.StringType{
					Encoding: bigtable.StringUtf8BytesEncoding{},
				},
			},
			wantHasType:  true,
			wantTypeJSON: `{"stringType":{"encoding":{"utf8Bytes":{}}}}`,
		},
		{
			name: "int64 type marshalled",
			family: bigtable.FamilyInfo{
				Name: "cf-int64",
				ValueType: bigtable.Int64Type{
					Encoding: bigtable.BigEndianBytesEncoding{},
				},
			},
			wantHasType:  true,
			wantTypeJSON: `{"int64Type":{"encoding":{"bigEndianBytes":{}}}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := FlattenColumnFamily([]bigtable.FamilyInfo{tc.family})
			if err != nil {
				t.Fatalf("FlattenColumnFamily() unexpected error: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("FlattenColumnFamily() returned %d entries, want 1", len(got))
			}
			if got[0]["family"] != tc.family.Name {
				t.Errorf("family = %v, want %v", got[0]["family"], tc.family.Name)
			}

			rawType, hasType := got[0]["type"]
			if hasType != tc.wantHasType {
				t.Fatalf("hasType = %v (val=%v), want %v", hasType, rawType, tc.wantHasType)
			}
			if !tc.wantHasType {
				return
			}

			gotStr, ok := rawType.(string)
			if !ok {
				t.Fatalf("type has unexpected type %T, want string", rawType)
			}
			if !typeDiffFunc("column_family.0.type", gotStr, tc.wantTypeJSON, nil) {
				t.Errorf("flattened type %s does not match expected %s", gotStr, tc.wantTypeJSON)
			}
		})
	}
}

func TestUnitBigtableTable_familyHashAndTypeDiff(t *testing.T) {
	compact := `{"stringType":{"encoding":{"utf8Bytes":{}}}}`
	pretty := `{
		"stringType": {
			"encoding": {
				"utf8Bytes": {}
			}
		}
	}`

	if !typeDiffFunc("column_family.0.type", compact, pretty, nil) {
		t.Errorf("expected compact and pretty stringType JSON to be equal")
	}

	h1 := familyHash(map[string]interface{}{"family": "cf1", "type": compact})
	h2 := familyHash(map[string]interface{}{"family": "cf1", "type": pretty})
	if h1 != h2 {
		t.Errorf("familyHash mismatch for equivalent stringType JSON: %d != %d", h1, h2)
	}

	hUntyped := familyHash(map[string]interface{}{"family": "cf1", "type": ""})
	if h1 == hUntyped {
		t.Errorf("expected distinct familyHash for stringType vs untyped")
	}

	if typeDiffFunc("column_family.0.type", compact, "", nil) {
		t.Errorf("expected stringType and empty string to differ")
	}
	if typeDiffFunc("column_family.0.type", "", "", nil) {
		t.Errorf("expected empty old and new values not to suppress set removal diffs")
	}

	if !typeDiffFunc("column_family.0.type", "intsum", `{"aggregateType":{"inputType":{"int64Type":{"encoding":{"bigEndianBytes":{}}}},"sum":{}}}`, nil) {
		t.Errorf("expected intsum alias to equal full aggregateType JSON")
	}
}

func TestUnitBigtableTable_typeStateFunc(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty string preserved",
			input: "",
			want:  "",
		},
		{
			name:  "intmax shorthand normalized to compact JSON",
			input: "intmax\n",
			want:  `{"aggregateType":{"inputType":{"int64Type":{"encoding":{"bigEndianBytes":{}}}},"max":{}}}`,
		},
		{
			name: "pretty stringType JSON normalized to compact JSON",
			input: `{
  "stringType": {
    "encoding": {
      "utf8Bytes": {}
    }
  }
}
`,
			want: `{"stringType":{"encoding":{"utf8Bytes":{}}}}`,
		},
		{
			name:  "invalid JSON returned unchanged",
			input: "not-valid-json",
			want:  "not-valid-json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := typeStateFunc(tc.input); got != tc.want {
				t.Errorf("typeStateFunc(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
