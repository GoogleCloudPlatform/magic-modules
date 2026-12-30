package integrations_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
)

func TestAccIntegrationsIntegrationVersion_valueTypeConflict(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccIntegrationsIntegrationVersion_paramConflictNonZeroAndZero(context),
				ExpectError: regexp.MustCompile(`integration_parameters\.0\.default_value: only one value field may be set, got string_value, boolean_value`),
			},
			{
				Config:      testAccIntegrationsIntegrationVersion_paramConflictTwoZeros(context),
				ExpectError: regexp.MustCompile(`integration_parameters\.0\.default_value: only one value field may be set, got string_value, boolean_value`),
			},
			{
				Config:      testAccIntegrationsIntegrationVersion_configParamDefaultConflictSecondElem(context),
				ExpectError: regexp.MustCompile(`integration_config_parameters\.1\.parameter\.0\.default_value: only one value field may be set, got string_value, double_value`),
			},
			{
				Config:      testAccIntegrationsIntegrationVersion_configParamValueConflictScalarAndArray(context),
				ExpectError: regexp.MustCompile(`integration_config_parameters\.0\.value: only one value field may be set, got boolean_value, string_array`),
			},
			{
				Config:             testAccIntegrationsIntegrationVersion_paramNullAndZero(context),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccIntegrationsIntegrationVersion_paramConflictNonZeroAndZero(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_integrations_integration_version" "example" {
  location    = "us-east4"
  integration = "tf-test-int-conflict-%{random_suffix}"

  integration_parameters {
    key       = "retry_mode"
    data_type = "STRING_VALUE"
    default_value {
      string_value  = "exponential"
      boolean_value = false
    }
  }
}
`, context)
}

func testAccIntegrationsIntegrationVersion_paramConflictTwoZeros(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_integrations_integration_version" "example" {
  location    = "us-east4"
  integration = "tf-test-int-conflict-%{random_suffix}"

  integration_parameters {
    key       = "retry_mode"
    data_type = "STRING_VALUE"
    default_value {
      string_value  = ""
      boolean_value = false
    }
  }
}
`, context)
}

func testAccIntegrationsIntegrationVersion_configParamDefaultConflictSecondElem(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_integrations_integration_version" "example" {
  location    = "us-east4"
  integration = "tf-test-int-conflict-%{random_suffix}"

  integration_config_parameters {
    parameter {
      key       = "\u0060CONFIG_ok\u0060"
      data_type = "STRING_VALUE"
      default_value {
        string_value = "ok"
      }
    }
  }

  integration_config_parameters {
    parameter {
      key       = "\u0060CONFIG_bad\u0060"
      data_type = "STRING_VALUE"
      default_value {
        string_value = sensitive("")
        double_value = 0
      }
    }
  }
}
`, context)
}

func testAccIntegrationsIntegrationVersion_configParamValueConflictScalarAndArray(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_integrations_integration_version" "example" {
  location    = "us-east4"
  integration = "tf-test-int-conflict-%{random_suffix}"

  integration_config_parameters {
    parameter {
      key       = "\u0060CONFIG_bad\u0060"
      data_type = "BOOLEAN_VALUE"
      default_value {
        boolean_value = true
      }
    }
    value {
      boolean_value = false
      string_array {
        string_values = ["a"]
      }
    }
  }
}
`, context)
}

func testAccIntegrationsIntegrationVersion_paramNullAndZero(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_integrations_integration_version" "example" {
  location    = "us-east4"
  integration = "tf-test-int-conflict-%{random_suffix}"

  integration_parameters {
    key       = "enabled"
    data_type = "BOOLEAN_VALUE"
    default_value {
      string_value  = null
      boolean_value = false
    }
  }
}
`, context)
}
