package compute_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/compute"
)

func TestAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeRegionSecurityPolicyRuleDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig_create(context),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig_update(context),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig_clear(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("google_compute_region_security_policy_rule.policy_rule", "preconfigured_waf_config.0"),
				),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig_create(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name        = "tf-test%{random_suffix}"
  region      = "us-west2"
  type        = "CLOUD_ARMOR"
  description = "Regional security policy - create"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "Rule with preconfiguredWafConfig - create"
  action   = "deny(403)"
  priority = "1000"
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["192.168.0.0/16", "10.0.0.0/8"]
    }
  }
  preconfigured_waf_config {
    exclusion {
      request_cookie {
        operator = "EQUALS_ANY"
      }
      request_header {
        operator = "EQUALS"
        value    = "Referer"
      }
      request_uri {
        operator = "STARTS_WITH"
        value    = "/admin"
      }
      request_query_param {
        operator = "EQUALS"
        value    = "password"
      }
      request_query_param {
        operator = "STARTS_WITH"
        value    = "freeform"
      }
      target_rule_set = "sqli-stable"
    }
    exclusion {
      request_query_param {
        operator = "CONTAINS"
        value    = "password"
      }
      request_query_param {
        operator = "STARTS_WITH"
        value    = "freeform"
      }
      target_rule_set = "xss-stable"
    }
  }
  preview = false
}
`, context)
}

func testAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name        = "tf-test%{random_suffix}"
  region      = "us-west2"
  type        = "CLOUD_ARMOR"
  description = "Regional security policy - update"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "Rule with preconfiguredWafConfig - update"
  action   = "deny(403)"
  priority = "1000"
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["192.168.0.0/16", "10.0.0.0/8"]
    }
  }
  preconfigured_waf_config {
    exclusion {
      request_uri {
        operator = "STARTS_WITH"
        value    = "/admin"
      }
      target_rule_set = "rce-stable"
    }
    exclusion {
      request_query_param {
        operator = "CONTAINS"
        value    = "password"
      }
      request_query_param {
        operator = "STARTS_WITH"
        value    = "freeform"
      }
      request_query_param {
        operator = "EQUALS"
        value    = "description"
      }
      request_cookie {
        operator = "CONTAINS"
        value    = "TokenExpired"
      }
      target_rule_set = "xss-stable"
      target_rule_ids = [
        "owasp-crs-v030001-id941330-xss",
        "owasp-crs-v030001-id941340-xss",
      ]
    }
  }
  preview = false
}
`, context)
}

func testAccComputeRegionSecurityPolicyRule_withPreconfiguredWafConfig_clear(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name        = "tf-test%{random_suffix}"
  region      = "us-west2"
  type        = "CLOUD_ARMOR"
  description = "Regional security policy - clear"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "Rule with preconfiguredWafConfig - clear"
  action   = "deny(403)"
  priority = "1000"
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["192.168.0.0/16", "10.0.0.0/8"]
    }
  }
  preview = false
}
`, context)
}

func TestAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs(t *testing.T) {
	t.Parallel()

	spName := fmt.Sprintf("tf-test-%s", acctest.RandString(t, 10))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeRegionSecurityPolicyDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs2(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs3(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccComputeRegionSecurityPolicyRule_EnforceOnKeyUpdates(t *testing.T) {
	t.Parallel()

	spName := fmt.Sprintf("tf-test-%s", acctest.RandString(t, 10))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckComputeRegionSecurityPolicyDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withoutRateLimitOptions(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKeyName(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKey(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKeyConfigs(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKey(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKeyName(spName),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKey(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "throttle rule withEnforceOnKey"
  action          = "throttle"
  priority        = "100"
  
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }

  rate_limit_options {
    conform_action = "allow"
    exceed_action = "deny(403)"

    enforce_on_key = "IP"

    rate_limit_threshold {
      count = 10
      interval_sec = 60
    }
  }
}
`, spName)
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKeyConfigs(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "throttle rule withEnforceOnKeyConfigs"
  action          = "throttle"
  priority        = "100"

  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }

  rate_limit_options {
    conform_action = "allow"
    exceed_action = "deny(403)"

    enforce_on_key_configs {
      enforce_on_key_type = "IP"
    }

    rate_limit_threshold {
      count = 10
      interval_sec = 60
    }
  }
}
`, spName)
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "throttle rule with withMultipleEnforceOnKeyConfigs"
  action          = "throttle"
  priority        = "100"

  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }

  rate_limit_options {
    conform_action = "allow"
    exceed_action = "deny(429)"

    rate_limit_threshold {
      count = 10
      interval_sec = 60
    }

    enforce_on_key_configs {
      enforce_on_key_type = "HTTP_PATH"
    }

    enforce_on_key_configs {
      enforce_on_key_type = "HTTP_HEADER"
      enforce_on_key_name = "user-agent"
    }

    enforce_on_key_configs {
      enforce_on_key_type = "REGION_CODE"
    }
  }
}
`, spName)
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs2(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "throttle rule withMultipleEnforceOnKeyConfigs2"
  action          = "throttle"
  priority        = "100"

  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }

  rate_limit_options {
    conform_action = "allow"
    exceed_action = "deny(429)"

    rate_limit_threshold {
      count = 10
      interval_sec = 60
    }

    enforce_on_key_configs {
      enforce_on_key_type = "REGION_CODE"
    }

    enforce_on_key_configs {
      enforce_on_key_type = "TLS_JA3_FINGERPRINT"
    }

    enforce_on_key_configs {
      enforce_on_key_type = "USER_IP"
    }
  }
}

