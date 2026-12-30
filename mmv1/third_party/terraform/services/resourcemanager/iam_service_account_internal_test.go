package resourcemanager

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func TestValidateServiceAccountResourceName(t *testing.T) {
	cases := []verify.StringValidationTestCase{
		{TestName: "email", Value: "projects/my-project/serviceAccounts/svcacct@my-project.iam.gserviceaccount.com"},
		{TestName: "robot email", Value: "projects/my-project/serviceAccounts/123456789012@serverless-robot-prod.iam.gserviceaccount.com"},
		{TestName: "numeric id", Value: "projects/my-project/serviceAccounts/123456789012345678901"},
		{TestName: "wildcard project numeric id", Value: "projects/-/serviceAccounts/123456789012345678901"},

		{TestName: "bare email", Value: "svcacct@my-project.iam.gserviceaccount.com", ExpectError: true},
		{TestName: "empty account", Value: "projects/my-project/serviceAccounts/", ExpectError: true},
		{TestName: "prefix segment", Value: "evil/projects/my-project/serviceAccounts/123456789012345678901", ExpectError: true},
		{TestName: "keys suffix", Value: "projects/my-project/serviceAccounts/123456789012345678901/keys/abc", ExpectError: true},
		{TestName: "trailing space", Value: "projects/my-project/serviceAccounts/123456789012345678901 ", ExpectError: true},
		{TestName: "embedded space", Value: "projects/my-project/serviceAccounts/svc acct@my-project.iam.gserviceaccount.com", ExpectError: true},
		{TestName: "trailing newline", Value: "projects/my-project/serviceAccounts/123456789012345678901\n", ExpectError: true},
	}

	if es := verify.TestStringValidationCases(cases, verify.ValidateRegexp(serviceAccountResourceNameRegex)); len(es) > 0 {
		t.Errorf("service_account_id validation failed: %v", es)
	}
}
