package secretmanagerregional_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/secretmanagerregional"
	"github.com/hashicorp/terraform-provider-google/google/services/tags"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccSecretManagerRegionalRegionalSecret_expireTimeUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"timestamp_1":   "2114-11-30T00:00:00Z",
		"timestamp_2":   "2116-11-30T00:00:00Z",
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSecretManagerRegionalRegionalSecretDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretManagerRegionalSecret_withoutTtlAndExpireTime(context),
			},
			{
				ResourceName:            "google_secret_manager_regional_secret.regional-secret-with-expiration",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "secret_id", "terraform_labels"},
			},
			{
				Config: testAccSecretManagerRegionalSecret_expireTimeBasic(context),
			},
			{
				ResourceName:            "google_secret_manager_regional_secret.regional-secret-with-expiration",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "secret_id", "terraform_labels"},
			},
			{
				Config: testAccSecretManagerRegionalSecret_expireTimeUpdate(context),
			},
			{
				ResourceName:            "google_secret_manager_regional_secret.regional-secret-with-expiration",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "secret_id", "terraform_labels"},
			},
			{
				Config: testAccSecretManagerRegionalSecret_withoutTtlAndExpireTime(context),
			},
			{
				ResourceName:            "google_secret_manager_regional_secret.regional-secret-with-expiration",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "secret_id", "terraform_labels"},
			},
		},
	})
}

func TestAccSecretManagerRegionalRegionalSecret_deletionprotection(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSecretManagerRegionalRegionalSecretDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretManagerRegionalSecretDeletionProtectionL1(context),
			},
			{
				ResourceName:            "google_secret_manager_regional_secret.regional-secret-deletion-protection",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "secret_id", "terraform_labels", "deletion_protection"},
			},
			{
				Config:      testAccSecretManagerRegionalSecretDeletionProtectionL2(context),
				ExpectError: regexp.MustCompile("deletion_protection"),
			},
			{
				Config: testAccSecretManagerRegionalSecretDeletionProtectionFalse(context),
			},
		},
	})
}

func TestAccSecretManagerRegionalRegionalSecret_tags(t *testing.T) {
	t.Parallel()

	tagKey := tags.BootstrapSharedTestOrganizationTagKey(t, "secretmanager_regional_regionalsecret-tagkey", map[string]interface{}{})
	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"org":           envvar.GetTestOrgFromEnv(t),
		"tagKey":        tagKey,
		"tagValue":      tags.BootstrapSharedTestOrganizationTagValue(t, "secretmanager_regional_regionalsecret-tagvalue", tagKey),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSecretManagerRegionalRegionalSecretDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretManagerRegionalSecretTags(context),
			},
			{
				ResourceName:            "google_secret_manager_regional_secret.regional-secret-basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"annotations", "labels", "location", "secret_id", "terraform_labels", "deletion_protection", "tags"},
			},
			{
				Config: testAccSecretManagerRegionalSecretTagsDeletionProtection(context),
			},
		},
	})
}

func TestAccSecretManagerRegionalRegionalSecret_rotationWithoutTopicsError(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"timestamp":     "2114-11-30T00:00:00Z",
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSecretManagerRegionalRegionalSecretDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccSecretManagerRegionalSecret_rotationWithoutTopics(context),
				ExpectError: regexp.MustCompile("`topics` is required when `rotation` is configured unless `secret_type` is `CLOUD_SQL_DB_CREDENTIALS`"),
			},
			{
				Config:      testAccSecretManagerRegionalSecret_rotationWithoutTopicsAccessKey(context),
				ExpectError: regexp.MustCompile("`topics` is required when `rotation` is configured unless `secret_type` is `CLOUD_SQL_DB_CREDENTIALS`"),
			},
		},
	})
}

func testAccSecretManagerRegionalSecret_withoutTtlAndExpireTime(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-with-expiration" {
  secret_id = "tf-test-reg-secret%{random_suffix}"
  location = "us-central1"

  labels = {
    mylabel = "mykey"
  }

  annotations = {
    myannot = "myannotkey"
  }
}
`, context)
}

func testAccSecretManagerRegionalSecret_expireTimeBasic(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-with-expiration" {
  secret_id = "tf-test-reg-secret%{random_suffix}"
  location = "us-central1"

  labels = {
    mylabel = "mykey"
  }

  annotations = {
    myannot = "myannotkey"
  }

  expire_time = "%{timestamp_1}"
}
`, context)
}

func testAccSecretManagerRegionalSecret_expireTimeUpdate(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-with-expiration" {
  secret_id = "tf-test-reg-secret%{random_suffix}"
  location = "us-central1"

  labels = {
    mylabel = "mykey"
  }

  annotations = {
    myannot = "myannotkey"
  }

  expire_time = "%{timestamp_2}"
}
`, context)
}

func testAccSecretManagerRegionalSecretDeletionProtectionL1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-deletion-protection" {
  secret_id = "tf-test-reg-secret%{random_suffix}"
  location = "us-central1"
  deletion_protection = true
}
`, context)
}

func testAccSecretManagerRegionalSecretDeletionProtectionL2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-deletion-protection" {
  secret_id = "tf-test-reg-secret%{random_suffix}"
  location = "us-west2"
  deletion_protection = true
}
`, context)
}

func testAccSecretManagerRegionalSecretDeletionProtectionFalse(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-deletion-protection" {
  secret_id = "tf-test-reg-secret%{random_suffix}"
  location = "us-central1"
  deletion_protection = false
}
`, context)
}

func testAccSecretManagerRegionalSecretTags(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-basic" {
  secret_id = "tf-test-reg-secret-%{random_suffix}"
  location = "us-central1"
  tags = {
	"%{org}/%{tagKey}" = "%{tagValue}"
  }
}
`, context)
}

func testAccSecretManagerRegionalSecretTagsDeletionProtection(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-basic" {
  secret_id = "tf-test-reg-secret-%{random_suffix}"
  location = "us-central1"
  tags = {
	"%{org}/%{tagKey}" = "%{tagValue}"
  }
  deletion_protection = false  
}
`, context)
}

func testAccSecretManagerRegionalSecret_rotationWithoutTopics(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-rotation-no-topics" {
  secret_id = "tf-test-reg-secret-%{random_suffix}"
  location  = "us-central1"

  rotation {
    rotation_period    = "7200s"
    next_rotation_time = "%{timestamp}"
  }
}
`, context)
}

func testAccSecretManagerRegionalSecret_rotationWithoutTopicsAccessKey(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_secret_manager_regional_secret" "regional-secret-rotation-no-topics" {
  secret_id   = "tf-test-reg-secret-%{random_suffix}"
  location    = "us-central1"
  secret_type = "ACCESS_KEY"

  rotation {
    rotation_period    = "7200s"
    next_rotation_time = "%{timestamp}"
  }
}
`, context)
}
