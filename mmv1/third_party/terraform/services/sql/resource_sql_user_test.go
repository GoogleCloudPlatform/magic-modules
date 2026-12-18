package sql_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"
	"github.com/hashicorp/terraform-provider-google/google/services/sql"
)

func TestAccSqlUser_mysql(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_mysql(instance, "password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user2"),
				),
			},
			{
				// Update password
				Config: testGoogleSqlUser_mysql(instance, "new_password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user2"),
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user3"),
				),
			},
			{
				ResourceName:            "google_sql_user.user2",
				ImportStateId:           fmt.Sprintf("%s/%s/gmail.com/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
			{
				ResourceName:            "google_sql_user.user3",
				ImportStateId:           fmt.Sprintf("%s/%s/10.0.0.0/24/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_password_wo(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_password_wo(instance, "password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
				),
			},
			{
				// Update password
				Config: testGoogleSqlUser_new_password_wo(instance, "new_password"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_sql_user.user1", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
				),
			},
			{
				ResourceName:            "google_sql_user.user1",
				ImportStateId:           fmt.Sprintf("%s/%s/gmail.com/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_iamUser(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_iamUser(instance),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
				),
			},
			{
				ResourceName:      "google_sql_user.user1",
				ImportStateId:     fmt.Sprintf("%s/%s/%%/%s@%s.iam.gserviceaccount.com", envvar.GetTestProjectFromEnv(), instance, instance, envvar.GetTestProjectFromEnv()),
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSqlUser_iamGroupUser(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_iamGroupUser("iam-group-auth-test-group@google.com", instance),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
					resource.TestCheckResourceAttr("google_sql_user.user", "iam_status", "ACTIVE"),
				),
			},
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/iam-group-auth-test-group@google.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_iamGroupUser_capitalizedHostName(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_iamGroupUser("iam-group-auth-test-group@GOOGLE.com", instance),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/iam-group-auth-test-group@google.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_postgres_iamGroupUser(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {},
		},
		CheckDestroy: testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgres_iamGroupUser("iam-group-auth-test-group@google.com", instance),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/iam-group-auth-test-group@google.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_postgres(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgres(instance, "password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				// Update password
				Config: testGoogleSqlUser_postgres(instance, "new_password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_postgresIAM(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	const iamUser = "admin@hashicorptest.com"
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {},
		},
		CheckDestroy: testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgresIAM(instance, iamUser),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/%s", envvar.GetTestProjectFromEnv(), instance, iamUser),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_postgresAbandon(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	userName := "admin"
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgresAbandon(instance, userName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "deletion_policy"},
			},
			{
				// Abandon user
				Config: testGoogleSqlUser_postgresNoUser(instance),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExistsWithName(t, instance, userName),
				),
			},
		},
	})
}

func testAccCheckGoogleSqlUserExists(t *testing.T, n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Resource not found: %s", n)
		}

		name := rs.Primary.Attributes["name"]
		instance := rs.Primary.Attributes["instance"]
		host := rs.Primary.Attributes["host"]
		databaseInstance, err := sql.NewClient(config, config.UserAgent).Instances.Get(config.Project, instance).Do()
		if err != nil {
			return err
		}
		users, err := sql.NewClient(config, config.UserAgent).Users.List(config.Project,
			instance).Do()

		if err != nil {
			return err
		}

		for _, user := range users.Items {
			username := name
			if user.Type == "CLOUD_IAM_GROUP" && strings.Contains(databaseInstance.DatabaseVersion, "MYSQL") {
				splitName := strings.SplitN(name, "@", 2)
				if len(splitName) == 2 {
					groupUsername := splitName[0]
					groupHostname := splitName[1]
					username = groupUsername + "@" + strings.ToLower(groupHostname)
				}
			}
			if user.Name == username && user.Host == host {
				return nil
			}
		}

		return fmt.Errorf("Not found: %s: %s", n, err)
	}
}

