// Copyright 2024 Google Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Code generator for a library converting terraform state to gcp objects.

package provider

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

type TerraformGoogleConversion struct {
	NonDefinedTests []string

	Tests []string

	TargetVersionName string

	Product *api.Product

	StartTime time.Time

	templateFS fs.FS
}

// legacyTgcResources lists the MMv1-generated non-IAM resources registered in
// mmv1/third_party/tgc/resource_converters.go.tmpl. Legacy TGC is frozen; new
// TGC resources should be added via tgc_next (include_in_tgc_next: true).
var legacyTgcResources = map[string]bool{
	"google_access_context_manager_access_policy":     true,
	"google_access_context_manager_service_perimeter": true,
	"google_alloydb_cluster":                          true,
	"google_alloydb_instance":                         true,
	"google_apigee_instance":                          true,
	"google_artifact_registry_repository":             true,
	"google_bigquery_dataset":                         true,
	"google_cloud_run_domain_mapping":                 true,
	"google_cloud_run_service":                        true,
	"google_cloud_run_v2_job":                         true,
	"google_cloud_run_v2_service":                     true,
	"google_cloud_tasks_queue":                        true,
	"google_compute_address":                          true,
	"google_compute_autoscaler":                       true,
	"google_compute_disk":                             true,
	"google_compute_firewall":                         true,
	"google_compute_forwarding_rule":                  true,
	"google_compute_global_address":                   true,
	"google_compute_global_forwarding_rule":           true,
	"google_compute_health_check":                     true,
	"google_compute_image":                            true,
	"google_compute_network":                          true,
	"google_compute_node_group":                       true,
	"google_compute_node_template":                    true,
	"google_compute_resource_policy":                  true,
	"google_compute_route":                            true,
	"google_compute_router":                           true,
	"google_compute_snapshot":                         true,
	"google_compute_ssl_certificate":                  true,
	"google_compute_ssl_policy":                       true,
	"google_compute_subnetwork":                       true,
	"google_compute_target_http_proxy":                true,
	"google_compute_target_https_proxy":               true,
	"google_compute_target_ssl_proxy":                 true,
	"google_compute_url_map":                          true,
	"google_compute_vpn_tunnel":                       true,
	"google_dataproc_autoscaling_policy":              true,
	"google_datastream_connection_profile":            true,
	"google_datastream_private_connection":            true,
	"google_datastream_stream":                        true,
	"google_dns_managed_zone":                         true,
	"google_dns_policy":                               true,
	"google_filestore_instance":                       true,
	"google_gke_hub_feature":                          true,
	"google_gke_hub_membership":                       true,
	"google_iam_workload_identity_pool_provider":      true,
	"google_kms_crypto_key":                           true,
	"google_kms_crypto_key_version":                   true,
	"google_kms_key_ring":                             true,
	"google_kms_key_ring_import_job":                  true,
	"google_logging_metric":                           true,
	"google_monitoring_alert_policy":                  true,
	"google_monitoring_notification_channel":          true,
	"google_org_policy_custom_constraint":             true,
	"google_pubsub_lite_reservation":                  true,
	"google_pubsub_lite_subscription":                 true,
	"google_pubsub_lite_topic":                        true,
	"google_pubsub_schema":                            true,
	"google_pubsub_subscription":                      true,
	"google_pubsub_topic":                             true,
	"google_redis_instance":                           true,
	"google_secret_manager_secret_version":            true,
	"google_spanner_database":                         true,
	"google_spanner_instance":                         true,
	"google_sql_database":                             true,
	"google_vertex_ai_dataset":                        true,
	"google_vmwareengine_cluster":                     true,
	"google_vmwareengine_external_address":            true,
	"google_vmwareengine_network_peering":             true,
	"google_vmwareengine_network_policy":              true,
	"google_vmwareengine_private_cloud":               true,
	"google_vpc_access_connector":                     true,
	"google_workbench_instance":                       true,
}

