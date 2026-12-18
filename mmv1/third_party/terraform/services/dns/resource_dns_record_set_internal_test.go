package dns

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func TestValidateRecordNameTrailingDot(t *testing.T) {
	cases := []verify.StringValidationTestCase{
		// No errors
		{TestName: "trailing dot", Value: "test-record.hashicorptest.com."},

		// With errors
		{TestName: "empty string", Value: "", ExpectError: true},
		{TestName: "no trailing dot", Value: "test-record.hashicorptest.com", ExpectError: true},
	}

	es := verify.TestStringValidationCases(cases, validateRecordNameTrailingDot)
	if len(es) > 0 {
		t.Errorf("Failed to validate DNS Record name with value: %v", es)
	}
}

func TestNormalizeRrdata(t *testing.T) {
	cases := map[string]struct {
		recordType string
		old, new   string
		equal      bool
	}{
		"AAAA compact and expanded forms are equal": {
			recordType: "AAAA",
			old:        "2a03:b0c0:1:e0::29b:8001",
			new:        "2a03:b0c0:0001:00e0:0000:0000:029b:8001",
			equal:      true,
		},
		"MX case is ignored": {
			recordType: "MX",
			old:        "1 aspmx.l.google.com.",
			new:        "1 ASPMX.L.GOOGLE.COM.",
			equal:      true,
		},
		"DS case is ignored": {
			recordType: "DS",
			old:        "2371 13 2 1f987cc6583e92df0890718c42",
			new:        "2371 13 2 1F987CC6583E92DF0890718C42",
			equal:      true,
		},
		"TXT quotes are ignored": {
			recordType: "TXT",
			old:        `"hello world"`,
			new:        "hello world",
			equal:      true,
		},
		"TXT case change is kept": {
			recordType: "TXT",
			old:        "Atlassian-domain-verification=abc",
			new:        "atlassian-domain-verification=abc",
			equal:      false,
		},
		"TXT case change is kept when quoted": {
			recordType: "TXT",
			old:        `"Atlassian-domain-verification=abc"`,
			new:        "atlassian-domain-verification=abc",
			equal:      false,
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			got := normalizeRrdata(tc.recordType, tc.old) == normalizeRrdata(tc.recordType, tc.new)
			if got != tc.equal {
				t.Errorf("normalizeRrdata(%q, %q) == normalizeRrdata(%q, %q) is %t, want %t", tc.recordType, tc.old, tc.recordType, tc.new, got, tc.equal)
			}
		})
	}
}