func testAccCheckGoogleSqlUserPasswordPolicy(t *testing.T, n string, wantAllowedFailedAttempts int64, wantEnablePasswordVerification bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Resource not found: %s", n)
		}

		name := rs.Primary.Attributes["name"]
		instance := rs.Primary.Attributes["instance"]
		host := rs.Primary.Attributes["host"]

		users, err := sql.NewClient(config, config.UserAgent).Users.List(config.Project, instance).Do()
		if err != nil {
			return err
		}

		for _, user := range users.Items {
			if user.Name != name || user.Host != host {
				continue
			}
			if user.PasswordPolicy == nil {
				return fmt.Errorf("user %s: password_policy not set on API", n)
			}
			if got := user.PasswordPolicy.AllowedFailedAttempts; got != wantAllowedFailedAttempts {
				return fmt.Errorf("user %s: allowed_failed_attempts = %d, want %d", n, got, wantAllowedFailedAttempts)
			}
			if got := user.PasswordPolicy.EnablePasswordVerification; got != wantEnablePasswordVerification {
				return fmt.Errorf("user %s: enable_password_verification = %t, want %t", n, got, wantEnablePasswordVerification)
			}
			return nil
		}

		return fmt.Errorf("user %s (%s@%s) not found in instance %s", n, name, host, instance)
	}
}

func testAccCheckGoogleSqlUserPasswordPolicyAttempts(t *testing.T, n string, wantAllowedFailedAttempts int64, wantEnableFailedAttemptsCheck bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Resource not found: %s", n)
		}

		name := rs.Primary.Attributes["name"]
		instance := rs.Primary.Attributes["instance"]

		users, err := sql.NewClient(config, config.UserAgent).Users.List(config.Project, instance).Do()
		if err != nil {
			return err
		}

		for _, user := range users.Items {
			if user.Name != name {
				continue
			}
			if user.PasswordPolicy == nil {
				return fmt.Errorf("user %s: password_policy not set on API", n)
			}
			if got := user.PasswordPolicy.AllowedFailedAttempts; got != wantAllowedFailedAttempts {
				return fmt.Errorf("user %s: allowed_failed_attempts = %d, want %d", n, got, wantAllowedFailedAttempts)
			}
			if got := user.PasswordPolicy.EnableFailedAttemptsCheck; got != wantEnableFailedAttemptsCheck {
				return fmt.Errorf("user %s: enable_failed_attempts_check = %t, want %t", n, got, wantEnableFailedAttemptsCheck)
			}
			return nil
		}

		return fmt.Errorf("user %s (%s) not found in instance %s", n, name, instance)
	}
}

func testAccCheckGoogleSqlUserExistsWithName(t *testing.T, instance, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)

		users, err := sql.NewClient(config, config.UserAgent).Users.List(config.Project,
			instance).Do()

		if err != nil {
			return err
		}

		for _, user := range users.Items {
			if user.Name == name {
				return nil
			}
		}

		return fmt.Errorf("Not found: User: %s in instance: %s: %s", name, instance, err)
	}
}

func testAccSqlUserDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			config := acctest.GoogleProviderConfig(t)
			if rs.Type != "google_sql_database" {
				continue
			}

			name := rs.Primary.Attributes["name"]
			instance := rs.Primary.Attributes["instance"]
			host := rs.Primary.Attributes["host"]
			users, err := sql.NewClient(config, config.UserAgent).Users.List(config.Project,
				instance).Do()

			if users == nil {
				return nil
			}

			for _, user := range users.Items {
				if user.Name == name && user.Host == host {
					return fmt.Errorf("User still %s exists %s", name, err)
				}
			}

			return nil
		}

		return nil
	}
}

