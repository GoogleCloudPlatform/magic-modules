package gkehub2

import "slices"

// clusterupgradeUpdateMask restricts the mask to the user-managed fields that
// changed, keeping the GKE-owned upgrade engine intact.
func clusterupgradeUpdateMask(updateMask []string, hasChange func(string) bool, getChange func(string) (interface{}, interface{})) []string {
	const clusterupgradePath = "spec.0.clusterupgrade"
	oldBlock, newBlock := getChange(clusterupgradePath)
	previous, _ := oldBlock.([]interface{})
	current, _ := newBlock.([]interface{})
	removed := len(previous) > 0 && len(current) == 0

	updateMask = slices.DeleteFunc(updateMask, func(field string) bool {
		return field == "spec"
	})
	for _, field := range []struct {
		terraform string
		api       string
	}{
		{"upstream_fleets", "upstreamFleets"},
		{"post_conditions", "postConditions"},
		{"gke_upgrade_overrides", "gkeUpgradeOverrides"},
	} {
		path := clusterupgradePath + ".0." + field.terraform
		changed := hasChange(path)
		if removed {
			// Optional+Computed fields can retain their prior value in the SDK diff
			// even when the enclosing block is removed. Clear only fields that existed.
			old, _ := getChange(path)
			values, _ := old.([]interface{})
			changed = changed || len(values) > 0
		}
		if changed {
			updateMask = append(updateMask, "spec.clusterupgrade."+field.api)
		}
	}
	return updateMask
}

// normalizeClusterupgradeSpec preserves the presence of a configured empty
// clusterupgrade block when the API omits it. Managed values still come from
// the response so actual drift remains visible.
func normalizeClusterupgradeSpec(res map[string]interface{}, configured bool) {
	if !configured {
		return
	}
	spec, _ := res["spec"].(map[string]interface{})
	if len(spec) == 0 {
		res["spec"] = map[string]interface{}{
			"clusterupgrade": map[string]interface{}{"upstreamFleets": []interface{}{}},
		}
		return
	}
	if clusterupgrade, ok := spec["clusterupgrade"].(map[string]interface{}); ok && len(clusterupgrade) == 0 {
		clusterupgrade["upstreamFleets"] = []interface{}{}
	}
}
