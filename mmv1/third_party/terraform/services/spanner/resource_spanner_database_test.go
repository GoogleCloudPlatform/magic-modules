package spanner_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/kms"
	"github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	_ "github.com/hashicorp/terraform-provider-google/google/services/spanner"
)

func TestAccSpannerDatabase_basic(t *testing.T) {
	t.Parallel()

	project := envvar.GetTestProjectFromEnv()
	rnd := acctest.RandString(t, 10)
	instanceName := fmt.Sprintf("tf-test-%s", rnd)
	databaseName := fmt.Sprintf("tfgen_%s", rnd)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSpannerDatabase_virtualUpdate(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "1h"), // default set by API
				),
			},
			{
				Config: testAccSpannerDatabase_basic(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "1h"), // default set by API
				),
			},
			{
				// Test import with default Terraform ID
				ResourceName:            "google_spanner_database.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
			{
				Config: testAccSpannerDatabase_basicUpdate(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "2d"),
				),
			},
			{
				// Test import with default Terraform ID
				ResourceName:            "google_spanner_database.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
			{
				ResourceName:            "google_spanner_database.basic",
				ImportStateId:           fmt.Sprintf("projects/%s/instances/%s/databases/%s", project, instanceName, databaseName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
			{
				ResourceName:            "google_spanner_database.basic",
				ImportStateId:           fmt.Sprintf("instances/%s/databases/%s", instanceName, databaseName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
			{
				ResourceName:            "google_spanner_database.basic",
				ImportStateId:           fmt.Sprintf("%s/%s", instanceName, databaseName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
		},
	})
}

func testAccSpannerDatabase_basic(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  ddl = [
	"CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
	"CREATE TABLE t2 (t2 INT64 NOT NULL,) PRIMARY KEY(t2)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_basicUpdate(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  version_retention_period = "2d" # increase from default 1h
  ddl = [
	"CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
	"CREATE TABLE t2 (t2 INT64 NOT NULL,) PRIMARY KEY(t2)",
	"CREATE TABLE t3 (t3 INT64 NOT NULL,) PRIMARY KEY(t3)",
	"CREATE TABLE t4 (t4 INT64 NOT NULL,) PRIMARY KEY(t4)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_virtualUpdate(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  ddl = [
	"CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
	"CREATE TABLE t2 (t2 INT64 NOT NULL,) PRIMARY KEY(t2)",
  ]
  deletion_protection = true
}
`, instanceName, instanceName, databaseName)
}

func TestAccSpannerDatabase_postgres(t *testing.T) {
	t.Parallel()

	rnd := acctest.RandString(t, 10)
	instanceName := fmt.Sprintf("tf-test-%s", rnd)
	databaseName := fmt.Sprintf("tfgen_%s", rnd)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSpannerDatabase_postgres(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic_spangres", "state"),
				),
			},
			{
				// Test import with default Terraform ID
				ResourceName:            "google_spanner_database.basic_spangres",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
			{
				Config: testAccSpannerDatabase_postgresUpdate(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic_spangres", "state"),
				),
			},
			{
				// Test import with default Terraform ID
				ResourceName:            "google_spanner_database.basic_spangres",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
		},
	})
}

func testAccSpannerDatabase_postgres(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic_spangres" {
  instance = google_spanner_instance.basic.name
  name     = "%s-spangres"
  database_dialect = "POSTGRESQL"
  // Confirm that DDL can be run at creation time for POSTGRESQL
  version_retention_period = "2h"
  ddl = [
     "CREATE TABLE t1 (t1 bigint NOT NULL PRIMARY KEY)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_postgresUpdate(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic_spangres" {
  instance = google_spanner_instance.basic.name
  name     = "%s-spangres"
  database_dialect = "POSTGRESQL"
  version_retention_period = "4d"
  ddl = [
     "CREATE TABLE t2 (t2 bigint NOT NULL PRIMARY KEY)",
     "CREATE TABLE t3 (t3 bigint NOT NULL PRIMARY KEY)",
     "CREATE TABLE t4 (t4 bigint NOT NULL PRIMARY KEY)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func TestAccSpannerDatabase_versionRetentionPeriod(t *testing.T) {
	t.Parallel()

	rnd := acctest.RandString(t, 10)
	instanceName := fmt.Sprintf("tf-test-%s", rnd)
	databaseName := fmt.Sprintf("tfgen_%s", rnd)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Test creating a database with `version_retention_period` set
				Config: testAccSpannerDatabase_versionRetentionPeriod(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "2h"),
				),
			},
			{
				// Test removing `version_retention_period` and setting retention period to a new value with a DDL statement in `ddl`
				Config: testAccSpannerDatabase_versionRetentionPeriodUpdate1(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "4h"),
				),
			},
			{
				// Test that adding `version_retention_period` controls retention time, regardless of any previous statements in `ddl`
				Config: testAccSpannerDatabase_versionRetentionPeriodUpdate2(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "2h"),
				),
			},
			{
				// Test that changing the retention value via DDL when `version_retention_period` is set:
				// - changes the value (from 2h to 8h)
				// - is unstable; non-empty plan afterwards due to conflict
				Config:             testAccSpannerDatabase_versionRetentionPeriodUpdate3(instanceName, databaseName),
				ExpectNonEmptyPlan: true, // is unstable
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "8h"),
				),
			},
			{
				// Test that when the above config is reapplied:
				// - changes the value (reverts to set value of `version_retention_period`, 2h)
				// - is stable; no further conflict
				Config:             testAccSpannerDatabase_versionRetentionPeriodUpdate3(instanceName, databaseName), // same as previous step
				ExpectNonEmptyPlan: false,                                                                            // is stable
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "version_retention_period", "2h"),
				),
			},
		},
	})
}

func testAccSpannerDatabase_versionRetentionPeriod(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  version_retention_period = "2h"
  ddl = [
     "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_versionRetentionPeriodUpdate1(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  // Change 1/2 : deleted version_retention_period argument
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
    "ALTER DATABASE %s SET OPTIONS (version_retention_period=\"4h\")",  // Change 2/2 : set retention with new DDL
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName, databaseName)
}

func testAccSpannerDatabase_versionRetentionPeriodUpdate2(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  version_retention_period = "2h" // Change : added version_retention_period argument
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
    "ALTER DATABASE %s SET OPTIONS (version_retention_period=\"4h\")",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName, databaseName)
}

func testAccSpannerDatabase_versionRetentionPeriodUpdate3(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  version_retention_period = "2h"
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
    "ALTER DATABASE %s SET OPTIONS (version_retention_period=\"4h\")",
    "ALTER DATABASE %s SET OPTIONS (version_retention_period=\"8h\")",  // Change : set retention with new DDL
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName, databaseName, databaseName)
}

func TestAccSpannerDatabase_defaultTimeZone(t *testing.T) {
	t.Parallel()

	rnd := acctest.RandString(t, 10)
	instanceName := fmt.Sprintf("tf-test-%s", rnd)
	databaseName := fmt.Sprintf("tfgen_%s", rnd)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Test creating a database with `default_time_zone` set
				Config: testAccSpannerDatabase_defaultTimeZone(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "default_time_zone", "UTC"),
				),
			},
			{
				// Test removing `default_time_zone` and setting default time zone to a new value with a DDL statement in `ddl`
				Config: testAccSpannerDatabase_defaultTimeZoneUpdate1(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "default_time_zone", "UTC"),
				),
			},
			{
				// Test that adding `default_time_zone`, regardless of any previous statements in `ddl`
				Config: testAccSpannerDatabase_defaultTimeZoneUpdate2(instanceName, databaseName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_spanner_database.basic", "state"),
					resource.TestCheckResourceAttr("google_spanner_database.basic", "default_time_zone", "Australia/Sydney"),
				),
			},
		},
	})
}

func testAccSpannerDatabase_defaultTimeZone(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  default_time_zone = "UTC"
  ddl = [
     "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_defaultTimeZoneUpdate1(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  default_time_zone = "UTC"
  // Change : remove the table.
  ddl = []
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_defaultTimeZoneUpdate2(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  default_time_zone = "Australia/Sydney" // Change : updated default_time_zone argument
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
  ]
  deletion_protection = false
}
`, instanceName, instanceName, databaseName)
}

func TestAccSpannerDatabase_enableDropProtection(t *testing.T) {
	t.Parallel()

	rnd := acctest.RandString(t, 10)
	instanceName := fmt.Sprintf("tf-test-%s", rnd)
	databaseName := fmt.Sprintf("tfgen_%s", rnd)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSpannerDatabase_enableDropProtection(instanceName, databaseName),
			},
			{
				ResourceName:            "google_spanner_database.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
			{
				Config: testAccSpannerDatabase_enableDropProtectionUpdate(instanceName, databaseName),
			},
			{
				ResourceName:            "google_spanner_database.basic",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
		},
	})
}