func TestAccSqlUser_mysqlPasswordPolicy(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-i%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_mysqlPasswordPolicy(instance, "password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user2"),
				),
			},
			{
				// Update password
				Config: testGoogleSqlUser_mysqlPasswordPolicy(instance, "new_password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user2"),
				),
			},
			{
				ResourceName:            "google_sql_user.user2",
				ImportStateId:           fmt.Sprintf("%s/%s/gmail.com/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_mysqlPasswordPolicyUpdate(t *testing.T) {
	// Verifies that changes to password_policy are actually sent on update.
	// A pure state check is insufficient (state is populated from config), so
	// the applied values are verified against the Cloud SQL API.
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-i%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_mysqlPasswordPolicyUpdate(instance, "password", 6, "2592000s", true, true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.allowed_failed_attempts", "6"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.enable_password_verification", "true"),
					testAccCheckGoogleSqlUserPasswordPolicy(t, "google_sql_user.user1", 6, true),
				),
			},
			{
				Config: testGoogleSqlUser_mysqlPasswordPolicyUpdate(instance, "password", 3, "1209600s", true, false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.allowed_failed_attempts", "3"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.enable_password_verification", "false"),
					testAccCheckGoogleSqlUserPasswordPolicy(t, "google_sql_user.user1", 3, false),
				),
			},
			{
				ResourceName:            "google_sql_user.user1",
				ImportStateId:           fmt.Sprintf("%s/%s/google.com/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_postgresPasswordPolicyUpdate(t *testing.T) {
	// Verifies that changes to password_policy are actually sent on update for
	// a POSTGRES_18 instance. A pure state check is insufficient (state is
	// populated from config), so the applied values are verified against the
	// Cloud SQL API.
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-i%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgresPasswordPolicyUpdate(instance, "password", 6, "2592000s", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.allowed_failed_attempts", "6"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.enable_failed_attempts_check", "true"),
					testAccCheckGoogleSqlUserPasswordPolicyAttempts(t, "google_sql_user.user1", 6, true),
				),
			},
			{
				Config: testGoogleSqlUser_postgresPasswordPolicyUpdate(instance, "password", 3, "1209600s", true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.allowed_failed_attempts", "3"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.enable_failed_attempts_check", "true"),
					testAccCheckGoogleSqlUserPasswordPolicyAttempts(t, "google_sql_user.user1", 3, true),
				),
			},
			{
				Config: testGoogleSqlUser_postgresPasswordPolicyUpdate(instance, "password", 0, "1209600s", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user1"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.allowed_failed_attempts", "0"),
					resource.TestCheckResourceAttr("google_sql_user.user1", "password_policy.0.enable_failed_attempts_check", "false"),
					testAccCheckGoogleSqlUserPasswordPolicyAttempts(t, "google_sql_user.user1", 0, false),
				),
			},
			{
				ResourceName:            "google_sql_user.user1",
				ImportStateId:           fmt.Sprintf("%s/%s/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestAccSqlUser_instanceWithActivationPolicy(t *testing.T) {
	// Multiple fine-grained resources
	acctest.SkipIfVcr(t)
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_instanceWithActivationPolicy(instance, "ALWAYS"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			// Step 2: Update activation_policy to NEVER
			{
				Config: testGoogleSqlUser_instanceWithActivationPolicy(instance, "NEVER"),
			},
			// Step 3: Refresh with instance stopped — identity attributes must still be set
			{
				Config: testGoogleSqlUser_instanceWithActivationPolicy(instance, "NEVER"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_sql_user.user", "project"),
					resource.TestCheckResourceAttr("google_sql_user.user", "instance", instance),
					resource.TestCheckResourceAttr("google_sql_user.user", "name", "admin"),
				),
			},
			// Step 3a: ImportState with instance stopped — verifies identity survives a round-trip
			{
				ResourceName:            "google_sql_user.user",
				ImportStateId:           fmt.Sprintf("%s/%s/admin", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "deletion_policy"},
			},
			// Step 4: Update activation_policy to ALWAYS so that post-test destroy code is able to delete the google_sql_user resource
			{
				Config: testGoogleSqlUser_instanceWithActivationPolicy(instance, "ALWAYS"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
		},
	})
}

func TestAccSqlUser_mysql_createUserWithDatabaseRoles(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "testuser", "gmail.com", "BUILT_IN", "password", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.testuser"),
				),
			},
			{
				ResourceName:            "google_sql_user.testuser",
				ImportStateId:           fmt.Sprintf("%s/%s/gmail.com/testuser", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "admin@hashicorptest.com", "", "CLOUD_IAM_USER", "", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.admin"),
				),
			},
			{
				ResourceName:            "google_sql_user.admin",
				ImportStateId:           fmt.Sprintf("%s/%s/%%/admin@hashicorptest.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "iam-group-auth-test-group@google.com", "", "CLOUD_IAM_GROUP", "", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.iam-group-auth-test-group"),
				),
			},
			{
				ResourceName:            "google_sql_user.iam-group-auth-test-group",
				ImportStateId:           fmt.Sprintf("%s/%s/%%/iam-group-auth-test-group@google.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
		},
	})
}

