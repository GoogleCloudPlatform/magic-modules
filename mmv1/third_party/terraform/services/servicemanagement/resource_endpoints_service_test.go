package servicemanagement_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/servicemanagement"
	_ "github.com/hashicorp/terraform-provider-google/google/services/tags"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccEndpointsService_basic(t *testing.T) {
	// Uses random provider
	acctest.SkipIfVcr(t)
	t.Parallel()
	serviceId := "tf-test" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		CheckDestroy:             testAccCheckEndpointServiceDestroyProducer(t),
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEndpointsService_basic(serviceId, envvar.GetTestProjectFromEnv(), "1"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
			{
				Config: testAccEndpointsService_basic(serviceId, envvar.GetTestProjectFromEnv(), "2"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
			{
				Config: testAccEndpointsService_basic(serviceId, envvar.GetTestProjectFromEnv(), "3"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
		},
	})
}

func TestAccEndpointsService_grpc(t *testing.T) {
	t.Parallel()
	serviceId := "tf-test" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckEndpointServiceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEndpointsService_grpc(serviceId, envvar.GetTestProjectFromEnv()),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
		},
	})
}

func TestAccEndpointsService_grpcNotPreComputeConfigIdByGrpcConfig(t *testing.T) {
	t.Parallel()
	prj := envvar.GetTestProjectFromEnv()
	parent := fmt.Sprintf("projects/%s", prj)
	serviceId := "tf-test" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckEndpointServiceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEndpointsService_grpcNotPreComputeConfigIdByGrpcConfig(serviceId, envvar.GetTestProjectFromEnv(), parent, "1"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
			{
				Config: testAccEndpointsService_grpcNotPreComputeConfigIdByGrpcConfig(serviceId, envvar.GetTestProjectFromEnv(), parent, "2"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
		},
	})
}

func TestAccEndpointsService_openapiNotPreComputeConfigId(t *testing.T) {
	t.Parallel()
	prj := envvar.GetTestProjectFromEnv()
	parent := fmt.Sprintf("projects/%s", prj)
	serviceId := "tf-test" + acctest.RandString(t, 10)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckEndpointServiceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEndpointsService_openapiNotPreComputeConfigId(serviceId, envvar.GetTestProjectFromEnv(), parent, "1"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
			{
				Config: testAccEndpointsService_openapiNotPreComputeConfigId(serviceId, envvar.GetTestProjectFromEnv(), parent, "2"),
				Check:  testAccCheckEndpointExistsByName(t, serviceId),
			},
		},
	})
}

