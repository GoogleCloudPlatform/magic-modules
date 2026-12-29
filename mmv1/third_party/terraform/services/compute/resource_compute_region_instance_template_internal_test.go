package compute

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestComputeRegionInstanceTemplate_sourceInstanceSetLabelsDiff(t *testing.T) {
	t.Parallel()

	type attrs = map[string]cty.Value
	res := ResourceComputeRegionInstanceTemplate()
	schemaBlock := res.CoreConfigSchema()
	impliedType := schemaBlock.ImpliedType()
	providerConfig := &transport_tpg.Config{
		Project:                      "my-project",
		Region:                       "us-central1",
		AddTerraformAttributionLabel: true,
		TerraformAttributionLabelAdditionStrategy: transport_tpg.ProactiveAttributionStrategy,
		DefaultLabels: map[string]string{"default_key": "default_val"},
	}

	const (
		srcRel = "projects/my-project/zones/us-central1-a/instances/my-vm"
		srcURL = "https://www.googleapis.com/compute/v1/" + srcRel
		imgRel = "projects/debian-cloud/global/images/debian-13"
		imgURL = "https://www.googleapis.com/compute/v1/" + imgRel
	)
	str, unkStr := cty.StringVal, cty.UnknownVal(cty.String)

	ctyVal := func(maps ...attrs) cty.Value {
		m := make(attrs, len(impliedType.AttributeTypes()))
		for k, ty := range impliedType.AttributeTypes() {
			m[k] = cty.NullVal(ty)
		}
		for _, ov := range maps {
			for k, v := range ov {
				m[k] = v
			}
		}
		return cty.ObjectVal(m)
	}
	makeParams := func(img string) cty.Value {
		dc := cty.ObjectVal(attrs{"device_name": str("boot-disk"), "auto_delete": cty.False, "instantiate_from": str("CUSTOM_IMAGE"), "custom_image": str(img)})
		return cty.ListVal([]cty.Value{cty.ObjectVal(attrs{"disk_configs": cty.ListVal([]cty.Value{dc})})})
	}

	cleanPriorAttrs := attrs{
		"id": str("projects/my-project/regions/us-central1/instanceTemplates/test-template"), "name": str("test-template"),
		"name_prefix": str(""), "project": str("my-project"), "region": str("us-central1"),
		"description": str("initial"), "can_ip_forward": cty.False, "deletion_policy": str("DELETE"),
		"machine_type": str("e2-medium"), "source_instance": str(srcRel),
		"terraform_labels": cty.MapValEmpty(cty.String), "effective_labels": cty.MapVal(attrs{"env": str("prod")}),
	}
	for _, f := range []string{"confidential_instance_config", "disk", "network_interface", "scheduling", "shielded_instance_config"} {
		cleanPriorAttrs[f] = cty.ListValEmpty(impliedType.AttributeType(f).ElementType())
	}
	baseCfg := attrs{
		"name": str("test-template"), "project": str("my-project"), "region": str("us-central1"),
		"description": str("initial"), "source_instance": str(srcRel),
	}

	runDiff := func(t *testing.T, create bool, priorOv, cfgOv attrs) *terraform.InstanceDiff {
		t.Helper()
		prior, cfg := ctyVal(cleanPriorAttrs, priorOv), ctyVal(baseCfg, cfgOv)
		if create {
			prior, cfg = cty.NullVal(impliedType), ctyVal(attrs{"id": unkStr, "name": str("test-template")}, cfgOv)
		}
		priorState, err := res.ShimInstanceStateFromValue(prior)
		if err != nil {
			t.Fatalf("ShimInstanceStateFromValue: %v", err)
		}
		priorState.RawState, priorState.RawPlan, priorState.RawConfig = prior, cfg, cfg
		diff, err := res.SimpleDiff(context.Background(), priorState, terraform.NewResourceConfigShimmed(cfg, schemaBlock), providerConfig)
		if err != nil {
			t.Fatalf("SimpleDiff: %v", err)
		}
		return diff
	}

	checkComputedEffective := func(clearPrior bool) func(*testing.T, *terraform.InstanceDiff) {
		return func(t *testing.T, diff *terraform.InstanceDiff) {
			t.Helper()
			if clearPrior {
				if got := diff.Attributes["terraform_labels.old"]; got == nil || !got.NewRemoved {
					t.Errorf("expected terraform_labels.old removed, got %#v", got)
				}
			}
			for k, attr := range diff.Attributes {
				if strings.HasPrefix(k, "terraform_labels.") && k != "terraform_labels.%" && !(clearPrior && k == "terraform_labels.old" && attr.NewRemoved) {
					t.Errorf("unexpected terraform_labels diff %s = %#v", k, attr)
				}
			}
			if attr := diff.Attributes["terraform_labels.%"]; attr != nil && attr.New != "0" && attr.New != "" {
				t.Errorf("expected terraform_labels.%% 0 or empty, got %#v", attr)
			}
			if got := diff.Attributes["effective_labels.%"]; got == nil || !got.NewComputed {
				t.Errorf("expected effective_labels.%% NewComputed=true, got %#v", got)
			}
		}
	}
	checkNoLabelDiff := func(t *testing.T, diff *terraform.InstanceDiff) {
		t.Helper()
		if diff == nil {
			return
		}
		if diff.RequiresNew() {
			t.Errorf("expected RequiresNew()=false, got diff: %#v", diff.Attributes)
		}
		for k, attr := range diff.Attributes {
			if strings.HasPrefix(k, "effective_labels.") || strings.HasPrefix(k, "terraform_labels.") {
				t.Errorf("expected no label diff, got %s = %#v", k, attr)
			}
		}
	}

	oldTFLabels := cty.MapVal(attrs{"old": str("val")})
	cases := []struct {
		name       string
		create     bool
		prior, cfg attrs
		check      func(*testing.T, *terraform.InstanceDiff)
	}{
		{name: "create with known source_instance", create: true, cfg: attrs{"source_instance": str(srcRel)}, check: checkComputedEffective(false)},
		{name: "create with unknown source_instance", create: true, cfg: attrs{"source_instance": unkStr}, check: checkComputedEffective(false)},
		{
			name: "create without source_instance falls back to SetLabelsDiff", create: true,
			cfg: attrs{"machine_type": str("e2-medium"), "source_instance": str(""), "labels": cty.MapVal(attrs{"user_key": str("user_val")})},
			check: func(t *testing.T, diff *terraform.InstanceDiff) {
				for _, p := range []string{"terraform_labels.", "effective_labels."} {
					for _, k := range []string{"user_key", "default_key", transport_tpg.AttributionKey} {
						if got := diff.Attributes[p+k]; got == nil || got.New == "" {
							t.Errorf("expected %s%s populated, got %#v", p, k, got)
						}
					}
				}
			},
		},
		{name: "equivalent relative and full source_instance URL", cfg: attrs{"source_instance": str(srcURL)}, check: checkNoLabelDiff},
		{name: "equivalent relative and full custom_image URL", prior: attrs{"source_instance_params": makeParams(imgRel)}, cfg: attrs{"source_instance_params": makeParams(imgURL)}, check: checkNoLabelDiff},
		{name: "ForceNew description replacement", prior: attrs{"terraform_labels": oldTFLabels}, cfg: attrs{"description": str("updated")}, check: checkComputedEffective(true)},
		{name: "existing resource source_instance empty to unknown", prior: attrs{"source_instance": str(""), "terraform_labels": oldTFLabels}, cfg: attrs{"source_instance": unkStr}, check: checkComputedEffective(true)},
		{
			name: "mutable deletion_policy update preserves effective_labels", cfg: attrs{"deletion_policy": str("ABANDON")},
			check: func(t *testing.T, diff *terraform.InstanceDiff) {
				checkNoLabelDiff(t, diff)
				if attr := diff.Attributes["deletion_policy"]; attr == nil || attr.New != "ABANDON" || attr.RequiresNew {
					t.Errorf("expected non-ForceNew deletion_policy update to ABANDON, got %#v", attr)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.check(t, runDiff(t, tc.create, tc.prior, tc.cfg))
		})
	}
}
