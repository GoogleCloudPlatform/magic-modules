package dialogflow

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestDialogflowEnvironmentDecoder_VoiceEmptyNestedSubmessage(t *testing.T) {
	t.Parallel()

	d := schema.TestResourceDataRaw(t, ResourceDialogflowEnvironment().Schema, map[string]interface{}{
		"environmentid": "env-1",
	})

	cases := []struct {
		name      string
		voiceIn   map[string]interface{}
		wantVoice interface{}
	}{
		{
			name:      "empty voice object flattens to nil",
			voiceIn:   map[string]interface{}{},
			wantVoice: nil,
		},
		{
			name: "voice with empty customVoice submessage flattens to nil",
			voiceIn: map[string]interface{}{
				"customVoice": map[string]interface{}{},
			},
			wantVoice: nil,
		},
		{
			name: "voice with populated name and empty customVoice preserves name",
			voiceIn: map[string]interface{}{
				"name":        "en-US-Standard-A",
				"customVoice": map[string]interface{}{},
			},
			wantVoice: []interface{}{
				map[string]interface{}{
					"name":        "en-US-Standard-A",
					"ssml_gender": nil,
				},
			},
		},
		{
			name: "voice with populated name and ssmlGender is preserved",
			voiceIn: map[string]interface{}{
				"name":       "voice",
				"ssmlGender": "SSML_VOICE_GENDER_MALE",
			},
			wantVoice: []interface{}{
				map[string]interface{}{
					"name":        "voice",
					"ssml_gender": "SSML_VOICE_GENDER_MALE",
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := map[string]interface{}{
				"textToSpeechSettings": map[string]interface{}{
					"enableTextToSpeech": true,
					"synthesizeSpeechConfigs": map[string]interface{}{
						"en": map[string]interface{}{
							"speakingRate": 1.0,
							"voice":        tc.voiceIn,
						},
					},
				},
			}

			decoded, err := resourceDialogflowEnvironmentDecoder(d, nil, res)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			flattened := flattenDialogflowEnvironmentTextToSpeechSettings(decoded["textToSpeechSettings"], d, nil)
			ttsList, ok := flattened.([]interface{})
			if !ok || len(ttsList) != 1 {
				t.Fatalf("expected 1 text_to_speech_settings item, got %#v", flattened)
			}
			tts := ttsList[0].(map[string]interface{})
			configs := tts["synthesize_speech_configs"].([]interface{})
			if len(configs) != 1 {
				t.Fatalf("expected 1 synthesize_speech_configs entry, got %#v", configs)
			}
			gotVoice := configs[0].(map[string]interface{})["voice"]
			if !reflect.DeepEqual(gotVoice, tc.wantVoice) {
				t.Errorf("voice = %#v, want %#v", gotVoice, tc.wantVoice)
			}
		})
	}
}

func TestDialogflowEnvironmentDecoder_FulfillmentDisabled(t *testing.T) {
	t.Parallel()

	t.Run("preserves disabled empty fulfillment block", func(t *testing.T) {
		d := schema.TestResourceDataRaw(t, ResourceDialogflowEnvironment().Schema, map[string]interface{}{
			"environmentid": "env-1",
			"fulfillment": []interface{}{
				map[string]interface{}{
					"enabled": false,
				},
			},
		})
		res := map[string]interface{}{
			"fulfillment": map[string]interface{}{},
		}
		decoded, err := resourceDialogflowEnvironmentDecoder(d, nil, res)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := map[string]interface{}{"enabled": false}
		if !reflect.DeepEqual(decoded["fulfillment"], want) {
			t.Errorf("fulfillment = %#v, want %#v", decoded["fulfillment"], want)
		}
	})

	t.Run("does not mask drift when fulfillment was enabled", func(t *testing.T) {
		d := schema.TestResourceDataRaw(t, ResourceDialogflowEnvironment().Schema, map[string]interface{}{
			"environmentid": "env-1",
			"fulfillment": []interface{}{
				map[string]interface{}{
					"enabled": true,
				},
			},
		})
		res := map[string]interface{}{
			"fulfillment": map[string]interface{}{},
		}
		decoded, err := resourceDialogflowEnvironmentDecoder(d, nil, res)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(decoded["fulfillment"].(map[string]interface{})) != 0 {
			t.Errorf("expected empty fulfillment to remain empty for drift detection, got %#v", decoded["fulfillment"])
		}
	})
}
