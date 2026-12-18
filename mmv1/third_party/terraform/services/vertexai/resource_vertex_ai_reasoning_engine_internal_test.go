package vertexai

import (
	"testing"
)

func TestUnitVertexAIReasoningEngine_AgentCardDiffSuppress(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		old      string
		new      string
		expected bool
	}{
		{
			name:     "both empty",
			old:      "",
			new:      "",
			expected: true,
		},
		{
			name:     "old empty new set",
			old:      "",
			new:      `{"name":"test-agent"}`,
			expected: false,
		},
		{
			name:     "identical JSON with different key order",
			old:      `{"name":"test-agent","description":"a test agent card"}`,
			new:      `{"description":"a test agent card","name":"test-agent"}`,
			expected: true,
		},
		{
			name:     "API adds top-level url when config does not set it",
			old:      `{"description":"a test agent card","name":"test-agent","url":"https://us-central1-aiplatform.googleapis.com/v1beta1/projects/123/locations/us-central1/reasoningEngines/456/a2a"}`,
			new:      `{"name":"test-agent","description":"a test agent card"}`,
			expected: true,
		},
		{
			name:     "other change is not suppressed when API adds url",
			old:      `{"description":"a test agent card","name":"test-agent","url":"https://us-central1-aiplatform.googleapis.com/v1beta1/projects/123/locations/us-central1/reasoningEngines/456/a2a"}`,
			new:      `{"name":"test-agent","description":"an updated agent card"}`,
			expected: false,
		},
		{
			name:     "configured url differing from the API value is not suppressed",
			old:      `{"name":"test-agent","url":"https://us-central1-aiplatform.googleapis.com/v1beta1/projects/123/locations/us-central1/reasoningEngines/456/a2a"}`,
			new:      `{"name":"test-agent","url":"https://example.com/a2a"}`,
			expected: false,
		},
		{
			name:     "adding url to config is not suppressed",
			old:      `{"name":"test-agent"}`,
			new:      `{"name":"test-agent","url":"https://example.com/a2a"}`,
			expected: false,
		},
		{
			name:     "nested url removed from config is not suppressed",
			old:      `{"name":"test-agent","provider":{"organization":"test","url":"https://example.com"}}`,
			new:      `{"name":"test-agent","provider":{"organization":"test"}}`,
			expected: false,
		},
		{
			name:     "invalid JSON returns false",
			old:      `{"name":`,
			new:      `{"name":"test-agent"}`,
			expected: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := vertexAiReasoningEngineAgentCardDiffSuppress("spec.0.agent_card", tc.old, tc.new, nil)
			if got != tc.expected {
				t.Errorf("vertexAiReasoningEngineAgentCardDiffSuppress(%q, %q) = %v, want %v", tc.old, tc.new, got, tc.expected)
			}
		})
	}
}