// legacyTgcIamResources lists the MMv1-generated IAM parent resources whose
// _iam_{policy,binding,member} converters are registered in
// mmv1/third_party/tgc/resource_converters.go.tmpl.
var legacyTgcIamResources = map[string]bool{
	"google_access_context_manager_access_policy":       true,
	"google_apigee_environment":                         true,
	"google_artifact_registry_repository":               true,
	"google_beyondcorp_security_gateway":                true,
	"google_beyondcorp_security_gateway_application":    true,
	"google_biglake_iceberg_catalog":                    true,
	"google_bigquery_analytics_hub_data_exchange":       true,
	"google_bigquery_analytics_hub_listing":             true,
	"google_bigquery_connection":                        true,
	"google_bigquery_datapolicy_data_policy":            true,
	"google_bigquery_datapolicyv2_data_policy":          true,
	"google_bigquery_table":                             true,
	"google_binary_authorization_attestor":              true,
	"google_cloud_run_service":                          true,
	"google_cloud_run_v2_job":                           true,
	"google_cloud_run_v2_service":                       true,
	"google_cloud_run_v2_worker_pool":                   true,
	"google_cloud_tasks_queue":                          true,
	"google_clouddeploy_custom_target_type":             true,
	"google_clouddeploy_delivery_pipeline":              true,
	"google_clouddeploy_target":                         true,
	"google_cloudfunctions2_function":                   true,
	"google_cloudfunctions_function":                    true,
	"google_colab_runtime_template":                     true,
	"google_compute_backend_bucket":                     true,
	"google_compute_backend_service":                    true,
	"google_compute_disk":                               true,
	"google_compute_image":                              true,
	"google_compute_instance":                           true,
	"google_compute_instance_template":                  true,
	"google_compute_instant_snapshot":                   true,
	"google_compute_region_backend_service":             true,
	"google_compute_region_disk":                        true,
	"google_compute_snapshot":                           true,
	"google_compute_storage_pool":                       true,
	"google_compute_subnetwork":                         true,
	"google_container_analysis_note":                    true,
	"google_data_catalog_entry_group":                   true,
	"google_data_catalog_policy_tag":                    true,
	"google_data_catalog_tag_template":                  true,
	"google_data_catalog_taxonomy":                      true,
	"google_data_fusion_instance":                       true,
	"google_dataplex_aspect_type":                       true,
	"google_dataplex_asset":                             true,
	"google_dataplex_datascan":                          true,
	"google_dataplex_entry_group":                       true,
	"google_dataplex_entry_type":                        true,
	"google_dataplex_glossary":                          true,
	"google_dataplex_lake":                              true,
	"google_dataplex_task":                              true,
	"google_dataplex_zone":                              true,
	"google_dataproc_autoscaling_policy":                true,
	"google_dataproc_metastore_database":                true,
	"google_dataproc_metastore_federation":              true,
	"google_dataproc_metastore_service":                 true,
	"google_dataproc_metastore_table":                   true,
	"google_dns_managed_zone":                           true,
	"google_endpoints_service":                          true,
	"google_endpoints_service_consumers":                true,
	"google_gemini_repository_group":                    true,
	"google_gke_backup_backup_plan":                     true,
	"google_gke_backup_restore_plan":                    true,
	"google_gke_hub_feature":                            true,
	"google_gke_hub_membership":                         true,
	"google_gke_hub_scope":                              true,
	"google_healthcare_consent_store":                   true,
	"google_iam_workforce_pool":                         true,
	"google_iam_workload_identity_pool":                 true,
	"google_iap_tunnel":                                 true,
	"google_iap_tunnel_dest_group":                      true,
	"google_iap_tunnel_instance":                        true,
	"google_iap_web":                                    true,
	"google_kms_ekm_connection":                         true,
	"google_logging_log_view":                           true,
	"google_privateca_ca_pool":                          true,
	"google_privateca_certificate_template":             true,
	"google_pubsub_schema":                              true,
	"google_pubsub_topic":                               true,
	"google_scc_source":                                 true,
	"google_scc_v2_organization_source":                 true,
	"google_secret_manager_regional_secret":             true,
	"google_secret_manager_secret":                      true,
	"google_secure_source_manager_instance":             true,
	"google_secure_source_manager_repository":           true,
	"google_service_directory_namespace":                true,
	"google_service_directory_service":                  true,
	"google_vertex_ai_endpoint":                         true,
	"google_vertex_ai_feature_group":                    true,
	"google_vertex_ai_feature_online_store":             true,
	"google_vertex_ai_feature_online_store_featureview": true,
	"google_vertex_ai_featurestore":                     true,
	"google_vertex_ai_featurestore_entitytype":          true,
	"google_workbench_instance":                         true,
}

func NewTerraformGoogleConversion(product *api.Product, versionName string, startTime time.Time, templateFS fs.FS) TerraformGoogleConversion {
	t := TerraformGoogleConversion{
		Product:           product,
		TargetVersionName: versionName,
		StartTime:         startTime,
		templateFS:        templateFS,
	}

	if product != nil {
		t.Product.ImportPath = ImportPathFromVersion(versionName)
		for _, r := range t.Product.Objects {
			r.ImportPath = ImportPathFromVersion(versionName)
		}
	}

	return t
}

