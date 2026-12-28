package networkservices

import "testing"

func TestUnitNetworkServicesWasmPlugin_isWasmPluginKmsKeyAddedOrRemovedFunc(t *testing.T) {
	const (
		key1 = "projects/my-project/locations/us-central1/keyRings/my-ring/cryptoKeys/key1"
		key2 = "projects/my-project/locations/us-central1/keyRings/my-ring/cryptoKeys/key2"
	)

	cases := map[string]struct {
		oldKey      string
		newKey      string
		newKeyKnown bool
		want        bool
	}{
		"unchanged unset": {
			oldKey: "", newKey: "", newKeyKnown: true, want: false,
		},
		"unchanged set": {
			oldKey: key1, newKey: key1, newKeyKnown: true, want: false,
		},
		"add known key forces replacement": {
			oldKey: "", newKey: key1, newKeyKnown: true, want: true,
		},
		"add unknown key forces replacement": {
			oldKey: "", newKey: "", newKeyKnown: false, want: true,
		},
		"rotate to known key stays in place": {
			oldKey: key1, newKey: key2, newKeyKnown: true, want: false,
		},
		"rotate to unknown key stays in place": {
			oldKey: key1, newKey: "", newKeyKnown: false, want: false,
		},
		"remove key forces replacement": {
			oldKey: key1, newKey: "", newKeyKnown: true, want: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isWasmPluginKmsKeyAddedOrRemovedFunc(tc.oldKey, tc.newKey, tc.newKeyKnown); got != tc.want {
				t.Errorf("isWasmPluginKmsKeyAddedOrRemovedFunc(%q, %q, %v) = %v, want %v",
					tc.oldKey, tc.newKey, tc.newKeyKnown, got, tc.want)
			}
		})
	}
}
