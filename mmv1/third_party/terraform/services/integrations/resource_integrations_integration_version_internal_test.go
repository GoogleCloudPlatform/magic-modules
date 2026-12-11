package integrations

import (
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func testIntegrationsIntegrationVersionResourceData(t *testing.T, raw map[string]interface{}, rawCfg cty.Value) *schema.ResourceData {
	t.Helper()
	res := ResourceIntegrationsIntegrationVersion()
	d := schema.TestResourceDataRaw(t, res.Schema, raw)
	if rawCfg != cty.NilVal && !rawCfg.IsNull() {
		d.SetId("test-id")
		st := d.State()
		st.RawConfig = rawCfg
		d = res.Data(st)
	}
	return d
}

func TestIntegrationsIntegrationVersionExtractZeroValueType(t *testing.T) {
	cases := map[string]struct {
		input cty.Value
		want  map[string]interface{}
	}{
		"null list": {
			input: cty.NullVal(cty.List(cty.EmptyObject)),
			want:  nil,
		},
		"unknown list": {
			input: cty.UnknownVal(cty.List(cty.EmptyObject)),
			want:  nil,
		},
		"empty list": {
			input: cty.ListValEmpty(cty.EmptyObject),
			want:  nil,
		},
		"explicit false boolean": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"boolean_value": cty.BoolVal(false),
					"double_value":  cty.NullVal(cty.Number),
					"string_value":  cty.NullVal(cty.String),
				}),
			}),
			want: map[string]interface{}{"booleanValue": false},
		},
		"true boolean returns nil": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"boolean_value": cty.BoolVal(true),
				}),
			}),
			want: nil,
		},
		"explicit zero double": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"double_value": cty.NumberFloatVal(0),
				}),
			}),
			want: map[string]interface{}{"doubleValue": float64(0)},
		},
		"non-zero double returns nil": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"double_value": cty.NumberFloatVal(1.5),
				}),
			}),
			want: nil,
		},
		"explicit empty string": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.StringVal(""),
				}),
			}),
			want: map[string]interface{}{"stringValue": ""},
		},
		"marked sensitive empty string": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.StringVal("").Mark("sensitive"),
				}).Mark("sensitive"),
			}).Mark("sensitive"),
			want: map[string]interface{}{"stringValue": ""},
		},
		"string array returns nil": {
			input: cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.NullVal(cty.String),
					"string_array": cty.TupleVal([]cty.Value{
						cty.ObjectVal(map[string]cty.Value{
							"string_values": cty.ListValEmpty(cty.String),
						}),
					}),
				}),
			}),
			want: nil,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := integrationsIntegrationVersionExtractZeroValueType(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestIntegrationsIntegrationVersionRawTaskParamZeroValue(t *testing.T) {
	makeRawCfg := func(taskID, key string, valList cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{
			"task_configs": cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"task_id": cty.StringVal(taskID),
					"parameters": cty.TupleVal([]cty.Value{
						cty.ObjectVal(map[string]cty.Value{
							"key":   cty.StringVal(key),
							"value": valList,
						}),
					}),
				}),
			}),
		})
	}

	cases := map[string]struct {
		rawCfg    cty.Value
		taskID    string
		paramKey  string
		wantVal   map[string]interface{}
		wantFound bool
	}{
		"null raw config": {
			rawCfg:    cty.NullVal(cty.EmptyObject),
			taskID:    "1",
			paramKey:  "p",
			wantVal:   nil,
			wantFound: false,
		},
		"matching explicit zero string": {
			rawCfg: makeRawCfg("1", "secret_str", cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.StringVal("").Mark("sensitive"),
				}),
			})),
			taskID:    "1",
			paramKey:  "secret_str",
			wantVal:   map[string]interface{}{"stringValue": ""},
			wantFound: true,
		},
		"matching explicit empty string_array is not misclassified as string": {
			rawCfg: makeRawCfg("1", "secret_sarr", cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.NullVal(cty.String),
					"string_array": cty.TupleVal([]cty.Value{
						cty.ObjectVal(map[string]cty.Value{
							"string_values": cty.ListValEmpty(cty.String),
						}),
					}),
				}),
			})),
			taskID:    "1",
			paramKey:  "secret_sarr",
			wantVal:   nil,
			wantFound: true,
		},
		"unknown scalar falls back": {
			rawCfg: makeRawCfg("1", "secret_str", cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.UnknownVal(cty.String),
				}),
			})),
			taskID:    "1",
			paramKey:  "secret_str",
			wantVal:   nil,
			wantFound: false,
		},
		"non-matching task returns not found": {
			rawCfg: makeRawCfg("2", "secret_str", cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"string_value": cty.StringVal(""),
				}),
			})),
			taskID:    "1",
			paramKey:  "secret_str",
			wantVal:   nil,
			wantFound: false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			gotVal, gotFound := integrationsIntegrationVersionRawTaskParamZeroValue(tc.rawCfg, tc.taskID, tc.paramKey)
			if gotFound != tc.wantFound || !reflect.DeepEqual(gotVal, tc.wantVal) {
				t.Errorf("got (%#v, %v), want (%#v, %v)", gotVal, gotFound, tc.wantVal, tc.wantFound)
			}
		})
	}
}

