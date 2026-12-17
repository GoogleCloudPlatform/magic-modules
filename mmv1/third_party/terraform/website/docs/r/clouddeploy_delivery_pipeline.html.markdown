---
subcategory: "Cloud Deploy"
description: |-
  The Cloud Deploy `DeliveryPipeline` resource
---

# google_clouddeploy_delivery_pipeline

The Cloud Deploy `DeliveryPipeline` resource

## Example Usage - canary_delivery_pipeline
Creates a basic Cloud Deploy delivery pipeline
```hcl
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "us-west1"
  name        = "pipeline"
  description = "basic description"
  project     = "my-project-name"

  serial_pipeline {
    stages {
      deploy_parameters {
        values = {
          deployParameterKey = "deployParameterValue"
        }

        match_target_labels = {}
      }

      profiles  = ["example-profile-one", "example-profile-two"]
      target_id = "example-target-one"
    }

    stages {
      profiles  = []
      target_id = "example-target-two"
    }
  }

  annotations = {
    my_first_annotation = "example-annotation-1"

    my_second_annotation = "example-annotation-2"
  }

  labels = {
    my_first_label = "example-label-1"

    my_second_label = "example-label-2"
  }
  provider    = google-beta
}

```
## Example Usage - canary_service_networking_delivery_pipeline
Creates a basic Cloud Deploy delivery pipeline
```hcl
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "us-west1"
  name        = "pipeline"
  description = "basic description"
  project     = "my-project-name"

  serial_pipeline {
    stages {
      deploy_parameters {
        values = {
          deployParameterKey = "deployParameterValue"
        }

        match_target_labels = {}
      }

      profiles  = ["example-profile-one", "example-profile-two"]
      target_id = "example-target-one"
    }

    stages {
      profiles  = []
      target_id = "example-target-two"
    }
  }

  annotations = {
    my_first_annotation = "example-annotation-1"

    my_second_annotation = "example-annotation-2"
  }

  labels = {
    my_first_label = "example-label-1"

    my_second_label = "example-label-2"
  }
  provider    = google-beta
}

```
## Example Usage - canaryrun_delivery_pipeline
Creates a basic Cloud Deploy delivery pipeline
```hcl
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "us-west1"
  name        = "pipeline"
  description = "basic description"
  project     = "my-project-name"

  serial_pipeline {
    stages {
      deploy_parameters {
        values = {
          deployParameterKey = "deployParameterValue"
        }

        match_target_labels = {}
      }

      profiles  = ["example-profile-one", "example-profile-two"]
      target_id = "example-target-one"
    }

    stages {
      profiles  = []
      target_id = "example-target-two"
    }
  }

  annotations = {
    my_first_annotation = "example-annotation-1"

    my_second_annotation = "example-annotation-2"
  }

  labels = {
    my_first_label = "example-label-1"

    my_second_label = "example-label-2"
  }
  provider    = google-beta
}

```
## Example Usage - delivery_pipeline
Creates a basic Cloud Deploy delivery pipeline
```hcl
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "us-west1"
  name        = "pipeline"
  description = "basic description"
  project     = "my-project-name"

  serial_pipeline {
    stages {
      deploy_parameters {
        values = {
          deployParameterKey = "deployParameterValue"
        }

        match_target_labels = {}
      }

      profiles  = ["example-profile-one", "example-profile-two"]
      target_id = "example-target-one"
    }

    stages {
      profiles  = []
      target_id = "example-target-two"
    }
  }

  annotations = {
    my_first_annotation = "example-annotation-1"

    my_second_annotation = "example-annotation-2"
  }

  labels = {
    my_first_label = "example-label-1"

    my_second_label = "example-label-2"
  }
}


```
## Example Usage - verify_delivery_pipeline
tests creating and updating a delivery pipeline with deployment verification strategy
```hcl
resource "google_clouddeploy_delivery_pipeline" "primary" {
  location    = "us-west1"
  name        = "pipeline"
  description = "basic description"
  project     = "my-project-name"

  serial_pipeline {
    stages {
      deploy_parameters {
        values = {
          deployParameterKey = "deployParameterValue"
        }

        match_target_labels = {}
      }

      profiles  = ["example-profile-one", "example-profile-two"]
      target_id = "example-target-one"
    }

    stages {
      profiles  = []
      target_id = "example-target-two"
    }
  }

  annotations = {
    my_first_annotation = "example-annotation-1"

    my_second_annotation = "example-annotation-2"
  }

  labels = {
    my_first_label = "example-label-1"

    my_second_label = "example-label-2"
  }
  provider    = google-beta
}

```

