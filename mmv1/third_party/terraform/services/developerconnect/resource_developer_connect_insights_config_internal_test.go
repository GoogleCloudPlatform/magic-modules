package developerconnect

import (
	"reflect"
	"testing"
)

func TestFlattenDeveloperConnectInsightsConfigErrorsDetails(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input interface{}
		want  interface{}
	}{
		{
			name:  "nil input",
			input: nil,
			want:  nil,
		},
		{
			name:  "non-slice input",
			input: map[string]interface{}{"@type": "type.googleapis.com/google.rpc.ErrorInfo"},
			want:  nil,
		},
		{
			name:  "empty slice",
			input: []interface{}{},
			want:  nil,
		},
		{
			name: "only empty maps and non-map elements",
			input: []interface{}{
				map[string]interface{}{},
				"not-a-map",
				nil,
			},
			want: nil,
		},
		{
			name: "structured google.protobuf.Any payload",
			input: []interface{}{
				map[string]interface{}{
					"@type":  "type.googleapis.com/google.rpc.ErrorInfo",
					"reason": "PERMISSION_DENIED",
					"domain": "developerconnect.googleapis.com",
					"metadata": map[string]interface{}{
						"service": "apphub.googleapis.com",
					},
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"detail_message": `{"@type":"type.googleapis.com/google.rpc.ErrorInfo","domain":"developerconnect.googleapis.com","metadata":{"service":"apphub.googleapis.com"},"reason":"PERMISSION_DENIED"}`,
				},
			},
		},
		{
			name: "legacy single-key detail_message passthrough",
			input: []interface{}{
				map[string]interface{}{
					"detail_message": "plain legacy detail",
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"detail_message": "plain legacy detail",
				},
			},
		},
		{
			name: "detail_message with additional keys is JSON marshaled",
			input: []interface{}{
				map[string]interface{}{
					"@type":          "type.googleapis.com/google.rpc.DebugInfo",
					"detail_message": "extra context",
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"detail_message": `{"@type":"type.googleapis.com/google.rpc.DebugInfo","detail_message":"extra context"}`,
				},
			},
		},
		{
			name: "non-string detail_message is JSON marshaled",
			input: []interface{}{
				map[string]interface{}{
					"detail_message": float64(42),
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"detail_message": `{"detail_message":42}`,
				},
			},
		},
		{
			name: "mixed valid, skipped, and unmarshalable entries",
			input: []interface{}{
				map[string]interface{}{},
				"not-a-map",
				map[string]interface{}{
					"detail_message": "legacy message",
				},
				map[string]interface{}{
					"bad": make(chan int),
				},
				map[string]interface{}{
					"@type":   "type.googleapis.com/google.rpc.LocalizedMessage",
					"locale":  "en-US",
					"message": "check permissions",
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"detail_message": "legacy message",
				},
				map[string]interface{}{
					"detail_message": `{"@type":"type.googleapis.com/google.rpc.LocalizedMessage","locale":"en-US","message":"check permissions"}`,
				},
			},
		},
		{
			name: "only unmarshalable entries returns nil",
			input: []interface{}{
				map[string]interface{}{
					"bad": make(chan int),
				},
			},
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := flattenDeveloperConnectInsightsConfigErrorsDetails(tc.input, nil, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("flattenDeveloperConnectInsightsConfigErrorsDetails() = %#v, want %#v", got, tc.want)
			}
		})
	}
}
