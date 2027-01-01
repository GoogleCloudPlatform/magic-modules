package cloudrunv2

import (
	"math"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/version"
)

func setCloudRunV2ClientDefaults(d *schema.ResourceData, obj map[string]interface{}) {
	_, hasClient := d.GetOk("client")
	_, hasClientVersion := d.GetOk("client_version")
	if !hasClient && !hasClientVersion {
		obj["client"] = "terraform"
		obj["clientVersion"] = version.ProviderVersion
	}
}

// cloudRunV2ServiceResourceLimitsDiffSuppress suppresses diffs for the `cpu`
// key in the container resources.limits map when it was added by the API but
// not specified in the user's config. When only `memory` is set, the Cloud Run
// API automatically populates a default `cpu` value. Without this suppression
// the provider would produce a perpetual diff trying to clear that API-set key.
//
// Only the `cpu` key is suppressed because it is the only key the API
// auto-populates. Other keys such as `nvidia.com/gpu` must never be suppressed
// so that intentional removals (e.g. switching from GPU to non-GPU) are applied.
//
// It also suppresses diffs between equivalent `cpu` values in different formats,
// e.g. "1" and "1000m". The API treats them as the same value.
func cloudRunV2ServiceResourceLimitsDiffSuppress(k, old, new string, d *schema.ResourceData) bool {
	// Only suppress the auto-populated cpu key, not user-set keys like nvidia.com/gpu.
	if !strings.HasSuffix(k, "limits.cpu") {
		return false
	}
	// Suppress when the user did not set cpu (new == "") but the API populated it (old != "").
	if new == "" && old != "" {
		return true
	}
	oldMillicores, ok := cloudRunV2CpuToMillicores(old)
	if !ok {
		return false
	}
	newMillicores, ok := cloudRunV2CpuToMillicores(new)
	return ok && oldMillicores == newMillicores
}

// cloudRunV2CpuToMillicores converts a cpu quantity like "1", "0.5" or "500m" to millicores.
func cloudRunV2CpuToMillicores(v string) (int64, bool) {
	if millicores, ok := strings.CutSuffix(v, "m"); ok {
		m, err := strconv.ParseInt(millicores, 10, 64)
		return m, err == nil && m >= 0
	}
	cores, err := strconv.ParseFloat(v, 64)
	if err != nil || cores < 0 || math.IsNaN(cores) || math.IsInf(cores, 0) {
		return 0, false
	}
	return int64(math.Round(cores * 1000)), true
}
