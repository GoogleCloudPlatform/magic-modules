package compute

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func makeRegionInstanceTemplateCtyVal(impliedType cty.Type, overrides map[string]cty.Value) cty.Value {
	attrs := make(map[string]cty.Value, len(impliedType.AttributeTypes()))
	for k, ty := range impliedType.AttributeTypes() {
		attrs[k] = cty.NullVal(ty)
	}
	for k, v := range overrides {
		attrs[k] = v
	}
	return cty.ObjectVal(attrs)
}

func TestComputeRegionInstanceTemplate_expandSourceInstanceParams(t *testing.T) {
	t.Parallel()

	r := ResourceComputeRegionInstanceTemplate()
	impliedType := r.CoreConfigSchema().ImpliedType()
	rawConfig := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
		"id":              cty.StringVal("projects/my-project/regions/us-central1/instanceTemplates/test-template"),
		"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		"source_instance_params": cty.ListVal([]cty.Value{
			cty.ObjectVal(map[string]cty.Value{
				"disk_configs": cty.ListVal([]cty.Value{
					cty.ObjectVal(map[string]cty.Value{
						"device_name":      cty.StringVal("boot-disk"),
						"auto_delete":      cty.False,
						"instantiate_from": cty.StringVal("CUSTOM_IMAGE"),
						"custom_image":     cty.StringVal("projects/debian-cloud/global/images/debian-13"),
					}),
					cty.ObjectVal(map[string]cty.Value{
						"device_name":      cty.StringVal("data-disk-1"),
						"auto_delete":      cty.True,
						"instantiate_from": cty.NullVal(cty.String),
						"custom_image":     cty.NullVal(cty.String),
					}),
					cty.ObjectVal(map[string]cty.Value{
						"device_name":      cty.StringVal("data-disk-2"),
						"auto_delete":      cty.NullVal(cty.Bool),
						"instantiate_from": cty.StringVal("DO_NOT_INCLUDE"),
						"custom_image":     cty.NullVal(cty.String),
					}),
				}),
			}),
		}),
	})

	state, err := r.ShimInstanceStateFromValue(rawConfig)
	if err != nil {
		t.Fatalf("ShimInstanceStateFromValue failed: %v", err)
	}
	state.RawConfig = rawConfig
	got := expandRegionInstanceTemplateSourceInstanceParams(r.Data(state))
	if got == nil {
		t.Fatalf("expected non-nil sourceInstanceParams")
	}
	diskConfigs, ok := got["diskConfigs"].([]map[string]interface{})
	if !ok || len(diskConfigs) != 3 {
		t.Fatalf("expected 3 diskConfigs, got %#v", got)
	}
	if val, present := diskConfigs[0]["autoDelete"]; !present || val != false {
		t.Errorf("expected diskConfigs[0].autoDelete=false, got %#v", diskConfigs[0])
	}
	if diskConfigs[0]["deviceName"] != "boot-disk" || diskConfigs[0]["instantiateFrom"] != "CUSTOM_IMAGE" || diskConfigs[0]["customImage"] != "projects/debian-cloud/global/images/debian-13" {
		t.Errorf("unexpected diskConfigs[0]: %#v", diskConfigs[0])
	}
	if val, present := diskConfigs[1]["autoDelete"]; !present || val != true {
		t.Errorf("expected diskConfigs[1].autoDelete=true, got %#v", diskConfigs[1])
	}
	if _, present := diskConfigs[2]["autoDelete"]; present {
		t.Errorf("expected diskConfigs[2].autoDelete to be omitted when unset, got %#v", diskConfigs[2])
	}

	emptyConfig := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
		"id":              cty.StringVal("projects/my-project/regions/us-central1/instanceTemplates/test-template"),
		"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		"source_instance_params": cty.ListVal([]cty.Value{
			cty.ObjectVal(map[string]cty.Value{
				"disk_configs": cty.ListValEmpty(impliedType.AttributeType("source_instance_params").ElementType().AttributeType("disk_configs").ElementType()),
			}),
		}),
	})
	emptyState, err := r.ShimInstanceStateFromValue(emptyConfig)
	if err != nil {
		t.Fatalf("ShimInstanceStateFromValue failed: %v", err)
	}
	emptyState.RawConfig = emptyConfig
	if got := expandRegionInstanceTemplateSourceInstanceParams(r.Data(emptyState)); got != nil {
		t.Errorf("expected nil for empty source_instance_params, got %#v", got)
	}
}