func (tgc TerraformGoogleConversion) Compiler() string {
	return "terraformgoogleconversion-codegen"
}

func (tgc TerraformGoogleConversion) Generate(outputFolder, resourceToGenerate string, generateCode, generateDocs bool) {
	// Temporary shim to generate the missing resources directory. Can be removed
	// once the folder exists downstream.
	resourcesFolder := path.Join(outputFolder, "converters/google/resources")
	if err := os.MkdirAll(resourcesFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating parent directory %v: %v", resourcesFolder, err))
	}
	tgc.GenerateObjects(outputFolder, resourceToGenerate, generateCode, generateDocs)
}

func (tgc TerraformGoogleConversion) GenerateObjects(outputFolder, resourceToGenerate string, generateCode, generateDocs bool) {
	for _, object := range tgc.Product.Objects {
		object.ExcludeIfNotInVersion(tgc.Product.Version)

		if resourceToGenerate != "" && object.Name != resourceToGenerate {
			google.LogVerbose("Excluding %s per user request", object.Name)
			continue
		}

		tgc.GenerateObject(*object, outputFolder, tgc.TargetVersionName, generateCode, generateDocs)
	}
}

func legacyTgcGeneratesIam(object api.Resource) bool {
	return object.IamPolicy != nil && !object.IamPolicy.Exclude && legacyTgcIamResources[object.TerraformName()]
}

func (tgc TerraformGoogleConversion) GenerateObject(object api.Resource, outputFolder, resourceToGenerate string, generateCode, generateDocs bool) {
	tfName := object.TerraformName()
	generateResource := !object.IsExcluded() && legacyTgcResources[tfName]
	generateIam := legacyTgcGeneratesIam(object)

	if !generateResource && !generateIam {
		return
	}

	templateData := NewTemplateData(outputFolder, tgc.TargetVersionName, tgc.templateFS)

	if generateResource {
		google.IncrementResourceGenerated()
		tgc.GenerateResource(object, *templateData, outputFolder, generateCode, generateDocs)
	}

	if generateIam {
		tgc.GenerateIamPolicy(object, *templateData, outputFolder, generateCode, generateDocs)
	}
}

func (tgc TerraformGoogleConversion) GenerateResource(object api.Resource, templateData TemplateData, outputFolder string, generateCode, generateDocs bool) {
	productName := tgc.Product.ApiName
	targetFolder := path.Join(outputFolder, "converters/google/resources/services", productName)
	if err := os.MkdirAll(targetFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating parent directory %v: %v", targetFolder, err))
	}

	templatePath := "templates/tgc/resource_converter.go.tmpl"
	targetFilePath := path.Join(targetFolder, fmt.Sprintf("%s_%s.go", productName, google.Underscore(object.Name)))
	templateData.GenerateTGCResourceFile(templatePath, targetFilePath, object)
}

func (tgc TerraformGoogleConversion) GenerateProduct(outputFolder string) {
	productName := tgc.Product.ApiName
	targetFolder := path.Join(outputFolder, "converters/google/resources/services", productName)
	if _, err := os.Stat(targetFolder); os.IsNotExist(err) {
		return
	}

	targetFile := path.Join("converters/google/resources/services", productName, "product.go")
	targetFilePath := path.Join(outputFolder, targetFile)
	templateData := NewTemplateData(outputFolder, tgc.TargetVersionName, tgc.templateFS)
	templateData.GenerateProductFile(targetFilePath, *tgc.Product)
	tgc.replaceImportPath(outputFolder, targetFile)
}

// Generate the IAM policy for this object. This is used to query and test
// IAM policies separately from the resource itself
// Docs are generated for the terraform provider, not here.
func (tgc TerraformGoogleConversion) GenerateIamPolicy(object api.Resource, templateData TemplateData, outputFolder string, generateCode, generateDocs bool) {
	if !generateCode {
		return
	}

	productName := tgc.Product.ApiName
	targetFolder := path.Join(outputFolder, "converters/google/resources/services", productName)
	if err := os.MkdirAll(targetFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating parent directory %v: %v", targetFolder, err))
	}

	name := object.FilenameOverride
	if name == "" {
		name = google.Underscore(object.Name)
	}

	targetFilePath := path.Join(targetFolder, fmt.Sprintf("%s_%s_iam.go", productName, name))
	templateData.GenerateTGCIamResourceFile(targetFilePath, object)

	targetFilePath = path.Join(targetFolder, fmt.Sprintf("iam_%s_%s.go", productName, name))
	templateData.GenerateIamPolicyFile(targetFilePath, object)

	// Don't generate tests - we can rely on the terraform provider
	//  to test these.
}

