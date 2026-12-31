package compute

import (
	"reflect"
	"testing"
)

func TestExpandAccessConfigs(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		input       []interface{}
		includeName bool
		expect      []interface{}
	}{
		"with name included": {
			input: []interface{}{
				map[string]interface{}{
					"name":         "Custom NAT",
					"nat_ip":       "1.2.3.4",
					"network_tier": "STANDARD",
				},
			},
			includeName: true,
			expect: []interface{}{
				map[string]interface{}{
					"type":        "ONE_TO_ONE_NAT",
					"name":        "Custom NAT",
					"natIP":       "1.2.3.4",
					"networkTier": "STANDARD",
				},
			},
		},
		"with name omitted by default": {
			input: []interface{}{
				map[string]interface{}{
					"name":         "External NAT",
					"nat_ip":       "1.2.3.4",
					"network_tier": "PREMIUM",
				},
			},
			includeName: false,
			expect: []interface{}{
				map[string]interface{}{
					"type":        "ONE_TO_ONE_NAT",
					"natIP":       "1.2.3.4",
					"networkTier": "PREMIUM",
				},
			},
		},
		"without name key": {
			input: []interface{}{
				map[string]interface{}{
					"nat_ip":       "",
					"network_tier": "PREMIUM",
				},
			},
			includeName: true,
			expect: []interface{}{
				map[string]interface{}{
					"type":        "ONE_TO_ONE_NAT",
					"networkTier": "PREMIUM",
				},
			},
		},
		"empty name": {
			input: []interface{}{
				map[string]interface{}{
					"name":         "",
					"nat_ip":       "",
					"network_tier": "",
				},
			},
			includeName: true,
			expect: []interface{}{
				map[string]interface{}{
					"type": "ONE_TO_ONE_NAT",
				},
			},
		},
	}
	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			var got []interface{}
			if tc.includeName {
				got = expandAccessConfigsInternal(tc.input, true)
			} else {
				got = expandAccessConfigs(tc.input)
			}
			if !reflect.DeepEqual(got, tc.expect) {
				t.Errorf("got %#v, want %#v", got, tc.expect)
			}
		})
	}
}

