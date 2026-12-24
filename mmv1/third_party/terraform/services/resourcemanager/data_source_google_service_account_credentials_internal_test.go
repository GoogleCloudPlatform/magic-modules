package resourcemanager

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/verify"
)

func elemValidateFunc(t *testing.T, s *schema.Schema) schema.SchemaValidateFunc {
	t.Helper()
	elem, ok := s.Elem.(*schema.Schema)
	if !ok {
		t.Fatalf("expected *schema.Schema Elem, got %T", s.Elem)
	}
	return elem.ValidateFunc
}

// The target_service_account and delegates values flow verbatim into the
// projects/-/serviceAccounts/{account} path of the iamcredentials calls, so the
// validators must reject anything that is not exactly a service account
// identifier (no traversal prefix, no extra path segments).
func TestServiceAccountCredentialDataSources_targetValidation(t *testing.T) {
	targetCases := []verify.StringValidationTestCase{
		{TestName: "created service account", Value: "my-service@my-project.iam.gserviceaccount.com"},
		{TestName: "compute default service account", Value: "123456789-compute@developer.gserviceaccount.com"},
		{TestName: "appspot default service account", Value: "my-project@appspot.gserviceaccount.com"},
		{TestName: "traversal prefix", Value: "attacker/../123456789-compute@developer.gserviceaccount.com", ExpectError: true},
		{TestName: "traversal suffix", Value: "123456789-compute@developer.gserviceaccount.com/../../projects/victim/serviceAccounts/svc", ExpectError: true},
	}
	delegateCases := []verify.StringValidationTestCase{
		{TestName: "created service account", Value: "projects/-/serviceAccounts/my-service@my-project.iam.gserviceaccount.com"},
		{TestName: "compute default service account", Value: "projects/-/serviceAccounts/123456789-compute@developer.gserviceaccount.com"},
		{TestName: "traversal prefix", Value: "evil/projects/-/serviceAccounts/my-service@my-project.iam.gserviceaccount.com", ExpectError: true},
		{TestName: "traversal suffix", Value: "projects/-/serviceAccounts/123456789-compute@developer.gserviceaccount.com/../../evil", ExpectError: true},
	}

	sources := map[string]*schema.Resource{
		"access_token": DataSourceGoogleServiceAccountAccessToken(),
		"id_token":     DataSourceGoogleServiceAccountIdToken(),
		"jwt":          DataSourceGoogleServiceAccountJwt(),
	}
	for ds, res := range sources {
		if es := verify.TestStringValidationCases(targetCases, res.Schema["target_service_account"].ValidateFunc); len(es) > 0 {
			t.Errorf("%s.target_service_account validation failed: %v", ds, es)
		}
		if es := verify.TestStringValidationCases(delegateCases, elemValidateFunc(t, res.Schema["delegates"])); len(es) > 0 {
			t.Errorf("%s.delegates validation failed: %v", ds, es)
		}
	}
}

func TestServiceAccountKeyDataSource_nameValidation(t *testing.T) {
	vf := DataSourceGoogleServiceAccountKey().Schema["name"].ValidateFunc
	cases := []verify.StringValidationTestCase{
		{TestName: "valid key name", Value: "projects/my-project/serviceAccounts/svcacct@my-project.iam.gserviceaccount.com/keys/abcd1234"},
		{TestName: "traversal prefix", Value: "../../../../projects/-/serviceAccounts/x@y.iam.gserviceaccount.com/keys/1", ExpectError: true},
		{TestName: "traversal suffix", Value: "projects/-/serviceAccounts/x@y.iam.gserviceaccount.com/keys/1/../../otherproj/keys/2", ExpectError: true},
	}
	if es := verify.TestStringValidationCases(cases, vf); len(es) > 0 {
		t.Errorf("name validation failed: %v", es)
	}
}