## Argument Reference

The following arguments are supported:

* `location` -
  (Required)
  The location for the resource
  
* `name` -
  (Required)
  Name of the `DeliveryPipeline`. Format is `[a-z]([a-z0-9-]{0,61}[a-z0-9])?`.
  


- - -

* `annotations` -
  (Optional)
  User annotations. These attributes can only be set and used by the user, and not by Google Cloud Deploy. See https://google.aip.dev/128#annotations for more details such as format and size limitations.

**Note**: This field is non-authoritative, and will only manage the annotations present in your configuration.
Please refer to the field `effective_annotations` for all of the annotations present on the resource.
  
* `description` -
  (Optional)
  Description of the `DeliveryPipeline`. Max length is 255 characters.
  
* `labels` -
  (Optional)
  Labels are attributes that can be set and used by both the user and by Google Cloud Deploy. Labels must meet the following constraints: * Keys and values can contain only lowercase letters, numeric characters, underscores, and dashes. * All characters must use UTF-8 encoding, and international characters are allowed. * Keys must start with a lowercase letter or international character. * Each resource is limited to a maximum of 64 labels. Both keys and values are additionally constrained to be <= 128 bytes.

**Note**: This field is non-authoritative, and will only manage the labels present in your configuration.
Please refer to the field `effective_labels` for all of the labels present on the resource.
  
* `project` -
  (Optional)
  The project for the resource
  
* `serial_pipeline` -
  (Optional)
  SerialPipeline defines a sequential set of stages for a `DeliveryPipeline`. Structure is [documented below](#nested_serial_pipeline).
  
* `suspended` -
  (Optional)
  When suspended, no new releases or rollouts can be created, but in-progress ones will complete.

* `deletion_policy` - (Optional) Whether Terraform will be prevented from destroying the resource. Defaults to "DELETE".
    When a 'terraform destroy' or 'terraform apply' would delete the resource,
    the command will fail if this field is set to "PREVENT" in Terraform state.
    When set to "ABANDON", the command will remove the resource from Terraform
    management without updating or deleting the resource in the API.
    When set to "DELETE", deleting the resource is allowed.


<a name="nested_serial_pipeline"></a>The `serial_pipeline` block supports:
    
* `stages` -
  (Optional)
  Each stage specifies configuration for a `Target`. The ordering of this list defines the promotion flow. Structure is [documented below](#nested_serial_pipeline_stages).
    
<a name="nested_serial_pipeline_stages"></a>The `stages` block supports:
    
* `deploy_parameters` -
  (Optional)
  Optional. The deploy parameters to use for the target in this stage. Structure is [documented below](#nested_serial_pipeline_stages_deploy_parameters).
    
* `profiles` -
  (Optional)
  Skaffold profiles to use when rendering the manifest for this stage's `Target`.
    
* `strategy` -
  (Optional)
  Optional. The strategy to use for a `Rollout` to this stage. Structure is [documented below](#nested_serial_pipeline_stages_strategy).
    
* `target_id` -
  (Optional)
  The target_id to which this stage points. This field refers exclusively to the last segment of a target name. For example, this field would just be `my-target` (rather than `projects/project/locations/location/targets/my-target`). The location of the `Target` is inferred to be the same as the location of the `DeliveryPipeline` that contains this `Stage`.
    
<a name="nested_serial_pipeline_stages_deploy_parameters"></a>The `deploy_parameters` block supports:
    
* `match_target_labels` -
  (Optional)
  Optional. Deploy parameters are applied to targets with match labels. If unspecified, deploy parameters are applied to all targets (including child targets of a multi-target).
    
* `values` -
  (Required)
  Required. Values are deploy parameters in key-value pairs.
    
<a name="nested_serial_pipeline_stages_strategy"></a>The `strategy` block supports:
    
* `canary` -
  (Optional)
  Canary deployment strategy provides progressive percentage based deployments to a Target. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary).
    
* `standard` -
  (Optional)
  Standard deployment strategy executes a single deploy and allows verifying the deployment. Structure is [documented below](#nested_serial_pipeline_stages_strategy_standard).
    
<a name="nested_serial_pipeline_stages_strategy_canary"></a>The `canary` block supports:
    
* `canary_deployment` -
  (Optional)
  Configures the progressive based deployment for a Target. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_canary_deployment).
    
* `custom_canary_deployment` -
  (Optional)
  Configures the progressive based deployment for a Target, but allows customizing at the phase level where a phase represents each of the percentage deployments. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment).
    
* `runtime_config` -
  (Optional)
  Optional. Runtime specific configurations for the deployment strategy. The runtime configuration is used to determine how Cloud Deploy will split traffic to enable a progressive deployment. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_runtime_config).
    
<a name="nested_serial_pipeline_stages_strategy_canary_canary_deployment"></a>The `canary_deployment` block supports:
    
* `percentages` -
  (Required)
  Required. The percentage based deployments that will occur as a part of a `Rollout`. List is expected in ascending order and each integer n is 0 <= n < 100.
    
* `postdeploy` -
  (Optional)
  Optional. Configuration for the postdeploy job of the last phase. If this is not configured, postdeploy job will not be present. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_canary_deployment_postdeploy).
    