func TestAccSqlUser_mysql_updateUserWithDatabaseRoles(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "testuser", "gmail.com", "BUILT_IN", "password", `[]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.testuser"),
				),
			},
			{
				ResourceName:            "google_sql_user.testuser",
				ImportStateId:           fmt.Sprintf("%s/%s/gmail.com/testuser", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "testuser", "gmail.com", "BUILT_IN", "password", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.testuser"),
				),
			},
			{
				ResourceName:            "google_sql_user.testuser",
				ImportStateId:           fmt.Sprintf("%s/%s/gmail.com/testuser", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "admin@hashicorptest.com", "", "CLOUD_IAM_USER", "", `[]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.admin"),
				),
			},
			{
				ResourceName:            "google_sql_user.admin",
				ImportStateId:           fmt.Sprintf("%s/%s/%%/admin@hashicorptest.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, "admin@hashicorptest.com", "", "CLOUD_IAM_USER", "", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.admin"),
				),
			},
			{
				ResourceName:            "google_sql_user.admin",
				ImportStateId:           fmt.Sprintf("%s/%s/%%/admin@hashicorptest.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_saUserWithDatabaseRoles(instance, "sa_user", `[]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.sa_user"),
				),
			},
			{
				ResourceName:            "google_sql_user.sa_user",
				ImportStateId:           fmt.Sprintf("%s/%s/%%/%s@%s.iam.gserviceaccount.com", envvar.GetTestProjectFromEnv(), instance, instance, envvar.GetTestProjectFromEnv()),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_mysql_saUserWithDatabaseRoles(instance, "sa_user", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.sa_user"),
				),
			},
			{
				ResourceName:            "google_sql_user.sa_user",
				ImportStateId:           fmt.Sprintf("%s/%s/%%/%s@%s.iam.gserviceaccount.com", envvar.GetTestProjectFromEnv(), instance, instance, envvar.GetTestProjectFromEnv()),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
		},
	})
}

func TestAccSqlUser_postgres_updateUserWithDatabaseRoles(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {},
		},
		CheckDestroy: testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgres_userWithDatabaseRoles(instance, "testuser", "BUILT_IN", "password", `[]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.testuser"),
				),
			},
			{
				ResourceName:            "google_sql_user.testuser",
				ImportStateId:           fmt.Sprintf("%s/%s/testuser", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_postgres_userWithDatabaseRoles(instance, "testuser", "BUILT_IN", "password", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.testuser"),
				),
			},
			{
				ResourceName:            "google_sql_user.testuser",
				ImportStateId:           fmt.Sprintf("%s/%s/testuser", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_postgres_iamUserWithDatabaseRoles(instance, "admin@hashicorptest.com", `[]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.admin"),
				),
			},
			{
				ResourceName:            "google_sql_user.admin",
				ImportStateId:           fmt.Sprintf("%s/%s/admin@hashicorptest.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_postgres_iamUserWithDatabaseRoles(instance, "admin@hashicorptest.com", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.admin"),
				),
			},
			{
				ResourceName:            "google_sql_user.admin",
				ImportStateId:           fmt.Sprintf("%s/%s/admin@hashicorptest.com", envvar.GetTestProjectFromEnv(), instance),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_postgres_saUserWithDatabaseRoles(instance, "sa_user", `[]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.sa_user"),
				),
			},
			{
				ResourceName:            "google_sql_user.sa_user",
				ImportStateId:           fmt.Sprintf("%s/%s//%s@%s.iam", envvar.GetTestProjectFromEnv(), instance, instance, envvar.GetTestProjectFromEnv()),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
			{
				Config: testGoogleSqlUser_postgres_saUserWithDatabaseRoles(instance, "sa_user", `["cloudsqlsuperuser"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.sa_user"),
				),
			},
			{
				ResourceName:            "google_sql_user.sa_user",
				ImportStateId:           fmt.Sprintf("%s/%s//%s@%s.iam", envvar.GetTestProjectFromEnv(), instance, instance, envvar.GetTestProjectFromEnv()),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "database_roles"},
			},
		},
	})
}

