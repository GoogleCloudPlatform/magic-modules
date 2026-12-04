package vertexai_test

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	"github.com/hashicorp/terraform-provider-google/google/services/vertexai"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestAccVertexAIEndpointDeployedModel_invalidID(t *testing.T) {
	t.Parallel()

	invalidIDError := regexp.MustCompile(`"deployed_model_id".*doesn't match regexp`)
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config:      testAccVertexAIEndpointDeployedModel_invalidID(`""`),
				PlanOnly:    true,
				ExpectError: invalidIDError,
			},
			{
				Config:      testAccVertexAIEndpointDeployedModel_invalidID(`"abc"`),
				PlanOnly:    true,
				ExpectError: invalidIDError,
			},
			{
				Config:      testAccVertexAIEndpointDeployedModel_invalidID(`"12345678901"`),
				PlanOnly:    true,
				ExpectError: invalidIDError,
			},
			{
				Config:      testAccVertexAIEndpointDeployedModel_invalidID("terraform_data.empty_id.output"),
				ExpectError: invalidIDError,
			},
		},
	})
}

func TestAccVertexAIEndpointDeployedModel_mutation(t *testing.T) {
	t.Parallel()

	sourceModel := vertexai.BootstrapVertexAIModel(t, "us-central1")
	suffix := acctest.RandString(t, 10)
	// A fixed deployed model ID can become unusable in a project after an aborted
	// deployment (deploys then fail with INTERNAL), so use a random ID per test.
	deployedModelID := fmt.Sprintf("%d", acctest.RandIntRange(t, 1000000000, 2147483647))
	trafficSplit := fmt.Sprintf(`{"%s":100}`, deployedModelID)
	quotedTrafficSplit := strconv.Quote(trafficSplit)
	// Each step uses a literal context so test-reader can track field changes.
	defaultsContext := map[string]interface{}{
		"source_model":      sourceModel,
		"suffix":            suffix,
		"deployed_model_id": deployedModelID,
		"min_replicas":      1,
		"max_replicas":      nil,
		"required_replicas": nil,
		"metric_name":       "aiplatform.googleapis.com/prediction/online/cpu/utilization",
		"target":            nil,
		"container_logging": false,
		"traffic_split":     nil,
	}
	raisedMinContext := map[string]interface{}{
		"source_model":      sourceModel,
		"suffix":            suffix,
		"deployed_model_id": deployedModelID,
		"min_replicas":      2,
		"max_replicas":      nil,
		"required_replicas": nil,
		"metric_name":       "aiplatform.googleapis.com/prediction/online/cpu/utilization",
		"target":            nil,
		"container_logging": false,
		"traffic_split":     nil,
	}
	updatedContext := map[string]interface{}{
		"source_model":      sourceModel,
		"suffix":            suffix,
		"deployed_model_id": deployedModelID,
		"min_replicas":      2,
		"max_replicas":      3,
		"required_replicas": 2,
		"metric_name":       "aiplatform.googleapis.com/prediction/online/request_count",
		"target":            75,
		"container_logging": true,
		"traffic_split":     quotedTrafficSplit,
	}
	restoredContext := map[string]interface{}{
		"source_model":      sourceModel,
		"suffix":            suffix,
		"deployed_model_id": deployedModelID,
		"min_replicas":      1,
		"max_replicas":      1,
		"required_replicas": 1,
		"metric_name":       "aiplatform.googleapis.com/prediction/online/cpu/utilization",
		"target":            60,
		"container_logging": false,
		"traffic_split":     quotedTrafficSplit,
	}
	clearedTrafficContext := map[string]interface{}{
		"source_model":      sourceModel,
		"suffix":            suffix,
		"deployed_model_id": deployedModelID,
		"min_replicas":      1,
		"max_replicas":      1,
		"required_replicas": 1,
		"metric_name":       "aiplatform.googleapis.com/prediction/online/cpu/utilization",
		"target":            60,
		"container_logging": false,
		"traffic_split":     `"{}"`,
	}
	omittedTrafficContext := map[string]interface{}{
		"source_model":      sourceModel,
		"suffix":            suffix,
		"deployed_model_id": deployedModelID,
		"min_replicas":      1,
		"max_replicas":      1,
		"required_replicas": 1,
		"metric_name":       "aiplatform.googleapis.com/prediction/online/cpu/utilization",
		"target":            60,
		"container_logging": false,
		"traffic_split":     nil,
	}
	const resourceName = "google_vertex_ai_endpoint_deployed_model.model"
	expectUpdate := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
		},
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVertexAIEndpointDeployedModelDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// max_replica_count, required_replica_count and target are omitted so
				// the API defaults are read back.
				Config: testAccVertexAIEndpointDeployedModel_mutation(defaultsContext),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "display_name", "Terraform deployed model"),
					resource.TestCheckResourceAttr(resourceName, "enable_access_logging", "true"),
					resource.TestCheckResourceAttr(resourceName, "enable_container_logging", "false"),
					resource.TestCheckResourceAttr(resourceName, "region", "us-central1"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.max_replica_count", "1"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.machine_spec.0.reservation_affinity.0.reservation_affinity_type", "NO_RESERVATION"),
					resource.TestCheckResourceAttrWith(resourceName, "status.0.available_replica_count", func(v string) error {
						count, err := strconv.Atoi(v)
						if err != nil {
							return err
						}
						if count < 1 {
							return fmt.Errorf("available_replica_count = %d, want at least 1", count)
						}
						return nil
					}),
					// The omitted field stays unset (0 in state); the API still
					// waits for min_replica_count replicas before reporting success.
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.required_replica_count", "0"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.0.target", "60"),
				),
			},
			{
				// Raising min_replica_count while max_replica_count is omitted must not
				// leave the deployment with fewer maximum than minimum replicas.
				Config:           testAccVertexAIEndpointDeployedModel_mutation(raisedMinContext),
				ConfigPlanChecks: expectUpdate,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.min_replica_count", "2"),
					resource.TestCheckResourceAttrWith(resourceName, "dedicated_resources.0.max_replica_count", func(v string) error {
						if n, err := strconv.Atoi(v); err != nil || n < 2 {
							return fmt.Errorf("max_replica_count = %q, want at least min_replica_count (2)", v)
						}
						return nil
					}),
				),
			},
			{
				// The remaining mutable fields change together and the endpoint starts
				// routing traffic to the deployed model, without replacing the deployment.
				Config:           testAccVertexAIEndpointDeployedModel_mutation(updatedContext),
				ConfigPlanChecks: expectUpdate,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.min_replica_count", "2"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.max_replica_count", "3"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.required_replica_count", "2"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.0.metric_name", "aiplatform.googleapis.com/prediction/online/request_count"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.0.target", "75"),
					resource.TestCheckResourceAttr(resourceName, "enable_container_logging", "true"),
					resource.TestCheckResourceAttr("google_vertex_ai_endpoint.endpoint", "traffic_split", trafficSplit),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				// The API omits the model version suffix, so import cannot
				// reconstruct the numeric pin. Plan diff suppression covers it.
				ImportStateVerifyIgnore: []string{"model"},
			},
			{
				// The target is set explicitly because removing it retains the
				// existing value rather than resetting to the API default.
				Config:           testAccVertexAIEndpointDeployedModel_mutation(restoredContext),
				ConfigPlanChecks: expectUpdate,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.min_replica_count", "1"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.max_replica_count", "1"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.required_replica_count", "1"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.0.metric_name", "aiplatform.googleapis.com/prediction/online/cpu/utilization"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.0.target", "60"),
					resource.TestCheckResourceAttr(resourceName, "enable_container_logging", "false"),
				),
			},
			{
				// The API rejects empty autoscaling metrics, so removing the block
				// keeps the current metrics without an update.
				Config: testAccVertexAIEndpointDeployedModel_mutationWithoutAutoscalingMetricSpecs(restoredContext),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "dedicated_resources.0.autoscaling_metric_specs.0.metric_name", "aiplatform.googleapis.com/prediction/online/cpu/utilization"),
				),
			},
			{
				// Deletion never changes the endpoint's traffic split, so clear it
				// before the deployment is destroyed.
				Config: testAccVertexAIEndpointDeployedModel_mutationWithoutAutoscalingMetricSpecs(clearedTrafficContext),
				Check:  resource.TestCheckResourceAttr("google_vertex_ai_endpoint.endpoint", "traffic_split", ""),
				// The API omits an empty split. Remove "{}" in the next step, as
				// documented by the endpoint resource, to restore an empty plan.
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_vertex_ai_endpoint.endpoint", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					},
				},
			},
			{
				Config: testAccVertexAIEndpointDeployedModel_mutationWithoutAutoscalingMetricSpecs(omittedTrafficContext),
				Check:  resource.TestCheckResourceAttr("google_vertex_ai_endpoint.endpoint", "traffic_split", ""),
			},
		},
	})
}

