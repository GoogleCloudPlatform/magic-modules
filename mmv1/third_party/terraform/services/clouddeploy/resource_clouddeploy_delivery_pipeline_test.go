package clouddeploy_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/hashicorp/terraform-provider-google/google/acctest"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
	_ "github.com/hashicorp/terraform-provider-google/google/services/clouddeploy"
)

func TestAccClouddeployDeliveryPipeline_withAnalysis(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_withAnalysis(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.canary.0.canary_deployment.0.analysis.0.duration", "3600s"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.canary.0.canary_deployment.0.analysis.0.google_cloud.0.alert_policy_checks.0.id", "alert-check"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.canary.0.canary_deployment.0.analysis.0.custom_checks.0.id", "custom-check"),
				),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_withAnalysis_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_withAnalysis_unsetOptionals(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_withAnalysis_unsetGoogleCloud(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_withAnalysis_unsetCustomChecks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_withAnalysis_unsetAnalysis(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_withAnalysis(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "basic description"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
            analysis {
              duration = "3600s"
              google_cloud {
                alert_policy_checks {
                  id = "alert-check"
                  alert_policies = ["projects/%{project_name}/alertPolicies/my-policy"]
                  labels = {
                    env = "prod"
                  }
                }
              }
              custom_checks {
                id = "custom-check"
                frequency = "300s"
                task {
                  container {
                    image = "my-image"
                    command = ["echo"]
                    args = ["hello"]
                    env = {
                      KEY = "VALUE"
                    }
                  }
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_withAnalysis_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "basic description"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
            analysis {
              duration = "1800s"
              google_cloud {
                alert_policy_checks {
                  id             = "alert-check-2"
                  alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                  labels = {
                    env = "staging"
                  }
                }
              }
              custom_checks {
                id        = "custom-check-2"
                frequency = "600s"
                task {
                  container {
                    image   = "my-image-v2"
                    command = ["sh"]
                    args    = ["-c", "echo hello-v2"]
                    env = {
                      KEY = "VALUE2"
                    }
                  }
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_withAnalysis_unsetOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "basic description"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
            analysis {
              duration = "1800s"
              google_cloud {
                alert_policy_checks {
                  id             = "alert-check-2"
                  alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                }
              }
              custom_checks {
                id = "custom-check-2"
                # Cloud Deploy rejects omitted frequency with "custom check frequency of 0 seconds is less than the minimum of 300 seconds".
                frequency = "600s"
                task {
                  container {
                    image = "my-image-v2"
                  }
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_withAnalysis_unsetGoogleCloud(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "basic description"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
            analysis {
              duration = "1800s"
              custom_checks {
                id = "custom-check-2"
                # Cloud Deploy rejects omitted frequency with "custom check frequency of 0 seconds is less than the minimum of 300 seconds".
                frequency = "600s"
                task {
                  container {
                    image = "my-image-v2"
                  }
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_withAnalysis_unsetCustomChecks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "basic description"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
            analysis {
              duration = "1800s"
              google_cloud {
                alert_policy_checks {
                  id             = "alert-check-2"
                  alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_withAnalysis_unsetAnalysis(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "basic description"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func TestAccClouddeployDeliveryPipeline_withPredeployTasks(t *testing.T) {
	t.Parallel()
	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}
	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_withPredeployTasks(context),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.standard.0.predeploy.0.tasks.0.container.0.image", "gcr.io/my-project/my-image"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.standard.0.predeploy.0.tasks.0.container.0.command.0", "echo"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.standard.0.predeploy.0.tasks.0.container.0.args.0", "hello"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.standard.0.postdeploy.0.tasks.0.container.0.image", "gcr.io/my-project/my-cleanup-image"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.standard.0.postdeploy.0.tasks.0.container.0.command.0", "cleanup"),
					resource.TestCheckResourceAttr("google_clouddeploy_delivery_pipeline.primary", "serial_pipeline.0.stages.0.strategy.0.standard.0.postdeploy.0.tasks.0.container.0.args.0", "--all"),
				),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_withPredeployTasks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location = "%{region}"
  name     = "tf-test-pipeline%{random_suffix}"

  description = "test predeploy and postdeploy tasks"

  project = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          predeploy {
            tasks {
              container {
                image   = "gcr.io/my-project/my-image"
                command = ["echo"]
                args    = ["hello"]
              }
            }
          }
          postdeploy {
            tasks {
              container {
                image   = "gcr.io/my-project/my-cleanup-image"
                command = ["cleanup"]
                args    = ["--all"]
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func TestAccClouddeployDeliveryPipeline_standardTaskHooks(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_standardTaskHooks_full(context),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardTaskHooks_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardTaskHooks_unsetOptionals(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardTaskHooks_unsetHooks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_standardTaskHooks_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-tasks%{random_suffix}"
  description = "standard task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          predeploy {
            tasks {
              container {
                image   = "gcr.io/my-project/predeploy-v1"
                command = ["echo"]
                args    = ["predeploy-v1"]
                env = {
                  STAGE = "pre"
                }
              }
            }
          }
          postdeploy {
            tasks {
              container {
                image   = "gcr.io/my-project/postdeploy-v1"
                command = ["echo"]
                args    = ["postdeploy-v1"]
                env = {
                  STAGE = "post"
                }
              }
            }
          }
          verify_config {
            tasks {
              container {
                image   = "gcr.io/my-project/verify-v1"
                command = ["echo"]
                args    = ["verify-v1"]
                env = {
                  STAGE = "verify"
                }
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardTaskHooks_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-tasks%{random_suffix}"
  description = "standard task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          predeploy {
            tasks {
              container {
                image   = "gcr.io/my-project/predeploy-v2"
                command = ["sh"]
                args    = ["-c", "echo predeploy-v2"]
                env = {
                  STAGE = "pre-v2"
                }
              }
            }
          }
          postdeploy {
            tasks {
              container {
                image   = "gcr.io/my-project/postdeploy-v2"
                command = ["sh"]
                args    = ["-c", "echo postdeploy-v2"]
                env = {
                  STAGE = "post-v2"
                }
              }
            }
          }
          verify_config {
            tasks {
              container {
                image   = "gcr.io/my-project/verify-v2"
                command = ["sh"]
                args    = ["-c", "echo verify-v2"]
                env = {
                  STAGE = "verify-v2"
                }
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardTaskHooks_unsetOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-tasks%{random_suffix}"
  description = "standard task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          predeploy {
            tasks {
              container {
                image = "gcr.io/my-project/predeploy-v2"
              }
            }
          }
          postdeploy {
            tasks {
              container {
                image = "gcr.io/my-project/postdeploy-v2"
              }
            }
          }
          verify_config {
            tasks {
              container {
                image = "gcr.io/my-project/verify-v2"
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardTaskHooks_unsetHooks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-tasks%{random_suffix}"
  description = "standard task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          verify = true
        }
      }
    }
  }
}
`, context)
}

func TestAccClouddeployDeliveryPipeline_standardAnalysis(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_standardAnalysis_full(context),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardAnalysis_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardAnalysis_unsetOptionals(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardAnalysis_unsetGoogleCloud(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardAnalysis_unsetCustomChecks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_standardAnalysis_unsetAnalysis(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_standardAnalysis_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-analysis%{random_suffix}"
  description = "standard analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          analysis {
            duration = "3600s"
            google_cloud {
              alert_policy_checks {
                id             = "alert-check-1"
                alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-1"]
                labels = {
                  env = "prod"
                }
              }
            }
            custom_checks {
              id        = "custom-check-1"
              frequency = "300s"
              task {
                container {
                  image   = "gcr.io/my-project/analysis-v1"
                  command = ["echo"]
                  args    = ["analysis-v1"]
                  env = {
                    CHECK = "v1"
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardAnalysis_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-analysis%{random_suffix}"
  description = "standard analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          analysis {
            duration = "1800s"
            google_cloud {
              alert_policy_checks {
                id             = "alert-check-2"
                alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                labels = {
                  env = "staging"
                }
              }
            }
            custom_checks {
              id        = "custom-check-2"
              frequency = "600s"
              task {
                container {
                  image   = "gcr.io/my-project/analysis-v2"
                  command = ["sh"]
                  args    = ["-c", "echo analysis-v2"]
                  env = {
                    CHECK = "v2"
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardAnalysis_unsetOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-analysis%{random_suffix}"
  description = "standard analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          analysis {
            duration = "1800s"
            google_cloud {
              alert_policy_checks {
                id             = "alert-check-2"
                alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
              }
            }
            custom_checks {
              id = "custom-check-2"
              # Cloud Deploy rejects omitted frequency with "custom check frequency of 0 seconds is less than the minimum of 300 seconds".
              frequency = "600s"
              task {
                container {
                  image = "gcr.io/my-project/analysis-v2"
                }
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardAnalysis_unsetGoogleCloud(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-analysis%{random_suffix}"
  description = "standard analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          analysis {
            duration = "1800s"
            custom_checks {
              id = "custom-check-2"
              # Cloud Deploy rejects omitted frequency with "custom check frequency of 0 seconds is less than the minimum of 300 seconds".
              frequency = "600s"
              task {
                container {
                  image = "gcr.io/my-project/analysis-v2"
                }
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardAnalysis_unsetCustomChecks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-analysis%{random_suffix}"
  description = "standard analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          analysis {
            duration = "1800s"
            google_cloud {
              alert_policy_checks {
                id             = "alert-check-2"
                alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
              }
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_standardAnalysis_unsetAnalysis(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-std-analysis%{random_suffix}"
  description = "standard analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        standard {
          verify = true
        }
      }
    }
  }
}
`, context)
}

func TestAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_full(context),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_unsetOptionals(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_unsetTasks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_unsetHooks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-canary-tasks%{random_suffix}"
  description = "canary deployment task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            predeploy {
              tasks {
                container {
                  image   = "gcr.io/my-project/predeploy-v1"
                  command = ["echo"]
                  args    = ["predeploy-v1"]
                  env = {
                    STAGE = "pre"
                  }
                }
              }
            }
            postdeploy {
              tasks {
                container {
                  image   = "gcr.io/my-project/postdeploy-v1"
                  command = ["echo"]
                  args    = ["postdeploy-v1"]
                  env = {
                    STAGE = "post"
                  }
                }
              }
            }
            verify_config {
              tasks {
                container {
                  image   = "gcr.io/my-project/verify-v1"
                  command = ["echo"]
                  args    = ["verify-v1"]
                  env = {
                    STAGE = "verify"
                  }
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-canary-tasks%{random_suffix}"
  description = "canary deployment task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            predeploy {
              tasks {
                container {
                  image   = "gcr.io/my-project/predeploy-v2"
                  command = ["sh"]
                  args    = ["-c", "echo predeploy-v2"]
                  env = {
                    STAGE = "pre-v2"
                  }
                }
              }
            }
            postdeploy {
              tasks {
                container {
                  image   = "gcr.io/my-project/postdeploy-v2"
                  command = ["sh"]
                  args    = ["-c", "echo postdeploy-v2"]
                  env = {
                    STAGE = "post-v2"
                  }
                }
              }
            }
            verify_config {
              tasks {
                container {
                  image   = "gcr.io/my-project/verify-v2"
                  command = ["sh"]
                  args    = ["-c", "echo verify-v2"]
                  env = {
                    STAGE = "verify-v2"
                  }
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_unsetOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-canary-tasks%{random_suffix}"
  description = "canary deployment task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            predeploy {
              tasks {
                container {
                  image = "gcr.io/my-project/predeploy-v2"
                }
              }
            }
            postdeploy {
              tasks {
                container {
                  image = "gcr.io/my-project/postdeploy-v2"
                }
              }
            }
            verify_config {
              tasks {
                container {
                  image = "gcr.io/my-project/verify-v2"
                }
              }
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_unsetTasks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-canary-tasks%{random_suffix}"
  description = "canary deployment task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            predeploy {
              actions = ["predeploy-action"]
            }
            postdeploy {
              actions = ["postdeploy-action"]
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_canaryDeploymentTaskHooks_unsetHooks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-canary-tasks%{random_suffix}"
  description = "canary deployment task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          canary_deployment {
            percentages = [50]
            verify      = true
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func TestAccClouddeployDeliveryPipeline_customCanaryTaskHooks(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_full(context),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_unsetOptionals(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_unsetTasks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_unsetHooks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-tasks%{random_suffix}"
  description = "custom canary task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              predeploy {
                tasks {
                  container {
                    image   = "gcr.io/my-project/predeploy-v1"
                    command = ["echo"]
                    args    = ["predeploy-v1"]
                    env = {
                      STAGE = "pre"
                    }
                  }
                }
              }
              postdeploy {
                tasks {
                  container {
                    image   = "gcr.io/my-project/postdeploy-v1"
                    command = ["echo"]
                    args    = ["postdeploy-v1"]
                    env = {
                      STAGE = "post"
                    }
                  }
                }
              }
              verify_config {
                tasks {
                  container {
                    image   = "gcr.io/my-project/verify-v1"
                    command = ["echo"]
                    args    = ["verify-v1"]
                    env = {
                      STAGE = "verify"
                    }
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-tasks%{random_suffix}"
  description = "custom canary task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              predeploy {
                tasks {
                  container {
                    image   = "gcr.io/my-project/predeploy-v2"
                    command = ["sh"]
                    args    = ["-c", "echo predeploy-v2"]
                    env = {
                      STAGE = "pre-v2"
                    }
                  }
                }
              }
              postdeploy {
                tasks {
                  container {
                    image   = "gcr.io/my-project/postdeploy-v2"
                    command = ["sh"]
                    args    = ["-c", "echo postdeploy-v2"]
                    env = {
                      STAGE = "post-v2"
                    }
                  }
                }
              }
              verify_config {
                tasks {
                  container {
                    image   = "gcr.io/my-project/verify-v2"
                    command = ["sh"]
                    args    = ["-c", "echo verify-v2"]
                    env = {
                      STAGE = "verify-v2"
                    }
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_unsetOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-tasks%{random_suffix}"
  description = "custom canary task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              predeploy {
                tasks {
                  container {
                    image = "gcr.io/my-project/predeploy-v2"
                  }
                }
              }
              postdeploy {
                tasks {
                  container {
                    image = "gcr.io/my-project/postdeploy-v2"
                  }
                }
              }
              verify_config {
                tasks {
                  container {
                    image = "gcr.io/my-project/verify-v2"
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_unsetTasks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-tasks%{random_suffix}"
  description = "custom canary task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              predeploy {
                actions = ["pre-action"]
              }
              postdeploy {
                actions = ["post-action"]
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryTaskHooks_unsetHooks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-tasks%{random_suffix}"
  description = "custom canary task hooks"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              verify     = true
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func TestAccClouddeployDeliveryPipeline_customCanaryAnalysis(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"project_name":  envvar.GetTestProjectFromEnv(),
		"region":        envvar.GetTestRegionFromEnv(),
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckClouddeployDeliveryPipelineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryAnalysis_full(context),
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryAnalysis_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetOptionals(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetGoogleCloud(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetCustomChecks(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
			{
				Config: testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetAnalysis(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_clouddeploy_delivery_pipeline.primary", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:            "google_clouddeploy_delivery_pipeline.primary",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"labels", "terraform_labels", "annotations"},
			},
		},
	})
}

func testAccClouddeployDeliveryPipeline_customCanaryAnalysis_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-analysis%{random_suffix}"
  description = "custom canary analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              analysis {
                duration = "3600s"
                google_cloud {
                  alert_policy_checks {
                    id             = "alert-check-1"
                    alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-1"]
                    labels = {
                      env = "prod"
                    }
                  }
                }
                custom_checks {
                  id        = "custom-check-1"
                  frequency = "300s"
                  task {
                    container {
                      image   = "gcr.io/my-project/analysis-v1"
                      command = ["echo"]
                      args    = ["analysis-v1"]
                      env = {
                        CHECK = "v1"
                      }
                    }
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryAnalysis_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-analysis%{random_suffix}"
  description = "custom canary analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              analysis {
                duration = "1800s"
                google_cloud {
                  alert_policy_checks {
                    id             = "alert-check-2"
                    alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                    labels = {
                      env = "staging"
                    }
                  }
                }
                custom_checks {
                  id        = "custom-check-2"
                  frequency = "600s"
                  task {
                    container {
                      image   = "gcr.io/my-project/analysis-v2"
                      command = ["sh"]
                      args    = ["-c", "echo analysis-v2"]
                      env = {
                        CHECK = "v2"
                      }
                    }
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetOptionals(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-analysis%{random_suffix}"
  description = "custom canary analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              analysis {
                duration = "1800s"
                google_cloud {
                  alert_policy_checks {
                    id             = "alert-check-2"
                    alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                  }
                }
                custom_checks {
                  id = "custom-check-2"
                  # Cloud Deploy rejects omitted frequency with "custom check frequency of 0 seconds is less than the minimum of 300 seconds".
                  frequency = "600s"
                  task {
                    container {
                      image = "gcr.io/my-project/analysis-v2"
                    }
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetGoogleCloud(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-analysis%{random_suffix}"
  description = "custom canary analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              analysis {
                duration = "1800s"
                custom_checks {
                  id = "custom-check-2"
                  # Cloud Deploy rejects omitted frequency with "custom check frequency of 0 seconds is less than the minimum of 300 seconds".
                  frequency = "600s"
                  task {
                    container {
                      image = "gcr.io/my-project/analysis-v2"
                    }
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetCustomChecks(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-analysis%{random_suffix}"
  description = "custom canary analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              analysis {
                duration = "1800s"
                google_cloud {
                  alert_policy_checks {
                    id             = "alert-check-2"
                    alert_policies = ["projects/%{project_name}/alertPolicies/my-policy-2"]
                  }
                }
              }
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}

func testAccClouddeployDeliveryPipeline_customCanaryAnalysis_unsetAnalysis(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "%{region}"
  name        = "tf-test-cc-analysis%{random_suffix}"
  description = "custom canary analysis"
  project     = "%{project_name}"

  serial_pipeline {
    stages {
      target_id = "my-target"
      strategy {
        canary {
          custom_canary_deployment {
            phase_configs {
              phase_id   = "first"
              percentage = 50
              verify     = true
            }
            phase_configs {
              phase_id   = "stable"
              percentage = 100
            }
          }
          runtime_config {
            cloud_run {
              automatic_traffic_control = true
            }
          }
        }
      }
    }
  }
}
`, context)
}