func testAccSpannerDatabase_enableDropProtection(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  enable_drop_protection = true
  deletion_protection = false
  ddl = [
     "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
  ]
}
`, instanceName, instanceName, databaseName)
}

func testAccSpannerDatabase_enableDropProtectionUpdate(instanceName, databaseName string) string {
	return fmt.Sprintf(`
resource "google_spanner_instance" "basic" {
  name         = "%s"
  config       = "regional-us-central1"
  display_name = "%s-display"
  num_nodes    = 1
}

resource "google_spanner_database" "basic" {
  instance = google_spanner_instance.basic.name
  name     = "%s"
  enable_drop_protection = false
  deletion_protection = false
  ddl = [
     "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
  ]
}
`, instanceName, instanceName, databaseName)
}

func TestAccSpannerDatabase_deletionProtection(t *testing.T) {
	t.Parallel()

	randomSuffix := acctest.RandString(t, 10)

	context := map[string]interface{}{
		"database_name": "tf-test-my-database" + randomSuffix,
		"instance_name": "tf-test-my-instance" + randomSuffix,
		"random_suffix": randomSuffix,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSpannerDatabase_deletionProtection(context),
			},
			{
				ResourceName:            "google_spanner_database.database",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "instance", "deletion_protection"},
			},
			{
				Config:      testAccSpannerDatabase_deletionProtection(context),
				Destroy:     true,
				ExpectError: regexp.MustCompile("deletion_protection"),
			},
			{
				Config: testAccSpannerDatabase_spannerDatabaseBasicExample(context),
			},
		},
	})
}

func testAccSpannerDatabase_deletionProtection(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name         = "%{instance_name}"
  display_name = "main-instance"
  config       = "regional-europe-west1"
  num_nodes    = 1
}

resource "google_spanner_database" "database" {
  instance = google_spanner_instance.main.name
  name     = "%{database_name}"
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
    "CREATE TABLE t2 (t2 INT64 NOT NULL,) PRIMARY KEY(t2)",
  ]
}
`, context)
}