func TestFlattenComputeInstanceResourceStatus(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		input map[string]interface{}
		want  []map[string]interface{}
	}{
		"nil": {
			input: nil,
			want:  nil,
		},
		"empty": {
			input: map[string]interface{}{},
			want:  nil,
		},
		"nested empty and unmapped fields": {
			input: map[string]interface{}{
				"effectiveInstanceMetadata": map[string]interface{}{
					"gceContainerDeclarationMetadataValue": true,
				},
				"physicalHost": "",
				"physicalHostTopology": map[string]interface{}{
					"additionalAttributes": map[string]interface{}{
						"acceleratorTopologyIds": map[string]interface{}{},
					},
				},
				"reservationConsumptionInfo": map[string]interface{}{},
				"scheduling": map[string]interface{}{
					"protectionTier": "STANDARD",
				},
				"shutdownDetails": map[string]interface{}{
					"maxDuration": map[string]interface{}{},
				},
				"upcomingMaintenance": map[string]interface{}{
					"maintenanceReasons": []interface{}{},
				},
			},
			want: nil,
		},
		"explicit false booleans and zero duration preserved": {
			input: map[string]interface{}{
				"effectiveInstanceMetadata": map[string]interface{}{
					"enableOsloginMetadataValue": false,
				},
				"shutdownDetails": map[string]interface{}{
					"maxDuration": map[string]interface{}{
						"seconds": "0",
						"nanos":   float64(0),
					},
				},
				"upcomingMaintenance": map[string]interface{}{
					"canReschedule":         false,
					"maintenanceOnShutdown": false,
				},
			},
			want: []map[string]interface{}{
				{
					"effective_instance_metadata": []map[string]interface{}{
						{
							"enable_oslogin_metadata_value": false,
						},
					},
					"shutdown_details": []map[string]interface{}{
						{
							"max_duration": []map[string]interface{}{
								{
									"seconds": int64(0),
									"nanos":   int64(0),
								},
							},
						},
					},
					"upcoming_maintenance": []map[string]interface{}{
						{
							"can_reschedule":          false,
							"maintenance_on_shutdown": false,
						},
					},
				},
			},
		},
		"full payload": {
			input: map[string]interface{}{
				"effectiveInstanceMetadata": map[string]interface{}{
					"blockProjectSshKeysMetadataValue":     true,
					"enableGuestAttributesMetadataValue":   false,
					"enableOsInventoryMetadataValue":       true,
					"enableOsconfigMetadataValue":          false,
					"enableOsloginMetadataValue":           true,
					"serialPortEnableMetadataValue":        false,
					"serialPortLoggingEnableMetadataValue": true,
					"vmDnsSettingMetadataValue":            "ZonalOnly",
				},
				"physicalHost": "block-1/subblock-1/host-1",
				"physicalHostTopology": map[string]interface{}{
					"additionalAttributes": map[string]interface{}{
						"acceleratorTopologyIds": map[string]interface{}{
							"4x4": "loc-1",
						},
					},
					"block":    "block-1",
					"cluster":  "cluster-1",
					"host":     "host-1",
					"subblock": "subblock-1",
				},
				"reservationConsumptionInfo": map[string]interface{}{
					"consumedReservation":         "projects/p/zones/z/reservations/r",
					"consumedReservationBlock":    "projects/p/zones/z/reservations/r/reservationBlocks/b",
					"consumedReservationSubBlock": "projects/p/zones/z/reservations/r/reservationBlocks/b/reservationSubBlocks/sb",
				},
				"scheduling": map[string]interface{}{
					"availabilityDomain":        float64(2),
					"gracefulShutdownTimestamp": "2026-12-23T01:00:00Z",
					"terminationTimestamp":      "2026-12-23T02:00:00Z",
				},
				"shutdownDetails": map[string]interface{}{
					"maxDuration": map[string]interface{}{
						"nanos":   float64(500000000),
						"seconds": "300",
					},
					"requestTimestamp": "2026-12-23T00:55:00Z",
					"stopState":        "PENDING_STOP",
					"targetState":      "STOPPED",
				},
				"upcomingMaintenance": map[string]interface{}{
					"canReschedule":         true,
					"latestWindowStartTime": "2026-12-24T04:00:00Z",
					"maintenanceOnShutdown": false,
					"maintenanceReasons":    []interface{}{"PLANNED_UPDATE", "FAILURE_GPU"},
					"maintenanceStatus":     "PENDING",
					"type":                  "SCHEDULED",
					"windowEndTime":         "2026-12-24T06:00:00Z",
					"windowStartTime":       "2026-12-24T02:00:00Z",
				},
			},
			want: []map[string]interface{}{
				{
					"effective_instance_metadata": []map[string]interface{}{
						{
							"block_project_ssh_keys_metadata_value":     true,
							"enable_guest_attributes_metadata_value":    false,
							"enable_os_inventory_metadata_value":        true,
							"enable_osconfig_metadata_value":            false,
							"enable_oslogin_metadata_value":             true,
							"serial_port_enable_metadata_value":         false,
							"serial_port_logging_enable_metadata_value": true,
							"vm_dns_setting_metadata_value":             "ZonalOnly",
						},
					},
					"physical_host": "block-1/subblock-1/host-1",
					"physical_host_topology": []map[string]interface{}{
						{
							"additional_attributes": []map[string]interface{}{
								{
									"accelerator_topology_ids": map[string]string{
										"4x4": "loc-1",
									},
								},
							},
							"block":    "block-1",
							"cluster":  "cluster-1",
							"host":     "host-1",
							"subblock": "subblock-1",
						},
					},
					"reservation_consumption_info": []map[string]interface{}{
						{
							"consumed_reservation":           "projects/p/zones/z/reservations/r",
							"consumed_reservation_block":     "projects/p/zones/z/reservations/r/reservationBlocks/b",
							"consumed_reservation_sub_block": "projects/p/zones/z/reservations/r/reservationBlocks/b/reservationSubBlocks/sb",
						},
					},
					"scheduling": []map[string]interface{}{
						{
							"availability_domain":         int64(2),
							"graceful_shutdown_timestamp": "2026-12-23T01:00:00Z",
							"termination_timestamp":       "2026-12-23T02:00:00Z",
						},
					},
					"shutdown_details": []map[string]interface{}{
						{
							"max_duration": []map[string]interface{}{
								{
									"nanos":   int64(500000000),
									"seconds": int64(300),
								},
							},
							"request_timestamp": "2026-12-23T00:55:00Z",
							"stop_state":        "PENDING_STOP",
							"target_state":      "STOPPED",
						},
					},
					"upcoming_maintenance": []map[string]interface{}{
						{
							"can_reschedule":           true,
							"latest_window_start_time": "2026-12-24T04:00:00Z",
							"maintenance_on_shutdown":  false,
							"maintenance_reasons":      []string{"PLANNED_UPDATE", "FAILURE_GPU"},
							"maintenance_status":       "PENDING",
							"type":                     "SCHEDULED",
							"window_end_time":          "2026-12-24T06:00:00Z",
							"window_start_time":        "2026-12-24T02:00:00Z",
						},
					},
				},
			},
		},
	}

	r := ResourceComputeInstance()
	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			got := flattenComputeInstanceResourceStatus(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("flattenComputeInstanceResourceStatus() mismatch:\ngot:  %#v\nwant: %#v", got, tc.want)
			}
			d := r.TestResourceData()
			if err := d.Set("resource_status", got); err != nil {
				t.Fatalf("d.Set(resource_status) failed: %v", err)
			}
		})
	}
}
