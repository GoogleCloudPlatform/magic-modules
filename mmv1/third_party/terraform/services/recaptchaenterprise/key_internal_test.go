package recaptchaenterprise

import (
	"testing"

	dcl "github.com/hashicorp/terraform-provider-google/google/tpgdclresource"
)

// Regression test for hashicorp/terraform-provider-google#28502.
func TestCanonicalizeKeyDesiredStatePreservesInitialActionSettings(t *testing.T) {
	initial := &Key{
		Project:     stringPtr("example-project"),
		DisplayName: stringPtr("policy-based-challenge-example"),
		WebSettings: &KeyWebSettings{
			IntegrationType: KeyWebSettingsIntegrationTypeEnumRef("POLICY_BASED_CHALLENGE"),
			ChallengeSettings: &KeyWebSettingsChallengeSettings{
				DefaultSettings: &KeyWebSettingsChallengeSettingsDefaultSettings{
					ScoreThreshold: float64Ptr(0.1),
				},
				ActionSettings: map[string]KeyWebSettingsChallengeSettingsActionSettings{
					"auth_email": {ScoreThreshold: float64Ptr(0.45)},
					"auth_phone": {ScoreThreshold: float64Ptr(0.1)},
				},
			},
		},
	}

	desired := &Key{
		Project:     stringPtr("example-project"),
		DisplayName: stringPtr("policy-based-challenge-example"),
		WebSettings: &KeyWebSettings{
			IntegrationType: KeyWebSettingsIntegrationTypeEnumRef("POLICY_BASED_CHALLENGE"),
			ChallengeSettings: &KeyWebSettingsChallengeSettings{
				DefaultSettings: &KeyWebSettingsChallengeSettingsDefaultSettings{
					ScoreThreshold: float64Ptr(0.1),
				},
				ActionSettings: map[string]KeyWebSettingsChallengeSettingsActionSettings{
					"auth": {ScoreThreshold: float64Ptr(0.45)},
				},
			},
		},
	}

	got, err := canonicalizeKeyDesiredState(desired, initial)
	if err != nil {
		t.Fatalf("canonicalizeKeyDesiredState returned an error: %v", err)
	}

	if got.WebSettings == nil || got.WebSettings.ChallengeSettings == nil || got.WebSettings.ChallengeSettings.ActionSettings == nil {
		t.Fatal("expected canonicalized key to preserve challenge settings action settings")
	}

	actionSettings := got.WebSettings.ChallengeSettings.ActionSettings
	if len(actionSettings) != 1 {
		t.Fatalf("expected only the desired auth action after canonicalization, got %d entries", len(actionSettings))
	}

	if _, ok := actionSettings["auth"]; !ok {
		t.Fatalf("expected the desired auth action to be present")
	}
	if _, ok := actionSettings["auth_email"]; ok {
		t.Fatalf("did not expect auth_email to remain after the update")
	}
	if _, ok := actionSettings["auth_phone"]; ok {
		t.Fatalf("did not expect auth_phone to remain after the update")
	}
}