func TestAccVertexAIEndpointDeployedModel_multipleModels(t *testing.T) {
	t.Parallel()

	sourceModel := vertexai.BootstrapVertexAIModel(t, "us-central1")
	suffix := acctest.RandString(t, 10)
	// Consecutive IDs with the same number of digits keep the traffic split's
	// JSON keys in the order the API returns them.
	id := acctest.RandIntRange(t, 1000000000, 2147483646)
	idA, idB := fmt.Sprintf("%d", id), fmt.Sprintf("%d", id+1)
	splitAB := fmt.Sprintf(`{"%s":50,"%s":50}`, idA, idB)
	splitA := fmt.Sprintf(`{"%s":100}`, idA)
	context := func(includeB bool, trafficSplit interface{}) map[string]interface{} {
		return map[string]interface{}{
			"source_model":  sourceModel,
			"suffix":        suffix,
			"id_a":          idA,
			"id_b":          idB,
			"include_b":     includeB,
			"traffic_split": trafficSplit,
		}
	}
	const (
		modelA       = "google_vertex_ai_endpoint_deployed_model.a"
		modelB       = "google_vertex_ai_endpoint_deployed_model.b.0"
		endpointName = "google_vertex_ai_endpoint.endpoint"
	)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckVertexAIEndpointDeployedModelDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				// Both models are deployed to the same endpoint concurrently. The
				// first uses the API's default machine type and the model's
				// `default` version alias, neither of which may cause a diff. The
				// second pins a model version, which must not cause a diff either,
				// sets a region matching the endpoint's, and runs on spot VMs as a
				// custom service account.
				Config: testAccVertexAIEndpointDeployedModel_multipleModels(context(true, nil)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(modelA, "deployed_model_id", idA),
					resource.TestMatchResourceAttr(modelA, "model", regexp.MustCompile(`@default$`)),
					resource.TestCheckResourceAttr(modelA, "model_version_id", "1"),
					resource.TestCheckResourceAttr(modelA, "dedicated_resources.0.machine_spec.0.machine_type", "n1-standard-2"),
					resource.TestCheckResourceAttr(modelB, "deployed_model_id", idB),
					resource.TestCheckResourceAttr(modelB, "model_version_id", "1"),
					resource.TestCheckResourceAttr(modelB, "region", "us-central1"),
					resource.TestCheckResourceAttr(modelB, "dedicated_resources.0.spot", "true"),
					resource.TestCheckResourceAttrPair(modelB, "service_account", "google_service_account.deployed_model", "email"),
				),
			},
			{
				Config: testAccVertexAIEndpointDeployedModel_multipleModels(context(true, strconv.Quote(splitAB))),
				Check:  resource.TestCheckResourceAttr(endpointName, "traffic_split", splitAB),
			},
			{
				// The API refuses to undeploy a model that still receives traffic.
				Config:      testAccVertexAIEndpointDeployedModel_multipleModels(context(false, strconv.Quote(splitAB))),
				ExpectError: regexp.MustCompile(`(?i)traffic`),
			},
			{
				// Stop routing traffic to the model before removing it.
				Config: testAccVertexAIEndpointDeployedModel_multipleModels(context(true, strconv.Quote(splitA))),
				Check:  resource.TestCheckResourceAttr(endpointName, "traffic_split", splitA),
			},
			{
				// Removing a model without traffic leaves the endpoint's split unchanged.
				Config: testAccVertexAIEndpointDeployedModel_multipleModels(context(false, strconv.Quote(splitA))),
				Check:  resource.TestCheckResourceAttr(endpointName, "traffic_split", splitA),
			},
			{
				// Clear the split so the remaining deployment can be destroyed.
				Config: testAccVertexAIEndpointDeployedModel_multipleModels(context(false, strconv.Quote("{}"))),
				Check:  resource.TestCheckResourceAttr(endpointName, "traffic_split", ""),
				// The API omits an empty split. Remove "{}" in the next step, as
				// documented by the endpoint resource, to restore an empty plan.
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(endpointName, plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction(modelA, plancheck.ResourceActionNoop),
					},
				},
			},
			{
				Config: testAccVertexAIEndpointDeployedModel_multipleModels(context(false, nil)),
				Check:  resource.TestCheckResourceAttr(endpointName, "traffic_split", ""),
			},
		},
	})
}

