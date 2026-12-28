package redis_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
)

func TestAccRedisClusterTokenAuthUser_basic(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckRedisClusterTokenAuthUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccRedisClusterTokenAuthUser_invalidUserId(context, "default"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`expected user_id to not match any of \[default\]`),
			},
			{
				Config: testAccRedisClusterTokenAuthUser_basic(context),
			},
			{
				ResourceName:      "google_redis_cluster_token_auth_user.user-basic",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccRedisClusterTokenAuthUser_basic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_redis_cluster" "cluster" {
  name                        = "tf-test-redis-cluster-%{random_suffix}"
  shard_count                 = 1
  region                      = "europe-west4"
  authorization_mode          = "AUTH_MODE_TOKEN_AUTH"
  deletion_protection_enabled = false
}

resource "google_redis_cluster_token_auth_user" "user-basic" {
  cluster                     = google_redis_cluster.cluster.name
  region                      = "europe-west4"
  user_id                     = "tf-test-user-%{random_suffix}"
}
`, context)
}

func testAccRedisClusterTokenAuthUser_invalidUserId(context map[string]interface{}, userId string) string {
	context["user_id"] = userId
	return acctest.Nprintf(`
resource "google_redis_cluster" "cluster" {
  name                        = "tf-test-redis-cluster-%{random_suffix}"
  shard_count                 = 1
  region                      = "europe-west4"
  authorization_mode          = "AUTH_MODE_TOKEN_AUTH"
  deletion_protection_enabled = false
}

resource "google_redis_cluster_token_auth_user" "user-invalid" {
  cluster                     = google_redis_cluster.cluster.name
  user_id                     = "%{user_id}"
}
`, context)
}
