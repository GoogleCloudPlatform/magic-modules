package compute_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/compute"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccComputePublicDelegatedPrefix_withSubPrefix(t *testing.T) {
	t.Parallel()

	subPrefixResourceName := "google_compute_public_delegated_prefix.subprefix"
	parentProject := "tf-static-byoip"
	parentRegion := "us-central1"
	parentName := "tf-test-delegation-mode-sub-pdp"

	context := map[string]interface{}{
		"parent_pdp_id": "projects/tf-static-byoip/regions/us-central1/publicDelegatedPrefixes/tf-test-delegation-mode-sub-pdp",
		"project":       "tf-static-byoip",
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputePublicDelegatedPrefixDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputePublicDelegatedPrefix_computePublicDelegatedPrefixWithSubPrefixExample(context),
				Check: resource.ComposeTestCheckFunc(
					// First, a basic check that the sub-prefix was created
					resource.TestCheckResourceAttrSet(subPrefixResourceName, "id"),

					// Now, the custom check function
					testAccCheckParentHasSubPrefix(t, parentProject, parentRegion, parentName, subPrefixResourceName),
				),
			},
			{
				ResourceName:            "google_compute_public_delegated_prefix.subprefix",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"region"},
			},
		},
	})
}

func testAccComputePublicDelegatedPrefix_computePublicDelegatedPrefixWithSubPrefixExample(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_public_delegated_prefix" "subprefix" {
  name = "tf-test-sub-prefix-1%{random_suffix}"
  description = "A nested address"
  region = "us-central1"
  ip_cidr_range = "2600:1901:4500:2::/64"
  parent_prefix = "%{parent_pdp_id}"
  mode = "DELEGATION"
}
`, context)
}

func testAccCheckParentHasSubPrefix(t *testing.T, project, region, parentName, subPrefixResourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[subPrefixResourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", subPrefixResourceName)
		}
		newSubPrefixName := rs.Primary.Attributes["name"]

		config := acctest.GoogleProviderConfig(t)
		url := fmt.Sprintf("%sprojects/%s/regions/%s/publicDelegatedPrefixes/%s", transport_tpg.BaseUrl(compute.Product, config), project, region, parentName)
		parent, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "GET",
			Project:   project,
			RawURL:    url,
			UserAgent: config.UserAgent,
		})
		if err != nil {
			return err
		}

		subPrefixes, _ := parent["publicDelegatedSubPrefixs"].([]interface{})
		for _, rawSub := range subPrefixes {
			sub, ok := rawSub.(map[string]interface{})
			if !ok {
				continue
			}
			if sub["name"] == newSubPrefixName {
				return nil
			}
		}

		return fmt.Errorf("Sub-Prefix %q not found in parent %q's sub-prefix list", newSubPrefixName, parentName)
	}
}