func TestAccSpannerDatabase_cmek(t *testing.T) {
	t.Parallel()

	resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
		{
			Member: "serviceAccount:service-{project_number}@gcp-sa-spanner.iam.gserviceaccount.com",
			Role:   "roles/cloudkms.cryptoKeyEncrypterDecrypter",
		},
	})

	// Make the keys outside of Terraform so that a) the project isn't littered with a key from each run and b) so that VCR
	// can work.
	kmsKey := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "europe-west1", "tf-test-cmek-test-key-europe-west1")

	context := map[string]interface{}{
		"key_name":      kmsKey.CryptoKey.Name,
		"key_ring_name": kmsKey.KeyRing.Name,
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSpannerDatabase_cmek(context),
			},
			{
				ResourceName:            "google_spanner_database.database",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection", "encryption_config.0.kms_key_names"},
			},
		},
	})
}

func testAccSpannerDatabase_cmek(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name         = "tf-test-%{random_suffix}"
  display_name = "main-instance1"

  config           = "regional-europe-west1"
  processing_units = 200
}

resource "google_spanner_database" "database" {
  instance = google_spanner_instance.main.name
  name     = "tf-test-cmek-db%{random_suffix}"
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
    "CREATE TABLE t2 (t2 INT64 NOT NULL,) PRIMARY KEY(t2)",
  ]

  encryption_config {
    kms_key_name = "%{key_name}"
  }

  deletion_protection = false
}
`, context)
}

func TestAccSpannerDatabase_mrcmek(t *testing.T) {
	t.Parallel()

	kms1 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-central1", "tf-mr-cmek-test-key-us-central1")
	kms2 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-east1", "tf-mr-cmek-test-key-us-east1")
	kms3 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-east4", "tf-mr-cmek-test-key-us-east4")
	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
		"key_ring1":     kms1.KeyRing.Name,
		"key_name1":     kms1.CryptoKey.Name,
		"key_ring2":     kms2.KeyRing.Name,
		"key_name2":     kms2.CryptoKey.Name,
		"key_ring3":     kms3.KeyRing.Name,
		"key_name3":     kms3.CryptoKey.Name,
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSpannerDatabase_mrcmek(context),
			},
			{
				ResourceName:            "google_spanner_database.database",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ddl", "deletion_protection"},
			},
		},
	})
}

func testAccSpannerDatabase_mrcmek(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name         = "tf-test-%{random_suffix}"
  display_name = "Terraform test"

  config           = "nam3"
  processing_units = 200
}

resource "google_spanner_database" "database" {
  instance = google_spanner_instance.main.name
  name     = "tf-test-mrcmek-db%{random_suffix}"
  ddl = [
    "CREATE TABLE t1 (t1 INT64 NOT NULL,) PRIMARY KEY(t1)",
    "CREATE TABLE t2 (t2 INT64 NOT NULL,) PRIMARY KEY(t2)",
  ]

  encryption_config {
    kms_key_names = [
      "%{key_name1}",
      "%{key_name2}",
      "%{key_name3}",
    ]
  }

  deletion_protection = false
}
`, context)
}

