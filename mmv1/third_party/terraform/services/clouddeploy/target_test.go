package clouddeploy

import (
	"testing"

	dcl "github.com/hashicorp/terraform-provider-google/google/tpgdclresource"
)

func TestUnitClouddeployTarget_diffAssociatedEntities(t *testing.T) {
	t.Parallel()

	client := NewClient(dcl.NewConfig())

	baseTarget := func(entities map[string]TargetAssociatedEntities) *Target {
		return &Target{
			Name:               dcl.String("test-target"),
			Project:            dcl.String("test-project"),
			Location:           dcl.String("us-central1"),
			AssociatedEntities: entities,
		}
	}

	cases := []struct {
		name     string
		desired  *Target
		actual   *Target
		wantDiff bool
	}{
		{
			name: "dns_endpoint false to true (actual nil)",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(true),
							InternalIP:  dcl.Bool(false),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: nil,
							InternalIP:  nil,
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			wantDiff: true,
		},
		{
			name: "dns_endpoint false to true (actual false)",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(true),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(false),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			wantDiff: true,
		},
		{
			name: "dns_endpoint true to false",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(false),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(true),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			wantDiff: true,
		},
		{
			name: "dns_endpoint false matches nil",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(false),
							InternalIP:  dcl.Bool(false),
							ProxyUrl:    dcl.String(""),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: nil,
							InternalIP:  nil,
							ProxyUrl:    nil,
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			wantDiff: false,
		},
		{
			name: "dns_endpoint true matches true",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(true),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
							DnsEndpoint: dcl.Bool(true),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
				},
			}),
			wantDiff: false,
		},
		{
			name: "cluster reference matches across project id and project number",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{
						{
							Membership: dcl.String("projects/test-project/locations/us-central1/memberships/membership-a"),
						},
					},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{
							Cluster: dcl.String("projects/123456789/locations/us-central1/clusters/cluster-a"),
						},
					},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{
						{
							Membership: dcl.String("projects/123456789/locations/us-central1/memberships/membership-a"),
						},
					},
				},
			}),
			wantDiff: false,
		},
		{
			name: "anthos_clusters membership changed",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{
						{
							Membership: dcl.String("projects/test-project/locations/us-central1/memberships/membership-b"),
						},
					},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{},
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{
						{
							Membership: dcl.String("projects/test-project/locations/us-central1/memberships/membership-a"),
						},
					},
				},
			}),
			wantDiff: true,
		},
		{
			name: "map key added",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"entity-1": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
				"entity-2": {
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{
						{Membership: dcl.String("projects/test-project/locations/us-central1/memberships/membership-a")},
					},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"entity-1": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
			}),
			wantDiff: true,
		},
		{
			name: "map key removed",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"entity-1": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"entity-1": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
				"entity-2": {
					AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{
						{Membership: dcl.String("projects/test-project/locations/us-central1/memberships/membership-a")},
					},
				},
			}),
			wantDiff: true,
		},
		{
			name: "map key replaced with same length",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"entity-2": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"entity-1": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
			}),
			wantDiff: true,
		},
		{
			name: "gke_clusters added to entry with nil actual slice",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {},
			}),
			wantDiff: true,
		},
		{
			name: "gke_clusters removed from entry (nil desired slice)",
			desired: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {},
			}),
			actual: baseTarget(map[string]TargetAssociatedEntities{
				"test-entity": {
					GkeClusters: []TargetAssociatedEntitiesGkeClusters{
						{Cluster: dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a")},
					},
				},
			}),
			wantDiff: true,
		},
		{
			name:     "all associated_entities cleared",
			desired:  baseTarget(map[string]TargetAssociatedEntities{}),
			actual:   baseTarget(map[string]TargetAssociatedEntities{"entity-1": {}}),
			wantDiff: true,
		},
		{
			name:     "both associated_entities empty",
			desired:  baseTarget(map[string]TargetAssociatedEntities{}),
			actual:   baseTarget(map[string]TargetAssociatedEntities{}),
			wantDiff: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			diffs, err := diffTarget(client, tc.desired, tc.actual)
			if err != nil {
				t.Fatalf("diffTarget returned unexpected error: %v", err)
			}
			gotDiff := len(diffs) > 0
			if gotDiff != tc.wantDiff {
				t.Fatalf("diffTarget() gotDiff=%v (diffs=%v), want %v", gotDiff, diffs, tc.wantDiff)
			}
			if !tc.wantDiff {
				return
			}

			if diffs[0].FieldName != "AssociatedEntities" {
				t.Fatalf("got FieldName=%q, want %q", diffs[0].FieldName, "AssociatedEntities")
			}
			if mask := dcl.UpdateMask(diffs); mask != "associatedEntities" {
				t.Fatalf("dcl.UpdateMask(diffs) = %q, want %q", mask, "associatedEntities")
			}
			targetDiffs, err := convertFieldDiffsToTargetDiffs(client.Config, diffs, nil)
			if err != nil {
				t.Fatalf("convertFieldDiffsToTargetDiffs returned unexpected error: %v", err)
			}
			if len(targetDiffs) != 1 || targetDiffs[0].RequiresRecreate {
				t.Fatalf("unexpected targetDiffs: %+v", targetDiffs)
			}
			if _, ok := targetDiffs[0].UpdateOp.(*updateTargetUpdateTargetOperation); !ok {
				t.Fatalf("got UpdateOp %T, want *updateTargetUpdateTargetOperation", targetDiffs[0].UpdateOp)
			}
		})
	}
}

func TestUnitClouddeployTarget_diffCustomTargetAndAssociatedEntities(t *testing.T) {
	t.Parallel()

	client := NewClient(dcl.NewConfig())
	desired := &Target{
		Name:     dcl.String("test-target"),
		Project:  dcl.String("test-project"),
		Location: dcl.String("us-central1"),
		CustomTarget: &TargetCustomTarget{
			CustomTargetType: dcl.String("projects/test-project/locations/us-central1/customTargetTypes/type-b"),
		},
		AssociatedEntities: map[string]TargetAssociatedEntities{
			"test-entity": {
				GkeClusters: []TargetAssociatedEntitiesGkeClusters{
					{
						Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
						DnsEndpoint: dcl.Bool(true),
					},
				},
				AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
			},
		},
	}
	actual := &Target{
		Name:     dcl.String("test-target"),
		Project:  dcl.String("test-project"),
		Location: dcl.String("us-central1"),
		CustomTarget: &TargetCustomTarget{
			CustomTargetType: dcl.String("projects/test-project/locations/us-central1/customTargetTypes/type-a"),
		},
		AssociatedEntities: map[string]TargetAssociatedEntities{
			"test-entity": {
				GkeClusters: []TargetAssociatedEntitiesGkeClusters{
					{
						Cluster:     dcl.String("projects/test-project/locations/us-central1/clusters/cluster-a"),
						DnsEndpoint: dcl.Bool(false),
					},
				},
				AnthosClusters: []TargetAssociatedEntitiesAnthosClusters{},
			},
		},
	}

	diffs, err := diffTarget(client, desired, actual)
	if err != nil {
		t.Fatalf("diffTarget returned unexpected error: %v", err)
	}
	if mask := dcl.UpdateMask(diffs); mask != "associatedEntities,customTarget.customTargetType" {
		t.Fatalf("dcl.UpdateMask(diffs) = %q, want %q", mask, "associatedEntities,customTarget.customTargetType")
	}
}