func TestIntegrationsIntegrationVersionEncoder(t *testing.T) {
	rawCfg := cty.ObjectVal(map[string]cty.Value{
		"integration_parameters": cty.TupleVal([]cty.Value{
			cty.ObjectVal(map[string]cty.Value{
				"default_value": cty.TupleVal([]cty.Value{
					cty.ObjectVal(map[string]cty.Value{
						"boolean_value": cty.BoolVal(false),
					}),
				}),
			}),
		}),
		"integration_config_parameters": cty.TupleVal([]cty.Value{
			cty.ObjectVal(map[string]cty.Value{
				"parameter": cty.TupleVal([]cty.Value{
					cty.ObjectVal(map[string]cty.Value{
						"default_value": cty.TupleVal([]cty.Value{
							cty.ObjectVal(map[string]cty.Value{
								"double_value": cty.NumberFloatVal(0),
							}),
						}),
					}),
				}),
				"value": cty.TupleVal([]cty.Value{
					cty.ObjectVal(map[string]cty.Value{
						"string_value": cty.StringVal(""),
					}),
				}),
			}),
		}),
		"task_configs": cty.TupleVal([]cty.Value{
			cty.ObjectVal(map[string]cty.Value{
				"task_id": cty.StringVal("1"),
				"parameters": cty.TupleVal([]cty.Value{
					cty.ObjectVal(map[string]cty.Value{
						"key": cty.StringVal("p_zero_str"),
						"value": cty.TupleVal([]cty.Value{
							cty.ObjectVal(map[string]cty.Value{
								"string_value": cty.StringVal(""),
							}),
						}),
					}),
					cty.ObjectVal(map[string]cty.Value{
						"key": cty.StringVal("p_non_zero"),
						"value": cty.TupleVal([]cty.Value{
							cty.ObjectVal(map[string]cty.Value{
								"string_value": cty.StringVal("abc"),
							}),
						}),
					}),
				}),
			}),
		}),
	})

	d := testIntegrationsIntegrationVersionResourceData(t, map[string]interface{}{}, rawCfg)
	obj := map[string]interface{}{
		"integrationParameters": []interface{}{
			map[string]interface{}{"key": "b_param", "dataType": "BOOLEAN_VALUE"},
		},
		"integrationConfigParameters": []interface{}{
			map[string]interface{}{
				"parameter": map[string]interface{}{"key": "`CONFIG_d`", "dataType": "DOUBLE_VALUE"},
			},
		},
		"taskConfigs": []interface{}{
			map[string]interface{}{
				"taskId": "1",
				"parameters": []interface{}{
					map[string]interface{}{"key": "p_zero_str", "masked": true},
					map[string]interface{}{"key": "p_non_zero", "value": map[string]interface{}{"stringValue": "abc"}},
				},
			},
		},
	}

	got, err := resourceIntegrationsIntegrationVersionEncoder(d, &transport_tpg.Config{}, obj)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	intParams := got["integrationParameters"].([]interface{})
	if want := map[string]interface{}{"booleanValue": false}; !reflect.DeepEqual(intParams[0].(map[string]interface{})["defaultValue"], want) {
		t.Errorf("integrationParameters[0].defaultValue = %#v, want %#v", intParams[0].(map[string]interface{})["defaultValue"], want)
	}

	cfgParams := got["integrationConfigParameters"].([]interface{})
	cfg0 := cfgParams[0].(map[string]interface{})
	if want := map[string]interface{}{"doubleValue": float64(0)}; !reflect.DeepEqual(cfg0["parameter"].(map[string]interface{})["defaultValue"], want) {
		t.Errorf("integrationConfigParameters[0].parameter.defaultValue = %#v, want %#v", cfg0["parameter"].(map[string]interface{})["defaultValue"], want)
	}
	if want := map[string]interface{}{"stringValue": ""}; !reflect.DeepEqual(cfg0["value"], want) {
		t.Errorf("integrationConfigParameters[0].value = %#v, want %#v", cfg0["value"], want)
	}

	tc0 := got["taskConfigs"].([]interface{})[0].(map[string]interface{})
	paramMap, ok := tc0["parameters"].(map[string]interface{})
	if !ok {
		t.Fatalf("taskConfigs[0].parameters type = %T, want map[string]interface{}", tc0["parameters"])
	}
	if want := map[string]interface{}{"stringValue": ""}; !reflect.DeepEqual(paramMap["p_zero_str"].(map[string]interface{})["value"], want) {
		t.Errorf("taskConfigs[0].parameters[p_zero_str].value = %#v, want %#v", paramMap["p_zero_str"].(map[string]interface{})["value"], want)
	}
	if want := map[string]interface{}{"stringValue": "abc"}; !reflect.DeepEqual(paramMap["p_non_zero"].(map[string]interface{})["value"], want) {
		t.Errorf("taskConfigs[0].parameters[p_non_zero].value = %#v, want %#v", paramMap["p_non_zero"].(map[string]interface{})["value"], want)
	}

	// Verify dataType fallback when raw config is unavailable.
	dNoRaw := testIntegrationsIntegrationVersionResourceData(t, map[string]interface{}{
		"integration_parameters": []interface{}{
			map[string]interface{}{
				"key":           "b_param",
				"data_type":     "BOOLEAN_VALUE",
				"default_value": []interface{}{map[string]interface{}{"boolean_value": false}},
			},
			map[string]interface{}{
				"key":           "d_param",
				"data_type":     "DOUBLE_VALUE",
				"default_value": []interface{}{map[string]interface{}{"double_value": float64(0)}},
			},
			map[string]interface{}{
				"key":           "s_param",
				"data_type":     "STRING_VALUE",
				"default_value": []interface{}{map[string]interface{}{"string_value": ""}},
			},
		},
	}, cty.NilVal)
	objNoRaw := map[string]interface{}{
		"integrationParameters": []interface{}{
			map[string]interface{}{"key": "b_param", "dataType": "BOOLEAN_VALUE"},
			map[string]interface{}{"key": "d_param", "dataType": "DOUBLE_VALUE"},
			map[string]interface{}{"key": "s_param", "dataType": "STRING_VALUE"},
		},
	}
	gotNoRaw, err := resourceIntegrationsIntegrationVersionEncoder(dNoRaw, &transport_tpg.Config{}, objNoRaw)
	if err != nil {
		t.Fatalf("unexpected error without raw config: %v", err)
	}
	gotIntParams := gotNoRaw["integrationParameters"].([]interface{})
	wantDefaults := []map[string]interface{}{
		{"booleanValue": false},
		{"doubleValue": float64(0)},
		{"stringValue": ""},
	}
	for i, want := range wantDefaults {
		if gotVal := gotIntParams[i].(map[string]interface{})["defaultValue"]; !reflect.DeepEqual(gotVal, want) {
			t.Errorf("no-raw integrationParameters[%d].defaultValue = %#v, want %#v", i, gotVal, want)
		}
	}
}