func TestAccSpannerDatabase_cmekReencryption(t *testing.T) {
	t.Parallel()

	// Grant the Spanner service account KMS permissions for the test project
	resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
		{
			Member: "serviceAccount:service-{project_number}@gcp-sa-spanner.iam.gserviceaccount.com",
			Role:   "roles/cloudkms.cryptoKeyEncrypterDecrypter",
		},
	})

	// Bootstrap two separate KMS keys in us-west2 (enabled globally in Spanner Wave 1) to test
	// GMEK -> CMEK, CMEK -> CMEK, and CMEK -> GMEK. Use three separate databases on one instance
	// so each database performs at most one encryption transition without overlapping with
	// background data re-encryption.
	kmsKey1 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-west2", "tf-test-cmek-reenc-key1-us-west2")
	kmsKey2 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-west2", "tf-test-cmek-reenc-key2-us-west2")

	context := map[string]interface{}{
		"key_name_1":    kmsKey1.CryptoKey.Name,
		"key_name_2":    kmsKey2.CryptoKey.Name,
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			// Step 1: Provision one GMEK database and two CMEK (Key 1) databases
			{
				Config: testAccSpannerDatabase_cmekReencryption_step1(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("google_spanner_database.gmek_to_cmek", "encryption_config.0.kms_key_name"),
					resource.TestCheckResourceAttr("google_spanner_database.cmek_to_cmek", "encryption_config.0.kms_key_name", kmsKey1.CryptoKey.Name),
					resource.TestCheckResourceAttr("google_spanner_database.cmek_to_gmek", "encryption_config.0.kms_key_name", kmsKey1.CryptoKey.Name),
				),
			},
			{
				ResourceName:            "google_spanner_database.gmek_to_cmek",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection"},
			},
			{
				ResourceName:            "google_spanner_database.cmek_to_cmek",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection", "encryption_config.0.kms_key_names"},
			},
			{
				ResourceName:            "google_spanner_database.cmek_to_gmek",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection", "encryption_config.0.kms_key_names"},
			},
			// Step 2: Update all three databases in place (GMEK -> CMEK, CMEK -> CMEK, CMEK -> GMEK)
			{
				Config: testAccSpannerDatabase_cmekReencryption_step2(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_spanner_database.gmek_to_cmek", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("google_spanner_database.cmek_to_cmek", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("google_spanner_database.cmek_to_gmek", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_spanner_database.gmek_to_cmek", "encryption_config.0.kms_key_name", kmsKey1.CryptoKey.Name),
					resource.TestCheckResourceAttr("google_spanner_database.cmek_to_cmek", "encryption_config.0.kms_key_name", kmsKey2.CryptoKey.Name),
					resource.TestCheckNoResourceAttr("google_spanner_database.cmek_to_gmek", "encryption_config.0.kms_key_name"),
				),
			},
			{
				ResourceName:            "google_spanner_database.gmek_to_cmek",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection", "encryption_config.0.kms_key_names"},
			},
			{
				ResourceName:            "google_spanner_database.cmek_to_cmek",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection", "encryption_config.0.kms_key_names"},
			},
			{
				ResourceName:            "google_spanner_database.cmek_to_gmek",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection"},
			},
		},
	})
}

func testAccSpannerDatabase_cmekReencryption_step1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name             = "tf-test-%{random_suffix}"
  display_name     = "Terraform test"
  config           = "regional-us-west2"
  processing_units = 200
}

resource "google_spanner_database" "gmek_to_cmek" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-gc-%{random_suffix}"
  deletion_protection = false
}

resource "google_spanner_database" "cmek_to_cmek" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-cc-%{random_suffix}"
  deletion_protection = false

  encryption_config {
    kms_key_name = "%{key_name_1}"
  }
}

