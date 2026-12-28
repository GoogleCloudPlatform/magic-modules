package alloydb_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/alloydb"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/servicenetworking"
)

func TestAccAlloydbUser_alloydbUserBuiltinWithPasswordWo(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"network_name":  servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "alloydb-1"),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckAlloydbUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccAlloydbUser_alloydbUserBuiltinWithPasswordWo(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("google_alloydb_user.user1", "password_wo"),
					resource.TestCheckResourceAttr("google_alloydb_user.user1", "password_wo_version", "1"),
				),
			},
			{
				ResourceName:            "google_alloydb_user.user1",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func testAccAlloydbUser_alloydbUserBuiltinWithPasswordWo(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_alloydb_instance" "default" {
  cluster       = google_alloydb_cluster.default.name
  instance_id   = "tf-test-alloydb-instance%{random_suffix}"
  instance_type = "PRIMARY"
}
resource "google_alloydb_cluster" "default" {
  cluster_id = "tf-test-alloydb-cluster%{random_suffix}"
  location   = "us-east1"
  network_config {
    network = data.google_compute_network.default.id
  }
  initial_user {
    password = "tf_test_cluster_secret%{random_suffix}"
  }
  deletion_protection = false
}
data "google_project" "project" {}
data "google_compute_network" "default" {
  name = "%{network_name}"
}
resource "google_alloydb_user" "user1" {
  cluster = google_alloydb_cluster.default.name
  user_id = "user1%{random_suffix}"
  user_type = "ALLOYDB_BUILT_IN"
  password_wo = "tf_test_user_secret%{random_suffix}"
  password_wo_version = 1
  database_roles = ["alloydbsuperuser"]
  depends_on = [google_alloydb_instance.default]
}`, context)
}

func TestAccAlloydbUser_alloydbUserBuiltinWithPasswordWo_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"network_name":  servicenetworking.BootstrapSharedServiceNetworkingConnection(t, "alloydb-1"),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckAlloydbUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccAlloydbUser_alloydbUserBuiltinWithPasswordWo(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("google_alloydb_user.user1", "password_wo"),
					resource.TestCheckResourceAttr("google_alloydb_user.user1", "password_wo_version", "1"),
				),
			},
			{
				Config: testAccAlloydbUser_alloydbUserBuiltinWithPasswordWo_update(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("google_alloydb_user.user1", "password_wo"),
					resource.TestCheckResourceAttr("google_alloydb_user.user1", "password_wo_version", "2"),
				),
			},
		},
	})
}

func testAccAlloydbUser_alloydbUserBuiltinWithPasswordWo_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_alloydb_instance" "default" {
  cluster       = google_alloydb_cluster.default.name
  instance_id   = "tf-test-alloydb-instance%{random_suffix}"
  instance_type = "PRIMARY"
}
resource "google_alloydb_cluster" "default" {
  cluster_id = "tf-test-alloydb-cluster%{random_suffix}"
  location   = "us-east1"
  network_config {
    network = data.google_compute_network.default.id
  }
  initial_user {
    password = "tf_test_cluster_secret%{random_suffix}"
  }
  deletion_protection = false
}
data "google_project" "project" {}
data "google_compute_network" "default" {
  name = "%{network_name}"
}
resource "google_alloydb_user" "user1" {
  cluster = google_alloydb_cluster.default.name
  user_id = "user1%{random_suffix}"
  user_type = "ALLOYDB_BUILT_IN"
  password_wo = "tf_test_user_updated_secret%{random_suffix}"
  password_wo_version = 2
  database_roles = ["alloydbsuperuser"]
  depends_on = [google_alloydb_instance.default]
}`, context)
}
