package gkehub2

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestClusterupgradeUpdateMask(t *testing.T) {
	for _, tc := range []struct {
		name     string
		changed  []string
		removed  bool
		previous []string
		want     []string
	}{
		{
			name: "only the empty block changed",
			want: []string{"labels"},
		},
		{
			name:    "upstream fleets changed",
			changed: []string{"spec.0.clusterupgrade.0.upstream_fleets"},
			want:    []string{"labels", "spec.clusterupgrade.upstreamFleets"},
		},
		{
			name:    "post conditions changed",
			changed: []string{"spec.0.clusterupgrade.0.post_conditions"},
			want:    []string{"labels", "spec.clusterupgrade.postConditions"},
		},
		{
			name:    "upgrade overrides changed",
			changed: []string{"spec.0.clusterupgrade.0.gke_upgrade_overrides"},
			want:    []string{"labels", "spec.clusterupgrade.gkeUpgradeOverrides"},
		},
		{
			name:    "removing an empty clusterupgrade block",
			removed: true,
			want:    []string{"labels"},
		},
		{
			name:     "removing block with a computed post condition",
			removed:  true,
			changed:  []string{"spec.0.clusterupgrade.0.upstream_fleets"},
			previous: []string{"spec.0.clusterupgrade.0.upstream_fleets", "spec.0.clusterupgrade.0.post_conditions"},
			want:     []string{"labels", "spec.clusterupgrade.upstreamFleets", "spec.clusterupgrade.postConditions"},
		},
		{
			name: "all managed fields changed",
			changed: []string{
				"spec.0.clusterupgrade.0.upstream_fleets",
				"spec.0.clusterupgrade.0.post_conditions",
				"spec.0.clusterupgrade.0.gke_upgrade_overrides",
			},
			want: []string{"labels", "spec.clusterupgrade.upstreamFleets", "spec.clusterupgrade.postConditions", "spec.clusterupgrade.gkeUpgradeOverrides"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := clusterupgradeUpdateMask([]string{"labels", "spec"}, func(path string) bool {
				for _, changed := range tc.changed {
					if path == changed {
						return true
					}
				}
				return false
			}, func(path string) (interface{}, interface{}) {
				if tc.removed && path == "spec.0.clusterupgrade" {
					return []interface{}{map[string]interface{}{}}, []interface{}{}
				}
				for _, previous := range tc.previous {
					if path == previous {
						return []interface{}{map[string]interface{}{}}, []interface{}{map[string]interface{}{}}
					}
				}
				return []interface{}{}, []interface{}{}
			})
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("update mask mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNormalizeClusterupgradeSpec(t *testing.T) {
	emptyBlock := func() map[string]interface{} {
		return map[string]interface{}{
			"spec": map[string]interface{}{
				"clusterupgrade": map[string]interface{}{"upstreamFleets": []interface{}{}},
			},
		}
	}
	managedValues := func() map[string]interface{} {
		return map[string]interface{}{
			"spec": map[string]interface{}{
				"clusterupgrade": map[string]interface{}{
					"upstreamFleets": []interface{}{"another-fleet"},
					"postConditions": map[string]interface{}{"soaking": "120s"},
				},
			},
		}
	}
	for _, tc := range []struct {
		name       string
		response   map[string]interface{}
		configured bool
		want       map[string]interface{}
	}{
		{"missing spec", map[string]interface{}{}, true, emptyBlock()},
		{"empty spec", map[string]interface{}{"spec": map[string]interface{}{}}, true, emptyBlock()},
		{"empty clusterupgrade", map[string]interface{}{"spec": map[string]interface{}{"clusterupgrade": map[string]interface{}{}}}, true, emptyBlock()},
		{"no configured block", map[string]interface{}{"spec": map[string]interface{}{}}, false, map[string]interface{}{"spec": map[string]interface{}{}}},
		{"managed values returned", managedValues(), true, managedValues()},
		{"existing empty upstream list", emptyBlock(), true, emptyBlock()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			normalizeClusterupgradeSpec(tc.response, tc.configured)
			if diff := cmp.Diff(tc.want, tc.response); diff != "" {
				t.Errorf("normalized spec mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