func TestIntegrationsIntegrationVersionDecoder_TaskOrderAndParams(t *testing.T) {
	// Prior state declares tasks in non-lexicographical order: "2", "10", "1"
	// and task "2" parameters in order: "z_key", "a_key".
	d := testIntegrationsIntegrationVersionResourceData(t, map[string]interface{}{
		"task_configs": []interface{}{
			map[string]interface{}{
				"task":    "FieldMappingTask",
				"task_id": "2",
				"parameters": []interface{}{
					map[string]interface{}{"key": "z_key"},
					map[string]interface{}{"key": "a_key"},
				},
			},
			map[string]interface{}{
				"task":    "FieldMappingTask",
				"task_id": "10",
			},
			map[string]interface{}{
				"task":    "FieldMappingTask",
				"task_id": "1",
			},
		},
	}, cty.NilVal)

	// API returns taskConfigs in lexicographical taskId order ("1", "10", "2", plus unknown "99").
	res := map[string]interface{}{
		"state": "DRAFT",
		"cloudLoggingDetails": map[string]interface{}{
			"cloudLoggingSeverity": "CLOUD_LOGGING_SEVERITY_UNSPECIFIED",
		},
		"integrationParameters": []interface{}{
			map[string]interface{}{"key": "`ExecutionMode`", "dataType": "STRING_VALUE"},
			map[string]interface{}{"key": "user_param", "dataType": "STRING_VALUE"},
		},
		"taskConfigs": []interface{}{
			map[string]interface{}{"taskId": "1", "task": "FieldMappingTask"},
			map[string]interface{}{"taskId": "10", "task": "FieldMappingTask"},
			map[string]interface{}{
				"taskId": "2",
				"task":   "FieldMappingTask",
				"parameters": map[string]interface{}{
					"a_key": map[string]interface{}{"value": map[string]interface{}{"stringValue": "a"}},
					"m_key": map[string]interface{}{"value": map[string]interface{}{"stringValue": "m"}},
					"b_key": map[string]interface{}{"value": map[string]interface{}{"stringValue": "b"}},
					"z_key": map[string]interface{}{"value": map[string]interface{}{"stringValue": "z"}},
				},
			},
			map[string]interface{}{"taskId": "99", "task": "FieldMappingTask"},
		},
	}

	got, err := resourceIntegrationsIntegrationVersionDecoder(d, &transport_tpg.Config{}, res)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, exists := got["cloudLoggingDetails"]; exists {
		t.Errorf("expected empty cloudLoggingDetails to be removed, got %#v", got["cloudLoggingDetails"])
	}

	intParams := got["integrationParameters"].([]interface{})
	if len(intParams) != 1 || intParams[0].(map[string]interface{})["key"] != "user_param" {
		t.Errorf("integrationParameters = %#v, want only user_param", intParams)
	}

	tasks := got["taskConfigs"].([]interface{})
	gotTaskIDs := make([]string, len(tasks))
	for i, raw := range tasks {
		gotTaskIDs[i] = raw.(map[string]interface{})["taskId"].(string)
	}
	wantTaskIDs := []string{"2", "10", "1", "99"}
	if !reflect.DeepEqual(gotTaskIDs, wantTaskIDs) {
		t.Errorf("taskConfigs order = %v, want %v", gotTaskIDs, wantTaskIDs)
	}

	task2Params := tasks[0].(map[string]interface{})["parameters"].([]interface{})
	gotParamKeys := make([]string, len(task2Params))
	for i, raw := range task2Params {
		gotParamKeys[i] = raw.(map[string]interface{})["key"].(string)
	}
	wantParamKeys := []string{"z_key", "a_key", "b_key", "m_key"}
	if !reflect.DeepEqual(gotParamKeys, wantParamKeys) {
		t.Errorf("task 2 parameter keys = %v, want %v", gotParamKeys, wantParamKeys)
	}
}

