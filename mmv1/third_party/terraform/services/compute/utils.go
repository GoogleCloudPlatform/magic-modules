package compute

import (
	"fmt"
	"strings"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func GetInterconnectAttachmentLink(config *transport_tpg.Config, project, region, ic, userAgent string) (string, error) {
	return getInterconnectAttachmentLink(config, project, region, ic, userAgent, "")
}

func getInterconnectAttachmentLink(config *transport_tpg.Config, project, region, ic, userAgent, apiVersion string) (string, error) {
	if !strings.Contains(ic, "/") {
		baseURL := transport_tpg.BaseUrl(Product, config)
		if apiVersion != "" {
			baseURL = transport_tpg.VersionedUrl(Product, config)
		}
		url := fmt.Sprintf("%sprojects/%s/regions/%s/interconnectAttachments/%s", baseURL, project, region, ic)
		icData, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:     config,
			Method:     "GET",
			Project:    project,
			RawURL:     url,
			UserAgent:  userAgent,
			ApiVersion: apiVersion,
		})
		if err != nil {
			return "", fmt.Errorf("Error reading interconnect attachment: %s", err)
		}
		selfLink, ok := icData["selfLink"].(string)
		if !ok {
			return "", fmt.Errorf("Error reading interconnect attachment: selfLink not found in response")
		}
		ic = selfLink
	}

	return ic, nil
}