func TestExpandAndFlattenKeyExpressSettings(t *testing.T) {
	if got := expandRecaptchaEnterpriseKeyExpressSettings(nil); !got.Empty() {
		t.Fatalf("expected nil input to expand to EmptyKeyExpressSettings")
	}
	if got := expandRecaptchaEnterpriseKeyExpressSettings([]interface{}{}); !got.Empty() {
		t.Fatalf("expected empty slice input to expand to EmptyKeyExpressSettings")
	}
	// Terraform Plugin SDK v2 represents an empty schema block (express_settings {}) as []interface{}{nil}.
	expanded := expandRecaptchaEnterpriseKeyExpressSettings([]interface{}{nil})
	if expanded == nil || expanded.Empty() {
		t.Fatalf("expected configured empty block to expand to non-empty KeyExpressSettings")
	}

	c := &Client{}
	key := &Key{
		Project:           stringPtr("example-project"),
		DisplayName:       stringPtr("express-key"),
		WebSettings:       EmptyKeyWebSettings,
		AndroidSettings:   EmptyKeyAndroidSettings,
		IosSettings:       EmptyKeyIosSettings,
		ExpressSettings:   expanded,
		UniversalSettings: EmptyKeyUniversalSettings,
	}
	if err := key.validate(); err != nil {
		t.Fatalf("expected express key to validate cleanly, got error: %v", err)
	}

	m, err := expandKey(c, key)
	if err != nil {
		t.Fatalf("expandKey failed: %v", err)
	}
	if _, ok := m["expressSettings"]; !ok {
		t.Fatalf("expected expanded key map to contain expressSettings, got: %#v", m)
	}
	if _, ok := m["universalSettings"]; ok {
		t.Fatalf("did not expect expanded key map to contain universalSettings, got: %#v", m)
	}

	flattenedKey := flattenKey(c, map[string]interface{}{
		"name":            "projects/example-project/keys/test-key",
		"displayName":     "express-key",
		"expressSettings": map[string]interface{}{},
	}, key)
	if flattenedKey.ExpressSettings == nil || flattenedKey.ExpressSettings.Empty() {
		t.Fatalf("expected flattened key to have non-empty ExpressSettings")
	}
	if flattenedKey.UniversalSettings != nil {
		t.Fatalf("expected flattened key UniversalSettings to be nil, got: %#v", flattenedKey.UniversalSettings)
	}

	tfStateVal := flattenRecaptchaEnterpriseKeyExpressSettings(flattenedKey.ExpressSettings)
	arr, ok := tfStateVal.([]interface{})
	if !ok || len(arr) != 1 {
		t.Fatalf("expected flattened state value to be single-element slice, got: %#v", tfStateVal)
	}
}

func TestExpandAndFlattenKeyUniversalSettings(t *testing.T) {
	if got := expandRecaptchaEnterpriseKeyUniversalSettings(nil); !got.Empty() {
		t.Fatalf("expected nil input to expand to EmptyKeyUniversalSettings")
	}
	if got := expandRecaptchaEnterpriseKeyUniversalSettings([]interface{}{}); !got.Empty() {
		t.Fatalf("expected empty slice input to expand to EmptyKeyUniversalSettings")
	}
	expanded := expandRecaptchaEnterpriseKeyUniversalSettings([]interface{}{nil})
	if expanded == nil || expanded.Empty() {
		t.Fatalf("expected configured empty block to expand to non-empty KeyUniversalSettings")
	}

	c := &Client{}
	key := &Key{
		Project:           stringPtr("example-project"),
		DisplayName:       stringPtr("universal-key"),
		WebSettings:       EmptyKeyWebSettings,
		AndroidSettings:   EmptyKeyAndroidSettings,
		IosSettings:       EmptyKeyIosSettings,
		ExpressSettings:   EmptyKeyExpressSettings,
		UniversalSettings: expanded,
	}
	if err := key.validate(); err != nil {
		t.Fatalf("expected universal key to validate cleanly, got error: %v", err)
	}

	m, err := expandKey(c, key)
	if err != nil {
		t.Fatalf("expandKey failed: %v", err)
	}
	if _, ok := m["universalSettings"]; !ok {
		t.Fatalf("expected expanded key map to contain universalSettings, got: %#v", m)
	}
	if _, ok := m["expressSettings"]; ok {
		t.Fatalf("did not expect expanded key map to contain expressSettings, got: %#v", m)
	}

	flattenedKey := flattenKey(c, map[string]interface{}{
		"name":              "projects/example-project/keys/test-key",
		"displayName":       "universal-key",
		"universalSettings": map[string]interface{}{},
	}, key)
	if flattenedKey.UniversalSettings == nil || flattenedKey.UniversalSettings.Empty() {
		t.Fatalf("expected flattened key to have non-empty UniversalSettings")
	}
	if flattenedKey.ExpressSettings != nil {
		t.Fatalf("expected flattened key ExpressSettings to be nil, got: %#v", flattenedKey.ExpressSettings)
	}

	tfStateVal := flattenRecaptchaEnterpriseKeyUniversalSettings(flattenedKey.UniversalSettings)
	arr, ok := tfStateVal.([]interface{})
	if !ok || len(arr) != 1 {
		t.Fatalf("expected flattened state value to be single-element slice, got: %#v", tfStateVal)
	}
}

func float64Ptr(v float64) *float64 {
	return &v
}

func stringPtr(v string) *string {
	return &v
}

