package compute_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"
)

func TestAccComputeInterconnect_computeInterconnectMacsecTest(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeInterconnectDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeInterconnect_computeInterconnectCreate(context),
				// The google_compute_interconnects data source is checked on this interconnect, so its test adds no interconnect of its own to a test location.
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.google_compute_interconnects.all", "id", "projects/"+envvar.GetTestProjectFromEnv()+"/global/interconnects"),
					resource.TestCheckResourceAttrPair("data.google_compute_interconnects.all", "project", "google_compute_interconnect.example-interconnect", "project"),
					// The shared test project holds other interconnects, so there is no count check and the list must hold this one.
					resource.TestCheckTypeSetElemNestedAttrs("data.google_compute_interconnects.all", "interconnects.*", map[string]string{
						"name":                 "tf-test-example-interconnect" + context["random_suffix"].(string),
						"description":          "example description",
						"link_type":            "LINK_TYPE_ETHERNET_100G_LR",
						"requested_link_count": "1",
						"admin_enabled":        "true",
						"customer_name":        "internal_customer",
						"noc_contact_email":    "user@example.com",
						"labels.mykey":         "myvalue",
					}),
					resource.TestCheckTypeSetElemAttrPair("data.google_compute_interconnects.all", "interconnects.*.id", "google_compute_interconnect.example-interconnect", "id"),
					// The API can answer IT_PRIVATE where the configuration says DEDICATED, so the type is compared with the resource.
					resource.TestCheckTypeSetElemAttrPair("data.google_compute_interconnects.all", "interconnects.*.interconnect_type", "google_compute_interconnect.example-interconnect", "interconnect_type"),
					resource.TestCheckTypeSetElemAttrPair("data.google_compute_interconnects.all", "interconnects.*.creation_timestamp", "google_compute_interconnect.example-interconnect", "creation_timestamp"),
				),
			},
			{
				ResourceName:            "google_compute_interconnect.example-interconnect",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "location", "terraform_labels"},
			},
			{
				Config: testAccComputeInterconnect_computeInterconnectEnableMacsec(context),
			},
			{
				ResourceName:            "google_compute_interconnect.example-interconnect",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "location", "terraform_labels"},
			},
			{
				Config:      testAccComputeInterconnect_computeInterconnectChangeLocation(context),
				ExpectError: regexp.MustCompile("The location field must match the effectiveLocation field on patch"),
			},
		},
	})
}

func testAccComputeInterconnect_computeInterconnectCreate(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_interconnect" "example-interconnect" {
  name                 = "tf-test-example-interconnect%{random_suffix}"
  customer_name        = "internal_customer" # Special customer only available for Google testing.
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_100G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/${data.google_project.project.project_id}/global/interconnectLocations/z2z-us-east4-zone1-lciadl-z" # Special location only available for Google testing.
  requested_link_count = 1
  admin_enabled        = true
  description          = "example description"
  macsec_enabled       = false
  noc_contact_email    = "user@example.com"
  requested_features   = ["IF_MACSEC"]
  labels = {
    mykey = "myvalue"
  }
}

data "google_compute_interconnects" "all" {
  project = google_compute_interconnect.example-interconnect.project
}
`, context)
}

func testAccComputeInterconnect_computeInterconnectEnableMacsec(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_interconnect" "example-interconnect" {
  name                 = "tf-test-example-interconnect%{random_suffix}"
  customer_name        = "internal_customer" # Special customer only available for Google testing.
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_100G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/${data.google_project.project.project_id}/global/interconnectLocations/z2z-us-east4-zone1-lciadl-z" # Special location only available for Google testing.
  requested_link_count = 1
  admin_enabled        = true
  description          = "example description"
  macsec_enabled       = true
  noc_contact_email    = "user@example.com"
  requested_features   = ["IF_MACSEC"]
  macsec {
    pre_shared_keys {
      name = "test-key"
      start_time = "2023-07-01T21:00:01.000Z"
    }
    fail_open = true
  }
  labels = {
    mykey = "newvalue"
  }
}
`, context)
}

func TestAccComputeInterconnect_resourceManagerTags(t *testing.T) {
	t.Parallel()
	org := envvar.GetTestOrgFromEnv(t)

	tagKeyResult := tags.BootstrapSharedTestTagKeyDetails(t, "crm-interconnects-tagkey", "organizations/"+org, make(map[string]interface{}))
	sharedTagkey, _ := tagKeyResult["shared_tag_key"]
	tagValueResult := tags.BootstrapSharedTestTagValueDetails(t, "crm-interconnects-tagvalue", sharedTagkey, org)

	context := map[string]interface{}{
		"tag_key_id":    tagKeyResult["name"],
		"tag_value_id":  tagValueResult["name"],
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeInterconnectDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeInterconnect_computeInterconnectParams(context),
			},
			{
				ResourceName:            "google_compute_interconnect.example-interconnect",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "location", "terraform_labels", "params"},
			},
		},
	})
}

func testAccComputeInterconnect_computeInterconnectParams(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_interconnect" "example-interconnect" {
  name                 = "tf-test-example-interconnect%{random_suffix}"
  customer_name        = "internal_customer" # Special customer only available for Google testing.
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_100G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/${data.google_project.project.name}/global/interconnectLocations/z2z-us-west2-zone2-nclaxw-a" # Special location only available for Google testing.
  requested_link_count = 1
  admin_enabled        = true
  description          = "example description"
  macsec_enabled       = false
  noc_contact_email    = "user@example.com"
  requested_features   = ["IF_MACSEC"]
  labels = {
    mykey = "myvalue"
  }
  params {
    resource_manager_tags = {
      "%{tag_key_id}" = "%{tag_value_id}"
    }
  }
}
`, context)
}

func testAccComputeInterconnect_computeInterconnectChangeLocation(context map[string]interface{}) string {
	return acctest.Nprintf(`
data "google_project" "project" {}

resource "google_compute_interconnect" "example-interconnect" {
  name                 = "tf-test-example-interconnect%{random_suffix}"
  customer_name        = "internal_customer" # Special customer only available for Google testing.
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_100G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/${data.google_project.project.project_id}/global/interconnectLocations/z2z-us-east4-zone1-lciadl-a" # Changed to lciadl-a
  requested_link_count = 1
  admin_enabled        = true
  description          = "example description"
  macsec_enabled       = true
  noc_contact_email    = "user@example.com"
  requested_features   = ["IF_MACSEC"]
}
`, context)
}