func (tgc TerraformGoogleConversion) CompileCommonFiles(outputFolder string, products []*api.Product, overridePath string) {
	google.LogVerbose("Compiling common files for tgc.")

	templateData := NewTemplateData(outputFolder, tgc.TargetVersionName, tgc.templateFS)

	resourceConverters := map[string]string{
		"converters/google/resources/resource_converters.go":                            "third_party/tgc/resource_converters.go.tmpl",
		"converters/google/resources/services/bigquery/iam_bigquery_dataset.go":         "third_party/terraform/services/bigquery/iam_bigquery_dataset.go.tmpl",
		"converters/google/resources/services/compute/compute_instance.go":              "third_party/tgc/services/compute/compute_instance.go.tmpl",
		"converters/google/resources/services/compute/compute_instance_helpers.go":      "third_party/terraform/services/compute/compute_instance_helpers.go.tmpl",
		"converters/google/resources/services/compute/compute_instance_http_helpers.go": "third_party/terraform/services/compute/compute_instance_http_helpers.go.tmpl",
		"converters/google/resources/services/compute/metadata.go":                      "third_party/terraform/services/compute/metadata.go.tmpl",
		"converters/google/resources/services/kms/iam_kms_crypto_key.go":                "third_party/terraform/services/kms/iam_kms_crypto_key.go.tmpl",
		"converters/google/resources/services/kms/iam_kms_key_ring.go":                  "third_party/terraform/services/kms/iam_kms_key_ring.go.tmpl",
		"converters/google/resources/services/pubsub/iam_pubsub_subscription.go":        "third_party/terraform/services/pubsub/iam_pubsub_subscription.go.tmpl",
		"converters/google/resources/services/resourcemanager/iam_folder.go":            "third_party/terraform/services/resourcemanager/iam_folder.go.tmpl",
		"converters/google/resources/services/resourcemanager/iam_organization.go":      "third_party/terraform/services/resourcemanager/iam_organization.go.tmpl",
		"converters/google/resources/services/resourcemanager/iam_project.go":           "third_party/terraform/services/resourcemanager/iam_project.go.tmpl",
		"converters/google/resources/services/spanner/client.go":                        "third_party/terraform/services/spanner/client.go",
		"converters/google/resources/services/spanner/iam_spanner_database.go":          "third_party/terraform/services/spanner/iam_spanner_database.go.tmpl",
		"converters/google/resources/services/spanner/iam_spanner_instance.go":          "third_party/terraform/services/spanner/iam_spanner_instance.go.tmpl",
	}

	filteredFiles := make(map[string]string)
	if tgc.Product != nil {
		for target, source := range resourceConverters {
			if strings.Contains(target, "/services/"+tgc.Product.ApiName+"/") {
				filteredFiles[target] = source
			}
		}
		tgc.CompileFileList(outputFolder, filteredFiles, *templateData, products)
		tgc.GenerateProduct(outputFolder)
	} else {
		// Shared compilation
		tgc.NonDefinedTests = retrieveFullManifestOfNonDefinedTests(tgc.templateFS)

		files := retrieveFullListOfTestFiles(tgc.templateFS)
		for _, file := range files {
			tgc.Tests = append(tgc.Tests, strings.Split(file, ".")[0])
		}
		tgc.Tests = slices.Compact(tgc.Tests)

		testSource := make(map[string]string)
		for target, source := range retrieveTestSourceCodeWithLocation(tgc.templateFS, ".tmpl") {
			target := strings.Replace(target, "go.tmpl", "go", 1)
			testSource[target] = source
		}
		tgc.CompileFileList(outputFolder, testSource, *templateData, products)

		for target, source := range resourceConverters {
			if !strings.Contains(target, "/services/") {
				filteredFiles[target] = source
			}
		}
		tgc.CompileFileList(outputFolder, filteredFiles, *templateData, products)
	}
}

func (tgc TerraformGoogleConversion) CompileFileList(outputFolder string, files map[string]string, fileTemplate TemplateData, products []*api.Product) {
	if err := os.MkdirAll(outputFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating output directory %v: %v", outputFolder, err))
	}

	for target, source := range files {
		targetFile := filepath.Join(outputFolder, target)
		targetDir := filepath.Dir(targetFile)
		if err := os.MkdirAll(targetDir, os.ModePerm); err != nil {
			log.Println(fmt.Errorf("error creating output directory %v: %v", targetDir, err))
		}

		templates := []string{
			source,
		}

		formatFile := filepath.Ext(targetFile) == ".go"

		fileTemplate.GenerateFile(targetFile, source, tgc, formatFile, templates...)
		tgc.replaceImportPath(outputFolder, target)
	}
}

