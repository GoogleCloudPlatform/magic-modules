package api

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTimeoutsUnmarshalYAMLDefaultsOmittedKeys(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		expected Timeouts
	}{
		{
			name: "partial insert_minutes inherits update and delete defaults",
			raw:  "insert_minutes: 60\n",
			expected: Timeouts{
				InsertMinutes: 60,
				UpdateMinutes: DEFAULT_UPDATE_TIMEOUT_MINUTES,
				DeleteMinutes: DEFAULT_DELETE_TIMEOUT_MINUTES,
			},
		},
		{
			name: "partial insert and delete inherits update default",
			raw:  "insert_minutes: 40\ndelete_minutes: 30\n",
			expected: Timeouts{
				InsertMinutes: 40,
				UpdateMinutes: DEFAULT_UPDATE_TIMEOUT_MINUTES,
				DeleteMinutes: 30,
			},
		},
		{
			name: "explicit zero is preserved for Validate to catch",
			raw:  "insert_minutes: 60\nupdate_minutes: 60\ndelete_minutes: 0\n",
			expected: Timeouts{
				InsertMinutes: 60,
				UpdateMinutes: 60,
				DeleteMinutes: 0,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got Timeouts
			if err := yaml.Unmarshal([]byte(tc.raw), &got); err != nil {
				t.Fatalf("yaml.Unmarshal failed: %v", err)
			}
			if got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

func TestTimeoutsValidate(t *testing.T) {
	t.Run("valid timeouts pass", func(t *testing.T) {
		errs := NewTimeouts().Validate("Foo", "timeouts", true, false)
		if len(errs) != 0 {
			t.Errorf("unexpected errors: %v", errs)
		}
	})

	t.Run("zero timeouts on active operations fail", func(t *testing.T) {
		to := &Timeouts{InsertMinutes: 0, UpdateMinutes: 0, DeleteMinutes: -5}
		errs := to.Validate("Foo", "timeouts", true, false)
		if len(errs) != 3 {
			t.Fatalf("got %d errors (%v), want 3", len(errs), errs)
		}
		for _, want := range []string{"insert_minutes", "update_minutes", "delete_minutes"} {
			found := false
			for _, e := range errs {
				if strings.Contains(e.Error(), want) {
					found = true
				}
			}
			if !found {
				t.Errorf("expected error mentioning %q in %v", want, errs)
			}
		}
	})

	t.Run("zero timeout on excluded operation is allowed", func(t *testing.T) {
		to := &Timeouts{InsertMinutes: 60, UpdateMinutes: 0, DeleteMinutes: 0}
		errs := to.Validate("Foo", "async.operation.timeouts", false, true)
		if len(errs) != 0 {
			t.Errorf("unexpected errors: %v", errs)
		}
	})
}