func TestIntegrationsIntegrationVersionDecoder_ArchivedReturnsNil(t *testing.T) {
	d := testIntegrationsIntegrationVersionResourceData(t, map[string]interface{}{}, cty.NilVal)
	got, err := resourceIntegrationsIntegrationVersionDecoder(d, &transport_tpg.Config{}, map[string]interface{}{
		"state": "ARCHIVED",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Errorf("got %#v, want nil for ARCHIVED version", got)
	}
}

func TestIntegrationsIntegrationVersionDecoder_MaskedValues(t *testing.T) {
	stateMap := map[string]interface{}{
		"task_configs": []interface{}{
			map[string]interface{}{
				"task":    "FieldMappingTask",
				"task_id": "1",
				"parameters": []interface{}{
					map[string]interface{}{
						"key":    "p_str",
						"masked": true,
						"value":  []interface{}{map[string]interface{}{"string_value": "top-secret"}},
					},
					map[string]interface{}{
						"key":    "p_empty_str",
						"masked": true,
						"value":  []interface{}{map[string]interface{}{"string_value": ""}},
					},
					map[string]interface{}{
						"key":    "p_zero_dbl",
						"masked": true,
						"value":  []interface{}{map[string]interface{}{"double_value": float64(0)}},
					},
					map[string]interface{}{
						"key":    "p_false_bool",
						"masked": true,
						"value":  []interface{}{map[string]interface{}{"boolean_value": false}},
					},
					map[string]interface{}{
						"key":    "p_empty_sarr",
						"masked": true,
						"value": []interface{}{map[string]interface{}{
							"string_array": []interface{}{map[string]interface{}{"string_values": []interface{}{}}},
						}},
					},
					map[string]interface{}{
						"key":    "p_no_val",
						"masked": true,
					},
				},
			},
		},
	}

	makeAPIRes := func() map[string]interface{} {
		return map[string]interface{}{
			"state": "DRAFT",
			"taskConfigs": []interface{}{
				map[string]interface{}{
					"taskId": "1",
					"task":   "FieldMappingTask",
					"parameters": map[string]interface{}{
						"p_str": map[string]interface{}{
							"key":    "p_str",
							"masked": true,
							"value":  map[string]interface{}{"stringValue": "Masked String of length 10."},
						},
						"p_empty_str": map[string]interface{}{
							"key":    "p_empty_str",
							"masked": true,
							"value":  map[string]interface{}{"stringValue": "Masked String of length 0."},
						},
						"p_zero_dbl": map[string]interface{}{
							"key":    "p_zero_dbl",
							"masked": true,
							"value":  map[string]interface{}{"stringValue": "Masked Double."},
						},
						"p_false_bool": map[string]interface{}{
							"key":    "p_false_bool",
							"masked": true,
							"value":  map[string]interface{}{"stringValue": "Masked Boolean."},
						},
						"p_empty_sarr": map[string]interface{}{
							"key":    "p_empty_sarr",
							"masked": true,
							"value":  map[string]interface{}{"stringValue": "Masked String Array of length 0."},
						},
						"p_no_val": map[string]interface{}{
							"key":    "p_no_val",
							"masked": true,
							"value":  map[string]interface{}{"stringValue": "Masked value of unknown type"},
						},
					},
				},
			},
		}
	}

	t.Run("prefers raw config when available", func(t *testing.T) {
		rawCfg := cty.ObjectVal(map[string]cty.Value{
			"task_configs": cty.TupleVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"task_id": cty.StringVal("1"),
					"parameters": cty.TupleVal([]cty.Value{
						cty.ObjectVal(map[string]cty.Value{
							"key": cty.StringVal("p_str"),
							"value": cty.TupleVal([]cty.Value{
								cty.ObjectVal(map[string]cty.Value{"string_value": cty.StringVal("top-secret")}),
							}),
						}),
						cty.ObjectVal(map[string]cty.Value{
							"key": cty.StringVal("p_empty_str"),
							"value": cty.TupleVal([]cty.Value{
								cty.ObjectVal(map[string]cty.Value{"string_value": cty.StringVal("")}),
							}),
						}),
						cty.ObjectVal(map[string]cty.Value{
							"key": cty.StringVal("p_zero_dbl"),
							"value": cty.TupleVal([]cty.Value{
								cty.ObjectVal(map[string]cty.Value{"double_value": cty.NumberFloatVal(0)}),
							}),
						}),
						cty.ObjectVal(map[string]cty.Value{
							"key": cty.StringVal("p_false_bool"),
							"value": cty.TupleVal([]cty.Value{
								cty.ObjectVal(map[string]cty.Value{"boolean_value": cty.BoolVal(false)}),
							}),
						}),
						cty.ObjectVal(map[string]cty.Value{
							"key": cty.StringVal("p_empty_sarr"),
							"value": cty.TupleVal([]cty.Value{
								cty.ObjectVal(map[string]cty.Value{
									"string_value": cty.NullVal(cty.String),
									"string_array": cty.TupleVal([]cty.Value{
										cty.ObjectVal(map[string]cty.Value{
											"string_values": cty.ListValEmpty(cty.String),
										}),
									}),
								}),
							}),
						}),
					}),
				}),
			}),
		})

		d := testIntegrationsIntegrationVersionResourceData(t, stateMap, rawCfg)
		// Replace API placeholder with an unrecognized string to prove raw config
		// disambiguation runs before placeholder matching.
		apiRes := makeAPIRes()
		apiParams := apiRes["taskConfigs"].([]interface{})[0].(map[string]interface{})["parameters"].(map[string]interface{})
		apiParams["p_empty_str"].(map[string]interface{})["value"] = map[string]interface{}{"stringValue": "Masked value of unknown type"}

		got, err := resourceIntegrationsIntegrationVersionDecoder(d, &transport_tpg.Config{}, apiRes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		params := got["taskConfigs"].([]interface{})[0].(map[string]interface{})["parameters"].([]interface{})
		byKey := make(map[string]interface{}, len(params))
		for _, raw := range params {
			pm := raw.(map[string]interface{})
			byKey[pm["key"].(string)] = pm["value"]
		}

		wantByKey := map[string]interface{}{
			"p_str":        map[string]interface{}{"stringValue": "top-secret"},
			"p_empty_str":  map[string]interface{}{"stringValue": ""},
			"p_zero_dbl":   map[string]interface{}{"doubleValue": float64(0)},
			"p_false_bool": map[string]interface{}{"booleanValue": false},
			"p_empty_sarr": map[string]interface{}{"stringValue": "Masked String Array of length 0."},
			"p_no_val":     nil,
		}
		for k, want := range wantByKey {
			if !reflect.DeepEqual(byKey[k], want) {
				t.Errorf("param %q value = %#v, want %#v", k, byKey[k], want)
			}
		}
	})

	t.Run("falls back to placeholder matching when raw config is unavailable", func(t *testing.T) {
		d := testIntegrationsIntegrationVersionResourceData(t, stateMap, cty.NilVal)
		got, err := resourceIntegrationsIntegrationVersionDecoder(d, &transport_tpg.Config{}, makeAPIRes())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		params := got["taskConfigs"].([]interface{})[0].(map[string]interface{})["parameters"].([]interface{})
		byKey := make(map[string]interface{}, len(params))
		for _, raw := range params {
			pm := raw.(map[string]interface{})
			byKey[pm["key"].(string)] = pm["value"]
		}

		wantByKey := map[string]interface{}{
			"p_str":        map[string]interface{}{"stringValue": "top-secret"},
			"p_empty_str":  map[string]interface{}{"stringValue": ""},
			"p_zero_dbl":   map[string]interface{}{"doubleValue": float64(0)},
			"p_false_bool": map[string]interface{}{"booleanValue": false},
			// Must NOT match "Masked String of length " and misclassify as stringValue: "".
			"p_empty_sarr": map[string]interface{}{"stringValue": "Masked String Array of length 0."},
			"p_no_val":     nil,
		}
		for k, want := range wantByKey {
			if !reflect.DeepEqual(byKey[k], want) {
				t.Errorf("param %q value = %#v, want %#v", k, byKey[k], want)
			}
		}
	})
}