func TestAccVertexAIEndpointDeployedModel_aliasReassignment(t *testing.T) {
	t.Parallel()

	sourceModel := vertexai.BootstrapVertexAIModel(t, "us-central1")
	suffix := acctest.RandString(t, 10)
	modelID := "tf-test-alias-" + suffix
	modelName := fmt.Sprintf("projects/%s/locations/us-central1/models/%s", envvar.GetTestProjectFromEnv(), modelID)
	deployedModelID := fmt.Sprintf("%d", acctest.RandIntRange(t, 1000000000, 2147483647))
	context := func(versionAliases string) map[string]interface{} {
		return map[string]interface{}{
			"source_model":      sourceModel,
			"suffix":            suffix,
			"model_id":          modelID,
			"deployed_model_id": deployedModelID,
			"version_aliases":   versionAliases,
		}
	}
	const (
		modelResource         = "google_vertex_ai_model.model"
		deployedModelResource = "google_vertex_ai_endpoint_deployed_model.model"
	)

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			testAccCheckVertexAIEndpointDeployedModelDestroyProducer(t),
			testAccCheckVertexAIModelDestroyProducer(t),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccVertexAIEndpointDeployedModel_aliasReassignment(context(`["candidate"]`)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(modelResource, "version_id", "1"),
					resource.TestCheckTypeSetElemAttr(modelResource, "version_aliases.*", "candidate"),
					resource.TestCheckResourceAttr(deployedModelResource, "model_version_id", "1"),
					resource.TestMatchResourceAttr(deployedModelResource, "model", regexp.MustCompile(`@candidate$`)),
				),
			},
			{
				// Refresh the model's aliases before checking the plan. A plan-only
				// step would check the stale state first and skip PreApply and Check.
				PreConfig: func() {
					reassignVertexAIModelVersionAliasForTest(t, modelName, "1")
				},
				Config: testAccVertexAIEndpointDeployedModel_aliasReassignment(context("[]")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(modelResource, plancheck.ResourceActionNoop),
						plancheck.ExpectResourceAction(deployedModelResource, plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(modelResource, "version_id", "1"),
					resource.TestCheckResourceAttr(modelResource, "version_aliases.#", "0"),
					resource.TestCheckResourceAttr(deployedModelResource, "model_version_id", "1"),
					resource.TestMatchResourceAttr(deployedModelResource, "model", regexp.MustCompile(`@candidate$`)),
				),
			},
		},
	})
}

