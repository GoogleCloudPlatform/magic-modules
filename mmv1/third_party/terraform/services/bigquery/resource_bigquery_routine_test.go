package bigquery_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
	_ "github.com/hashicorp/terraform-provider-google/google/services/bigquery"
	_ "github.com/hashicorp/terraform-provider-google/google/services/bigqueryconnection"
)

func TestAccBigQueryRoutine_bigQueryRoutine_Update(t *testing.T) {
	t.Parallel()

	dataset := fmt.Sprintf("tf_test_manualdataset%s", acctest.RandString(t, 10))
	routine := fmt.Sprintf("tf_test_manualroutine%s", acctest.RandString(t, 10))

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckBigQueryRoutineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBigQueryRoutine_bigQueryRoutine(dataset, routine),
			},
			{
				ResourceName:      "google_bigquery_routine.sproc",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccBigQueryRoutine_bigQueryRoutine_Update(dataset, routine),
			},
			{
				ResourceName:      "google_bigquery_routine.sproc",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccBigQueryRoutine_bigQueryRoutine(dataset, routine string) string {
	return fmt.Sprintf(`
resource "google_bigquery_dataset" "test" {
	dataset_id = "%s"
}

resource "google_bigquery_routine" "sproc" {
  dataset_id = google_bigquery_dataset.test.dataset_id
  routine_id     = "%s"
  routine_type = "SCALAR_FUNCTION"
  language = "SQL"
  security_mode = "INVOKER"
  definition_body = "1"
}
`, dataset, routine)
}

func testAccBigQueryRoutine_bigQueryRoutine_Update(dataset, routine string) string {
	return fmt.Sprintf(`
resource "google_bigquery_dataset" "test" {
	dataset_id = "%s"
}

resource "google_bigquery_routine" "sproc" {
  dataset_id = google_bigquery_dataset.test.dataset_id
  routine_id     = "%s"
  routine_type = "SCALAR_FUNCTION"
  language = "JAVASCRIPT"
  security_mode = "DEFINER"
  definition_body = "CREATE FUNCTION multiplyInputs return x*y;"
  arguments {
    name = "x"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  arguments {
    name = "y"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }

  return_type = "{\"typeKind\" :  \"FLOAT64\"}"
}
`, dataset, routine)
}

func TestAccBigQueryRoutine_bigqueryRoutinePythonOptions_update(t *testing.T) {
	t.Parallel()

	context := map[string]interface{}{
		"random_suffix": acctest.RandString(t, 10),
	}

	acctest.VcrTest(t, resource.TestCase{
		PreCheck:                 func() { acctest.AccTestPreCheck(t) },
		ProtoV5ProviderFactories: acctest.ProtoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckBigQueryRoutineDestroyProducer(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBigQueryRoutine_bigqueryRoutinePythonOptions_full(context),
			},
			{
				ResourceName:      "google_bigquery_routine.python_function",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccBigQueryRoutine_bigqueryRoutinePythonOptions_update(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_bigquery_routine.python_function", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_bigquery_routine.python_function",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccBigQueryRoutine_bigqueryRoutinePythonOptions_unsetFields(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_bigquery_routine.python_function", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_bigquery_routine.python_function",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccBigQueryRoutine_bigqueryRoutinePythonOptions_unsetOptions(context),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("google_bigquery_routine.python_function", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				ResourceName:      "google_bigquery_routine.python_function",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccBigQueryRoutine_bigqueryRoutinePythonOptions_full(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_dataset" "test" {
  dataset_id = "tf_test_dataset_id%{random_suffix}"
}

resource "google_bigquery_connection" "test" {
  connection_id = "tf_test_connection_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_connection" "test2" {
  connection_id = "tf_test_connection2_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_routine" "python_function" {
  dataset_id   = google_bigquery_dataset.test.dataset_id
  routine_id   = "tf_test_routine_id%{random_suffix}"
  routine_type = "SCALAR_FUNCTION"
  language     = "PYTHON"
  arguments {
    name      = "x"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  arguments {
    name      = "y"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  definition_body = <<-EOS
    def multiply(x, y):
      return x * y
  EOS
  return_type = "{\"typeKind\" :  \"FLOAT64\"}"
  python_options {
    entry_point = "multiply"
    packages    = ["six"]
  }
  external_runtime_options {
    container_memory              = "512Mi"
    container_cpu                 = 1
    runtime_connection            = google_bigquery_connection.test.name
    runtime_version               = "python-3.11"
    max_batching_rows             = "10"
    container_request_concurrency = "1"
  }
}
`, context)
}

func testAccBigQueryRoutine_bigqueryRoutinePythonOptions_update(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_dataset" "test" {
  dataset_id = "tf_test_dataset_id%{random_suffix}"
}

resource "google_bigquery_connection" "test" {
  connection_id = "tf_test_connection_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_connection" "test2" {
  connection_id = "tf_test_connection2_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_routine" "python_function" {
  dataset_id   = google_bigquery_dataset.test.dataset_id
  routine_id   = "tf_test_routine_id%{random_suffix}"
  routine_type = "SCALAR_FUNCTION"
  language     = "PYTHON"
  arguments {
    name      = "x"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  arguments {
    name      = "y"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  definition_body = <<-EOS
    def multiply_updated(x, y):
      return x * y
  EOS
  return_type = "{\"typeKind\" :  \"FLOAT64\"}"
  python_options {
    entry_point = "multiply_updated"
    packages    = ["six", "idna"]
  }
  external_runtime_options {
    container_memory              = "1Gi"
    container_cpu                 = 2
    runtime_connection            = google_bigquery_connection.test2.name
    runtime_version               = "python-3.11"
    max_batching_rows             = "20"
    container_request_concurrency = "2"
  }
}
`, context)
}

func testAccBigQueryRoutine_bigqueryRoutinePythonOptions_unsetFields(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_dataset" "test" {
  dataset_id = "tf_test_dataset_id%{random_suffix}"
}

resource "google_bigquery_connection" "test" {
  connection_id = "tf_test_connection_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_connection" "test2" {
  connection_id = "tf_test_connection2_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_routine" "python_function" {
  dataset_id   = google_bigquery_dataset.test.dataset_id
  routine_id   = "tf_test_routine_id%{random_suffix}"
  routine_type = "SCALAR_FUNCTION"
  language     = "PYTHON"
  arguments {
    name      = "x"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  arguments {
    name      = "y"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  definition_body = <<-EOS
    def multiply_updated(x, y):
      return x * y
  EOS
  return_type = "{\"typeKind\" :  \"FLOAT64\"}"
  python_options {
    entry_point = "multiply_updated"
  }
  external_runtime_options {
    runtime_version = "python-3.11"
  }
}
`, context)
}

func testAccBigQueryRoutine_bigqueryRoutinePythonOptions_unsetOptions(context map[string]interface{}) string {
	return acctest.Nprintf(`
resource "google_bigquery_dataset" "test" {
  dataset_id = "tf_test_dataset_id%{random_suffix}"
}

resource "google_bigquery_connection" "test" {
  connection_id = "tf_test_connection_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_connection" "test2" {
  connection_id = "tf_test_connection2_id%{random_suffix}"
  location      = "US"
  cloud_resource {}
}

resource "google_bigquery_routine" "python_function" {
  dataset_id   = google_bigquery_dataset.test.dataset_id
  routine_id   = "tf_test_routine_id%{random_suffix}"
  routine_type = "SCALAR_FUNCTION"
  language     = "SQL"
  arguments {
    name      = "x"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  arguments {
    name      = "y"
    data_type = "{\"typeKind\" :  \"FLOAT64\"}"
  }
  definition_body = "x * y"
  return_type     = "{\"typeKind\" :  \"FLOAT64\"}"
}
`, context)
}
