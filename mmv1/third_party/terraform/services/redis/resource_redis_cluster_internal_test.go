package redis

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestFlattenRedisClusterClusterEndpoints(t *testing.T) {
	t.Parallel()

	net1 := "projects/my-project/global/networks/net-1"
	net2 := "projects/my-project/global/networks/net-2"
	proj := "my-project"

	apiAutoEndpoint := func(network, projectID string) map[string]interface{} {
		return map[string]interface{}{
			"connections": []interface{}{
				map[string]interface{}{
					"pscAutoConnection": map[string]interface{}{
						"network":             network,
						"projectId":           projectID,
						"address":             "10.0.0.10",
						"connectionType":      "CONNECTION_TYPE_DISCOVERY",
						"pscConnectionId":     "111",
						"pscConnectionStatus": "PSC_CONNECTION_STATUS_ACTIVE",
					},
				},
				map[string]interface{}{
					"pscAutoConnection": map[string]interface{}{
						"network":             network,
						"projectId":           projectID,
						"address":             "10.0.0.11",
						"pscConnectionId":     "112",
						"pscConnectionStatus": "PSC_CONNECTION_STATUS_ACTIVE",
					},
				},
			},
		}
	}

	apiUserEndpoint := map[string]interface{}{
		"connections": []interface{}{
			map[string]interface{}{
				"pscConnection": map[string]interface{}{
					"network":         "projects/other-project/global/networks/user-net",
					"projectId":       "other-project",
					"pscConnectionId": "999",
				},
			},
		},
	}

	tfEndpoint := func(network, projectID string) map[string]interface{} {
		return map[string]interface{}{
			"connections": []interface{}{
				map[string]interface{}{
					"psc_auto_connection": []interface{}{
						map[string]interface{}{
							"network":    network,
							"project_id": projectID,
						},
					},
				},
			},
		}
	}

	newResourceData := func(t *testing.T, endpoints []interface{}) *schema.ResourceData {
		t.Helper()
		res := ResourceRedisCluster()
		raw := map[string]interface{}{}
		if endpoints != nil {
			raw["cluster_endpoints"] = endpoints
		}
		return schema.TestResourceDataRaw(t, res.Schema, raw)
	}

	cases := []struct {
		name       string
		apiVal     interface{}
		configured []interface{}
		nilData    bool
		want       interface{}
	}{
		{
			name:   "nil input",
			apiVal: nil,
			want:   nil,
		},
		{
			name:   "import deduplicates auto connections and ignores user-created connections",
			apiVal: []interface{}{apiAutoEndpoint(net1, proj), apiUserEndpoint},
			want:   []interface{}{tfEndpoint(net1, proj)},
		},
		{
			name:   "only user-created connections flattens to empty",
			apiVal: []interface{}{apiUserEndpoint},
			want:   []interface{}{},
		},
		{
			name:    "nil ResourceData (TGC/cai2hcl) returns deduplicated auto endpoints",
			apiVal:  []interface{}{apiAutoEndpoint(net1, proj), apiUserEndpoint},
			nilData: true,
			want:    []interface{}{tfEndpoint(net1, proj)},
		},
		{
			name:       "non-authoritative preserves only configured endpoints in config order",
			apiVal:     []interface{}{apiAutoEndpoint(net2, proj), apiAutoEndpoint(net1, proj), apiUserEndpoint},
			configured: []interface{}{tfEndpoint(net1, proj)},
			want:       []interface{}{tfEndpoint(net1, proj)},
		},
		{
			name:       "non-authoritative preserves multi-endpoint config order",
			apiVal:     []interface{}{apiAutoEndpoint(net2, proj), apiAutoEndpoint(net1, proj)},
			configured: []interface{}{tfEndpoint(net1, proj), tfEndpoint(net2, proj)},
			want:       []interface{}{tfEndpoint(net1, proj), tfEndpoint(net2, proj)},
		},
		{
			name:       "detects drift when configured endpoint is removed on server",
			apiVal:     []interface{}{apiAutoEndpoint(net2, proj)},
			configured: []interface{}{tfEndpoint(net1, proj)},
			want:       []interface{}{},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var d *schema.ResourceData
			if !tc.nilData {
				d = newResourceData(t, tc.configured)
			}
			got := flattenRedisClusterClusterEndpoints(tc.apiVal, d, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("flattenRedisClusterClusterEndpoints() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFlattenRedisClusterAutomatedBackupConfig(t *testing.T) {
	t.Parallel()

	newResourceData := func(t *testing.T, abc []interface{}) *schema.ResourceData {
		t.Helper()
		res := ResourceRedisCluster()
		raw := map[string]interface{}{}
		if abc != nil {
			raw["automated_backup_config"] = abc
		}
		return schema.TestResourceDataRaw(t, res.Schema, raw)
	}

	cases := []struct {
		name       string
		apiVal     interface{}
		configured []interface{}
		nilData    bool
		want       interface{}
	}{
		{
			name:   "nil input",
			apiVal: nil,
			want:   nil,
		},
		{
			name: "DISABLED with empty state returns nil for backwards compatibility",
			apiVal: map[string]interface{}{
				"automatedBackupMode": "DISABLED",
			},
			want: nil,
		},
		{
			name: "DISABLED with nil ResourceData returns nil",
			apiVal: map[string]interface{}{
				"automatedBackupMode": "DISABLED",
			},
			nilData: true,
			want:    nil,
		},
		{
			name: "DISABLED with configured block preserves DISABLED",
			apiVal: map[string]interface{}{
				"automatedBackupMode": "DISABLED",
			},
			configured: []interface{}{
				map[string]interface{}{
					"automated_backup_mode": "DISABLED",
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"automated_backup_mode":    "DISABLED",
					"fixed_frequency_schedule": nil,
					"retention":                nil,
				},
			},
		},
		{
			name: "ENABLED flattens mode, schedule, and retention",
			apiVal: map[string]interface{}{
				"automatedBackupMode": "ENABLED",
				"retention":           "259200s",
				"fixedFrequencySchedule": map[string]interface{}{
					"startTime": map[string]interface{}{
						"hours": float64(20),
					},
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"automated_backup_mode": "ENABLED",
					"retention":             "259200s",
					"fixed_frequency_schedule": []interface{}{
						map[string]interface{}{
							"start_time": []interface{}{
								map[string]interface{}{
									"hours":   20,
									"minutes": nil,
									"seconds": nil,
									"nanos":   nil,
								},
							},
						},
					},
				},
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var d *schema.ResourceData
			if !tc.nilData {
				d = newResourceData(t, tc.configured)
			}
			got := flattenRedisClusterAutomatedBackupConfig(tc.apiVal, d, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("flattenRedisClusterAutomatedBackupConfig() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestExpandRedisClusterAutomatedBackupConfig(t *testing.T) {
	t.Parallel()

	newResourceData := func(t *testing.T, abc []interface{}) *schema.ResourceData {
		t.Helper()
		res := ResourceRedisCluster()
		raw := map[string]interface{}{}
		if abc != nil {
			raw["automated_backup_config"] = abc
		}
		return schema.TestResourceDataRaw(t, res.Schema, raw)
	}

	cases := []struct {
		name  string
		input []interface{}
		want  interface{}
	}{
		{
			name:  "empty block returns nil",
			input: []interface{}{},
			want:  nil,
		},
		{
			name: "omitted automated_backup_mode defaults to ENABLED",
			input: []interface{}{
				map[string]interface{}{
					"retention": "259200s",
					"fixed_frequency_schedule": []interface{}{
						map[string]interface{}{
							"start_time": []interface{}{
								map[string]interface{}{
									"hours": 20,
								},
							},
						},
					},
				},
			},
			want: map[string]interface{}{
				"automatedBackupMode": "ENABLED",
				"retention":           "259200s",
				"fixedFrequencySchedule": map[string]interface{}{
					"startTime": map[string]interface{}{
						"hours": 20,
					},
				},
			},
		},
		{
			name: "explicit DISABLED ignores schedule and retention",
			input: []interface{}{
				map[string]interface{}{
					"automated_backup_mode": "DISABLED",
					"retention":             "259200s",
				},
			},
			want: map[string]interface{}{
				"automatedBackupMode": "DISABLED",
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := newResourceData(t, tc.input)
			got, err := expandRedisClusterAutomatedBackupConfig(tc.input, d, nil)
			if err != nil {
				t.Fatalf("expandRedisClusterAutomatedBackupConfig() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("expandRedisClusterAutomatedBackupConfig() = %#v, want %#v", got, tc.want)
			}
		})
	}
}
