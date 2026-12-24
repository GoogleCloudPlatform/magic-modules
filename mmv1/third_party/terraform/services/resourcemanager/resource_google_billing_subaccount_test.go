package resourcemanager_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/cloudbilling"
	_ "github.com/hashicorp/terraform-provider-google/google/services/resourcemanager"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccBillingSubaccount_renameOnDestroy(t *testing.T) {
	t.Parallel()

	masterBilling := envvar.GetTestMasterBillingAccountFromEnv(t)
	acctest.VcrTest(t, resource.TestCase{

		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckGoogleBillingSubaccountDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Test Billing Subaccount creation
				Config: testAccBillingSubccount_renameOnDestroy(masterBilling),
				Check:  testAccCheckGoogleBillingSubaccountExists(t, "subaccount_with_rename_on_destroy"),
			},
		},
	})
}

func TestAccBillingSubaccount_basic(t *testing.T) {
	t.Parallel()

	masterBilling := envvar.GetTestMasterBillingAccountFromEnv(t)
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckGoogleBillingSubaccountDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Test Billing Subaccount creation
				Config: testAccBillingSubccount_basic(masterBilling),
				Check:  testAccCheckGoogleBillingSubaccountExists(t, "subaccount"),
			},
			{
				ResourceName:            "google_billing_subaccount.subaccount",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_policy"},
			},
			{
				// Test Billing Subaccount update
				Config: testAccBillingSubccount_update(masterBilling),
				Check:  testAccCheckGoogleBillingSubaccountExists(t, "subaccount"),
			},
			{
				ResourceName:            "google_billing_subaccount.subaccount",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deletion_policy"},
			},
		},
	})
}

func testAccBillingSubccount_basic(masterBillingAccountId string) string {
	return fmt.Sprintf(`
resource "google_billing_subaccount" "subaccount" {
  display_name = "Test Billing Subaccount"
  master_billing_account  = "%s"
}
`, masterBillingAccountId)
}

func testAccBillingSubccount_update(masterBillingAccountId string) string {
	return fmt.Sprintf(`
resource "google_billing_subaccount" "subaccount" {
  display_name = "Rename Test Billing Subaccount"
  master_billing_account  = "%s"
}
`, masterBillingAccountId)
}

func testAccBillingSubccount_renameOnDestroy(masterBillingAccountId string) string {
	return fmt.Sprintf(`
resource "google_billing_subaccount" "subaccount_with_rename_on_destroy" {
  display_name = "Test Billing Subaccount (Rename on Destroy)"
  master_billing_account  = "%s"
  deletion_policy = "RENAME_ON_DESTROY"
}
`, masterBillingAccountId)
}

func testAccCheckGoogleBillingSubaccountExists(t *testing.T, bindingResourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		subaccount, ok := s.RootModule().Resources["google_billing_subaccount."+bindingResourceName]
		if !ok {
			return fmt.Errorf("Not found: %s", bindingResourceName)
		}

		config := acctest.GoogleProviderConfig(t)
		_, err := cloudbilling.NewClient(config, config.UserAgent).BillingAccounts.Get(subaccount.Primary.ID).Do()
		if err != nil {
			return err
		}

		return nil
	}
}

// The Cloud Billing API does not support deleting or closing billing subaccounts:
// deleting a google_billing_subaccount renames it when deletion_policy is
// "RENAME_ON_DESTROY" and otherwise leaves the subaccount open and unchanged.
func testAccCheckGoogleBillingSubaccountDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != "google_billing_subaccount" {
				continue
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}

			config := acctest.GoogleProviderConfig(t)

			res, err := cloudbilling.NewClient(config, config.UserAgent).BillingAccounts.Get(rs.Primary.ID).Do()
			if err != nil {
				return err
			}

			if rs.Primary.Attributes["deletion_policy"] == "RENAME_ON_DESTROY" {
				if !strings.HasPrefix(res.DisplayName, "Terraform Destroyed") {
					return fmt.Errorf("Billing account %s was not renamed on destroy", rs.Primary.ID)
				}
			} else {
				if !res.Open {
					return fmt.Errorf("Billing account %s was unexpectedly closed on destroy", rs.Primary.ID)
				}
				if expected := rs.Primary.Attributes["display_name"]; res.DisplayName != expected {
					return fmt.Errorf("Billing account %s display_name changed on destroy: got %q, want %q", rs.Primary.ID, res.DisplayName, expected)
				}
			}
		}

		return nil
	}
}
