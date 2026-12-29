// Contains common diff suppress functions.

package tpgresource

import "testing"

func TestCaseDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"differents cases": {
			Old:                "Value",
			New:                "value",
			ExpectDiffSuppress: true,
		},
		"different values": {
			Old:                "value",
			New:                "NewValue",
			ExpectDiffSuppress: false,
		},
		"same cases": {
			Old:                "value",
			New:                "value",
			ExpectDiffSuppress: true,
		},
	}

	for tn, tc := range cases {
		if CaseDiffSuppress("key", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s, '%s' => '%s' expect %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}

func TestDurationDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		old, new string
		want     bool
	}{
		"same values":                          {old: "60s", new: "60s", want: true},
		"different values":                     {old: "60s", new: "65s", want: false},
		"same values, different formats":       {old: "60.0s", new: "60s", want: true},
		"different values, different formats":  {old: "65s", new: "60.0s", want: false},
		"fractional trailing zeros":            {old: "3.5s", new: "3.500s", want: true},
		"nanosecond precision preserved":       {old: "100000000.000000001s", new: "100000000s", want: false},
		"zero and fractional zero":             {old: "0s", new: "0.000s", want: true},
		"negative zero equals zero":            {old: "0s", new: "-0s", want: true},
		"negative fractional zero equals zero": {old: "0s", new: "-0.000s", want: true},
		"negative fractional equivalent":       {old: "-3.5s", new: "-3.500s", want: true},
		"negative sub-second equivalent":       {old: "-0.5s", new: "-0.500s", want: true},
		"negative vs positive sub-second":      {old: "-0.5s", new: "0.5s", want: false},
		"past int64 nanosecond limit":          {old: "9223372037s", new: "9223372037.0s", want: true},
		"max positive bound":                   {old: "315576000000s", new: "315576000000.0s", want: true},
		"max positive with nanos":              {old: "315576000000.999999999s", new: "315576000000.999999999s", want: true},
		"max negative with nanos":              {old: "-315576000000.999999999s", new: "-315576000000.999999999s", want: true},
		"above max bound":                      {old: "315576000001s", new: "315576000001s", want: false},
		"below min bound":                      {old: "-315576000001s", new: "-315576000001s", want: false},
		"int64 overflow":                       {old: "99999999999999999999s", new: "99999999999999999999s", want: false},
		"more than nine fractional digits":     {old: "1s", new: "1.0000000009s", want: false},
		"ten fractional digits trailing zero":  {old: "1.123456789s", new: "1.1234567890s", want: false},
		"leading zero":                         {old: "5s", new: "05s", want: false},
		"double zero":                          {old: "0s", new: "00s", want: false},
		"negative double zero":                 {old: "0s", new: "-00s", want: false},
		"leading plus":                         {old: "5s", new: "+5s", want: false},
		"trailing dot":                         {old: "5s", new: "5.s", want: false},
		"leading dot":                          {old: "0.5s", new: ".5s", want: false},
		"bare dot":                             {old: "0s", new: ".s", want: false},
		"unitless zero":                        {old: "0s", new: "0", want: false},
		"go minute unit":                       {old: "60s", new: "1m", want: false},
		"go hour unit":                         {old: "14400s", new: "4h", want: false},
		"go millisecond unit":                  {old: "0.1s", new: "100ms", want: false},
		"uppercase suffix":                     {old: "60s", new: "60S", want: false},
		"leading whitespace":                   {old: "60s", new: " 60s", want: false},
		"trailing newline":                     {old: "60s", new: "60s\n", want: false},
		"scientific notation":                  {old: "100s", new: "1e2s", want: false},
		"NaN":                                  {old: "NaNs", new: "NaNs", want: false},
		"non-ASCII digit":                      {old: "5s", new: "\u0665s", want: false},
		"empty vs zero":                        {old: "", new: "0s", want: false},
		"both empty":                           {old: "", new: "", want: false},
		"both invalid":                         {old: "bad", new: "bad", want: false},
		"invalid old":                          {old: "bad", new: "60s", want: false},
	}

	for tn, tc := range cases {
		if got := DurationDiffSuppress("duration", tc.old, tc.new, nil); got != tc.want {
			t.Errorf("bad: %s, %q => %q got %t, want %t", tn, tc.old, tc.new, got, tc.want)
		}
	}
}

func TestProjectNumberDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"different project identifiers": {
			Old:                "projects/1234/locations/abc/serviceAttachments/xyz",
			New:                "projects/ten-tp/locations/abc/serviceAttachments/xyz",
			ExpectDiffSuppress: true,
		},
		"different resources": {
			Old:                "projects/1234/locations/abc/serviceAttachments/jkl",
			New:                "projects/ten-tp/locations/abc/serviceAttachments/xyz",
			ExpectDiffSuppress: false,
		},
	}

	for tn, tc := range cases {
		if ProjectNumberDiffSuppress("diffSuppress", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s, '%s' => '%s' expect %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}

func TestProjectIDDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"different project identifiers": {
			Old:                "projects/ten-tp/locations/abc/serviceAttachments/xyz",
			New:                "projects/1234/locations/abc/serviceAttachments/xyz",
			ExpectDiffSuppress: true,
		},
		"different resources": {
			Old:                "projects/ten-tp/locations/abc/serviceAttachments/xyz",
			New:                "projects/1234/locations/abc/serviceAttachments/jkl",
			ExpectDiffSuppress: false,
		},
	}

	for tn, tc := range cases {
		if ProjectIDDiffSuppress("diffSuppress", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s, '%s' => '%s' expect %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}

func TestCompareProjectNames(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"bare project id and prefixed project id": {
			Old:                "my-project",
			New:                "projects/my-project",
			ExpectDiffSuppress: true,
		},
		"prefixed project id and bare project id": {
			Old:                "projects/my-project",
			New:                "my-project",
			ExpectDiffSuppress: true,
		},
		"prefixed project number and prefixed project id": {
			Old:                "projects/1234",
			New:                "projects/my-project",
			ExpectDiffSuppress: true,
		},
		"prefixed project number and bare project id": {
			Old:                "projects/1234",
			New:                "my-project",
			ExpectDiffSuppress: true,
		},
		"bare project id and prefixed project number": {
			Old:                "my-project",
			New:                "projects/1234",
			ExpectDiffSuppress: true,
		},
		"bare project id and bare project number": {
			Old:                "my-project",
			New:                "1234",
			ExpectDiffSuppress: true,
		},
		"different project ids": {
			Old:                "my-project",
			New:                "projects/other-project",
			ExpectDiffSuppress: false,
		},
		"different project numbers": {
			Old:                "projects/1234",
			New:                "projects/5678",
			ExpectDiffSuppress: false,
		},
		"empty old with project number": {
			Old:                "",
			New:                "projects/1234",
			ExpectDiffSuppress: false,
		},
		"empty new with project id": {
			Old:                "my-project",
			New:                "",
			ExpectDiffSuppress: false,
		},
	}

	for tn, tc := range cases {
		if CompareProjectNames("diffSuppress", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s, '%s' => '%s' expect %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}
func TestEmptyOrUnsetBlockDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		Key, Old, New      string
		OldVal, NewVal     interface{}
		ExpectDiffSuppress bool
	}{
		"empty block vs. block containing empty string": {
			Key:                "example_block.#",
			Old:                "0",
			New:                "1",
			OldVal:             []interface{}{},
			NewVal:             []interface{}{map[string]interface{}{"empty_string": ""}},
			ExpectDiffSuppress: true,
		},
		"empty block vs. block containing false bool": {
			Key:                "example_block.#",
			Old:                "0",
			New:                "1",
			OldVal:             []interface{}{},
			NewVal:             []interface{}{map[string]interface{}{"false_bool": false}},
			ExpectDiffSuppress: true,
		},
		"empty block vs. block containing empty list": {
			Key:                "example_block.#",
			Old:                "0",
			New:                "1",
			OldVal:             []interface{}{},
			NewVal:             []interface{}{map[string]interface{}{"example_list": []interface{}{}}},
			ExpectDiffSuppress: true,
		},
		// If a parent block returns an empty sub-block in lieu of nil or an empty map, the values of the undefined
		// parent block and an empty, but defined block will be identical while the array count will have changed
		"nested block, defined empty vs. undefined": {
			Key:                "example_block.#",
			Old:                "1",
			New:                "0",
			OldVal:             []interface{}{map[string]interface{}{"nested_block": []interface{}{}}},
			NewVal:             []interface{}{map[string]interface{}{"nested_block": []interface{}{}}},
			ExpectDiffSuppress: true,
		},
		"nested block, defined empty vs. nil": {
			Key:                "node_pool_auto_config.#",
			Old:                "1",
			New:                "0",
			OldVal:             []interface{}{map[string]interface{}{"network_tags": []interface{}{}}},
			NewVal:             nil,
			ExpectDiffSuppress: true,
		},
		"nested block, empty vs. non-empty list": {
			Key:                "node_pool_auto_config.#",
			Old:                "0",
			New:                "1",
			OldVal:             []interface{}{},
			NewVal:             []interface{}{map[string]interface{}{"network_tags": []interface{}{map[string]interface{}{"tags": []interface{}{"test-network-tag"}}}}},
			ExpectDiffSuppress: false,
		},
		"nested block with nil list": {
			Key:                "node_pool_auto_config.#",
			Old:                "0",
			New:                "1",
			OldVal:             nil,
			NewVal:             []interface{}{map[string]interface{}{"network_tags": []interface{}{map[string]interface{}{"tags": nil}}}},
			ExpectDiffSuppress: false,
		},
		"nested block with empty list": {
			Key:                "node_pool_auto_config.#",
			Old:                "0",
			New:                "1",
			OldVal:             nil,
			NewVal:             []interface{}{map[string]interface{}{"network_tags": []interface{}{map[string]interface{}{"tags": []interface{}{}}}}},
			ExpectDiffSuppress: false,
		},
		"list inside nested optional block": {
			Key:                "node_pool_auto_config.0.network_tags.0.tags.#",
			Old:                "0",
			New:                "1",
			OldVal:             []interface{}{},
			NewVal:             []interface{}{"test-network-tag"},
			ExpectDiffSuppress: false,
		},
		"list item inside optional block": {
			Key:                "node_pool_auto_config.0.network_tags.0.tags.0",
			Old:                "",
			New:                "test-network-tag",
			OldVal:             "",
			NewVal:             "test-network-tag",
			ExpectDiffSuppress: false,
		},
	}

	for tn, tc := range cases {
		if EmptyOrUnsetBlockDiffSuppressLogic(tc.Key, tc.Old, tc.New, tc.OldVal, tc.NewVal) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s, '%s' => '%s' expect %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
		if EmptyOrUnsetBlockDiffSuppressLogic(tc.Key, tc.New, tc.Old, tc.NewVal, tc.OldVal) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s (reverse check), '%s' => '%s' expect %t", tn, tc.New, tc.Old, tc.ExpectDiffSuppress)
		}
	}
}

