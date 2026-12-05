package iambeta_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/services/iambeta"
	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func TestValidateIAMBetaWorkloadIdentityPoolProviderKeyId(t *testing.T) {
	x := []verify.StringValidationTestCase{
		// No errors
		{TestName: "basic", Value: "foobar"},
		{TestName: "with numbers", Value: "foobar123"},
		{TestName: "short", Value: "foo-"},
		{TestName: "long", Value: strings.Repeat("f", 32)},
		{TestName: "has a hyphen", Value: "foo-bar"},

		// With errors
		{TestName: "empty", Value: "", ExpectError: true},
		{TestName: "starts with a gcp-", Value: "gcp-foobar", ExpectError: true},
		{TestName: "with uppercase", Value: "fooBar", ExpectError: true},
		{TestName: "has a slash", Value: "foo/bar", ExpectError: true},
		{TestName: "has a backslash", Value: "foo\\bar", ExpectError: true},
		{TestName: "too short", Value: "foo", ExpectError: true},
		{TestName: "too long", Value: strings.Repeat("f", 33), ExpectError: true},
	}

	es := verify.TestStringValidationCases(x, iambeta.ValidateWorkloadIdentityPoolProviderKeyId)
	if len(es) > 0 {
		t.Errorf("Failed to validate WorkloadIdentityPoolProviderKey IDs: %v", es)
	}
}
