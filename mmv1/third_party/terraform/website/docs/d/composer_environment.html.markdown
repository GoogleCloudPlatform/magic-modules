---
subcategory: "Managed Service for Apache Airflow"
description: |-
  Provides Managed Airflow environment configuration data.
---

# google_composer_environment

Provides access to Managed Airflow environment configuration in a region for a
given project.

To get more information about Managed Airflow Environment, see:

* [API documentation](https://cloud.google.com/composer/docs/reference/rest/v1/projects.locations.environments)
* How-to Guides
    * [Official Documentation](https://docs.cloud.google.com/composer/docs/latest/composer-overview)

## Example Usage

```hcl
resource "google_composer_environment" "composer_env" {
    name = "composer-environment"
}

data "google_composer_environment" "composer_env" {
    name = google_composer_environment.test.name

    depends_on = [google_composer_environment.composer_env]
}

output "debug" {
    value = data.google_composer_environment.composer_env.config
}
```

## Argument Reference

The following arguments are supported:

* `name` - (Required) Name of the environment.

* `project` - (Optional) The ID of the project in which the resource belongs.
    If it is not provided, the provider project is used.

* `region` - (Optional) The location or Compute Engine region of the environment.

## Attributes Reference

The following attributes are exported:

* `id` - An identifier for the resource in format `projects/{{project}}/locations/{{region}}/environments/{{name}}`

* `config` - Configuration parameters for the environment.
    Full structure is provided by [composer environment resource documentation](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/composer_environment#config).

    * `config.0.gke_cluster` -
    The Kubernetes Engine cluster used to run the environment.

    * `config.0.dag_gcs_prefix` -
    The Cloud Storage prefix of the DAGs for the environment.

    * `config.0.airflow_uri` -
    The URI of the Apache Airflow Web UI hosted within the
    environment.

    * `config.0.airflow_byoid_uri` -
    The 'bring your own identity' variant of the URI of the Apache Airflow Web UI
    hosted within the environment.

* `mode` -
    The environment mode that determines what settings are customizable
    and what features are available in the environment.

* `state` -
    The current state of the environment.