resource "google_spanner_database" "cmek_to_gmek" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-cg-%{random_suffix}"
  deletion_protection = false

  encryption_config {
    kms_key_name = "%{key_name_1}"
  }
}
`, context)
}

func testAccSpannerDatabase_cmekReencryption_step2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name             = "tf-test-%{random_suffix}"
  display_name     = "Terraform test"
  config           = "regional-us-west2"
  processing_units = 200
}

resource "google_spanner_database" "gmek_to_cmek" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-gc-%{random_suffix}"
  deletion_protection = false

  encryption_config {
    kms_key_name = "%{key_name_1}"
  }
}

resource "google_spanner_database" "cmek_to_cmek" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-cc-%{random_suffix}"
  deletion_protection = false

  encryption_config {
    kms_key_name = "%{key_name_2}"
  }
}

resource "google_spanner_database" "cmek_to_gmek" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-cg-%{random_suffix}"
  deletion_protection = false
}
`, context)
}

func TestAccSpannerDatabase_mrcmekReencryption(t *testing.T) {
	acctest.SkipTestUntil(t, "2027-01-15") // Waiting for Spanner CMEK re-encryption multi-region nam3 rollout (b/585605076)
	t.Parallel()

	// Grant the Spanner service account KMS permissions
	resourcemanager.BootstrapIamMembers(t, []resourcemanager.IamMember{
		{
			Member: "serviceAccount:service-{project_number}@gcp-sa-spanner.iam.gserviceaccount.com",
			Role:   "roles/cloudkms.cryptoKeyEncrypterDecrypter",
		},
	})

	// Bootstrap keys covering all 3 regions of nam3 (us-central1, us-east1, us-east4),
	// plus a fourth key in us-east4 to test rotating a regional key in place.
	kmsKey1 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-central1", "tf-test-mr-cmek-reenc-key1")
	kmsKey2 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-east1", "tf-test-mr-cmek-reenc-key2")
	kmsKey3 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-east4", "tf-test-mr-cmek-reenc-key3")
	kmsKey4 := kms.BootstrapKMSKeyWithPurposeInLocationAndName(t, "ENCRYPT_DECRYPT", "us-east4", "tf-test-mr-cmek-reenc-key4")

	context := map[string]interface{}{
		"key_name_1":    kmsKey1.CryptoKey.Name,
		"key_name_2":    kmsKey2.CryptoKey.Name,
		"key_name_3":    kmsKey3.CryptoKey.Name,
		"key_name_4":    kmsKey4.CryptoKey.Name,
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckSpannerDatabaseDestroyProducer(t),
		Steps: []resource.TestStep{
			// Step 1: Provision with MR-CMEK (Keys 1, 2, & 3 covering nam3)
			{
				Config: testAccSpannerDatabase_mrcmekReencryption_1(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.#", "3"),
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.0", kmsKey1.CryptoKey.Name),
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.1", kmsKey2.CryptoKey.Name),
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.2", kmsKey3.CryptoKey.Name),
				),
			},
			{
				ResourceName:            "google_spanner_database.database",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection"},
			},
			// Step 2: Update MR-CMEK keys in place (Keep Keys 1 & 2, Rotate Key 3 -> Key 4 in us-east4)
			{
				Config: testAccSpannerDatabase_mrcmekReencryption_2(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_spanner_database.database", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.#", "3"),
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.0", kmsKey1.CryptoKey.Name),
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.1", kmsKey2.CryptoKey.Name),
					resource.TestCheckResourceAttr("google_spanner_database.database", "encryption_config.0.kms_key_names.2", kmsKey4.CryptoKey.Name),
				),
			},
			{
				ResourceName:            "google_spanner_database.database",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_protection"},
			},
		},
	})
}

func testAccSpannerDatabase_mrcmekReencryption_1(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name             = "tf-test-%{random_suffix}"
  display_name     = "Terraform test"
  config           = "nam3"
  processing_units = 200
}

resource "google_spanner_database" "database" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-cmek-db%{random_suffix}"
  deletion_protection = false

  encryption_config {
    kms_key_names = [
      "%{key_name_1}",
      "%{key_name_2}",
      "%{key_name_3}",
    ]
  }
}
`, context)
}

func testAccSpannerDatabase_mrcmekReencryption_2(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_spanner_instance" "main" {
  name             = "tf-test-%{random_suffix}"
  display_name     = "Terraform test"
  config           = "nam3"
  processing_units = 200
}

resource "google_spanner_database" "database" {
  instance            = google_spanner_instance.main.name
  name                = "tf-test-cmek-db%{random_suffix}"
  deletion_protection = false

  encryption_config {
    kms_key_names = [
      "%{key_name_1}",
      "%{key_name_2}",
      "%{key_name_4}",
    ]
  }
}
`, context)
}
