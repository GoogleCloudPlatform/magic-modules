package kms_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
)

func TestAccDataSourceGoogleKmsKeyRing_basic(t *testing.T) {
	bootstrapped := kms.BootstrapKMSKey(t)

	keyParts := strings.Split(bootstrapped.KeyRing.Name, "/")
	keyRingId := keyParts[len(keyParts)-1]

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataSourceGoogleKmsKeyRing_basic(keyRingId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr("data.google_kms_key_ring.kms_key_ring", "id", regexp.MustCompile(bootstrapped.KeyRing.Name)),
					resource.TestCheckResourceAttrSet("data.google_kms_key_ring.kms_key_ring", "create_time"),
				),
			},
		},
	})
}

func testAccDataSourceGoogleKmsKeyRing_basic(keyRingName string) string {
	return fmt.Sprintf(`
data "google_kms_key_ring" "kms_key_ring" {
  name     = "%s"
  location = "global"
}
`, keyRingName)
}
