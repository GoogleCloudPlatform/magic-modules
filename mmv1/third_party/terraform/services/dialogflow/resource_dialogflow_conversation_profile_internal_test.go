// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package dialogflow

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestResourceDialogflowConversationProfileDecoder(t *testing.T) {
	t.Parallel()

	resourceSchema := ResourceDialogflowConversationProfile().Schema

	cases := map[string]struct {
		input        map[string]interface{}
		wantSttExist bool
		wantStt      map[string]interface{}
	}{
		"nil response": {
			input:        nil,
			wantSttExist: false,
		},
		"absent sttConfig": {
			input: map[string]interface{}{
				"displayName":  "test-profile",
				"languageCode": "en-US",
			},
			wantSttExist: false,
		},
		"empty sttConfig map": {
			input: map[string]interface{}{
				"displayName": "test-profile",
				"sttConfig":   map[string]interface{}{},
			},
			wantSttExist: false,
		},
		"cleared sttConfig stub with disableInterimInputTranscripts false": {
			input: map[string]interface{}{
				"displayName": "test-profile",
				"sttConfig": map[string]interface{}{
					"disableInterimInputTranscripts": false,
				},
			},
			wantSttExist: false,
		},
		"sttConfig with only zero values": {
			input: map[string]interface{}{
				"displayName": "test-profile",
				"sttConfig": map[string]interface{}{
					"disableInterimInputTranscripts": false,
					"profanityFilter":                false,
					"sampleRateHertz":                float64(0),
					"model":                          "",
					"alternativeLanguageCodes":       []interface{}{},
					"geminiAsrConfig":                map[string]interface{}{},
				},
			},
			wantSttExist: false,
		},
		"sttConfig with languageCode and disableInterimInputTranscripts false": {
			input: map[string]interface{}{
				"displayName": "test-profile",
				"sttConfig": map[string]interface{}{
					"disableInterimInputTranscripts": false,
					"languageCode":                   "en-US",
				},
			},
			wantSttExist: true,
			wantStt: map[string]interface{}{
				"disableInterimInputTranscripts": false,
				"languageCode":                   "en-US",
			},
		},
		"sttConfig with boolean true only": {
			input: map[string]interface{}{
				"displayName": "test-profile",
				"sttConfig": map[string]interface{}{
					"profanityFilter": true,
				},
			},
			wantSttExist: true,
			wantStt: map[string]interface{}{
				"profanityFilter": true,
			},
		},
		"sttConfig with non-empty nested geminiAsrConfig": {
			input: map[string]interface{}{
				"displayName": "test-profile",
				"sttConfig": map[string]interface{}{
					"disableInterimInputTranscripts": false,
					"useGeminiAsr":                   false,
					"geminiAsrConfig": map[string]interface{}{
						"silenceDurationMs": float64(2000),
					},
				},
			},
			wantSttExist: true,
			wantStt: map[string]interface{}{
				"disableInterimInputTranscripts": false,
				"useGeminiAsr":                   false,
				"geminiAsrConfig": map[string]interface{}{
					"silenceDurationMs": float64(2000),
				},
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, resourceSchema, map[string]interface{}{})
			got, err := resourceDialogflowConversationProfileDecoder(d, nil, tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.input == nil {
				if got != nil {
					t.Fatalf("expected nil response, got %#v", got)
				}
				return
			}
			rawStt, exists := got["sttConfig"]
			if exists != tc.wantSttExist {
				t.Fatalf("sttConfig exists = %v, want %v (got=%#v)", exists, tc.wantSttExist, got)
			}
			if tc.wantSttExist {
				if !reflect.DeepEqual(rawStt, tc.wantStt) {
					t.Errorf("sttConfig = %#v, want %#v", rawStt, tc.wantStt)
				}
				flattened := flattenDialogflowConversationProfileSttConfig(rawStt, d, nil)
				if flattened == nil {
					t.Errorf("expected non-nil flattened stt_config for %#v", rawStt)
				}
			} else {
				flattened := flattenDialogflowConversationProfileSttConfig(rawStt, d, nil)
				if flattened != nil {
					t.Errorf("expected nil flattened stt_config, got %#v", flattened)
				}
			}
		})
	}
}