func boolPtr(v bool) *bool {
	return &v
}

func newTestClient() *Client {
	return NewClient(dcl.NewConfig())
}

func extractAppleDeveloperIdMap(t *testing.T, req map[string]interface{}) map[string]interface{} {
	t.Helper()
	iosMap, ok := req["iosSettings"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected iosSettings map in request, got %#v", req["iosSettings"])
	}
	appleMap, ok := iosMap["appleDeveloperId"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected appleDeveloperId map in iosSettings, got %#v", iosMap["appleDeveloperId"])
	}
	return appleMap
}

func assertNoPostApplyDiffs(t *testing.T, c *Client, rawDesired *Key, serverResp map[string]interface{}) *Key {
	t.Helper()
	rawNew := flattenKey(c, serverResp, rawDesired)
	newState, err := canonicalizeKeyNewState(c, rawNew, rawDesired)
	if err != nil {
		t.Fatalf("canonicalizeKeyNewState failed: %v", err)
	}
	newDesired, err := canonicalizeKeyDesiredState(rawDesired, newState)
	if err != nil {
		t.Fatalf("canonicalizeKeyDesiredState failed: %v", err)
	}
	postDiffs, err := diffKey(c, newDesired, newState)
	if err != nil {
		t.Fatalf("post-apply diffKey failed: %v", err)
	}
	if len(postDiffs) != 0 {
		t.Fatalf("expected zero post-apply diffs (no DiffAfterApplyError), got %v", postDiffs)
	}
	return newState
}

func TestAndroidSettingsSupportNonGoogleAppStoreDistribution(t *testing.T) {
	c := newTestClient()

	expandedTrue := expandRecaptchaEnterpriseKeyAndroidSettings([]interface{}{
		map[string]interface{}{
			"allow_all_package_names":                   true,
			"allowed_package_names":                     []interface{}{},
			"support_non_google_app_store_distribution": true,
		},
	})
	if expandedTrue.SupportNonGoogleAppStoreDistribution == nil || !*expandedTrue.SupportNonGoogleAppStoreDistribution {
		t.Fatalf("expected SupportNonGoogleAppStoreDistribution to be true, got %#v", expandedTrue.SupportNonGoogleAppStoreDistribution)
	}

	mTrue, err := expandKeyAndroidSettings(c, expandedTrue, nil)
	if err != nil {
		t.Fatalf("expandKeyAndroidSettings(true) failed: %v", err)
	}
	if got, ok := mTrue["supportNonGoogleAppStoreDistribution"].(*bool); !ok || got == nil || !*got {
		t.Fatalf("expected supportNonGoogleAppStoreDistribution=true in expanded map, got %#v", mTrue)
	}

	expandedFalse := expandRecaptchaEnterpriseKeyAndroidSettings([]interface{}{
		map[string]interface{}{
			"allow_all_package_names":                   true,
			"allowed_package_names":                     []interface{}{},
			"support_non_google_app_store_distribution": false,
		},
	})
	mFalse, err := expandKeyAndroidSettings(c, expandedFalse, nil)
	if err != nil {
		t.Fatalf("expandKeyAndroidSettings(false) failed: %v", err)
	}
	if _, ok := mFalse["supportNonGoogleAppStoreDistribution"]; ok {
		t.Fatalf("expected supportNonGoogleAppStoreDistribution to be omitted when false, got %#v", mFalse)
	}

	flattened := flattenKeyAndroidSettings(c, map[string]interface{}{
		"allowAllPackageNames":                 true,
		"supportNonGoogleAppStoreDistribution": true,
	}, nil)
	if flattened.SupportNonGoogleAppStoreDistribution == nil || !*flattened.SupportNonGoogleAppStoreDistribution {
		t.Fatalf("expected flattened SupportNonGoogleAppStoreDistribution to be true, got %#v", flattened)
	}

	// Changing support_non_google_app_store_distribution in either direction must require recreate.
	diffCases := []struct {
		name            string
		desiredVal      *bool
		actualVal       *bool
		wantRecreate    bool
		wantNoDiffCount bool
	}{
		{
			name:         "false to true requires recreate",
			desiredVal:   boolPtr(true),
			actualVal:    boolPtr(false),
			wantRecreate: true,
		},
		{
			name:         "true to false requires recreate",
			desiredVal:   boolPtr(false),
			actualVal:    boolPtr(true),
			wantRecreate: true,
		},
		{
			name:            "false matches omitted server field",
			desiredVal:      boolPtr(false),
			actualVal:       nil,
			wantNoDiffCount: true,
		},
		{
			name:            "true matches true",
			desiredVal:      boolPtr(true),
			actualVal:       boolPtr(true),
			wantNoDiffCount: true,
		},
	}

	for _, tc := range diffCases {
		t.Run(tc.name, func(t *testing.T) {
			desired := &Key{
				Project:     stringPtr("example-project"),
				DisplayName: stringPtr("android-key"),
				AndroidSettings: &KeyAndroidSettings{
					AllowAllPackageNames:                 boolPtr(true),
					SupportNonGoogleAppStoreDistribution: tc.desiredVal,
				},
			}
			actual := &Key{
				Project:     stringPtr("example-project"),
				DisplayName: stringPtr("android-key"),
				AndroidSettings: &KeyAndroidSettings{
					AllowAllPackageNames:                 boolPtr(true),
					SupportNonGoogleAppStoreDistribution: tc.actualVal,
				},
			}

			cDesired, err := canonicalizeKeyDesiredState(desired, actual)
			if err != nil {
				t.Fatalf("canonicalizeKeyDesiredState failed: %v", err)
			}
			fds, err := diffKey(c, cDesired, actual)
			if err != nil {
				t.Fatalf("diffKey failed: %v", err)
			}
			if tc.wantNoDiffCount {
				if len(fds) != 0 {
					t.Fatalf("expected 0 diffs, got %v", fds)
				}
				return
			}
			keyDiffs, err := convertFieldDiffsToKeyDiffs(c.Config, fds, nil)
			if err != nil {
				t.Fatalf("convertFieldDiffsToKeyDiffs failed: %v", err)
			}
			if len(keyDiffs) != 1 || keyDiffs[0].RequiresRecreate != tc.wantRecreate {
				t.Fatalf("expected single RequiresRecreate=%v diff, got %#v", tc.wantRecreate, keyDiffs)
			}
		})
	}
}