func retrieveFullManifestOfNonDefinedTests(fs fs.FS) []string {
	var tests []string
	fileMap := make(map[string]bool)

	files := retrieveFullListOfTestFiles(fs)
	for _, file := range files {
		tests = append(tests, strings.Split(file, ".")[0])
		fileMap[file] = true
	}
	tests = slices.Compact(tests)

	nonDefinedTests := google.Diff(tests, retrieveListOfManuallyDefinedTests(fs))
	nonDefinedTests = google.Reject(nonDefinedTests, func(file string) bool {
		return strings.HasSuffix(file, "_without_default_project")
	})

	for _, test := range nonDefinedTests {
		_, ok := fileMap[fmt.Sprintf("%s.json", test)]
		if !ok {
			log.Fatalf("test file named %s.json expected but found none", test)
		}

		_, ok = fileMap[fmt.Sprintf("%s.tf", test)]
		if !ok {
			log.Fatalf("test file named %s.tf expected but found none", test)
		}
	}

	return nonDefinedTests
}

// Gets all of the test files in the folder third_party/tgc/tests/data
func retrieveFullListOfTestFiles(fsys fs.FS) []string {
	var testFiles []string

	files, err := fs.ReadDir(fsys, "third_party/tgc/tests/data")
	if err != nil {
		log.Fatal(err)
	}
	for _, file := range files {
		testFiles = append(testFiles, file.Name())
	}
	slices.Sort(testFiles)

	return testFiles
}

// Gets all of files in the folder third_party/tgc/tests/data
func retrieveFullListOfTestTilesWithLocation(fs fs.FS) map[string]string {
	testFiles := make(map[string]string)
	files := retrieveFullListOfTestFiles(fs)
	for _, file := range files {
		target := fmt.Sprintf("testdata/templates/%s", file)
		source := fmt.Sprintf("third_party/tgc/tests/data/%s", file)
		testFiles[target] = source
	}
	return testFiles
}

func retrieveTestSourceCodeWithLocation(fsys fs.FS, suffix string) map[string]string {
	var fileNames []string
	path := "third_party/tgc/tests/source"
	files, err := fs.ReadDir(fsys, path)
	if err != nil {
		log.Fatal(err)
	}

	for _, file := range files {
		if filepath.Ext(file.Name()) == suffix {
			fileNames = append(fileNames, file.Name())
		}
	}

	slices.Sort(fileNames)

	testSource := make(map[string]string)
	for _, file := range fileNames {
		target := fmt.Sprintf("test/%s", file)
		source := fmt.Sprintf("%s/%s", path, file)
		testSource[target] = source
	}
	return testSource
}

func retrieveListOfManuallyDefinedTests(fs fs.FS) []string {
	m1 := retrieveListOfManuallyDefinedTestsFromFile(fs, "third_party/tgc/tests/source/cli_test.go.tmpl")
	m2 := retrieveListOfManuallyDefinedTestsFromFile(fs, "third_party/tgc/tests/source/read_test.go.tmpl")
	return google.Concat(m1, m2)
}

// Reads the content of the file and then finds all of the tests in the contents
func retrieveListOfManuallyDefinedTestsFromFile(fsys fs.FS, file string) []string {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		log.Fatalf("Cannot open the file: %v", file)
	}

	var tests []string
	testsReg := regexp.MustCompile(`\s*name\s*:\s*"([^,]+)"`)
	matches := testsReg.FindAllStringSubmatch(string(data), -1)
	for _, testWithName := range matches {
		tests = append(tests, testWithName[1])
	}
	return tests
}