func TestComputeRegionInstanceTemplate_sourceInstanceSetLabelsDiff(t *testing.T) {
	t.Parallel()

	res := ResourceComputeRegionInstanceTemplate()
	schemaBlock := res.CoreConfigSchema()
	impliedType := schemaBlock.ImpliedType()

	providerConfig := &transport_tpg.Config{
		Project:                                   "my-project",
		Region:                                    "us-central1",
		AddTerraformAttributionLabel:              true,
		TerraformAttributionLabelAdditionStrategy: transport_tpg.ProactiveAttributionStrategy,
		DefaultLabels: map[string]string{
			"default_key": "default_val",
		},
	}

	runDiff := func(t *testing.T, priorVal, configVal, planVal cty.Value) *terraform.InstanceDiff {
		t.Helper()
		priorState, err := res.ShimInstanceStateFromValue(priorVal)
		if err != nil {
			t.Fatalf("ShimInstanceStateFromValue failed: %v", err)
		}
		priorState.RawState = priorVal
		priorState.RawPlan = planVal
		priorState.RawConfig = configVal
		cfg := terraform.NewResourceConfigShimmed(configVal, schemaBlock)
		diff, err := res.SimpleDiff(context.Background(), priorState, cfg, providerConfig)
		if err != nil {
			t.Fatalf("SimpleDiff failed: %v", err)
		}
		return diff
	}

	assertNoTerraformLabels := func(t *testing.T, diff *terraform.InstanceDiff) {
		t.Helper()
		if diff == nil {
			return
		}
		for k, attrDiff := range diff.Attributes {
			if strings.HasPrefix(k, "terraform_labels.") && k != "terraform_labels.%" {
				t.Errorf("expected no terraform_labels entries, got %s = %#v", k, attrDiff)
			}
		}
		if attrDiff := diff.Attributes["terraform_labels.%"]; attrDiff != nil && attrDiff.New != "0" && attrDiff.New != "" {
			t.Errorf("expected terraform_labels.%% to be 0 or empty, got %#v", attrDiff)
		}
	}

	t.Run("create with known source_instance", func(t *testing.T) {
		t.Parallel()
		proposed := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"id":              cty.UnknownVal(cty.String),
			"name":            cty.StringVal("test-template"),
			"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		})
		diff := runDiff(t, cty.NullVal(impliedType), proposed, proposed)
		assertNoTerraformLabels(t, diff)
		if got := diff.Attributes["effective_labels.%"]; got == nil || !got.NewComputed {
			t.Errorf("expected effective_labels.%% NewComputed=true, got %#v", got)
		}
	})

	t.Run("create with unknown source_instance", func(t *testing.T) {
		t.Parallel()
		proposed := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"id":              cty.UnknownVal(cty.String),
			"name":            cty.StringVal("test-template"),
			"source_instance": cty.UnknownVal(cty.String),
		})
		diff := runDiff(t, cty.NullVal(impliedType), proposed, proposed)
		assertNoTerraformLabels(t, diff)
		if got := diff.Attributes["effective_labels.%"]; got == nil || !got.NewComputed {
			t.Errorf("expected effective_labels.%% NewComputed=true, got %#v", got)
		}
	})

	fullPrior := func(overrides map[string]cty.Value) cty.Value {
		attrs := map[string]cty.Value{
			"id":                           cty.StringVal("projects/my-project/regions/us-central1/instanceTemplates/test-template"),
			"name":                         cty.StringVal("test-template"),
			"name_prefix":                  cty.StringVal(""),
			"project":                      cty.StringVal("my-project"),
			"region":                       cty.StringVal("us-central1"),
			"description":                  cty.StringVal(""),
			"can_ip_forward":               cty.False,
			"deletion_policy":              cty.StringVal("DELETE"),
			"machine_type":                 cty.StringVal("e2-medium"),
			"source_instance":              cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
			"disk":                         cty.ListValEmpty(impliedType.AttributeType("disk").ElementType()),
			"network_interface":            cty.ListValEmpty(impliedType.AttributeType("network_interface").ElementType()),
			"scheduling":                   cty.ListValEmpty(impliedType.AttributeType("scheduling").ElementType()),
			"shielded_instance_config":     cty.ListValEmpty(impliedType.AttributeType("shielded_instance_config").ElementType()),
			"confidential_instance_config": cty.ListValEmpty(impliedType.AttributeType("confidential_instance_config").ElementType()),
			"terraform_labels":             cty.MapValEmpty(cty.String),
			"effective_labels":             cty.MapVal(map[string]cty.Value{"env": cty.StringVal("prod")}),
		}
		for k, v := range overrides {
			attrs[k] = v
		}
		return makeRegionInstanceTemplateCtyVal(impliedType, attrs)
	}

	assertNoLabelDiff := func(t *testing.T, diff *terraform.InstanceDiff, label string) {
		t.Helper()
		if diff == nil {
			return
		}
		for k, attrDiff := range diff.Attributes {
			if strings.HasPrefix(k, "effective_labels.") || strings.HasPrefix(k, "terraform_labels.") {
				t.Errorf("expected no label diff on %s, got %s = %#v", label, k, attrDiff)
			}
		}
	}

	t.Run("unchanged refresh has no label diff", func(t *testing.T) {
		t.Parallel()
		prior := fullPrior(map[string]cty.Value{
			"description": cty.StringVal("initial"),
		})
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":            cty.StringVal("test-template"),
			"project":         cty.StringVal("my-project"),
			"region":          cty.StringVal("us-central1"),
			"description":     cty.StringVal("initial"),
			"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		})
		diff := runDiff(t, prior, cfg, prior)
		assertNoTerraformLabels(t, diff)
		assertNoLabelDiff(t, diff, "unchanged refresh")
		if diff != nil && diff.RequiresNew() {
			t.Errorf("expected unchanged refresh not to force new, got %#v", diff.Attributes)
		}
	})

	t.Run("equivalent relative and full source_instance URL causes no diff or ForceNew", func(t *testing.T) {
		t.Parallel()
		prior := fullPrior(map[string]cty.Value{
			"source_instance":  cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
			"effective_labels": cty.MapValEmpty(cty.String),
		})
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":            cty.StringVal("test-template"),
			"project":         cty.StringVal("my-project"),
			"region":          cty.StringVal("us-central1"),
			"source_instance": cty.StringVal("https://www.googleapis.com/compute/v1/projects/my-project/zones/us-central1-a/instances/my-vm"),
		})
		diff := runDiff(t, prior, cfg, cfg)
		assertNoLabelDiff(t, diff, "equivalent source_instance URL")
		if diff != nil && diff.RequiresNew() {
			t.Errorf("expected equivalent source_instance URL not to force new, got %#v", diff.Attributes)
		}
	})

	t.Run("equivalent relative and full custom_image URL causes no diff or ForceNew", func(t *testing.T) {
		t.Parallel()
		makeSIP := func(img string) cty.Value {
			return cty.ListVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"disk_configs": cty.ListVal([]cty.Value{
						cty.ObjectVal(map[string]cty.Value{
							"device_name":      cty.StringVal("boot-disk"),
							"auto_delete":      cty.False,
							"instantiate_from": cty.StringVal("CUSTOM_IMAGE"),
							"custom_image":     cty.StringVal(img),
						}),
					}),
				}),
			})
		}
		prior := fullPrior(map[string]cty.Value{
			"source_instance_params": makeSIP("projects/debian-cloud/global/images/debian-13"),
		})
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":                   cty.StringVal("test-template"),
			"project":                cty.StringVal("my-project"),
			"region":                 cty.StringVal("us-central1"),
			"source_instance":        cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
			"source_instance_params": makeSIP("https://www.googleapis.com/compute/v1/projects/debian-cloud/global/images/debian-13"),
		})
		diff := runDiff(t, prior, cfg, cfg)
		assertNoLabelDiff(t, diff, "equivalent custom_image URL")
		if diff != nil && diff.RequiresNew() {
			t.Errorf("expected equivalent custom_image URL not to force new, got %#v", diff.Attributes)
		}
	})

	t.Run("existing resource empty to unknown source_instance marks effective_labels computed", func(t *testing.T) {
		t.Parallel()
		prior := fullPrior(map[string]cty.Value{
			"source_instance":  cty.StringVal(""),
			"terraform_labels": cty.MapVal(map[string]cty.Value{"old": cty.StringVal("val")}),
		})
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":            cty.StringVal("test-template"),
			"project":         cty.StringVal("my-project"),
			"region":          cty.StringVal("us-central1"),
			"source_instance": cty.UnknownVal(cty.String),
		})
		diff := runDiff(t, prior, cfg, cfg)
		if got := diff.Attributes["terraform_labels.old"]; got == nil || !got.NewRemoved {
			t.Errorf("expected terraform_labels.old to be removed, got %#v", got)
		}
		if got := diff.Attributes["effective_labels.%"]; got == nil || !got.NewComputed {
			t.Errorf("expected effective_labels.%% NewComputed=true, got %#v", got)
		}
	})

	t.Run("existing resource empty to unknown description marks effective_labels computed", func(t *testing.T) {
		t.Parallel()
		prior := fullPrior(map[string]cty.Value{
			"description": cty.StringVal(""),
		})
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":            cty.StringVal("test-template"),
			"project":         cty.StringVal("my-project"),
			"region":          cty.StringVal("us-central1"),
			"description":     cty.UnknownVal(cty.String),
			"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		})
		diff := runDiff(t, prior, cfg, cfg)
		if got := diff.Attributes["effective_labels.%"]; got == nil || !got.NewComputed {
			t.Errorf("expected effective_labels.%% NewComputed=true, got %#v", got)
		}
	})

	t.Run("mutable deletion_policy update preserves effective_labels", func(t *testing.T) {
		t.Parallel()
		prior := fullPrior(nil)
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":            cty.StringVal("test-template"),
			"project":         cty.StringVal("my-project"),
			"region":          cty.StringVal("us-central1"),
			"deletion_policy": cty.StringVal("ABANDON"),
			"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		})
		diff := runDiff(t, prior, cfg, cfg)
		if diff.RequiresNew() {
			t.Errorf("expected deletion_policy update not to force new, got %#v", diff.Attributes)
		}
		if attr := diff.Attributes["deletion_policy"]; attr == nil || attr.New != "ABANDON" || attr.RequiresNew {
			t.Errorf("expected non-ForceNew deletion_policy update to ABANDON, got %#v", attr)
		}
		assertNoLabelDiff(t, diff, "deletion_policy update")
	})

	t.Run("ForceNew replacement marks effective_labels computed and clears terraform_labels", func(t *testing.T) {
		t.Parallel()
		prior := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"id":               cty.StringVal("projects/my-project/regions/us-central1/instanceTemplates/test-template"),
			"name":             cty.StringVal("test-template"),
			"project":          cty.StringVal("my-project"),
			"region":           cty.StringVal("us-central1"),
			"description":      cty.StringVal("initial"),
			"source_instance":  cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
			"terraform_labels": cty.MapVal(map[string]cty.Value{"old": cty.StringVal("val")}),
			"effective_labels": cty.MapVal(map[string]cty.Value{"env": cty.StringVal("prod")}),
		})
		cfg := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"name":            cty.StringVal("test-template"),
			"project":         cty.StringVal("my-project"),
			"region":          cty.StringVal("us-central1"),
			"description":     cty.StringVal("updated"),
			"source_instance": cty.StringVal("projects/my-project/zones/us-central1-a/instances/my-vm"),
		})
		diff := runDiff(t, prior, cfg, cfg)
		if got := diff.Attributes["terraform_labels.old"]; got == nil || !got.NewRemoved {
			t.Errorf("expected terraform_labels.old to be removed, got %#v", got)
		}
		for k, attrDiff := range diff.Attributes {
			if strings.HasPrefix(k, "terraform_labels.") && k != "terraform_labels.old" && k != "terraform_labels.%" {
				t.Errorf("expected no remaining terraform_labels entries, got %s = %#v", k, attrDiff)
			}
		}
		if got := diff.Attributes["effective_labels.%"]; got == nil || !got.NewComputed {
			t.Errorf("expected effective_labels.%% NewComputed=true, got %#v", got)
		}
	})

	t.Run("create without source_instance or with empty string applies default and attribution labels", func(t *testing.T) {
		t.Parallel()
		proposed := makeRegionInstanceTemplateCtyVal(impliedType, map[string]cty.Value{
			"id":              cty.UnknownVal(cty.String),
			"name":            cty.StringVal("test-template"),
			"machine_type":    cty.StringVal("e2-medium"),
			"source_instance": cty.StringVal(""),
			"labels":          cty.MapVal(map[string]cty.Value{"user_key": cty.StringVal("user_val")}),
		})
		diff := runDiff(t, cty.NullVal(impliedType), proposed, proposed)
		for _, key := range []string{"user_key", "default_key", transport_tpg.AttributionKey} {
			if got := diff.Attributes["terraform_labels."+key]; got == nil || got.New == "" {
				t.Errorf("expected terraform_labels.%s populated, got %#v", key, got)
			}
			if got := diff.Attributes["effective_labels."+key]; got == nil || got.New == "" {
				t.Errorf("expected effective_labels.%s populated, got %#v", key, got)
			}
		}
	})
}
