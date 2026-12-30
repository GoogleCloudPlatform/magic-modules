package cloudquotas

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func TestValidateQuotaPreferenceIgnoreSafetyChecks(t *testing.T) {
	t.Parallel()

	cases := []verify.StringValidationTestCase{
		{TestName: "empty", Value: ""},
		{TestName: "unspecified", Value: "QUOTA_SAFETY_CHECK_UNSPECIFIED"},
		{TestName: "single", Value: "QUOTA_DECREASE_BELOW_USAGE"},
		{TestName: "multiple", Value: "QUOTA_DECREASE_BELOW_USAGE,QUOTA_DECREASE_PERCENTAGE_TOO_HIGH"},
		{TestName: "multiple with spaces", Value: "QUOTA_DECREASE_BELOW_USAGE, QUOTA_DECREASE_PERCENTAGE_TOO_HIGH"},
		{TestName: "invalid value", Value: "QUOTA_DECREASE_BELOW_USAGE,NOT_A_CHECK", ExpectError: true},
		{TestName: "trailing comma", Value: "QUOTA_DECREASE_BELOW_USAGE,", ExpectError: true},
		{TestName: "unspecified with another", Value: "QUOTA_SAFETY_CHECK_UNSPECIFIED,QUOTA_DECREASE_BELOW_USAGE", ExpectError: true},
	}

	if es := verify.TestStringValidationCases(cases, validateQuotaPreferenceIgnoreSafetyChecks); len(es) > 0 {
		t.Errorf("ignore_safety_checks validation failed: %v", es)
	}
}
