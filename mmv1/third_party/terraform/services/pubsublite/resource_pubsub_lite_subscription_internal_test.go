package pubsublite

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestUnitPubsubLiteSubscription_exportConfigCustomizeDiff(t *testing.T) {
	t.Parallel()

	initialExportConfig := []interface{}{
		map[string]interface{}{
			"desired_state":     "ACTIVE",
			"dead_letter_topic": "projects/123456789/locations/us-central1-a/topics/dlq-1",
			"pubsub_config": []interface{}{
				map[string]interface{}{
					"topic": "projects/123456789/topics/export-1",
				},
			},
		},
	}
	updatedExportConfig := []interface{}{
		map[string]interface{}{
			"desired_state":     "PAUSED",
			"dead_letter_topic": "projects/123456789/locations/us-central1-a/topics/dlq-2",
			"pubsub_config": []interface{}{
				map[string]interface{}{
					"topic": "projects/123456789/topics/export-2",
				},
			},
		},
	}

	const (
		subID     = "projects/my-project/locations/us-central1-a/subscriptions/my-sub"
		subName   = "my-sub"
		topicName = "projects/my-project/locations/us-central1-a/topics/my-topic"
	)

	cases := []struct {
		name                      string
		id                        string
		priorExportConfig         []interface{}
		configExportConfig        []interface{}
		wantExportConfigForceNew  bool
		wantResourceRequiresNew   bool
		checkResourceRequiresNew  bool
		wantEmptyDiff             bool
	}{
		{
			name:                     "create with export_config does not force new on export_config",
			id:                       "",
			priorExportConfig:        nil,
			configExportConfig:       initialExportConfig,
			wantExportConfigForceNew: false,
			checkResourceRequiresNew: false,
			wantEmptyDiff:            false,
		},
		{
			name:                     "adding export_config to existing subscription forces replacement",
			id:                       subID,
			priorExportConfig:        nil,
			configExportConfig:       initialExportConfig,
			wantExportConfigForceNew: true,
			wantResourceRequiresNew:  true,
			checkResourceRequiresNew: true,
			wantEmptyDiff:            false,
		},
		{
			name:                     "removing export_config from existing subscription forces replacement",
			id:                       subID,
			priorExportConfig:        initialExportConfig,
			configExportConfig:       nil,
			wantExportConfigForceNew: true,
			wantResourceRequiresNew:  true,
			checkResourceRequiresNew: true,
			wantEmptyDiff:            false,
		},
		{
			name:                     "updating export_config subfields updates in place",
			id:                       subID,
			priorExportConfig:        initialExportConfig,
			configExportConfig:       updatedExportConfig,
			wantExportConfigForceNew: false,
			wantResourceRequiresNew:  false,
			checkResourceRequiresNew: true,
			wantEmptyDiff:            false,
		},
		{
			name:                     "existing subscription without export_config has no diff",
			id:                       subID,
			priorExportConfig:        nil,
			configExportConfig:       nil,
			wantExportConfigForceNew: false,
			wantResourceRequiresNew:  false,
			checkResourceRequiresNew: true,
			wantEmptyDiff:            true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := ResourcePubsubLiteSubscription()

			var priorState *terraform.InstanceState
			if tc.id != "" {
				d := r.TestResourceData()
				d.SetId(tc.id)
				if err := d.Set("name", subName); err != nil {
					t.Fatalf("failed to set name: %v", err)
				}
				if err := d.Set("topic", topicName); err != nil {
					t.Fatalf("failed to set topic: %v", err)
				}
				if tc.priorExportConfig != nil {
					if err := d.Set("export_config", tc.priorExportConfig); err != nil {
						t.Fatalf("failed to set export_config: %v", err)
					}
				}
				priorState = d.State()
			}

			rawConfig := map[string]interface{}{
				"name":  subName,
				"topic": topicName,
			}
			if tc.configExportConfig != nil {
				rawConfig["export_config"] = tc.configExportConfig
			}

			diff, err := schema.InternalMap(r.Schema).Diff(
				context.Background(),
				priorState,
				terraform.NewResourceConfigRaw(rawConfig),
				pubsubLiteSubscriptionExportConfigCustomizeDiff,
				nil,
				false,
			)
			if err != nil {
				t.Fatalf("unexpected error from Diff: %v", err)
			}

			if gotEmpty := diff.Empty(); gotEmpty != tc.wantEmptyDiff {
				t.Errorf("diff.Empty() = %v, want %v (diff: %#v)", gotEmpty, tc.wantEmptyDiff, diff)
			}

			gotExportForceNew := false
			if diff != nil {
				if attr, ok := diff.Attributes["export_config.#"]; ok && attr.RequiresNew {
					gotExportForceNew = true
				}
			}
			if gotExportForceNew != tc.wantExportConfigForceNew {
				t.Errorf("export_config.# RequiresNew = %v, want %v", gotExportForceNew, tc.wantExportConfigForceNew)
			}

			if tc.checkResourceRequiresNew {
				if gotRequiresNew := diff.RequiresNew(); gotRequiresNew != tc.wantResourceRequiresNew {
					t.Errorf("diff.RequiresNew() = %v, want %v", gotRequiresNew, tc.wantResourceRequiresNew)
				}
			}
		})
	}
}
