package cloudrunv2_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/cloudrunv2"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// testAccCloudRunV2PatchOutOfBand returns a PreConfig func that writes to a Cloud Run v2
// resource outside Terraform, the way an autoscaler or a deploy pipeline does.
func testAccCloudRunV2PatchOutOfBand(t *testing.T, collection, name, updateMask string, body map[string]interface{}) func() {
	return func() {
		config := acctest.GoogleProviderConfig(t)
		project := envvar.GetTestProjectFromEnv()
		url := fmt.Sprintf("%sprojects/%s/locations/us-central1/%s/%s?updateMask=%s", transport_tpg.BaseUrl(cloudrunv2.Product, config), project, collection, name, updateMask)
		res, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "PATCH",
			Project:   project,
			RawURL:    url,
			UserAgent: config.UserAgent,
			Body:      body,
		})
		if err != nil {
			t.Fatalf("out-of-band PATCH of %s: %s", name, err)
		}
		if err := cloudrunv2.CloudRunV2OperationWaitTime(config, res, project, "Out-of-band update", config.UserAgent, 10*time.Minute); err != nil {
			t.Fatalf("out-of-band PATCH of %s: %s", name, err)
		}
	}
}