* `predeploy` -
  (Optional)
  Optional. Configuration for the predeploy job of the first phase. If this is not configured, predeploy job will not be present. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_canary_deployment_predeploy).
    
* `verify` -
  (Optional)
  Whether to run verify tests after each percentage deployment.

* `verify_config` -
  (Optional)
  Optional. Configuration for the verify job. Structure is [documented below](#nested_verify_config).

* `analysis` -
  (Optional)
  Optional. Configuration for the analysis job. Structure is [documented below](#nested_analysis).
    
<a name="nested_serial_pipeline_stages_strategy_canary_canary_deployment_postdeploy"></a>The `postdeploy` block supports:
    
* `actions` -
  (Optional)
  Optional. A sequence of skaffold custom actions to invoke during execution of the postdeploy job.
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the postdeploy job. Only one of `actions` or `tasks` can be specified. Structure is [documented below](#nested_tasks).

<a name="nested_serial_pipeline_stages_strategy_canary_canary_deployment_predeploy"></a>The `predeploy` block supports:
    
* `actions` -
  (Optional)
  Optional. A sequence of skaffold custom actions to invoke during execution of the predeploy job.
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the predeploy job. Only one of `actions` or `tasks` can be specified. Structure is [documented below](#nested_tasks).

<a name="nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment"></a>The `custom_canary_deployment` block supports:
    
* `phase_configs` -
  (Required)
  Required. Configuration for each phase in the canary deployment in the order executed. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment_phase_configs).
    
<a name="nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment_phase_configs"></a>The `phase_configs` block supports:
    
* `percentage` -
  (Required)
  Required. Percentage deployment for the phase.
    
* `phase_id` -
  (Required)
  Required. The ID to assign to the `Rollout` phase. This value must consist of lower-case letters, numbers, and hyphens, start with a letter and end with a letter or a number, and have a max length of 63 characters. In other words, it must match the following regex: `^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`.
    
* `postdeploy` -
  (Optional)
  Optional. Configuration for the postdeploy job of this phase. If this is not configured, postdeploy job will not be present for this phase. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment_phase_configs_postdeploy).
    
* `predeploy` -
  (Optional)
  Optional. Configuration for the predeploy job of this phase. If this is not configured, predeploy job will not be present for this phase. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment_phase_configs_predeploy).
    
* `profiles` -
  (Optional)
  Skaffold profiles to use when rendering the manifest for this phase. These are in addition to the profiles list specified in the `DeliveryPipeline` stage.
    
* `verify` -
  (Optional)
  Whether to run verify tests after the deployment.

* `verify_config` -
  (Optional)
  Optional. Configuration for the verify job. Structure is [documented below](#nested_verify_config).

* `analysis` -
  (Optional)
  Optional. Configuration for the analysis job. Structure is [documented below](#nested_analysis).

<a name="nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment_phase_configs_postdeploy"></a>The `postdeploy` block supports:
    
* `actions` -
  (Optional)
  Optional. A sequence of skaffold custom actions to invoke during execution of the postdeploy job.
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the postdeploy job. Only one of `actions` or `tasks` can be specified. Structure is [documented below](#nested_tasks).

<a name="nested_serial_pipeline_stages_strategy_canary_custom_canary_deployment_phase_configs_predeploy"></a>The `predeploy` block supports:
    
* `actions` -
  (Optional)
  Optional. A sequence of skaffold custom actions to invoke during execution of the predeploy job.
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the predeploy job. Only one of `actions` or `tasks` can be specified. Structure is [documented below](#nested_tasks).

<a name="nested_serial_pipeline_stages_strategy_canary_runtime_config"></a>The `runtime_config` block supports:
    
* `cloud_run` -
  (Optional)
  Cloud Run runtime configuration. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_runtime_config_cloud_run).
    
* `kubernetes` -
  (Optional)
  Kubernetes runtime configuration. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes).
    
<a name="nested_serial_pipeline_stages_strategy_canary_runtime_config_cloud_run"></a>The `cloud_run` block supports:
    
* `automatic_traffic_control` -
  (Optional)
  Whether Cloud Deploy should update the traffic stanza in a Cloud Run Service on the user's behalf to facilitate traffic splitting. This is required to be true for CanaryDeployments, but optional for CustomCanaryDeployments.
    
* `canary_revision_tags` -
  (Optional)
  Optional. A list of tags that are added to the canary revision while the canary phase is in progress.
    
* `prior_revision_tags` -
  (Optional)
  Optional. A list of tags that are added to the prior revision while the canary phase is in progress.
    
* `stable_revision_tags` -
  (Optional)
  Optional. A list of tags that are added to the final stable revision when the stable phase is applied.
    
<a name="nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes"></a>The `kubernetes` block supports:
    
* `gateway_service_mesh` -
  (Optional)
  Kubernetes Gateway API service mesh configuration. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes_gateway_service_mesh).
    
* `service_networking` -
  (Optional)
  Kubernetes Service networking configuration. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes_service_networking).
    
<a name="nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes_gateway_service_mesh"></a>The `gateway_service_mesh` block supports:
    
* `deployment` -
  (Required)
  Required. Name of the Kubernetes Deployment whose traffic is managed by the specified HTTPRoute and Service.
    
* `http_route` -
  (Required)
  Required. Name of the Gateway API HTTPRoute.
    
* `pod_selector_label` -
  (Optional)
  Optional. The label to use when selecting Pods for the Deployment and Service resources. This label must already be present in both resources.
    
* `route_destinations` -
  (Optional)
  Optional. Route destinations allow configuring the Gateway API HTTPRoute to be deployed to additional clusters. This option is available for multi-cluster service mesh set ups that require the route to exist in the clusters that call the service. If unspecified, the HTTPRoute will only be deployed to the Target cluster. Structure is [documented below](#nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes_gateway_service_mesh_route_destinations).
    
* `route_update_wait_time` -
  (Optional)
  Optional. The time to wait for route updates to propagate. The maximum configurable time is 3 hours, in seconds format. If unspecified, there is no wait time.
    
* `service` -
  (Required)
  Required. Name of the Kubernetes Service.
    
* `stable_cutback_duration` -
  (Optional)
  Optional. The amount of time to migrate traffic back from the canary Service to the original Service during the stable phase deployment. If specified, must be between 15s and 3600s. If unspecified, there is no cutback time.
    
<a name="nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes_gateway_service_mesh_route_destinations"></a>The `route_destinations` block supports:
    
* `destination_ids` -
  (Required)
  Required. The clusters where the Gateway API HTTPRoute resource will be deployed to. Valid entries include the associated entities IDs configured in the Target resource and "@self" to include the Target cluster.
    
* `propagate_service` -
  (Optional)
  Optional. Whether to propagate the Kubernetes Service to the route destination clusters. The Service will always be deployed to the Target cluster even if the HTTPRoute is not. This option may be used to facilitiate successful DNS lookup in the route destination clusters. Can only be set to true if destinations are specified.
    
<a name="nested_serial_pipeline_stages_strategy_canary_runtime_config_kubernetes_service_networking"></a>The `service_networking` block supports:
    
* `deployment` -
  (Required)
  Required. Name of the Kubernetes Deployment whose traffic is managed by the specified Service.
    
* `disable_pod_overprovisioning` -
  (Optional)
  Optional. Whether to disable Pod overprovisioning. If Pod overprovisioning is disabled then Cloud Deploy will limit the number of total Pods used for the deployment strategy to the number of Pods the Deployment has on the cluster.
    
* `pod_selector_label` -
  (Optional)
  Optional. The label to use when selecting Pods for the Deployment resource. This label must already be present in the Deployment.
    
* `service` -
  (Required)
  Required. Name of the Kubernetes Service.
    
<a name="nested_serial_pipeline_stages_strategy_standard"></a>The `standard` block supports:
    
* `postdeploy` -
  (Optional)
  Optional. Configuration for the postdeploy job. If this is not configured, postdeploy job will not be present. Structure is [documented below](#nested_serial_pipeline_stages_strategy_standard_postdeploy).
    
* `predeploy` -
  (Optional)
  Optional. Configuration for the predeploy job. If this is not configured, predeploy job will not be present. Structure is [documented below](#nested_serial_pipeline_stages_strategy_standard_predeploy).
    
* `verify` -
  (Optional)
  Whether to verify a deployment.

* `verify_config` -
  (Optional)
  Optional. Configuration for the verify job. Structure is [documented below](#nested_verify_config).

* `analysis` -
  (Optional)
  Optional. Configuration for the analysis job. Structure is [documented below](#nested_analysis).

<a name="nested_serial_pipeline_stages_strategy_standard_postdeploy"></a>The `postdeploy` block supports:
    
* `actions` -
  (Optional)
  Optional. A sequence of skaffold custom actions to invoke during execution of the postdeploy job.
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the postdeploy job. Only one of `actions` or `tasks` can be specified. Structure is [documented below](#nested_tasks).

<a name="nested_serial_pipeline_stages_strategy_standard_predeploy"></a>The `predeploy` block supports:
    
* `actions` -
  (Optional)
  Optional. A sequence of skaffold custom actions to invoke during execution of the predeploy job.
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the predeploy job. Only one of `actions` or `tasks` can be specified. Structure is [documented below](#nested_tasks).

<a name="nested_verify_config"></a>The `verify_config` block supports:
    
* `tasks` -
  (Optional)
  Optional. The tasks that will run as a part of the verify job. The tasks are executed sequentially in the order specified. Structure is [documented below](#nested_tasks).

<a name="nested_analysis"></a>The `analysis` block supports:
    
* `duration` -
  (Required)
  Required. The amount of time in minutes the analysis on the target will last. If all analysis checks have successfully completed before the specified duration, the analysis is successful. If a check is still running while the specified duration passes, it will wait for that check to complete to determine if the analysis is successful. The maximum duration is 48 hours.
    
* `google_cloud` -
  (Optional)
  Optional. Google Cloud - based analysis checks. Structure is [documented below](#nested_analysis_google_cloud).
    
* `custom_checks` -
  (Optional)
  Optional. Custom analysis checks from 3P metric providers. Structure is [documented below](#nested_analysis_custom_checks).

<a name="nested_analysis_google_cloud"></a>The `google_cloud` block supports:
    
* `alert_policy_checks` -
  (Optional)
  Optional. A list of Cloud Monitoring Alert Policy checks to perform as part of the analysis. Structure is [documented below](#nested_analysis_google_cloud_alert_policy_checks).

<a name="nested_analysis_google_cloud_alert_policy_checks"></a>The `alert_policy_checks` block supports:
    
* `id` -
  (Required)
  Required. The ID of the analysis check.
    
* `alert_policies` -
  (Required)
  Required. The Cloud Monitoring Alert Policies to check for active alerts. Format is `projects/{project}/alertPolicies/{alert_policy}`.
    
* `labels` -
  (Optional)
  Optional. A set of labels to filter active alerts. If set, only alerts having all of the specified labels will be considered. Otherwise, all active alerts will be considered.

<a name="nested_analysis_custom_checks"></a>The `custom_checks` block supports:
    
* `id` -
  (Required)
  Required. The ID of the custom Analysis check.
    
* `frequency` -
  (Optional)
  The frequency at which the custom check will be run, specified as a duration in seconds (for example, `"300s"`). Although optional in the Terraform schema, the Cloud Deploy API enforces a minimum of 5 minutes (`"300s"`) and rejects requests that omit or unset it.
    
* `task` -
  (Required)
  Required. The Task to be run for this custom check. Structure is [documented below](#nested_task).

<a name="nested_task"></a>The `task` block supports:
    
* `container` -
  (Optional)
  Optional. This task is represented by a container that is executed in the Cloud Build execution environment. Structure is [documented below](#nested_container).

<a name="nested_tasks"></a>The `tasks` block supports:
    
* `container` -
  (Optional)
  Optional. This task is represented by a container that is executed in the Cloud Build execution environment. Structure is [documented below](#nested_container).

<a name="nested_container"></a>The `container` block supports:
    
* `image` -
  (Required)
  Required. Image is the container image to use.
    
* `command` -
  (Optional)
  Optional. Command is the container entrypoint to use. This overrides the default entrypoint defined in the container image.
    
* `args` -
  (Optional)
  Optional. Args is the container arguments to use. This overrides the default arguments defined in the container image.
    
* `env` -
  (Optional)
  Optional. Environment variables that are set in the container.    
## Attributes Reference

In addition to the arguments listed above, the following computed attributes are exported:

* `id` - an identifier for the resource with format `projects/{{project}}/locations/{{location}}/deliveryPipelines/{{name}}`

* `condition` -
  Output only. Information around the state of the Delivery Pipeline.
  
* `create_time` -
  Output only. Time at which the pipeline was created.
  
* `effective_annotations` -
  All of annotations (key/value pairs) present on the resource in GCP, including the annotations configured through Terraform, other clients and services.
  
* `effective_labels` -
  All of labels (key/value pairs) present on the resource in GCP, including the labels configured through Terraform, other clients and services.
  
* `etag` -
  This checksum is computed by the server based on the value of other fields, and may be sent on update and delete requests to ensure the client has an up-to-date value before proceeding.
  
* `terraform_labels` -
  The combination of labels configured directly on the resource and default labels configured on the provider.
  
* `uid` -
  Output only. Unique identifier of the `DeliveryPipeline`.
  
* `update_time` -
  Output only. Most recent time at which the pipeline was updated.
  
## Timeouts

This resource provides the following
[Timeouts](https://developer.hashicorp.com/terraform/plugin/sdkv2/resources/retries-and-customizable-timeouts) configuration options:

- `create` - Default is 20 minutes.
- `update` - Default is 20 minutes.
- `delete` - Default is 20 minutes.

## Import

DeliveryPipeline can be imported using any of these accepted formats:
* `projects/{{project}}/locations/{{location}}/deliveryPipelines/{{name}}`
* `{{project}}/{{location}}/{{name}}`
* `{{location}}/{{name}}`

In Terraform v1.5.0 and later, use an [`import` block](https://developer.hashicorp.com/terraform/language/import) to import DeliveryPipeline using one of the formats above. For example:


```tf
import {
  id = "projects/{{project}}/locations/{{location}}/deliveryPipelines/{{name}}"
  to = google_clouddeploy_delivery_pipeline.default
}
```

When using the [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import), DeliveryPipeline can be imported using one of the formats above. For example:

```
$ terraform import google_clouddeploy_delivery_pipeline.default projects/{{project}}/locations/{{location}}/deliveryPipelines/{{name}}
$ terraform import google_clouddeploy_delivery_pipeline.default {{project}}/{{location}}/{{name}}
$ terraform import google_clouddeploy_delivery_pipeline.default {{location}}/{{name}}
```