func TestIosSettingsAppleDeveloperIdLifecycle(t *testing.T) {
	c := newTestClient()

	t.Run("validate requires keyId and teamId while allowing nil PrivateKey", func(t *testing.T) {
		missingKeyId := &KeyIosSettingsAppleDeveloperId{TeamId: stringPtr("TEAMID1234")}
		if err := missingKeyId.validate(); err == nil {
			t.Fatal("expected validate() to fail when keyId is missing")
		}
		missingTeamId := &KeyIosSettingsAppleDeveloperId{KeyId: stringPtr("KEYID12345")}
		if err := missingTeamId.validate(); err == nil {
			t.Fatal("expected validate() to fail when teamId is missing")
		}
		nilPrivateKey := &KeyIosSettingsAppleDeveloperId{
			KeyId:  stringPtr("KEYID12345"),
			TeamId: stringPtr("TEAMID1234"),
		}
		if err := nilPrivateKey.validate(); err != nil {
			t.Fatalf("expected validate() to allow nil PrivateKey for partial updates, got: %v", err)
		}
	})

	t.Run("create sends all fields and post-apply diff is empty", func(t *testing.T) {
		desired := &Key{
			Project:     stringPtr("example-project"),
			DisplayName: stringPtr("ios-key"),
			IosSettings: &KeyIosSettings{
				AllowAllBundleIds: boolPtr(false),
				AllowedBundleIds:  []string{"com.example.app"},
				AppleDeveloperId: &KeyIosSettingsAppleDeveloperId{
					KeyId:      stringPtr("KEYID12345"),
					TeamId:     stringPtr("TEAMID1234"),
					PrivateKey: stringPtr("test-private-key-1"),
				},
			},
		}
		if err := desired.validate(); err != nil {
			t.Fatalf("expected create desired key to validate, got: %v", err)
		}

		req, err := expandKey(c, desired)
		if err != nil {
			t.Fatalf("expandKey failed: %v", err)
		}
		appleMap := extractAppleDeveloperIdMap(t, req)
		if got, ok := appleMap["privateKey"].(*string); !ok || got == nil || *got != "test-private-key-1" {
			t.Fatalf("expected privateKey in create payload, got %#v", appleMap["privateKey"])
		}

		// Server GetKey response omits INPUT_ONLY privateKey.
		newState := assertNoPostApplyDiffs(t, c, desired, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
				"appleDeveloperId": map[string]interface{}{
					"keyId":  "KEYID12345",
					"teamId": "TEAMID1234",
				},
			},
		})
		if newState.IosSettings.AppleDeveloperId.PrivateKey == nil || *newState.IosSettings.AppleDeveloperId.PrivateKey != "test-private-key-1" {
			t.Fatalf("expected canonicalized newState to preserve PrivateKey, got %#v", newState.IosSettings.AppleDeveloperId)
		}
	})

	t.Run("partial update omits unchanged privateKey in mask and body", func(t *testing.T) {
		rawInitial := &Key{
			Name:        stringPtr("key-1"),
			Project:     stringPtr("example-project"),
			DisplayName: stringPtr("ios-key"),
			IosSettings: &KeyIosSettings{
				AllowAllBundleIds: boolPtr(false),
				AllowedBundleIds:  []string{"com.example.app"},
				AppleDeveloperId: &KeyIosSettingsAppleDeveloperId{
					KeyId:  stringPtr("KEYID12345"),
					TeamId: stringPtr("TEAMID1234"),
				},
			},
		}
		rawDesired := &Key{
			Name:        stringPtr("key-1"),
			Project:     stringPtr("example-project"),
			DisplayName: stringPtr("ios-key"),
			IosSettings: &KeyIosSettings{
				AllowAllBundleIds: boolPtr(false),
				AllowedBundleIds:  []string{"com.example.app"},
				AppleDeveloperId: &KeyIosSettingsAppleDeveloperId{
					KeyId:      stringPtr("KEYID67890"),
					TeamId:     stringPtr("TEAMID1234"),
					PrivateKey: nil, // Unchanged private_key omitted by Update handler.
				},
			},
		}
		if err := rawDesired.validate(); err != nil {
			t.Fatalf("expected partial update with nil PrivateKey to pass validate(), got: %v", err)
		}

		initial, err := canonicalizeKeyInitialState(rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyInitialState failed: %v", err)
		}
		desired, err := canonicalizeKeyDesiredState(rawDesired, initial)
		if err != nil {
			t.Fatalf("canonicalizeKeyDesiredState failed: %v", err)
		}
		fds, err := diffKey(c, desired, initial)
		if err != nil {
			t.Fatalf("diffKey failed: %v", err)
		}
		if gotMask := dcl.UpdateMask(fds); gotMask != "iosSettings.appleDeveloperId.keyId" {
			t.Fatalf("expected updateMask iosSettings.appleDeveloperId.keyId, got %q", gotMask)
		}

		req, err := newUpdateKeyUpdateKeyRequest(t.Context(), desired, c)
		if err != nil {
			t.Fatalf("newUpdateKeyUpdateKeyRequest failed: %v", err)
		}
		appleMap := extractAppleDeveloperIdMap(t, req)
		if _, exists := appleMap["privateKey"]; exists {
			t.Fatalf("expected privateKey to be omitted from partial update body, got %#v", appleMap)
		}

		assertNoPostApplyDiffs(t, c, rawDesired, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
				"appleDeveloperId": map[string]interface{}{
					"keyId":  "KEYID67890",
					"teamId": "TEAMID1234",
				},
			},
		})
	})

	t.Run("full update diffs privateKey even after GetKey canonicalization", func(t *testing.T) {
		rawDesired := &Key{
			Name:        stringPtr("key-1"),
			Project:     stringPtr("example-project"),
			DisplayName: stringPtr("ios-key"),
			IosSettings: &KeyIosSettings{
				AllowAllBundleIds: boolPtr(false),
				AllowedBundleIds:  []string{"com.example.app"},
				AppleDeveloperId: &KeyIosSettingsAppleDeveloperId{
					KeyId:      stringPtr("KEYID99999"),
					TeamId:     stringPtr("TEAMID5678"),
					PrivateKey: stringPtr("test-private-key-2"),
				},
			},
		}
		// Simulate GetKey(ctx, fetchState=rawDesired) canonicalizing rawInitial with rawDesired.
		rawInitial := flattenKey(c, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
				"appleDeveloperId": map[string]interface{}{
					"keyId":  "KEYID67890",
					"teamId": "TEAMID1234",
				},
			},
		}, rawDesired)
		rawInitial, err := canonicalizeKeyNewState(c, rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyNewState failed: %v", err)
		}

		initial, err := canonicalizeKeyInitialState(rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyInitialState failed: %v", err)
		}
		desired, err := canonicalizeKeyDesiredState(rawDesired, initial)
		if err != nil {
			t.Fatalf("canonicalizeKeyDesiredState failed: %v", err)
		}
		fds, err := diffKey(c, desired, initial)
		if err != nil {
			t.Fatalf("diffKey failed: %v", err)
		}
		wantMask := "iosSettings.appleDeveloperId.keyId,iosSettings.appleDeveloperId.privateKey,iosSettings.appleDeveloperId.teamId"
		if gotMask := dcl.UpdateMask(fds); gotMask != wantMask {
			t.Fatalf("expected updateMask %q, got %q", wantMask, gotMask)
		}

		req, err := newUpdateKeyUpdateKeyRequest(t.Context(), desired, c)
		if err != nil {
			t.Fatalf("newUpdateKeyUpdateKeyRequest failed: %v", err)
		}
		appleMap := extractAppleDeveloperIdMap(t, req)
		if got, ok := appleMap["privateKey"].(*string); !ok || got == nil || *got != "test-private-key-2" {
			t.Fatalf("expected updated privateKey in update body, got %#v", appleMap)
		}

		newState := assertNoPostApplyDiffs(t, c, rawDesired, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
				"appleDeveloperId": map[string]interface{}{
					"keyId":  "KEYID99999",
					"teamId": "TEAMID5678",
				},
			},
		})
		if newState.IosSettings.AppleDeveloperId.PrivateKey == nil || *newState.IosSettings.AppleDeveloperId.PrivateKey != "test-private-key-2" {
			t.Fatalf("expected updated PrivateKey to be preserved after apply, got %#v", newState.IosSettings.AppleDeveloperId)
		}
	})

	t.Run("add apple_developer_id to existing iOS key uses parent mask", func(t *testing.T) {
		rawDesired := &Key{
			Name:        stringPtr("key-1"),
			Project:     stringPtr("example-project"),
			DisplayName: stringPtr("ios-key"),
			IosSettings: &KeyIosSettings{
				AllowAllBundleIds: boolPtr(false),
				AllowedBundleIds:  []string{"com.example.app"},
				AppleDeveloperId: &KeyIosSettingsAppleDeveloperId{
					KeyId:      stringPtr("KEYID12345"),
					TeamId:     stringPtr("TEAMID1234"),
					PrivateKey: stringPtr("test-private-key-1"),
				},
			},
		}
		// Existing key on server has no appleDeveloperId.
		rawInitial := flattenKey(c, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
			},
		}, rawDesired)
		rawInitial, err := canonicalizeKeyNewState(c, rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyNewState failed: %v", err)
		}
		if rawInitial.IosSettings.AppleDeveloperId != nil {
			t.Fatalf("expected canonicalizeKeyNewState not to inject AppleDeveloperId when absent on server, got %#v", rawInitial.IosSettings.AppleDeveloperId)
		}

		// Also verify canonicalizeNewKeyIosSettingsAppleDeveloperId does not inject into EmptyKeyIosSettingsAppleDeveloperId.
		if got := canonicalizeNewKeyIosSettingsAppleDeveloperId(c, rawDesired.IosSettings.AppleDeveloperId, EmptyKeyIosSettingsAppleDeveloperId); got == nil || !got.Empty() {
			t.Fatalf("expected explicitly empty actual AppleDeveloperId to stay empty, got %#v", got)
		}

		initial, err := canonicalizeKeyInitialState(rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyInitialState failed: %v", err)
		}
		desired, err := canonicalizeKeyDesiredState(rawDesired, initial)
		if err != nil {
			t.Fatalf("canonicalizeKeyDesiredState failed: %v", err)
		}
		fds, err := diffKey(c, desired, initial)
		if err != nil {
			t.Fatalf("diffKey failed: %v", err)
		}
		if gotMask := dcl.UpdateMask(fds); gotMask != "iosSettings.appleDeveloperId" {
			t.Fatalf("expected updateMask iosSettings.appleDeveloperId, got %q", gotMask)
		}

		req, err := newUpdateKeyUpdateKeyRequest(t.Context(), desired, c)
		if err != nil {
			t.Fatalf("newUpdateKeyUpdateKeyRequest failed: %v", err)
		}
		appleMap := extractAppleDeveloperIdMap(t, req)
		if got, ok := appleMap["privateKey"].(*string); !ok || got == nil || *got != "test-private-key-1" {
			t.Fatalf("expected privateKey in add update body, got %#v", appleMap)
		}

		assertNoPostApplyDiffs(t, c, rawDesired, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
				"appleDeveloperId": map[string]interface{}{
					"keyId":  "KEYID12345",
					"teamId": "TEAMID1234",
				},
			},
		})
	})

	t.Run("unset apple_developer_id uses parent mask and does not re-inject privateKey", func(t *testing.T) {
		rawDesired := &Key{
			Name:        stringPtr("key-1"),
			Project:     stringPtr("example-project"),
			DisplayName: stringPtr("ios-key"),
			IosSettings: &KeyIosSettings{
				AllowAllBundleIds: boolPtr(false),
				AllowedBundleIds:  []string{"com.example.app"},
				AppleDeveloperId:  EmptyKeyIosSettingsAppleDeveloperId,
			},
		}
		if err := rawDesired.validate(); err != nil {
			t.Fatalf("expected unset desired key to validate, got: %v", err)
		}
		rawInitial := flattenKey(c, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
				"appleDeveloperId": map[string]interface{}{
					"keyId":  "KEYID12345",
					"teamId": "TEAMID1234",
				},
			},
		}, rawDesired)
		rawInitial, err := canonicalizeKeyNewState(c, rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyNewState failed: %v", err)
		}
		initial, err := canonicalizeKeyInitialState(rawInitial, rawDesired)
		if err != nil {
			t.Fatalf("canonicalizeKeyInitialState failed: %v", err)
		}
		desired, err := canonicalizeKeyDesiredState(rawDesired, initial)
		if err != nil {
			t.Fatalf("canonicalizeKeyDesiredState failed: %v", err)
		}
		fds, err := diffKey(c, desired, initial)
		if err != nil {
			t.Fatalf("diffKey failed: %v", err)
		}
		if gotMask := dcl.UpdateMask(fds); gotMask != "iosSettings.appleDeveloperId" {
			t.Fatalf("expected updateMask iosSettings.appleDeveloperId, got %q", gotMask)
		}

		req, err := newUpdateKeyUpdateKeyRequest(t.Context(), desired, c)
		if err != nil {
			t.Fatalf("newUpdateKeyUpdateKeyRequest failed: %v", err)
		}
		iosMap, ok := req["iosSettings"].(map[string]interface{})
		if !ok {
			t.Fatalf("expected iosSettings map in unset request, got %#v", req["iosSettings"])
		}
		if _, exists := iosMap["appleDeveloperId"]; exists {
			t.Fatalf("expected appleDeveloperId to be omitted when unsetting, got %#v", iosMap)
		}

		// Server response after clearing omits appleDeveloperId; post-apply diff must be empty.
		newState := assertNoPostApplyDiffs(t, c, rawDesired, map[string]interface{}{
			"name":        "projects/example-project/keys/key-1",
			"displayName": "ios-key",
			"iosSettings": map[string]interface{}{
				"allowedBundleIds": []interface{}{"com.example.app"},
			},
		})
		if newState.IosSettings.AppleDeveloperId != nil && !newState.IosSettings.AppleDeveloperId.Empty() {
			t.Fatalf("expected cleared AppleDeveloperId to be nil or empty, got %#v", newState.IosSettings.AppleDeveloperId)
		}

		// Terraform state flattener must return nil for cleared AppleDeveloperId.
		if got := flattenRecaptchaEnterpriseKeyIosSettingsAppleDeveloperId(newState.IosSettings.AppleDeveloperId, nil); got != nil {
			t.Fatalf("expected nil flattened apple_developer_id after unset, got %#v", got)
		}
	})
}