func (tgc TerraformGoogleConversion) CopyCommonFiles(outputFolder string, generateCode, generateDocs bool) {
	google.LogVerbose("Copying common files for tgc.")

	if !generateCode {
		return
	}

	resourceConverters := map[string]string{
		"../caiasset/asset.go":                                                                  "third_party/tgc/caiasset/asset.go",
		"converters/google/resources/cai/constants.go":                                          "third_party/tgc/cai/constants.go",
		"converters/google/resources/constants.go":                                              "third_party/tgc/constants.go",
		"converters/google/resources/cai.go":                                                    "third_party/tgc/cai.go",
		"converters/google/resources/cai/cai.go":                                                "third_party/tgc/cai/cai.go",
		"converters/google/resources/cai/cai_test.go":                                           "third_party/tgc/cai/cai_test.go",
		"converters/google/resources/services/resourcemanager/org_policy_policy.go":             "third_party/tgc/services/resourcemanager/org_policy_policy.go",
		"converters/google/resources/getconfig.go":                                              "third_party/tgc/getconfig.go",
		"converters/google/resources/services/resourcemanager/folder.go":                        "third_party/tgc/services/resourcemanager/folder.go",
		"converters/google/resources/getconfig_test.go":                                         "third_party/tgc/getconfig_test.go",
		"converters/google/resources/cai/json_map.go":                                           "third_party/tgc/cai/json_map.go",
		"converters/google/resources/cai/string_helpers.go":                                     "third_party/tgc/cai/string_helpers.go",
		"converters/google/resources/services/resourcemanager/project.go":                       "third_party/tgc/services/resourcemanager/project.go",
		"converters/google/resources/services/sql/sql_database_instance.go":                     "third_party/tgc/services/sql/sql_database_instance.go",
		"converters/google/resources/services/storage/storage_bucket.go":                        "third_party/tgc/services/storage/storage_bucket.go",
		"converters/google/resources/services/cloudfunctions/cloudfunctions_function.go":        "third_party/tgc/services/cloudfunctions/cloudfunctions_function.go",
		"converters/google/resources/services/cloudfunctions/cloudfunctions_cloud_function.go":  "third_party/tgc/services/cloudfunctions/cloudfunctions_cloud_function.go",
		"converters/google/resources/services/bigquery/bigquery_table.go":                       "third_party/tgc/services/bigquery/bigquery_table.go",
		"converters/google/resources/services/bigtable/bigtable_cluster.go":                     "third_party/tgc/services/bigtable/bigtable_cluster.go",
		"converters/google/resources/services/bigtable/bigtable_instance.go":                    "third_party/tgc/services/bigtable/bigtable_instance.go",
		"converters/google/resources/services/bigtable/bigtable_app_profile_handwritten.go":     "third_party/terraform/services/bigtable/bigtable_app_profile_handwritten.go",
		"converters/google/resources/cai/iam_helpers.go":                                        "third_party/tgc/cai/iam_helpers.go",
		"converters/google/resources/cai/iam_helpers_test.go":                                   "third_party/tgc/cai/iam_helpers_test.go",
		"converters/google/resources/services/resourcemanager/organization_iam.go":              "third_party/tgc/services/resourcemanager/organization_iam.go",
		"converters/google/resources/services/resourcemanager/project_iam.go":                   "third_party/tgc/services/resourcemanager/project_iam.go",
		"converters/google/resources/services/resourcemanager/project_organization_policy.go":   "third_party/tgc/services/resourcemanager/project_organization_policy.go",
		"converters/google/resources/services/resourcemanager/folder_organization_policy.go":    "third_party/tgc/services/resourcemanager/folder_organization_policy.go",
		"converters/google/resources/services/resourcemanager/folder_iam.go":                    "third_party/tgc/services/resourcemanager/folder_iam.go",
		"converters/google/resources/services/container/container.go":                           "third_party/tgc/services/container/container.go",
		"converters/google/resources/services/resourcemanager/project_service.go":               "third_party/tgc/services/resourcemanager/project_service.go",
		"converters/google/resources/services/monitoring/monitoring_slo_helper.go":              "third_party/tgc/services/monitoring/monitoring_slo_helper.go",
		"converters/google/resources/services/resourcemanager/service_account.go":               "third_party/tgc/services/resourcemanager/service_account.go",
		"converters/google/resources/services/compute/image.go":                                 "third_party/terraform/services/compute/image.go",
		"converters/google/resources/services/compute/disk_type.go":                             "third_party/terraform/services/compute/disk_type.go",
		"converters/google/resources/services/kms/client.go":                                    "third_party/terraform/services/kms/client.go",
		"converters/google/resources/services/kms/kms_utils.go":                                 "third_party/terraform/services/kms/kms_utils.go",
		"converters/google/resources/services/sourcerepo/source_repo_utils.go":                  "third_party/terraform/services/sourcerepo/source_repo_utils.go",
		"converters/google/resources/services/pubsub/pubsub_utils.go":                           "third_party/terraform/services/pubsub/pubsub_utils.go",
		"converters/google/resources/services/pubsub/client.go":                                 "third_party/terraform/services/pubsub/client.go",
		"converters/google/resources/services/privateca/privateca_utils.go":                     "third_party/terraform/services/privateca/privateca_utils.go",
		"converters/google/resources/services/bigquery/bigquery_dataset_iam.go":                 "third_party/tgc/services/bigquery/bigquery_dataset_iam.go",
		"converters/google/resources/services/compute/compute_security_policy.go":               "third_party/tgc/services/compute/compute_security_policy.go",
		"converters/google/resources/services/eventarc/eventarc_utils.go":                       "third_party/terraform/services/eventarc/eventarc_utils.go",
		"converters/google/resources/services/kms/kms_key_ring_iam.go":                          "third_party/tgc/services/kms/kms_key_ring_iam.go",
		"converters/google/resources/services/kms/kms_crypto_key_iam.go":                        "third_party/tgc/services/kms/kms_crypto_key_iam.go",
		"converters/google/resources/services/resourcemanager/project_iam_custom_role.go":       "third_party/tgc/services/resourcemanager/project_iam_custom_role.go",
		"converters/google/resources/services/resourcemanager/organization_iam_custom_role.go":  "third_party/tgc/services/resourcemanager/organization_iam_custom_role.go",
		"converters/google/resources/services/pubsub/pubsub_subscription_iam.go":                "third_party/tgc/services/pubsub/pubsub_subscription_iam.go",
		"converters/google/resources/services/spanner/spanner_database_iam.go":                  "third_party/tgc/services/spanner/spanner_database_iam.go",
		"converters/google/resources/services/spanner/spanner_instance_iam.go":                  "third_party/tgc/services/spanner/spanner_instance_iam.go",
		"converters/google/resources/services/storage/storage_bucket_iam.go":                    "third_party/tgc/services/storage/storage_bucket_iam.go",
		"converters/google/resources/services/resourcemanager/organization_policy.go":           "third_party/tgc/services/resourcemanager/organization_policy.go",
		"converters/google/resources/services/storage/iam_storage_bucket.go":                    "third_party/tgc/services/storage/iam_storage_bucket.go",
		"ancestrymanager/ancestrymanager.go":                                                    "third_party/tgc/ancestrymanager/ancestrymanager.go",
		"ancestrymanager/ancestrymanager_test.go":                                               "third_party/tgc/ancestrymanager/ancestrymanager_test.go",
		"ancestrymanager/ancestryutil.go":                                                       "third_party/tgc/ancestrymanager/ancestryutil.go",
		"ancestrymanager/ancestryutil_test.go":                                                  "third_party/tgc/ancestrymanager/ancestryutil_test.go",
		"converters/google/convert.go":                                                          "third_party/tgc/convert.go",
		"converters/google/convert_test.go":                                                     "third_party/tgc/convert_test.go",
		"tfdata/fake_resource_data.go":                                                          "third_party/tgc/tfdata/fake_resource_data.go",
		"tfdata/fake_resource_data_test.go":                                                     "third_party/tgc/tfdata/fake_resource_data_test.go",
		"tfplan/json_plan.go":                                                                   "third_party/tgc/tfplan/json_plan.go",
		"tfplan/json_plan_test.go":                                                              "third_party/tgc/tfplan/json_plan_test.go",
		"converters/google/resources/services/compute/compute_instance_group.go":                "third_party/tgc/services/compute/compute_instance_group.go",
		"converters/google/resources/services/dataflow/job.go":                                  "third_party/tgc/services/dataflow/job.go",
		"converters/google/resources/services/resourcemanager/service_account_key.go":           "third_party/tgc/services/resourcemanager/service_account_key.go",
		"converters/google/resources/services/compute/compute_target_pool.go":                   "third_party/tgc/services/compute/compute_target_pool.go",
		"converters/google/resources/services/dataproc/dataproc_cluster.go":                     "third_party/tgc/services/dataproc/dataproc_cluster.go",
		"converters/google/resources/services/composer/composer_environment.go":                 "third_party/tgc/services/composer/composer_environment.go",
		"converters/google/resources/services/compute/commitment.go":                            "third_party/tgc/services/compute/commitment.go",
		"converters/google/resources/services/firebase/firebase_project.go":                     "third_party/tgc/services/firebase/firebase_project.go",
		"converters/google/resources/services/appengine/appengine_application.go":               "third_party/tgc/services/appengine/appengine_application.go",
		"converters/google/resources/services/apikeys/apikeys_key.go":                           "third_party/tgc/services/apikeys/apikeys_key.go",
		"converters/google/resources/services/logging/logging_folder_bucket_config.go":          "third_party/tgc/services/logging/logging_folder_bucket_config.go",
		"converters/google/resources/services/logging/logging_organization_bucket_config.go":    "third_party/tgc/services/logging/logging_organization_bucket_config.go",
		"converters/google/resources/services/logging/logging_project_bucket_config.go":         "third_party/tgc/services/logging/logging_project_bucket_config.go",
		"converters/google/resources/services/logging/logging_billing_account_bucket_config.go": "third_party/tgc/services/logging/logging_billing_account_bucket_config.go",
		"converters/google/resources/services/appengine/appengine_standard_version.go":          "third_party/tgc/services/appengine/appengine_standard_version.go",
		"converters/google/resources/services/logging/logging_project_sink.go":                  "third_party/tgc/services/logging/logging_project_sink.go",
		"converters/google/resources/services/logging/logging_folder_sink.go":                   "third_party/tgc/services/logging/logging_folder_sink.go",
		"converters/google/resources/services/logging/logging_organization_sink.go":             "third_party/tgc/services/logging/logging_organization_sink.go",
		"../cmd/tfplan2cai/convert.go":                                                          "third_party/tgc/cmd/tfplan2cai/convert.go",
		"../cmd/tfplan2cai/convert_test.go":                                                     "third_party/tgc/cmd/tfplan2cai/convert_test.go",
		"../cmd/tfplan2cai/list_supported_resources.go":                                         "third_party/tgc/cmd/tfplan2cai/list_supported_resources.go",
		"../cmd/tfplan2cai/logger.go":                                                           "third_party/tgc/cmd/tfplan2cai/logger.go",
		"../cmd/tfplan2cai/logger_test.go":                                                      "third_party/tgc/cmd/tfplan2cai/logger_test.go",
		"../cmd/tfplan2cai/main.go":                                                             "third_party/tgc/cmd/tfplan2cai/main.go",
		"../cmd/tfplan2cai/root.go":                                                             "third_party/tgc/cmd/tfplan2cai/root.go",
		"tfplan2cai.go":                                                                         "third_party/tgc/tfplan2cai.go",
		"tfplan_to_cai_test.go":                                                                 "third_party/tgc/tfplan_to_cai_test.go",
	}

	filteredFiles := make(map[string]string)
	if tgc.Product != nil {
		for target, source := range resourceConverters {
			if strings.Contains(target, "/services/"+tgc.Product.ApiName+"/") {
				filteredFiles[target] = source
			}
		}
	} else {
		// Shared files
		tgc.CopyFileList(outputFolder, retrieveFullListOfTestTilesWithLocation(tgc.templateFS))
		tgc.CopyFileList(outputFolder, retrieveTestSourceCodeWithLocation(tgc.templateFS, ".go"))
		for target, source := range resourceConverters {
			if !strings.Contains(target, "/services/") {
				filteredFiles[target] = source
			}
		}
	}
	tgc.CopyFileList(outputFolder, filteredFiles)
}