func testGoogleSqlUser_mysql_userWithDatabaseRoles(instance, username, host, usertype, password, roles string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_8_0"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql_iam_authentication"
      value = "on"
    }
  }
}

resource "google_sql_user" "%s" {
  name     = "%s"
  host     = "%s"
  password = "%s"
  type     = "%s"
  instance = google_sql_database_instance.instance.name
  database_roles = %s
}
`, instance, strings.Split(username, "@")[0], username, host, password, usertype, roles)
}

func testGoogleSqlUser_mysql_saUserWithDatabaseRoles(instance, username, roles string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_8_0"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql_iam_authentication"
      value = "on"
    }
  }
}

resource "google_service_account" "sa" {
  account_id   = "%s"
  display_name = "%s"
}

resource "google_service_account_key" "sa_key" {
  service_account_id = google_service_account.sa.email
}

resource "google_sql_user" "%s" {
  name     = google_service_account.sa.email
  instance = google_sql_database_instance.instance.name
  type     = "CLOUD_IAM_SERVICE_ACCOUNT"
  database_roles = %s
}
`, instance, instance, instance, username, roles)
}

func testGoogleSqlUser_postgres_saUserWithDatabaseRoles(instance, username, roles string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "POSTGRES_9_6"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

# TODO: Remove with resolution of https://github.com/hashicorp/terraform-provider-google/issues/14233
resource "time_sleep" "wait_60_seconds" {
  depends_on = [google_sql_database_instance.instance]
  create_duration = "60s"
}

resource "google_service_account" "sa" {
  account_id   = "%s"
  display_name = "%s"
}

resource "google_service_account_key" "sa_key" {
  service_account_id = google_service_account.sa.email
}

resource "google_sql_user" "%s" {
  depends_on = [time_sleep.wait_60_seconds]
  name     = trimsuffix(google_service_account.sa.email, ".gserviceaccount.com")
  instance = google_sql_database_instance.instance.name
  type     = "CLOUD_IAM_SERVICE_ACCOUNT"
  database_roles = %s
}
`, instance, instance, instance, username, roles)
}

func testGoogleSqlUser_postgres_userWithDatabaseRoles(instance, username, usertype, password, roles string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "POSTGRES_9_6"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

resource "google_sql_user" "%s" {
  name     = "%s"
  password = "%s"
  type     = "%s"
  instance = google_sql_database_instance.instance.name
  database_roles = %s
}
`, instance, strings.Split(username, "@")[0], username, password, usertype, roles)
}

func testGoogleSqlUser_postgres_iamUserWithDatabaseRoles(instance, username, roles string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "POSTGRES_9_6"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

# TODO: Remove with resolution of https://github.com/hashicorp/terraform-provider-google/issues/14233
resource "time_sleep" "wait_60_seconds" {
  depends_on = [google_sql_database_instance.instance]
  create_duration = "60s"
}

resource "google_sql_user" "%s" {
  depends_on = [time_sleep.wait_60_seconds]
  name     = "%s"
  type     = "CLOUD_IAM_USER"
  instance = google_sql_database_instance.instance.name
  database_roles = %s
}
`, instance, strings.Split(username, "@")[0], username, roles)
}

func testGoogleSqlUser_instanceWithActivationPolicy(instance, activationPolicy string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name             = "%s"
  database_version = "MYSQL_5_7"
  region          = "us-central1"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    availability_type = "ZONAL"
    activation_policy = "%s"
  }
}

resource "google_sql_user" "user" {
	name     = "admin"
	instance = google_sql_database_instance.instance.name
	password = "password"
  }
`, instance, activationPolicy)
}

func testGoogleSqlUser_password_wo(instance, password string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_5_7"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user1" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "gmail.com"
  password_wo = "%s"
  password_wo_version = 1
}
`, instance, password)
}

func testGoogleSqlUser_new_password_wo(instance, password string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_5_7"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user1" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "gmail.com"
  password_wo = "%s"
  password_wo_version = 2
}
`, instance, password)
}

