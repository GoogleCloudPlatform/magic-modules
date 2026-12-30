package appengine

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestFlattenAppEngineStandardAppVersionErrorHandlers(t *testing.T) {
	handler := func(errorCode, mimeType, staticFile string) map[string]interface{} {
		return map[string]interface{}{
			"error_code":  errorCode,
			"mime_type":   mimeType,
			"static_file": staticFile,
		}
	}

	cases := map[string]struct {
		// error_handlers in the prior state or configuration, if any.
		Prior []interface{}
		// errorHandlers as returned by the API.
		Api      interface{}
		Expected interface{}
	}{
		"nil": {
			Api:      nil,
			Expected: nil,
		},
		"non-list value is returned unchanged": {
			Api:      "unexpected",
			Expected: "unexpected",
		},
		"missing error code defaults and mime type comes from prior state": {
			Prior: []interface{}{
				handler("ERROR_CODE_DEFAULT", "text/html", "error_default.html"),
				handler("ERROR_CODE_OVER_QUOTA", "text/plain", "error_over_quota.txt"),
			},
			Api: []interface{}{
				map[string]interface{}{"staticFile": "error_default.html"},
				map[string]interface{}{"errorCode": "ERROR_CODE_OVER_QUOTA", "staticFile": "error_over_quota.txt"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_DEFAULT", "text/html", "error_default.html"),
				handler("ERROR_CODE_OVER_QUOTA", "text/plain", "error_over_quota.txt"),
			},
		},
		"keeps the prior order when the API returns handlers in file order": {
			Prior: []interface{}{
				handler("ERROR_CODE_TIMEOUT", "text/xml", "error_timeout.html"),
				handler("ERROR_CODE_DEFAULT", "text/html", "error_default.html"),
			},
			Api: []interface{}{
				map[string]interface{}{"staticFile": "error_default.html"},
				map[string]interface{}{"errorCode": "ERROR_CODE_TIMEOUT", "staticFile": "error_timeout.html"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_TIMEOUT", "text/xml", "error_timeout.html"),
				handler("ERROR_CODE_DEFAULT", "text/html", "error_default.html"),
			},
		},
		"appends handlers missing from prior state in API order": {
			Prior: []interface{}{
				handler("ERROR_CODE_TIMEOUT", "text/xml", "error_timeout.html"),
			},
			Api: []interface{}{
				map[string]interface{}{"staticFile": "error_default.html"},
				map[string]interface{}{"errorCode": "ERROR_CODE_OVER_QUOTA", "staticFile": "error_over_quota.txt"},
				map[string]interface{}{"errorCode": "ERROR_CODE_TIMEOUT", "staticFile": "error_timeout.html"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_TIMEOUT", "text/xml", "error_timeout.html"),
				handler("ERROR_CODE_DEFAULT", "", "error_default.html"),
				handler("ERROR_CODE_OVER_QUOTA", "", "error_over_quota.txt"),
			},
		},
		"drops handlers the API no longer returns": {
			Prior: []interface{}{
				handler("ERROR_CODE_DEFAULT", "text/html", "error_default.html"),
				handler("ERROR_CODE_OVER_QUOTA", "text/plain", "error_over_quota.txt"),
			},
			Api: []interface{}{
				map[string]interface{}{"errorCode": "ERROR_CODE_OVER_QUOTA", "staticFile": "error_over_quota.txt"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_OVER_QUOTA", "text/plain", "error_over_quota.txt"),
			},
		},
		"import without prior state uses API order and an empty mime type": {
			Api: []interface{}{
				map[string]interface{}{"staticFile": "error_default.html"},
				map[string]interface{}{"errorCode": "ERROR_CODE_TIMEOUT", "staticFile": "error_timeout.html"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_DEFAULT", "", "error_default.html"),
				handler("ERROR_CODE_TIMEOUT", "", "error_timeout.html"),
			},
		},
		"mime type returned by the API takes precedence": {
			Prior: []interface{}{
				handler("ERROR_CODE_DEFAULT", "text/html", "error_default.html"),
			},
			Api: []interface{}{
				map[string]interface{}{"mimeType": "text/plain", "staticFile": "error_default.html"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_DEFAULT", "text/plain", "error_default.html"),
			},
		},
		"skips empty objects": {
			Api: []interface{}{
				map[string]interface{}{},
				map[string]interface{}{"errorCode": "ERROR_CODE_TIMEOUT", "staticFile": "error_timeout.html"},
			},
			Expected: []interface{}{
				handler("ERROR_CODE_TIMEOUT", "", "error_timeout.html"),
			},
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			raw := map[string]interface{}{}
			if tc.Prior != nil {
				raw["error_handlers"] = tc.Prior
			}
			d := schema.TestResourceDataRaw(t, ResourceAppEngineStandardAppVersion().Schema, raw)

			got := flattenAppEngineStandardAppVersionErrorHandlers(tc.Api, d, nil)
			if !reflect.DeepEqual(got, tc.Expected) {
				t.Errorf("got %#v, want %#v", got, tc.Expected)
			}
		})
	}
}
