// Copyright IBM Corp. 2014, 2026
// SPDX-License-Identifier: MPL-2.0
package containeranalysis

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestUnitContainerAnalysisRegionalNote_kindCustomizeDiff(t *testing.T) {
	t.Parallel()

	sampleValues := map[string]interface{}{
		"attestation": []interface{}{
			map[string]interface{}{
				"hint": []interface{}{
					map[string]interface{}{"human_readable_name": "initial"},
				},
			},
		},
		"build": []interface{}{
			map[string]interface{}{"builder_version": "1.0.0"},
		},
		"sbom_reference": []interface{}{
			map[string]interface{}{"format": "spdx", "version": "2.3"},
		},
		"vulnerability_assessment": []interface{}{
			map[string]interface{}{
				"title": "VEX 1.0",
				"product": []interface{}{
					map[string]interface{}{"generic_uri": "https://example.com/p"},
				},
				"assessment": []interface{}{
					map[string]interface{}{"vulnerability_id": "CVE-2024-0001"},
				},
			},
		},
	}

	updatedValues := map[string]interface{}{
		"attestation": []interface{}{
			map[string]interface{}{
				"hint": []interface{}{
					map[string]interface{}{"human_readable_name": "updated"},
				},
			},
		},
		"build": []interface{}{
			map[string]interface{}{"builder_version": "1.0.0"},
		},
		"sbom_reference": []interface{}{
			map[string]interface{}{"format": "cyclonedx", "version": "1.5"},
		},
		"vulnerability_assessment": []interface{}{
			map[string]interface{}{
				"title": "VEX 2.0",
				"product": []interface{}{
					map[string]interface{}{"generic_uri": "https://example.com/p"},
				},
				"assessment": []interface{}{
					map[string]interface{}{"vulnerability_id": "CVE-2024-0001"},
				},
			},
		},
	}

	kinds := []string{"attestation", "build", "sbom_reference", "vulnerability_assessment"}

	// Creating any note kind should not ForceNew.
	for _, kind := range kinds {
		t.Run("create_"+kind, func(t *testing.T) {
			d := &tpgresource.ResourceDiffMock{
				Before: map[string]interface{}{},
				After: map[string]interface{}{
					kind: sampleValues[kind],
				},
			}
			if err := containerAnalysisRegionalNoteKindCustomizeDiffFunc(d); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if d.IsForceNew {
				t.Errorf("expected IsForceNew=false when creating %s", kind)
			}
		})
	}

	// Updating fields within the same note kind should not ForceNew.
	for _, kind := range kinds {
		t.Run("update_same_kind_"+kind, func(t *testing.T) {
			d := &tpgresource.ResourceDiffMock{
				Before: map[string]interface{}{
					kind: sampleValues[kind],
				},
				After: map[string]interface{}{
					kind: updatedValues[kind],
				},
			}
			if err := containerAnalysisRegionalNoteKindCustomizeDiffFunc(d); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if d.IsForceNew {
				t.Errorf("expected IsForceNew=false when updating %s in-place", kind)
			}
		})
	}

	// Switching between any two different note kinds must ForceNew.
	for _, from := range kinds {
		for _, to := range kinds {
			if from == to {
				continue
			}
			t.Run("switch_"+from+"_to_"+to, func(t *testing.T) {
				d := &tpgresource.ResourceDiffMock{
					Before: map[string]interface{}{
						from: sampleValues[from],
					},
					After: map[string]interface{}{
						to: sampleValues[to],
					},
				}
				if err := containerAnalysisRegionalNoteKindCustomizeDiffFunc(d); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !d.IsForceNew {
					t.Errorf("expected IsForceNew=true when switching from %s to %s", from, to)
				}
			})
		}
	}
}

func TestUnitContainerAnalysisRegionalNote_locationValidation(t *testing.T) {
	t.Parallel()

	validateFunc := ResourceContainerAnalysisRegionalNote().Schema["location"].ValidateFunc
	if validateFunc == nil {
		t.Fatalf("expected non-nil ValidateFunc on location")
	}

	invalidLocations := []string{"global", "GLOBAL", "Global"}
	for _, loc := range invalidLocations {
		_, errs := validateFunc(loc, "location")
		if len(errs) == 0 {
			t.Errorf("expected validation error for location %q, got none", loc)
		}
	}

	validLocations := []string{"us-central1", "us", "eu", "asia", "europe-west1"}
	for _, loc := range validLocations {
		_, errs := validateFunc(loc, "location")
		if len(errs) > 0 {
			t.Errorf("expected no validation error for location %q, got %v", loc, errs)
		}
	}
}