func testAccVertexAIEndpointDeployedModel_invalidID(id string) string {
	// Prevent a regressed validation from creating an untracked deployment.
	return fmt.Sprintf(`
provider "google" {
  vertex_ai_custom_endpoint = "http://127.0.0.1:1/v1/"
}

resource "terraform_data" "empty_id" {
  input = ""
}

resource "google_vertex_ai_endpoint_deployed_model" "model" {
  endpoint          = "projects/test-project/locations/us-central1/endpoints/123"
  region            = "us-central1"
  deployed_model_id = %s
  model             = "projects/test-project/locations/us-central1/models/123"

  dedicated_resources {
    machine_spec {
      machine_type = "n1-standard-2"
    }

    min_replica_count = 1
  }
}
`, id)
}

func testAccVertexAIEndpointDeployedModel_multipleModels(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_endpoint_deployed_model" "a" {
  endpoint          = google_vertex_ai_endpoint.endpoint.id
  deployed_model_id = "%{id_a}"
  model             = "${google_vertex_ai_model.model.id}@default"

  dedicated_resources {
    machine_spec {}

    min_replica_count = 1
    max_replica_count = 1
  }
}

resource "google_vertex_ai_endpoint_deployed_model" "b" {
  count             = %{include_b} ? 1 : 0
  endpoint          = google_vertex_ai_endpoint.endpoint.id
  region            = "us-central1"
  deployed_model_id = "%{id_b}"
  model             = "${google_vertex_ai_model.model.id}@1"
  service_account   = google_service_account.deployed_model.email

  dedicated_resources {
    machine_spec {
      machine_type = "n1-standard-2"
    }

    min_replica_count = 1
    max_replica_count = 1
    spot              = true
  }
}