func (tgc TerraformGoogleConversion) CopyFileList(outputFolder string, files map[string]string) {
	for target, source := range files {
		targetFile := filepath.Join(outputFolder, target)
		targetDir := filepath.Dir(targetFile)

		if err := os.MkdirAll(targetDir, os.ModePerm); err != nil {
			log.Println(fmt.Errorf("error creating output directory %v: %v", targetDir, err))
		}
		// If we've modified a file since starting an MM run, it's a reasonable
		// assumption that it was this run that modified it.
		if info, err := os.Stat(targetFile); !errors.Is(err, os.ErrNotExist) && tgc.StartTime.Before(info.ModTime()) {
			log.Fatalf("%s was already modified during this run at %s", targetFile, info.ModTime().String())
		}

		sourceByte, err := fs.ReadFile(tgc.templateFS, source)
		if err != nil {
			log.Fatalf("Cannot read source file %s while copying: %s", source, err)
		}

		err = os.WriteFile(targetFile, sourceByte, 0644)
		if err != nil {
			log.Fatalf("Cannot write target file %s while copying: %s", target, err)
		}

		// Replace import path based on version (beta/alpha)
		if filepath.Ext(target) == ".go" || filepath.Ext(target) == ".mod" {
			tgc.replaceImportPath(outputFolder, target)
		}
	}
}

func (tgc TerraformGoogleConversion) replaceImportPath(outputFolder, target string) {
	// Replace import paths to reference the resources dir instead of the google provider
	targetFile := filepath.Join(outputFolder, target)
	sourceByte, err := os.ReadFile(targetFile)
	if err != nil {
		log.Fatalf("Cannot read file %s to replace import path: %s", targetFile, err)
	}

	// replace google to google-beta
	gaImportPath := ImportPathFromVersion("ga")
	sourceByte = bytes.Replace(sourceByte, []byte(gaImportPath), []byte(TERRAFORM_PROVIDER_BETA+"/"+RESOURCE_DIRECTORY_BETA), -1)
	err = os.WriteFile(targetFile, sourceByte, 0644)
	if err != nil {
		log.Fatalf("Cannot write file %s to replace import path: %s", target, err)
	}
}
