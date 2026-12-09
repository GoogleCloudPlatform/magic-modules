package dns_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
	_ "github.com/hashicorp/terraform-provider-google/google/services/dns"
)

func TestAccDNSResponsePolicyRule_update(t *testing.T) {
	t.Parallel()

	responsePolicyRuleSuffix := acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDNSResponsePolicyRuleDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDnsResponsePolicyRule_privateUpdate(responsePolicyRuleSuffix, "network-1"),
			},
			{
				ResourceName:      "google_dns_response_policy_rule.example-response-policy-rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDnsResponsePolicyRule_privateUpdate(responsePolicyRuleSuffix, "network-2"),
			},
			{
				ResourceName:      "google_dns_response_policy_rule.example-response-policy-rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDNSResponsePolicyRuleBehavior_update(t *testing.T) {
	t.Parallel()

	responsePolicyRuleSuffix := acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckDNSResponsePolicyRuleDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccDnsResponsePolicyRuleBehavior_unspecified(responsePolicyRuleSuffix, "network-1"),
			},
			{
				ResourceName:      "google_dns_response_policy_rule.example-response-policy-rule-behavior",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDnsResponsePolicyRuleBehavior_byPass(responsePolicyRuleSuffix, "network-1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dns_response_policy_rule.example-response-policy-rule-behavior", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_dns_response_policy_rule.example-response-policy-rule-behavior",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDnsResponsePolicyRuleBehavior_unspecified(responsePolicyRuleSuffix, "network-1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_dns_response_policy_rule.example-response-policy-rule-behavior", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_dns_response_policy_rule.example-response-policy-rule-behavior",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDnsResponsePolicyRuleBehavior_unspecified(suffix, network string) string {
	return fmt.Sprintf(`
resource "google_compute_network" "network-1" {
  name                    = "tf-test-network-1-%s"
  auto_create_subnetworks = false
}

resource "google_dns_response_policy" "response-policy" {
  response_policy_name = "tf-test-response-policy-%s"

  networks {
    network_url = google_compute_network.%s.self_link
  }
}

resource "google_dns_response_policy_rule" "example-response-policy-rule-behavior" {
  response_policy = google_dns_response_policy.response-policy.response_policy_name
  rule_name       = "tf-test-response-policy-rule-%s"
  dns_name        = "dns.example.com."

  local_data {
    local_datas {
      name    = "dns.example.com."
      type    = "A"
      ttl     = 300
      rrdatas = ["192.0.2.91"]
    }
  }
}
`, suffix, suffix, network, suffix)
}

func testAccDnsResponsePolicyRuleBehavior_byPass(suffix, network string) string {
	return fmt.Sprintf(`
resource "google_compute_network" "network-1" {
  name                    = "tf-test-network-1-%s"
  auto_create_subnetworks = false
}

resource "google_dns_response_policy" "response-policy" {
  response_policy_name = "tf-test-response-policy-%s"

  networks {
    network_url = google_compute_network.%s.self_link
  }
}

resource "google_dns_response_policy_rule" "example-response-policy-rule-behavior" {
  behavior        = "bypassResponsePolicy"
  dns_name        = "dns.example.com."
  rule_name       = "tf-test-response-policy-rule-%s"
  response_policy = google_dns_response_policy.response-policy.response_policy_name
}
`, suffix, suffix, network, suffix)
}

func testAccDnsResponsePolicyRule_privateUpdate(suffix, network string) string {
	return fmt.Sprintf(`
resource "google_compute_network" "network-1" {
  name                    = "tf-test-network-1-%s"
  auto_create_subnetworks = false
}

resource "google_compute_network" "network-2" {
  name                    = "tf-test-network-2-%s"
  auto_create_subnetworks = false
}

resource "google_dns_response_policy" "response-policy" {
  response_policy_name = "tf-test-response-policy-%s"

  networks {
    network_url = google_compute_network.%s.self_link
  }
}

resource "google_dns_response_policy_rule" "example-response-policy-rule" {
  response_policy = google_dns_response_policy.response-policy.response_policy_name
  rule_name       = "tf-test-response-policy-rule-%s"
  dns_name        = "dns.example.com."

  local_data {
    local_datas {
      name    = "dns.example.com."
      type    = "A"
      ttl     = 300
      rrdatas = ["192.0.2.91"]
    }
  }
}
`, suffix, suffix, suffix, network, suffix)
}
