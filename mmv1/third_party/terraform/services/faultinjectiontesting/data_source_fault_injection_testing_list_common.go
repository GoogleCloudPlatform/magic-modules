package faultinjectiontesting

import (
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func faultInjectionTestingListResourceElemSchema(resourceKind string) *schema.Resource {
	return &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: fmt.Sprintf("Unique identifier for this %s record.", resourceKind),
			},
			"display_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: fmt.Sprintf("A human-readable name for the %s record.", resourceKind),
			},
			"affected_resource_uri": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The full unique address (URI) of the Google Cloud resource.`,
			},
			"cloud_console_path": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `A direct link to view this specific resource in the Google Cloud Console.`,
			},
			"state": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `The current state of this resource.`,
			},
			"state_message": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: `A plain-language explanation of the current status for this resource.`,
			},
			"error": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: `Details of any error that occurred for this resource.`,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"code": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: `The status code, which should be an enum value of google.rpc.Code.`,
						},
						"message": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: `A developer-facing error message, which should be in English.`,
						},
						"details": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: `A list of messages that carry the error details.`,
							Elem: &schema.Schema{
								Type: schema.TypeMap,
								Elem: &schema.Schema{Type: schema.TypeString},
							},
						},
					},
				},
			},
		},
	}
}

func flattenFaultInjectionTestingListResources(v []interface{}) []interface{} {
	transformed := make([]interface{}, 0, len(v))
	for _, raw := range v {
		original, ok := raw.(map[string]interface{})
		if !ok || len(original) < 1 {
			continue
		}
		transformed = append(transformed, map[string]interface{}{
			"name":                  original["name"],
			"display_name":          original["displayName"],
			"affected_resource_uri": original["affectedResourceUri"],
			"cloud_console_path":    original["cloudConsolePath"],
			"state":                 original["state"],
			"state_message":         original["stateMessage"],
			"error":                 flattenFaultInjectionTestingStatusError(original["error"]),
		})
	}
	return transformed
}

func flattenFaultInjectionTestingStatusError(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	original, ok := v.(map[string]interface{})
	if !ok || len(original) == 0 {
		return nil
	}
	transformed := make(map[string]interface{})
	switch code := original["code"].(type) {
	case float64:
		transformed["code"] = int(code)
	case int:
		transformed["code"] = code
	case int64:
		transformed["code"] = int(code)
	case json.Number:
		if n, err := code.Int64(); err == nil {
			transformed["code"] = int(n)
		}
	}
	if msg, ok := original["message"].(string); ok {
		transformed["message"] = msg
	}
	if detailsRaw, ok := original["details"].([]interface{}); ok && len(detailsRaw) > 0 {
		details := make([]interface{}, 0, len(detailsRaw))
		for _, item := range detailsRaw {
			if m, ok := item.(map[string]interface{}); ok && len(m) > 0 {
				strMap := make(map[string]string, len(m))
				for k, val := range m {
					if s, ok := val.(string); ok {
						strMap[k] = s
					} else if b, err := json.Marshal(val); err == nil {
						strMap[k] = string(b)
					} else {
						strMap[k] = fmt.Sprintf("%v", val)
					}
				}
				details = append(details, strMap)
			}
		}
		if len(details) > 0 {
			transformed["details"] = details
		}
	}
	if len(transformed) == 0 {
		return nil
	}
	return []interface{}{transformed}
}