func testGoogleSqlUser_mysql(instance, password string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_5_7"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user1" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "google.com"
  password = "%s"
}

resource "google_sql_user" "user2" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "gmail.com"
  password = "hunter2"
}

resource "google_sql_user" "user3" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "10.0.0.0/24"
  password = "hunter3"
}
`, instance, password)
}

func testGoogleSqlUser_mysqlPasswordPolicy(instance, password string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_8_0"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user1" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "google.com"
  password = "%s"

  password_policy {
    allowed_failed_attempts  = 6
    password_expiration_duration  =  "2592000s"
    enable_failed_attempts_check = true
    enable_password_verification = true
  }
}

resource "google_sql_user" "user2" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "gmail.com"
  password = "hunter2"
  password_policy {
    allowed_failed_attempts  = 6
    enable_failed_attempts_check = true
  }
}
`, instance, password)
}

func testGoogleSqlUser_mysqlPasswordPolicyUpdate(instance, password string, allowedFailedAttempts int, passwordExpirationDuration string, enableFailedAttemptsCheck, enablePasswordVerification bool) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_8_4"
  deletion_protection = false
  settings {
    edition = "ENTERPRISE"
    tier    = "db-f1-micro"
  }
}

resource "google_sql_user" "user1" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  host     = "google.com"
  password = "%s"

  password_policy {
    allowed_failed_attempts      = %d
    password_expiration_duration = "%s"
    enable_failed_attempts_check = %t
    enable_password_verification = %t
  }
}
`, instance, password, allowedFailedAttempts, passwordExpirationDuration, enableFailedAttemptsCheck, enablePasswordVerification)
}

func testGoogleSqlUser_postgresPasswordPolicyUpdate(instance, password string, allowedFailedAttempts int, passwordExpirationDuration string, enableFailedAttemptsCheck bool) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "POSTGRES_18"
  deletion_protection = false
  settings {
    edition = "ENTERPRISE"
    tier    = "db-f1-micro"

    password_validation_policy {
      enable_password_policy = true
    }
  }
}

resource "google_sql_user" "user1" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  password = "%s"

  password_policy {
    allowed_failed_attempts      = %d
    password_expiration_duration = "%s"
    enable_failed_attempts_check = %t
  }
}
`, instance, password, allowedFailedAttempts, passwordExpirationDuration, enableFailedAttemptsCheck)
}

func testGoogleSqlUser_postgres(instance, password string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name             = "%s"
  region           = "us-central1"
  database_version = "POSTGRES_9_6"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  password = "%s"
}
`, instance, password)
}

func testGoogleSqlUser_postgresIAM(instance, iamUser string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name             = "%s"
  region           = "us-central1"
  database_version = "POSTGRES_9_6"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

# TODO: Remove with resolution of https://github.com/hashicorp/terraform-provider-google/issues/14233
resource "time_sleep" "wait_60_seconds" {
  depends_on = [google_sql_database_instance.instance]

  create_duration = "60s"
}

resource "google_sql_user" "user" {
  depends_on = [time_sleep.wait_60_seconds]
  name     = "%s"
  instance = google_sql_database_instance.instance.name
  type     = "CLOUD_IAM_USER"
}
`, instance, iamUser)
}

func testGoogleSqlUser_postgresAbandon(instance, name string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name             = "%s"
  region           = "us-central1"
  database_version = "POSTGRES_9_6"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user" {
  name     = "%s"
  instance = google_sql_database_instance.instance.name
  password = "password"
  deletion_policy = "ABANDON"
}
`, instance, name)
}

func testGoogleSqlUser_postgresNoUser(instance string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name             = "%s"
  region           = "us-central1"
  database_version = "POSTGRES_9_6"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
  }
}
`, instance)
}

