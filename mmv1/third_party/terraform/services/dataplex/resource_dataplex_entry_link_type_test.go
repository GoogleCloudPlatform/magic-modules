package dataplex_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/dataplex"
)

func TestAccDataplexEntryLinkType_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDataplexEntryLinkTypeDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDataplexEntryLinkType_basicUpdate(context),
			},
			{
				ResourceName:            "google_dataplex_entry_link_type.test_entry_link_type",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"entry_link_type_id", "labels", "location", "terraform_labels"},
			},
			{
				Config: testAccDataplexEntryLinkType_update(context),
			},
			{
				ResourceName:            "google_dataplex_entry_link_type.test_entry_link_type",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"entry_link_type_id", "labels", "location", "terraform_labels"},
			},
		},
	})
}

func testAccDataplexEntryLinkType_basicUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataplex_entry_type" "source_et_1" {
  entry_type_id = "tf-test-src-et1%{random_suffix}"
  project       = "%{project_name}"
  location      = "us-central1"
}

resource "google_dataplex_entry_type" "target_et_1" {
  entry_type_id = "tf-test-tgt-et1%{random_suffix}"
  project       = "%{project_name}"
  location      = "us-central1"
}

resource "google_dataplex_entry_link_type" "test_entry_link_type" {
  entry_link_type_id = "tf-test-elt%{random_suffix}"
  project            = "%{project_name}"
  location           = "us-central1"

  display_name = "terraform entry link type"
  description  = "initial description"
  labels       = { "env" = "dev" }

  directed {
    source {
      allowed_types {
        names = [google_dataplex_entry_type.source_et_1.name]
      }
    }
    target {
      allowed_types {
        names = [google_dataplex_entry_type.target_et_1.name]
      }
    }
  }
}
`, context)
}

func testAccDataplexEntryLinkType_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_dataplex_entry_type" "source_et_1" {
  entry_type_id = "tf-test-src-et1%{random_suffix}"
  project       = "%{project_name}"
  location      = "us-central1"
}

resource "google_dataplex_entry_type" "source_et_2" {
  entry_type_id = "tf-test-src-et2%{random_suffix}"
  project       = "%{project_name}"
  location      = "us-central1"
}

resource "google_dataplex_entry_type" "target_et_1" {
  entry_type_id = "tf-test-tgt-et1%{random_suffix}"
  project       = "%{project_name}"
  location      = "us-central1"
}

resource "google_dataplex_entry_link_type" "test_entry_link_type" {
  entry_link_type_id = "tf-test-elt%{random_suffix}"
  project            = "%{project_name}"
  location           = "us-central1"

  display_name = "terraform entry link type updated"
  description  = "updated description"
  labels       = { "env" = "prod" }

  directed {
    source {
      allowed_types {
        names = [
          google_dataplex_entry_type.source_et_1.name,
          google_dataplex_entry_type.source_et_2.name,
        ]
      }
    }
    target {
      allowed_types {
        names = [google_dataplex_entry_type.target_et_1.name]
      }
    }
  }
}
`, context)
}
