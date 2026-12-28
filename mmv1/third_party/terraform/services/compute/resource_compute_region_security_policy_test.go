package compute_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccComputeRegionSecurityPolicy_ruleActionUpdate(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeSecurityPolicyDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRegionSecurityPolicy_ruleActionThrottle(context),
			},
			{
				ResourceName:      "google_compute_region_security_policy.policy",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicy_ruleActionDeny(context),
			},
			{
				ResourceName:      "google_compute_region_security_policy.policy",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccComputeRegionSecurityPolicy_ruleActionThrottle(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name = "tf-test%{random_suffix}"
  region = "us-central1"
  type   = "CLOUD_ARMOR"

  rules {
    action   = "throttle"
    priority = "1000"
    match {
      expr {
        expression = "request.path == 'my-path' && token.recaptcha_action.score <= 0.5"
      }
    }

    rate_limit_options {
      conform_action = "allow"
      exceed_action = "deny(403)"

      rate_limit_threshold {
        count = 10
        interval_sec = 10
      }
    }
    description = "Block requests if their reCAPTCHA Enterprise score is too low"
    preview = true
  }

  rules {
    action   = "allow"
    priority = "2147483647"
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    description = "default rule"
    preview 	= false
  }
}
`, context)
}

func testAccComputeRegionSecurityPolicy_ruleActionDeny(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name = "tf-test%{random_suffix}"
  region = "us-central1"
  type   = "CLOUD_ARMOR"

  rules {
    action   = "deny(403)"
    priority = "1000"
    match {
      expr {
        expression = "request.path == 'my-path' && token.recaptcha_action.score <= 0.5"
      }
    }
    description = "Block requests if their reCAPTCHA Enterprise score is too low"
    preview = true
  }

  rules {
    action   = "allow"
    priority = "2147483647"
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    description = "default rule"
    preview 	= false
  }
}
`, context)
}