func testGoogleSqlUser_iamUser(instance string) string {
	return fmt.Sprintf(`
data "google_project" "project" {}

resource "google_sql_database_instance" "instance" {
  database_version = "MYSQL_8_0"
  name             = "%s"
  region           = "us-central1"

  settings {
    tier              = "db-f1-micro"
    availability_type = "REGIONAL"

    backup_configuration {
      enabled            = true
      binary_log_enabled = true
    }

    database_flags {
      name  = "cloudsql_iam_authentication"
      value = "on"
    }
  }

  deletion_protection = false
}

resource "google_sql_database" "db" {
  name     = "%s"
  instance = google_sql_database_instance.instance.name
}

resource "google_service_account" "sa" {
  account_id   = "%s"
  display_name = "%s"
}

resource "google_service_account_key" "sa_key" {
  service_account_id = google_service_account.sa.email
}

resource "google_sql_user" "user1" {
  name     = google_service_account.sa.email
  instance = google_sql_database_instance.instance.name
  type     = "CLOUD_IAM_SERVICE_ACCOUNT"
}

resource "google_project_iam_member" "instance_user" {
  project = data.google_project.project.project_id
  role    = "roles/cloudsql.instanceUser"
  member  = "serviceAccount:${google_service_account.sa.email}"
}

resource "google_project_iam_member" "sa_user" {
  project = data.google_project.project.project_id
  role    = "roles/iam.serviceAccountUser"
  member  = "serviceAccount:${google_service_account.sa.email}"
}
`, instance, instance, instance, instance)
}

func testGoogleSqlUser_iamGroupUser(username, instance string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "MYSQL_8_0"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql_iam_authentication"
      value = "on"
    }
  }
}

resource "google_sql_user" "user" {
  name     = "%s"
  instance = google_sql_database_instance.instance.name
  type     = "CLOUD_IAM_GROUP"
}
`, instance, username)
}

func testGoogleSqlUser_postgres_iamGroupUser(username, instance string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "POSTGRES_9_6"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
  }
}

# TODO: Remove with resolution of https://github.com/hashicorp/terraform-provider-google/issues/14233
resource "time_sleep" "wait_60_seconds" {
  depends_on = [google_sql_database_instance.instance]

  create_duration = "60s"
}

resource "google_sql_user" "user" {
  depends_on = [time_sleep.wait_60_seconds]
  name     = "%s"
  instance = google_sql_database_instance.instance.name
  type     = "CLOUD_IAM_GROUP"
}
`, instance, username)
}

func TestAccSqlUser_importBlockWithResourceIdentity(t *testing.T) {
	t.Parallel()
	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_12_0),
		},
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgres(instance, "password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				Config:          testGoogleSqlUser_postgresNoPassword(instance),
				ResourceName:    "google_sql_user.user",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func testGoogleSqlUser_postgresNoPassword(instance string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name             = "%s"
  region           = "us-central1"
  database_version = "POSTGRES_9_6"
  deletion_protection = false
  settings {
    tier = "db-f1-micro"
  }
}
resource "google_sql_user" "user" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
}
`, instance)
}

func TestAccSqlUser_externalInstanceDeletion(t *testing.T) {
	t.Parallel()

	instance := fmt.Sprintf("tf-test-%d", acctest.RandInt(t))
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccSqlUserDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testGoogleSqlUser_postgres15(instance, "password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGoogleSqlUserExists(t, "google_sql_user.user"),
				),
			},
			{
				PreConfig: func() {
					config := acctest.GoogleProviderConfig(t)
					op, err := sql.NewClient(config, config.UserAgent).Instances.Delete(config.Project, instance).Do()
					if err != nil {
						t.Fatalf("Error deleting instance %s: %s", instance, err)
					}
					err = sql.SqlAdminOperationWaitTime(config, op, config.Project, "Delete Instance", config.UserAgent, 20*time.Minute)
					if err != nil {
						t.Fatalf("Error waiting for instance deletion: %s", err)
					}
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testGoogleSqlUser_postgres15(instance, password string) string {
	return fmt.Sprintf(`
resource "google_sql_database_instance" "instance" {
  name                = "%s"
  region              = "us-central1"
  database_version    = "POSTGRES_15"
  deletion_protection = false

  settings {
    tier = "db-f1-micro"
  }
}

resource "google_sql_user" "user" {
  name     = "admin"
  instance = google_sql_database_instance.instance.name
  password = "%s"
}
`, instance, password)
}