func TestBase64DiffSuppress(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"identical strings": {
			Old:                "aGVsbG8=",
			New:                "aGVsbG8=",
			ExpectDiffSuppress: true,
		},
		"standard vs url safe": {
			Old:                "hello+world/123==",
			New:                "hello-world_123",
			ExpectDiffSuppress: true,
		},
		"with line endings": {
			Old:                "aGVs\nbG8=\r\n",
			New:                "aGVsbG8=",
			ExpectDiffSuppress: true,
		},
		"different content": {
			Old:                "aGVsbG8=",
			New:                "d29ybGQ=",
			ExpectDiffSuppress: false,
		},
		"empty strings": {
			Old:                "",
			New:                "",
			ExpectDiffSuppress: true,
		},
	}

	for tn, tc := range cases {
		if Base64DiffSuppress("key", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Fatalf("bad: %s, '%s' => '%s' expect %t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}

func TestIpAddressDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"identical IPv6": {
			Old:                "2600:1900:4000:1::1",
			New:                "2600:1900:4000:1::1",
			ExpectDiffSuppress: true,
		},
		"IPv6 compressed vs uncompressed": {
			Old:                "2600:1900:4000:0001:0000:0000:0000:0001",
			New:                "2600:1900:4000:1::1",
			ExpectDiffSuppress: true,
		},
		"IPv6 trailing zeros uncompressed vs compressed": {
			Old:                "2600:1900:4000:318:0:0:0:0",
			New:                "2600:1900:4000:318::",
			ExpectDiffSuppress: true,
		},
		"IPv6 leading zeros omitted": {
			Old:                "2001:0db8:0000:0000:0000:0000:0000:0001",
			New:                "2001:db8::1",
			ExpectDiffSuppress: true,
		},
		"IPv6 uppercase vs lowercase hex": {
			Old:                "2001:DB8::ABCD",
			New:                "2001:db8::abcd",
			ExpectDiffSuppress: true,
		},
		"different IPv6": {
			Old:                "2600:1900:4000:1::1",
			New:                "2600:1900:4000:1::2",
			ExpectDiffSuppress: false,
		},
		"both empty": {
			Old:                "",
			New:                "",
			ExpectDiffSuppress: false,
		},
		"old empty, new set": {
			Old:                "",
			New:                "2600:1900:4000:1::1",
			ExpectDiffSuppress: false,
		},
		"old set, new empty": {
			Old:                "2600:1900:4000:1::1",
			New:                "",
			ExpectDiffSuppress: false,
		},
		"invalid IP matching": {
			Old:                "not-an-ip",
			New:                "not-an-ip",
			ExpectDiffSuppress: true,
		},
		"invalid IP not matching": {
			Old:                "not-an-ip-1",
			New:                "not-an-ip-2",
			ExpectDiffSuppress: false,
		},
	}

	for tn, tc := range cases {
		if IpAddressDiffSuppress("ipv6_address", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Errorf("failed case %s: Old='%s', New='%s', expected suppress=%t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}

func TestEmptyOrFalseSuppressBoolean(t *testing.T) {
	cases := map[string]struct {
		Old, New           string
		ExpectDiffSuppress bool
	}{
		"empty to false": {
			Old:                "",
			New:                "false",
			ExpectDiffSuppress: true,
		},
		"false to empty": {
			Old:                "false",
			New:                "",
			ExpectDiffSuppress: true,
		},
		"empty to true": {
			Old:                "",
			New:                "true",
			ExpectDiffSuppress: false,
		},
		"true to empty": {
			Old:                "true",
			New:                "",
			ExpectDiffSuppress: false,
		},
		"false to true": {
			Old:                "false",
			New:                "true",
			ExpectDiffSuppress: false,
		},
		"true to false": {
			Old:                "true",
			New:                "false",
			ExpectDiffSuppress: false,
		},
	}

	for tn, tc := range cases {
		if EmptyOrFalseSuppressBoolean("key", tc.Old, tc.New, nil) != tc.ExpectDiffSuppress {
			t.Errorf("failed case %s: Old='%s', New='%s', expected suppress=%t", tn, tc.Old, tc.New, tc.ExpectDiffSuppress)
		}
	}
}