resource "google_service_account" "deployed_model" {
  account_id   = "tf-test-dm-%{suffix}"
  display_name = "Vertex AI deployed model"
}

resource "google_vertex_ai_endpoint" "endpoint" {
  name          = "tf-test-multi-%{suffix}"
  display_name  = "Terraform deployed models endpoint"
  location      = "us-central1"
  region        = "us-central1"
  traffic_split = %{traffic_split}
}

resource "google_vertex_ai_model" "model" {
  model_id     = "tf-test-multi-%{suffix}"
  region       = "us-central1"
  source_model = "%{source_model}"
}
`, context)
}

func testAccVertexAIEndpointDeployedModel_mutation(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_endpoint_deployed_model" "model" {
  endpoint                 = google_vertex_ai_endpoint.endpoint.id
  deployed_model_id        = "%{deployed_model_id}"
  model                    = "${google_vertex_ai_model.model.id}@${google_vertex_ai_model.model.version_id}"
  display_name             = "Terraform deployed model"
  enable_access_logging    = true
  enable_container_logging = %{container_logging}

  dedicated_resources {
    machine_spec {
      machine_type = "n1-standard-2"

      reservation_affinity {
        reservation_affinity_type = "NO_RESERVATION"
      }
    }

    min_replica_count      = %{min_replicas}
    max_replica_count      = %{max_replicas}
    required_replica_count = %{required_replicas}
    autoscaling_metric_specs {
      metric_name = "%{metric_name}"
      target      = %{target}
    }
  }
}

resource "google_vertex_ai_endpoint" "endpoint" {
  name          = "tf-test-deployment-%{suffix}"
  display_name  = "Terraform deployed model endpoint"
  location      = "us-central1"
  region        = "us-central1"
  traffic_split = %{traffic_split}
}

resource "google_vertex_ai_model" "model" {
  model_id     = "tf-test-deployment-%{suffix}"
  region       = "us-central1"
  source_model = "%{source_model}"
}
`, context)
}