func TestAccEndpointsService_rolloutUpdate(t *testing.T) {
	// Skipped in VCR mode because config_id_1/config_id_2 and predictServiceId rely on
	// time.Now().UTC() to match Google Service Management's UTC date-based config IDs,
	// which would not match recorded cassettes replayed on a subsequent day.
	acctest.SkipIfVcr(t)
	t.Parallel()

	project := envvar.GetTestProjectFromEnv()
	suffix := acctest.RandString(t, 10)
	datePrefix := time.Now().UTC().Format("2006-01-02")
	configId1 := datePrefix + "r0"
	configId2 := datePrefix + "r1"

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckEndpointServiceDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccEndpointsService_rolloutConfig(map[string]interface{}{
					"project":       project,
					"random_suffix": suffix,
					"rev":           "1",
					"rollout_id":    "rollout-1",
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "rollout_id", "rollout-1"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "create_time"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "created_by"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "status", "SUCCESS"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", fmt.Sprintf("traffic_percent_strategy.0.percentages.%s", configId1), "100"),
				),
			},
			{
				// Submit a second OpenAPI revision while keeping an explicit single-entry
				// traffic_percent_strategy pinning 100% traffic to configId1.
				Config: testAccEndpointsService_rolloutSingleTrafficTarget(map[string]interface{}{
					"project":       project,
					"random_suffix": suffix,
					"rev":           "2",
					"rollout_id":    "rollout-2",
					"config_id_1":   configId1,
					"pct_1":         100,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_endpoints_service.endpoints_service", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "config_id", configId1),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "rollout_id", "rollout-2"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "create_time"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "created_by"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "status", "SUCCESS"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", fmt.Sprintf("traffic_percent_strategy.0.percentages.%s", configId1), "100"),
				),
			},
			{
				// Rollout-only update splitting traffic 20/80 across configId1 and configId2.
				Config: testAccEndpointsService_rolloutTrafficSplit(map[string]interface{}{
					"project":       project,
					"random_suffix": suffix,
					"rev":           "2",
					"rollout_id":    "rollout-3",
					"config_id_1":   configId1,
					"config_id_2":   configId2,
					"pct_1":         20,
					"pct_2":         80,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_endpoints_service.endpoints_service", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "rollout_id", "rollout-3"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "create_time"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "created_by"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "status", "SUCCESS"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", fmt.Sprintf("traffic_percent_strategy.0.percentages.%s", configId1), "20"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", fmt.Sprintf("traffic_percent_strategy.0.percentages.%s", configId2), "80"),
				),
			},
			{
				// Rollout-only update shifting traffic split to 40/60.
				Config: testAccEndpointsService_rolloutTrafficSplit(map[string]interface{}{
					"project":       project,
					"random_suffix": suffix,
					"rev":           "2",
					"rollout_id":    "rollout-4",
					"config_id_1":   configId1,
					"config_id_2":   configId2,
					"pct_1":         40,
					"pct_2":         60,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_endpoints_service.endpoints_service", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "rollout_id", "rollout-4"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "create_time"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "created_by"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "status", "SUCCESS"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", fmt.Sprintf("traffic_percent_strategy.0.percentages.%s", configId1), "40"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", fmt.Sprintf("traffic_percent_strategy.0.percentages.%s", configId2), "60"),
				),
			},
			{
				// Remove traffic_percent_strategy during a rollout_id-only update (falls back to 100% on active config).
				Config: testAccEndpointsService_rolloutConfig(map[string]interface{}{
					"project":       project,
					"random_suffix": suffix,
					"rev":           "2",
					"rollout_id":    "rollout-5",
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_endpoints_service.endpoints_service", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "rollout_id", "rollout-5"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "create_time"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "created_by"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "status", "SUCCESS"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "traffic_percent_strategy.#", "1"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "traffic_percent_strategy.0.percentages.%", "1"),
				),
			},
			{
				// Unset rollout_id (null) on a config update so the server auto-generates rollout_id.
				Config: testAccEndpointsService_rolloutConfig(map[string]interface{}{
					"project":       project,
					"random_suffix": suffix,
					"rev":           "3",
					"rollout_id":    nil,
				}),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_endpoints_service.endpoints_service", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "rollout_id"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "create_time"),
					resource.TestCheckResourceAttrSet("google_endpoints_service.endpoints_service", "created_by"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "status", "SUCCESS"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "traffic_percent_strategy.#", "1"),
					resource.TestCheckResourceAttr("google_endpoints_service.endpoints_service", "traffic_percent_strategy.0.percentages.%", "1"),
				),
			},
		},
	})
}

const testAccEndpointsService_rolloutOpenAPITemplate = `swagger: "2.0"
info:
  description: "A simple Google Cloud Endpoints API example."
  title: "Endpoints Example, rev. %{rev}"
  version: "1.0.0"
host: "tf-test-%{random_suffix}.endpoints.%{project}.cloud.goog"
basePath: "/"
consumes:
- "application/json"
produces:
- "application/json"
schemes:
- "https"
paths:
  "/echo":
    post:
      description: "Echo back a given message."
      operationId: "echo"
      produces:
      - "application/json"
      responses:
        200:
          description: "Echo"
          schema:
            $ref: "#/definitions/echoMessage"
      parameters:
      - description: "Message to echo"
        in: body
        name: message
        required: true
        schema:
          $ref: "#/definitions/echoMessage"
      security:
      - api_key: []
definitions:
  echoMessage:
    properties:
      message:
        type: "string"
`

