package parametermanager_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/parametermanager"
)

func TestAccParameterManagerParameterVersion_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckParameterManagerParameterVersionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccParameterManagerParameterVersion_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-update", "data_crc32c", "1083866889"),
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-update", "checksum_source", "SERVER_GENERATED"),
				),
			},
			{
				ResourceName:            "google_parameter_manager_parameter_version.parameter-version-update",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parameter", "parameter_version_id"},
			},
			{
				Config: testAccParameterManagerParameterVersion_update(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-update", "data_crc32c", "1083866889"),
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-update", "checksum_source", "SERVER_GENERATED"),
				),
			},
			{
				ResourceName:      "google_parameter_manager_parameter_version.parameter-version-update",
				ImportState:       true,
				ImportStateVerify: true,
				// When disabled = true, the API omits the payload object on GET, so data_crc32c is not returned on import
				// (parameter_data is also omitted, and is matched by the "parameter" prefix ignore).
				ImportStateVerifyIgnore: []string{"parameter", "parameter_version_id", "data_crc32c"},
			},
			{
				Config: testAccParameterManagerParameterVersion_basic(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-update", "data_crc32c", "1083866889"),
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-update", "checksum_source", "SERVER_GENERATED"),
				),
			},
			{
				ResourceName:            "google_parameter_manager_parameter_version.parameter-version-update",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parameter", "parameter_version_id"},
			},
		},
	})
}

func TestAccParameterManagerParameterVersion_dataCrc32c(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckParameterManagerParameterVersionDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccParameterManagerParameterVersion_dataCrc32c(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-crc32c", "data_crc32c", "1083866889"),
					resource.TestCheckResourceAttr("google_parameter_manager_parameter_version.parameter-version-crc32c", "checksum_source", "USER_SPECIFIED"),
				),
			},
			{
				ResourceName:            "google_parameter_manager_parameter_version.parameter-version-crc32c",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parameter", "parameter_version_id"},
			},
		},
	})
}

func testAccParameterManagerParameterVersion_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_parameter_manager_parameter" "parameter-update" {
  parameter_id = "tf_test_parameter%{random_suffix}"
}

resource "google_parameter_manager_parameter_version" "parameter-version-update" {
  parameter = google_parameter_manager_parameter.parameter-update.id
  parameter_version_id = "tf_test_parameter_version%{random_suffix}"
  parameter_data = "parameter-version-data"
}
`, context)
}

func testAccParameterManagerParameterVersion_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_parameter_manager_parameter" "parameter-update" {
  parameter_id = "tf_test_parameter%{random_suffix}"
}

resource "google_parameter_manager_parameter_version" "parameter-version-update" {
  parameter = google_parameter_manager_parameter.parameter-update.id
  parameter_version_id = "tf_test_parameter_version%{random_suffix}"
  parameter_data = "parameter-version-data"
  disabled = true
}
`, context)
}

func testAccParameterManagerParameterVersion_dataCrc32c(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_parameter_manager_parameter" "parameter-crc32c" {
  parameter_id = "tf_test_parameter%{random_suffix}"
}

resource "google_parameter_manager_parameter_version" "parameter-version-crc32c" {
  parameter = google_parameter_manager_parameter.parameter-crc32c.id
  parameter_version_id = "tf_test_parameter_version%{random_suffix}"
  parameter_data = "parameter-version-data"
  data_crc32c = "1083866889"
}
`, context)
}