func testAccVertexAIEndpointDeployedModel_mutationWithoutAutoscalingMetricSpecs(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_endpoint_deployed_model" "model" {
  endpoint                 = google_vertex_ai_endpoint.endpoint.id
  deployed_model_id        = "%{deployed_model_id}"
  model                    = "${google_vertex_ai_model.model.id}@${google_vertex_ai_model.model.version_id}"
  display_name             = "Terraform deployed model"
  enable_access_logging    = true
  enable_container_logging = %{container_logging}

  dedicated_resources {
    machine_spec {
      machine_type = "n1-standard-2"

      reservation_affinity {
        reservation_affinity_type = "NO_RESERVATION"
      }
    }

    min_replica_count      = %{min_replicas}
    max_replica_count      = %{max_replicas}
    required_replica_count = %{required_replicas}
  }
}

resource "google_vertex_ai_endpoint" "endpoint" {
  name          = "tf-test-deployment-%{suffix}"
  display_name  = "Terraform deployed model endpoint"
  location      = "us-central1"
  region        = "us-central1"
  traffic_split = %{traffic_split}
}

resource "google_vertex_ai_model" "model" {
  model_id     = "tf-test-deployment-%{suffix}"
  region       = "us-central1"
  source_model = "%{source_model}"
}
`, context)
}

func testAccVertexAIEndpointDeployedModel_aliasReassignment(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_vertex_ai_endpoint_deployed_model" "model" {
  endpoint          = google_vertex_ai_endpoint.endpoint.id
  deployed_model_id = "%{deployed_model_id}"
  model             = "${google_vertex_ai_model.model.id}@candidate"

  dedicated_resources {
    machine_spec {
      machine_type = "n1-standard-2"
    }

    min_replica_count = 1
    max_replica_count = 1
  }
}

resource "google_vertex_ai_endpoint" "endpoint" {
  name         = "tf-test-alias-%{suffix}"
  display_name = "Terraform alias reassignment endpoint"
  location     = "us-central1"
  region       = "us-central1"
}

resource "google_vertex_ai_model" "model" {
  model_id        = "%{model_id}"
  region          = "us-central1"
  source_model    = "%{source_model}"
  version_aliases = %{version_aliases}
}
`, context)
}

// The GPU example needs a GPU-serving copy source instead of the shared CPU model.
func uploadVertexAIGPUModelForTest(t *testing.T, suffix string) string {
	t.Helper()
	const region = "us-central1"
	project := envvar.GetTestProjectFromEnv()
	parent := fmt.Sprintf("projects/%s/locations/%s", project, region)
	modelID := "tf-test-deployed-model-gpu-src-" + suffix
	modelName := parent + "/models/" + modelID
	if acctest.IsVcrReplaying() {
		return modelName
	}

	config := transport_tpg.BootstrapConfig(t)
	apiURL := strings.ReplaceAll(transport_tpg.BaseUrl(vertexai.Product, config), "{{region}}", region)
	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    apiURL + parent + "/models:upload",
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"modelId": modelID,
			"model": map[string]interface{}{
				"displayName": modelID,
				"artifactUri": "gs://cloud-samples-data/vertex-ai/model-deployment/models/resnet",
				"containerSpec": map[string]interface{}{
					"imageUri": "us-docker.pkg.dev/vertex-ai/prediction/tf2-gpu.2-15:latest",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Error uploading GPU source model %q: %s", modelName, err)
	}
	t.Cleanup(func() {
		op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
			Config:    config,
			Method:    "DELETE",
			Project:   project,
			RawURL:    apiURL + modelName,
			UserAgent: config.UserAgent,
		})
		if transport_tpg.IsGoogleApiErrorWithCode(err, 404) {
			return
		}
		if err != nil {
			t.Errorf("Error deleting GPU source model %q: %s", modelName, err)
			return
		}
		if name, ok := op["name"].(string); !ok || name == "" {
			t.Errorf("Deleting GPU source model %q did not return an operation: %#v", modelName, op)
			return
		}
		if err := vertexai.VertexAIOperationWaitTime(config, op, project, region, "Deleting GPU source model", config.UserAgent, 5*time.Minute); err != nil {
			t.Errorf("Error waiting for deletion of GPU source model %q: %s", modelName, err)
		}
	})
	if name, ok := op["name"].(string); !ok || name == "" {
		t.Fatalf("Uploading GPU source model %q did not return an operation: %#v", modelName, op)
	}
	if err := vertexai.VertexAIOperationWaitTime(config, op, project, region, "Uploading GPU source model", config.UserAgent, 20*time.Minute); err != nil {
		t.Fatalf("Error waiting for GPU source model %q: %s", modelName, err)
	}
	return modelName
}

