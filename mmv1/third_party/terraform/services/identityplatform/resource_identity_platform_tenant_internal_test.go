package identityplatform

import (
	"reflect"
	"testing"
)

func TestIdentityPlatformTenantDecoder_recaptchaConfig(t *testing.T) {
	cases := []struct {
		name  string
		input map[string]interface{}
		want  map[string]interface{}
	}{
		{
			name:  "nil response",
			input: nil,
			want:  nil,
		},
		{
			name: "absent recaptchaConfig",
			input: map[string]interface{}{
				"displayName": "tenant",
			},
			want: map[string]interface{}{
				"displayName": "tenant",
			},
		},
		{
			name: "cleared recaptchaConfig with unspecified states and false booleans is removed",
			input: map[string]interface{}{
				"displayName": "tenant",
				"recaptchaConfig": map[string]interface{}{
					"emailPasswordEnforcementState": "RECAPTCHA_PROVIDER_ENFORCEMENT_STATE_UNSPECIFIED",
					"phoneEnforcementState":         "RECAPTCHA_PROVIDER_ENFORCEMENT_STATE_UNSPECIFIED",
					"useSmsBotScore":                false,
					"useSmsTollFraudProtection":     false,
				},
			},
			want: map[string]interface{}{
				"displayName": "tenant",
			},
		},
		{
			name: "empty recaptchaKeys placeholders are dropped and cleared config is removed",
			input: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"emailPasswordEnforcementState": "RECAPTCHA_PROVIDER_ENFORCEMENT_STATE_UNSPECIFIED",
					"recaptchaKeys": []interface{}{
						map[string]interface{}{"type": "WEB"},
						map[string]interface{}{"key": "", "type": "IOS"},
						map[string]interface{}{"type": "ANDROID"},
					},
					"useAccountDefender": false,
				},
			},
			want: map[string]interface{}{},
		},
		{
			name: "explicit OFF enforcement state preserves config and false booleans",
			input: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"emailPasswordEnforcementState": "OFF",
					"phoneEnforcementState":         "OFF",
					"useAccountDefender":            false,
					"useSmsBotScore":                false,
					"useSmsTollFraudProtection":     false,
				},
			},
			want: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"emailPasswordEnforcementState": "OFF",
					"phoneEnforcementState":         "OFF",
					"useAccountDefender":            false,
					"useSmsBotScore":                false,
					"useSmsTollFraudProtection":     false,
				},
			},
		},
		{
			name: "partial provider config removes unspecified sibling and empty keys",
			input: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"emailPasswordEnforcementState": "AUDIT",
					"phoneEnforcementState":         "RECAPTCHA_PROVIDER_ENFORCEMENT_STATE_UNSPECIFIED",
					"recaptchaKeys": []interface{}{
						map[string]interface{}{"key": "projects/my-project/keys/web-key", "type": "WEB"},
						map[string]interface{}{"type": "IOS"},
						map[string]interface{}{"type": "ANDROID"},
					},
					"useSmsBotScore":            false,
					"useSmsTollFraudProtection": false,
				},
			},
			want: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"emailPasswordEnforcementState": "AUDIT",
					"recaptchaKeys": []interface{}{
						map[string]interface{}{"key": "projects/my-project/keys/web-key", "type": "WEB"},
					},
					"useSmsBotScore":            false,
					"useSmsTollFraudProtection": false,
				},
			},
		},
		{
			name: "true boolean flag alone preserves recaptchaConfig",
			input: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"useAccountDefender": true,
				},
			},
			want: map[string]interface{}{
				"recaptchaConfig": map[string]interface{}{
					"useAccountDefender": true,
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resourceIdentityPlatformTenantDecoder(nil, nil, tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("resourceIdentityPlatformTenantDecoder() = %#v, want %#v", got, tc.want)
			}
		})
	}
}
