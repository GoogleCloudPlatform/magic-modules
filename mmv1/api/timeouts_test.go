package api

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestTimeoutsValidate(t *testing.T) {
	t.Run("default timeouts pass", func(t *testing.T) {
		errs := NewTimeouts().Validate("Foo", "timeouts", true)
		if len(errs) != 0 {
			t.Fatalf("unexpected errors: %v", errs)
		}
	})

	t.Run("zero and negative emitted fields fail", func(t *testing.T) {
		to := &Timeouts{InsertMinutes: 0, UpdateMinutes: 0, DeleteMinutes: -5}
		errs := to.Validate("Foo", "timeouts", true)
		if len(errs) != 3 {
			t.Fatalf("got %d errors (%v), want 3", len(errs), errs)
		}
		joined := errs[0].Error() + "\n" + errs[1].Error() + "\n" + errs[2].Error()
		for _, want := range []string{"timeouts.insert_minutes", "timeouts.update_minutes", "timeouts.delete_minutes"} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected error mentioning %q, got:\n%s", want, joined)
			}
		}
	})

	t.Run("zero update_minutes allowed when resource has no update", func(t *testing.T) {
		to := &Timeouts{InsertMinutes: 60, UpdateMinutes: 0, DeleteMinutes: 20}
		errs := to.Validate("Foo", "timeouts", false)
		if len(errs) != 0 {
			t.Fatalf("unexpected errors for non-updatable resource: %v", errs)
		}
	})

	t.Run("zero delete_minutes still fails even without update", func(t *testing.T) {
		to := &Timeouts{InsertMinutes: 60, UpdateMinutes: 0, DeleteMinutes: 0}
		errs := to.Validate("Foo", "timeouts", false)
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "timeouts.delete_minutes") {
			t.Fatalf("got %v, want timeouts.delete_minutes error", errs)
		}
	})
}

func TestTimeoutsMergePartialOverridePreservesBase(t *testing.T) {
	var base, override Timeouts
	if err := yaml.Unmarshal([]byte("insert_minutes: 60\nupdate_minutes: 45\ndelete_minutes: 60\n"), &base); err != nil {
		t.Fatalf("unmarshal base: %v", err)
	}
	if err := yaml.Unmarshal([]byte("insert_minutes: 90\n"), &override); err != nil {
		t.Fatalf("unmarshal override: %v", err)
	}

	Merge(reflect.ValueOf(&base), reflect.ValueOf(override), "ga")

	want := Timeouts{InsertMinutes: 90, UpdateMinutes: 45, DeleteMinutes: 60}
	if base != want {
		t.Fatalf("merged timeouts = %+v, want %+v", base, want)
	}
	if errs := base.Validate("Foo", "timeouts", true); len(errs) != 0 {
		t.Errorf("merged timeouts failed validation: %v", errs)
	}
}