func testAccEndpointsService_rolloutConfig(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_endpoints_service" "endpoints_service" {
  service_name   = "tf-test-%{random_suffix}.endpoints.%{project}.cloud.goog"
  project        = "%{project}"
  rollout_id     = "%{rollout_id}"
  openapi_config = <<EOF
`+testAccEndpointsService_rolloutOpenAPITemplate+`EOF
}
`, context)
}

func testAccEndpointsService_rolloutSingleTrafficTarget(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_endpoints_service" "endpoints_service" {
  service_name   = "tf-test-%{random_suffix}.endpoints.%{project}.cloud.goog"
  project        = "%{project}"
  rollout_id     = "%{rollout_id}"
  traffic_percent_strategy {
    percentages = {
      "%{config_id_1}" = %{pct_1}
    }
  }
  openapi_config = <<EOF
`+testAccEndpointsService_rolloutOpenAPITemplate+`EOF
}
`, context)
}

func testAccEndpointsService_rolloutTrafficSplit(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_endpoints_service" "endpoints_service" {
  service_name   = "tf-test-%{random_suffix}.endpoints.%{project}.cloud.goog"
  project        = "%{project}"
  rollout_id     = "%{rollout_id}"
  traffic_percent_strategy {
    percentages = {
      "%{config_id_1}" = %{pct_1}
      "%{config_id_2}" = %{pct_2}
    }
  }
  openapi_config = <<EOF
`+testAccEndpointsService_rolloutOpenAPITemplate+`EOF
}
`, context)
}

func testAccEndpointsService_basic(serviceId, project, rev string) string {
	return fmt.Sprintf(`
resource "google_endpoints_service" "endpoints_service" {
  service_name   = "%s.endpoints.%s.cloud.goog"
  project        = "%s"
  openapi_config = <<EOF
swagger: "2.0"
info:
  description: "A simple Google Cloud Endpoints API example."
  title: "Endpoints Example, rev. %s"
  version: "1.0.0"
host: "%s.endpoints.%s.cloud.goog"
basePath: "/"
consumes:
- "application/json"
produces:
- "application/json"
schemes:
- "https"
paths:
  "/echo":
    post:
      description: "Echo back a given message."
      operationId: "echo"
      produces:
      - "application/json"
      responses:
        200:
          description: "Echo"
          schema:
            $ref: "#/definitions/echoMessage"
      parameters:
      - description: "Message to echo"
        in: body
        name: message
        required: true
        schema:
          $ref: "#/definitions/echoMessage"
      security:
      - api_key: []
definitions:
  echoMessage:
    properties:
      message:
        type: "string"
EOF

}
`, serviceId, project, project, rev, serviceId, project)
}

func testAccEndpointsService_grpc(serviceId, project string) string {
	return fmt.Sprintf(`
resource "google_endpoints_service" "endpoints_service" {
  service_name = "%s.endpoints.%s.cloud.goog"
  project      = "%s"
  grpc_config  = <<EOF
type: google.api.Service
config_version: 3
name: %s.endpoints.%s.cloud.goog
usage:
  rules:
  - selector: endpoints.examples.bookstore.Bookstore.ListShelves
    allow_unregistered_calls: true
EOF

  protoc_output_base64 = filebase64("test-fixtures/test_api_descriptor.pb")
}
`, serviceId, project, project, serviceId, project)
}

func testAccEndpointsService_grpcNotPreComputeConfigIdByGrpcConfig(serviceId, project, parent, description string) string {
	return fmt.Sprintf(`
resource "google_tags_tag_key" "key1" {
  parent      = "%s"
  short_name  = "endpoints-%s-1"
  description = "%s"
}

