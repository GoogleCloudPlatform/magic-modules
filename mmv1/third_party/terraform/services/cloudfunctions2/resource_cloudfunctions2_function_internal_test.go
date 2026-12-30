package cloudfunctions2

import (
	"testing"
)

func TestEnvironmentVariablesDiffSuppress(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		key      string
		old      string
		new      string
		expected bool
	}{
		"LOG_EXECUTION_ID added by the service is kept": {
			key:      "service_config.0.environment_variables.LOG_EXECUTION_ID",
			old:      "true",
			new:      "",
			expected: true,
		},
		"LOG_EXECUTION_ID set in config is diffed": {
			key:      "service_config.0.environment_variables.LOG_EXECUTION_ID",
			old:      "true",
			new:      "false",
			expected: false,
		},
		"other variable is diffed": {
			key:      "service_config.0.environment_variables.FOO",
			old:      "bar",
			new:      "baz",
			expected: false,
		},
		"known count change is suppressed": {
			key:      "service_config.0.environment_variables.%",
			old:      "3",
			new:      "2",
			expected: true,
		},
		// The SDK marks the whole map unknown through an unknown count when a value in it is
		// unknown at plan time. Suppressing it plans the map without the configured keys, and
		// the apply then fails with "Provider produced inconsistent final plan".
		"unknown count is not suppressed": {
			key:      "service_config.0.environment_variables.%",
			old:      "",
			new:      "",
			expected: false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := environmentVariablesDiffSuppress(tc.key, tc.old, tc.new, nil); got != tc.expected {
				t.Errorf("environmentVariablesDiffSuppress(%q, %q, %q) = %v, want %v", tc.key, tc.old, tc.new, got, tc.expected)
			}
		})
	}
}
