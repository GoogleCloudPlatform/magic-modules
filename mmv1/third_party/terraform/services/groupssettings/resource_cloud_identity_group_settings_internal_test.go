package groupssettings

import (
	"context"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// Plans a change from existing settings to the given configuration, the way
// the SDK does over the plugin protocol (with the raw configuration attached).
func testGroupSettingsPlan(t *testing.T, config map[string]string) *terraform.InstanceDiff {
	t.Helper()
	r := ResourceGroupsSettingsGroupSettings()
	block := r.CoreConfigSchema()
	attrs := map[string]cty.Value{}
	for name, attr := range block.Attributes {
		if v, ok := config[name]; ok {
			attrs[name] = cty.StringVal(v)
		} else {
			attrs[name] = cty.NullVal(attr.Type)
		}
	}
	for name, b := range block.BlockTypes {
		attrs[name] = cty.NullVal(b.ImpliedType())
	}
	raw := cty.ObjectVal(attrs)
	state := &terraform.InstanceState{
		ID: "groups/group@example.com",
		Attributes: map[string]string{
			"id":                 "groups/group@example.com",
			"group_email":        "group@example.com",
			"custom_footer_text": "Existing footer",
		},
		RawConfig: raw,
	}
	rc := terraform.NewResourceConfigShimmed(raw, block)
	rc.CtyValue = raw
	diff, err := r.SimpleDiff(context.Background(), state, rc, nil)
	if err != nil {
		t.Fatal(err)
	}
	return diff
}

func TestGroupsSettingsUnsetTextDiffSuppress(t *testing.T) {
	cases := map[string]struct {
		config  map[string]string
		wantNew *string
	}{
		"unset text is left alone": {
			config: map[string]string{"group_email": "group@example.com"},
		},
		"empty text clears it": {
			config:  map[string]string{"group_email": "group@example.com", "custom_footer_text": ""},
			wantNew: new(string),
		},
		"new text replaces it": {
			config:  map[string]string{"group_email": "group@example.com", "custom_footer_text": "New footer"},
			wantNew: func() *string { s := "New footer"; return &s }(),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			diff := testGroupSettingsPlan(t, tc.config)
			var attr *terraform.ResourceAttrDiff
			if diff != nil {
				attr = diff.Attributes["custom_footer_text"]
			}
			switch {
			case tc.wantNew == nil && attr != nil:
				t.Fatalf("expected no change to custom_footer_text, got %+v", *attr)
			case tc.wantNew != nil && attr == nil:
				t.Fatalf("expected custom_footer_text to change to %q, got no change", *tc.wantNew)
			case tc.wantNew != nil && attr.New != *tc.wantNew:
				t.Fatalf("expected custom_footer_text to change to %q, got %q", *tc.wantNew, attr.New)
			}
		})
	}
}