func reassignVertexAIModelVersionAliasForTest(t *testing.T, modelName, versionID string) {
	t.Helper()

	const region = "us-central1"
	project := envvar.GetTestProjectFromEnv()
	config := acctest.GoogleProviderConfig(t)
	if config == nil {
		t.Fatal("Vertex AI provider config is unavailable")
	}
	apiURL := strings.ReplaceAll(transport_tpg.BaseUrl(vertexai.Product, config), "{{region}}", region)

	op, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    apiURL + fmt.Sprintf("projects/%s/locations/%s/models:upload", project, region),
		UserAgent: config.UserAgent,
		Body: map[string]interface{}{
			"parentModel": modelName,
			"model": map[string]interface{}{
				"displayName": "alias reassignment test version",
				"artifactUri": "gs://cloud-samples-data/vertex-ai/model-deployment/models/resnet",
				"containerSpec": map[string]interface{}{
					"imageUri": "us-docker.pkg.dev/vertex-ai/prediction/tf2-cpu.2-12:latest",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Error uploading a new version of Vertex AI model %q: %s", modelName, err)
	}

	var response map[string]interface{}
	if err := vertexai.VertexAIOperationWaitTimeWithResponse(config, op, &response, project, region, "Uploading a new Vertex AI model version", config.UserAgent, 20*time.Minute); err != nil {
		t.Fatalf("Error waiting for a new version of Vertex AI model %q: %s", modelName, err)
	}
	newVersionID, ok := response["modelVersionId"].(string)
	if !ok || newVersionID == "" || newVersionID == versionID {
		t.Fatalf("Uploading a new version of Vertex AI model %q did not return a new modelVersionId: %#v", modelName, response)
	}
	versionName := modelName + "@" + newVersionID

	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    apiURL + modelName + "@" + versionID + ":mergeVersionAliases",
		UserAgent: config.UserAgent,
		Body:      map[string]interface{}{"versionAliases": []string{"-candidate"}},
	})
	if err != nil {
		t.Fatalf("Error removing alias candidate from Vertex AI model %q version %q: %s", modelName, versionID, err)
	}

	_, err = transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "POST",
		Project:   project,
		RawURL:    apiURL + versionName + ":mergeVersionAliases",
		UserAgent: config.UserAgent,
		Body:      map[string]interface{}{"versionAliases": []string{"candidate"}},
	})
	if err != nil {
		t.Fatalf("Error assigning alias candidate to Vertex AI model version %q: %s", versionName, err)
	}

	aliasTarget, err := transport_tpg.SendRequest(transport_tpg.SendRequestOptions{
		Config:    config,
		Method:    "GET",
		Project:   project,
		RawURL:    apiURL + modelName + "@candidate",
		UserAgent: config.UserAgent,
	})
	if err != nil {
		t.Fatalf("Error reading Vertex AI model %q through alias candidate: %s", modelName, err)
	}
	if got, ok := aliasTarget["versionId"].(string); !ok || got != newVersionID {
		t.Fatalf("Vertex AI model alias candidate resolved to version ID %q, want %q", got, newVersionID)
	}
}