`, spName)
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOption_withMultipleEnforceOnKeyConfigs3(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "throttle rule withMultipleEnforceOnKeyConfigs3"
  action          = "throttle"
  priority        = "100"

  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }

  rate_limit_options {
    conform_action = "allow"
    exceed_action = "deny(429)"

    rate_limit_threshold {
      count = 10
      interval_sec = 60
    }

    enforce_on_key_configs {
      enforce_on_key_type = "ASN"
    }

    enforce_on_key_configs {
      enforce_on_key_type = "TLS_JA3_FINGERPRINT"
    }
  }
}

`, spName)
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withoutRateLimitOptions(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "basic policy rule withoutRateLimitOptions"
  action          = "deny(403)"
  priority        = "100"
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }
}

`, spName)
}

func testAccComputeRegionSecurityPolicyRule_withRateLimitOptions_withEnforceOnKeyName(spName string) string {
	return fmt.Sprintf(`
resource "google_compute_region_security_policy" "policy" {
  region      = "us-west2"
  name        = "%s"
  description = "basic regional policy base"
  type        = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-west2"
  description     = "throttle rule withEnforceOnKeyName"
  action          = "throttle"
  priority        = "100"

  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }

  rate_limit_options {
    conform_action = "allow"
    exceed_action = "deny(403)"

    enforce_on_key = "HTTP_HEADER"
    enforce_on_key_name = "user-agent"

    rate_limit_threshold {
      count = 10
      interval_sec = 60
    }
  }
}
`, spName)
}

func TestAccComputeRegionSecurityPolicyRule_ruleActionUpdate(t *testing.T) {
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
				Config: testAccComputeRegionSecurityPolicyRule_ruleActionThrottle(context),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccComputeRegionSecurityPolicyRule_ruleActionDeny(context),
			},
			{
				ResourceName:      "google_compute_region_security_policy_rule.policy_rule",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccComputeRegionSecurityPolicyRule_ruleActionThrottle(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name = "tf-test%{random_suffix}"
	region = "us-central1"
	type	= "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-central1"
  action          = "throttle"
  description = "Block requests if their reCAPTCHA Enterprise score is too low"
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
  preview = true
}
`, context)
}

func testAccComputeRegionSecurityPolicyRule_ruleActionDeny(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_compute_region_security_policy" "policy" {
  name  = "tf-test%{random_suffix}"
  region = "us-central1"
	type	= "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "policy_rule" {
  security_policy = google_compute_region_security_policy.policy.name
  region          = "us-central1"
  action          = "deny(403)"
  priority = "1000"
  match {
    expr {
      expression = "request.path == 'my-path' && token.recaptcha_action.score <= 0.5"
    }
  }
  description = "Block requests if their reCAPTCHA Enterprise score is too low"
  preview = true
}
`, context)
}