resource "google_tags_tag_key" "key2" {
  parent      = "%s"
  short_name  = "endpoints-%s-2"
  lifecycle {
    replace_triggered_by = [google_tags_tag_key.key1.description]
  }
}

resource "google_endpoints_service" "endpoints_service" {
  service_name = "%s.endpoints.%s.cloud.goog"
  project      = "%s"
  grpc_config  = <<EOF
type: google.api.Service
config_version: 3
name: %s.endpoints.%s.cloud.goog
title: Test ${google_tags_tag_key.key2.namespaced_name}
usage:
  rules:
  - selector: endpoints.examples.bookstore.Bookstore.ListShelves
    allow_unregistered_calls: true
EOF

  protoc_output_base64 = filebase64("test-fixtures/test_api_descriptor.pb")
}
`,
		parent,
		serviceId,
		description,
		parent,
		serviceId,
		serviceId,
		project,
		project,
		serviceId,
		project,
	)
}

func testAccEndpointsService_openapiNotPreComputeConfigId(serviceId, project, parent, description string) string {
	return fmt.Sprintf(`
resource "google_tags_tag_key" "key1" {
  parent      = "%s"
  short_name  = "endpoints-%s-1"
  description = "%s"
}

resource "google_tags_tag_key" "key2" {
  parent      = "%s"
  short_name  = "endpoints-%s-2"
  lifecycle {
    replace_triggered_by = [google_tags_tag_key.key1.description]
  }
}
resource "google_endpoints_service" "endpoints_service" {
  service_name   = "%s.endpoints.%s.cloud.goog"
  project        = "%s"
  openapi_config = <<EOF
swagger: "2.0"
info:
  description: "${google_tags_tag_key.key2.namespaced_name}"
  title: "Endpoints Example, rev. 1"
  version: "1.0.0"
host: "%s.endpoints.%s.cloud.goog"
basePath: "/"
consumes:
- "application/json"
produces:
- "application/json"
schemes:
- "https"
paths:
  "/echo":
    post:
      description: "Echo back a given message."
      operationId: "echo"
      produces:
      - "application/json"
      responses:
        200:
          description: "Echo"
          schema:
            $ref: "#/definitions/echoMessage"
      parameters:
      - description: "Message to echo"
        in: body
        name: message
        required: true
        schema:
          $ref: "#/definitions/echoMessage"
      security:
      - api_key: []
definitions:
  echoMessage:
    properties:
      message:
        type: "string"
EOF

}

`,
		parent,
		serviceId,
		description,
		parent,
		serviceId,
		serviceId,
		project,
		project,
		serviceId,
		project,
	)
}

func testAccCheckEndpointExistsByName(t *testing.T, serviceId string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)
		service, err := servicemanagement.NewClient(config, config.UserAgent).Services.GetConfig(
			fmt.Sprintf("%s.endpoints.%s.cloud.goog", serviceId, config.Project)).Do()
		if err != nil {
			return err
		}
		if service != nil {
			return nil
		} else {
			return fmt.Errorf("Service %s.endpoints.%s.cloud.goog does not seem to exist.", serviceId, config.Project)
		}
	}
}

func testAccCheckEndpointServiceDestroyProducer(t *testing.T) func(s *terraform.State) error {
	return func(s *terraform.State) error {
		config := acctest.GoogleProviderConfig(t)

		for name, rs := range s.RootModule().Resources {
			if strings.HasPrefix(name, "data.") {
				continue
			}
			if rs.Type != "google_endpoints_service" {
				continue
			}

			serviceName := rs.Primary.Attributes["service_name"]
			service, err := servicemanagement.NewClient(config, config.UserAgent).Services.GetConfig(serviceName).Do()
			if err != nil {
				// ServiceManagement returns 403 if service doesn't exist.
				if !transport_tpg.IsGoogleApiErrorWithCode(err, 403) {
					return err
				}
			}
			if service != nil {
				return fmt.Errorf("expected service %q to have been destroyed, got %+v", service.Name, service)
			}
		}
		return nil
	}
}
