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
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
)

var testRegex = regexp.MustCompile("func (TestAcc[^(]+)")

// TerraformGoogleConversionNext is for both tfplan2cai and cai2hcl conversions
// and copying other files, such as transport.go
type TerraformGoogleConversionNext struct {
	ResourceCount int

	ResourcesForVersion []ResourceIdentifier

	// Multiple Terraform resources can share the same CAI resource type.
	// For example, "google_compute_region_autoscaler" and "google_region_autoscaler"
	ResourcesByCaiResourceType map[string][]ResourceIdentifier

	TargetVersionName string

	Product *api.Product

	StartTime time.Time

	templateFS fs.FS
}

type ResourceIdentifier struct {
	ServiceName        string
	TerraformName      string
	ResourceName       string
	AliasName          string // It can be "Default" or the same with ResourceName
	CaiAssetNameFormat string
	ImportFormats      []string
	IdentityParams     []string
}

func NewTerraformGoogleConversionNext(product *api.Product, versionName string, startTime time.Time, templateFS fs.FS) TerraformGoogleConversionNext {
	t := TerraformGoogleConversionNext{
		Product:                    product,
		TargetVersionName:          versionName,
		StartTime:                  startTime,
		ResourcesByCaiResourceType: make(map[string][]ResourceIdentifier),
		templateFS:                 templateFS,
	}

	if product != nil {
		t.Product.ImportPath = ImportPathFromVersion(versionName)
		for _, r := range t.Product.Objects {
			r.ImportPath = ImportPathFromVersion(versionName)
		}
	}

	return t
}

func (tgc TerraformGoogleConversionNext) Generate(outputFolder, resourceToGenerate string, generateCode, generateDocs bool) {
	if tgc.shouldGenerateProduct(resourceToGenerate) {
		tgc.GenerateProduct(outputFolder)
	}
	for _, object := range tgc.Product.Objects {
		object.ExcludeIfNotInVersion(tgc.Product.Version)

		if resourceToGenerate != "" && object.Name != resourceToGenerate {
			google.LogVerbose("Excluding %s per user request", object.Name)
			continue
		}

		tgc.GenerateObject(*object, outputFolder, tgc.TargetVersionName, generateCode, generateDocs)
	}
}

func (tgc *TerraformGoogleConversionNext) shouldGenerateProduct(resourceToGenerate string) bool {
	if tgc.Product == nil {
		return false
	}
	for _, object := range tgc.Product.Objects {
		if resourceToGenerate != "" && object.Name != resourceToGenerate {
			continue
		}
		if object.IncludeInTGCNext && !object.ExcludeResource {
			return true
		}
	}
	return tgc.hasServiceFiles()
}

// hasServiceFiles reports whether the product has any service-specific files
// under pkg/services/<product>/ beyond generated resources.
func (tgc *TerraformGoogleConversionNext) hasServiceFiles() bool {
	if tgc.Product == nil || tgc.Product.ApiName == "" {
		return false
	}
	// Some copied service helpers (e.g. pkg/services/storage/client.go and
	// pkg/services/resourcemanagerv3/client.go) reference Product from
	// product.go even though those services have no include_in_tgc_next
	// resources or third_party/tgc_next/pkg/services/ files.
	servicePrefix := path.Join("pkg/services", tgc.Product.ApiName) + "/"
	for target := range tgcNextCopiedCommonFiles {
		if strings.HasPrefix(target, servicePrefix) {
			return true
		}
	}
	if tgc.templateFS != nil {
		entries, err := fs.ReadDir(tgc.templateFS, path.Join("third_party/tgc_next/pkg/services", tgc.Product.ApiName))
		if err == nil && len(entries) > 0 {
			return true
		}
	}
	return false
}

func (tgc TerraformGoogleConversionNext) GenerateObject(object api.Resource, outputFolder, resourceToGenerate string, generateCode, generateDocs bool) {
	if !object.IncludeInTGCNext {
		return
	}

	templateData := NewTemplateData(outputFolder, tgc.TargetVersionName, tgc.templateFS)

	if !object.ExcludeResource {
		google.IncrementResourceGenerated()
		tgc.GenerateResource(object, *templateData, outputFolder, generateCode, generateDocs)
	}
	tgc.addTestsFromSamples(&object)
	if err := tgc.addTestsFromHandwrittenTests(&object); err != nil {
		log.Printf("Error adding examples from handwritten tests: %v", err)
	}

	if err := tgc.GenerateResourceTests(object, *templateData, outputFolder); err != nil {
		log.Fatalf("Error generating resource tests: %v", err)
	}
}

func (tgc TerraformGoogleConversionNext) GenerateResource(object api.Resource, templateData TemplateData, outputFolder string, generateCode, generateDocs bool) {
	productName := tgc.Product.ApiName
	targetFolder := path.Join(outputFolder, "pkg/services", productName)
	if err := os.MkdirAll(targetFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating parent directory %v: %v", targetFolder, err))
	}

	fileNamePrefix := tgc.ResourceGoFilename(object)

	converters := []string{"tfplan2cai", "cai2hcl"}
	for _, converter := range converters {
		templatePath := fmt.Sprintf("templates/tgc_next/%s/resource_converter.go.tmpl", converter)
		targetFilePath := path.Join(targetFolder, fmt.Sprintf("%s_%s.go", fileNamePrefix, converter))
		templateData.GenerateTGCResourceFile(templatePath, targetFilePath, object)
	}

	templatePath := "templates/tgc_next/services/resource.go.tmpl"
	fileName := fmt.Sprintf("%s.go", fileNamePrefix)
	targetFilePath := path.Join(targetFolder, fileName)
	templateData.GenerateTGCResourceFile(templatePath, targetFilePath, object)
	tgc.replaceImportPath(targetFolder, fileName)
}

func (tgc TerraformGoogleConversionNext) GenerateCaiToHclObjects(outputFolder, resourceToGenerate string, generateCode, generateDocs bool) {
}

func (tgc *TerraformGoogleConversionNext) GenerateResourceTests(object api.Resource, templateData TemplateData, outputFolder string) error {
	if len(object.TGCTests) == 0 {
		return fmt.Errorf("No TGC tests generated for resource %s. This commonly happens when all examples in the YAML are excluded AND no matching handwritten tests were found (ensure handwritten test file names match the expected convention, e.g., resource_<product>_<resource_name>_test.go)", object.Name)
	}

	for _, test := range object.TGCTests {
		if !strings.HasPrefix(test.Name, "TestAcc") {
			return fmt.Errorf("TGC test name %s for resource %s does not start with TestAcc", test.Name, object.Name)
		}
	}

	productName := tgc.Product.ApiName
	targetFolder := path.Join(outputFolder, "test", "services", productName)
	if err := os.MkdirAll(targetFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating parent directory %v: %v", targetFolder, err))
	}
	targetFilePath := path.Join(targetFolder, fmt.Sprintf("%s_generated_test.go", tgc.ResourceGoFilename(object)))
	templateData.GenerateTGCNextTestFile(targetFilePath, object)
	return nil
}

// GenerateProduct creates the product.go file for a given service directory.
// This will be used to seed the directory and add a package-level comment
// specific to the product.
func (tgc *TerraformGoogleConversionNext) GenerateProduct(outputFolder string) {
	targetFolder := path.Join(outputFolder, "pkg", "services", tgc.Product.ApiName)
	if err := os.MkdirAll(targetFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating parent directory %v: %v", targetFolder, err))
	}

	targetFilePath := path.Join(targetFolder, "product.go")
	templateData := NewTemplateData(outputFolder, tgc.TargetVersionName, tgc.templateFS)
	templateData.GenerateProductFile(targetFilePath, *tgc.Product)
	tgc.replaceImportPath(targetFolder, "product.go")
}

// tgcNextCopiedCommonFiles lists files copied verbatim from third_party/terraform/
// into tgc_next. Hoisted to package scope so hasServiceFiles can retain
// product.go for services like storage and resourcemanagerv3 whose copied
// client.go files reference Product despite having no tgc_next resources.
var tgcNextCopiedCommonFiles = map[string]string{
	// common
	"pkg/envvar/envvar_utils.go":              "third_party/terraform/envvar/envvar_utils.go",
	"pkg/transport/base_url.go":               "third_party/terraform/transport/base_url.go",
	"pkg/transport/batcher.go":                "third_party/terraform/transport/batcher.go",
	"pkg/transport/error_retry_predicates.go": "third_party/terraform/transport/error_retry_predicates.go",
	"pkg/transport/header_transport.go":       "third_party/terraform/transport/header_transport.go",
	"pkg/transport/retry_transport.go":        "third_party/terraform/transport/retry_transport.go",
	"pkg/transport/retry_utils.go":            "third_party/terraform/transport/retry_utils.go",
	"pkg/transport/transport.go":              "third_party/terraform/transport/transport.go",
	"pkg/tpgresource/utils.go":                "third_party/terraform/tpgresource/utils.go",
	"pkg/tpgresource/self_link_helpers.go":    "third_party/terraform/tpgresource/self_link_helpers.go",
	"pkg/tpgresource/hashcode.go":             "third_party/terraform/tpgresource/hashcode.go",
	"pkg/tpgresource/regional_utils.go":       "third_party/terraform/tpgresource/regional_utils.go",
	"pkg/tpgresource/field_helpers.go":        "third_party/terraform/tpgresource/field_helpers.go",
	"pkg/tpgresource/service_scope.go":        "third_party/terraform/tpgresource/service_scope.go",
	"pkg/verify/validation.go":                "third_party/terraform/verify/validation.go",
	"pkg/verify/path_or_contents.go":          "third_party/terraform/verify/path_or_contents.go",
	"pkg/version/version.go":                  "third_party/terraform/version/version.go",

	// services
	"pkg/services/compute/image.go":                 "third_party/terraform/services/compute/image.go",
	"pkg/services/compute/disk_type.go":             "third_party/terraform/services/compute/disk_type.go",
	"pkg/services/kms/client.go":                    "third_party/terraform/services/kms/client.go",
	"pkg/services/kms/kms_utils.go":                 "third_party/terraform/services/kms/kms_utils.go",
	"pkg/services/privateca/privateca_utils.go":     "third_party/terraform/services/privateca/privateca_utils.go",
	"pkg/services/eventarc/eventarc_utils.go":       "third_party/terraform/services/eventarc/eventarc_utils.go",
	"pkg/services/resourcemanager/client/client.go": "third_party/terraform/services/resourcemanager/client/client.go",
	"pkg/services/resourcemanagerv3/client.go":      "third_party/terraform/services/resourcemanagerv3/client.go",
	"pkg/services/storage/client.go":                "third_party/terraform/services/storage/client.go",
}

func (tgc TerraformGoogleConversionNext) CompileCommonFiles(outputFolder string, products []*api.Product, overridePath string) {
	resourceConverters := map[string]string{
		// common
		"pkg/transport/config.go":                    "third_party/terraform/transport/config.go.tmpl",
		"pkg/tpgresource/common_diff_suppress.go":    "third_party/terraform/tpgresource/common_diff_suppress.go",
		"pkg/provider/provider.go":                   "third_party/terraform/provider/provider.go.tmpl",
		"pkg/provider/provider_validators.go":        "third_party/terraform/provider/provider_validators.go",
		"pkg/provider/provider_register_services.go": "templates/tgc_next/provider/provider_register_services.go.tmpl",
		"pkg/registry/registry.go":                   "third_party/terraform/registry/registry.go",

		// services
		"pkg/services/compute/compute_instance_helpers.go":      "third_party/terraform/services/compute/compute_instance_helpers.go.tmpl",
		"pkg/services/compute/compute_instance_http_helpers.go": "third_party/terraform/services/compute/compute_instance_http_helpers.go.tmpl",
		"pkg/services/compute/metadata.go":                      "third_party/terraform/services/compute/metadata.go.tmpl",
		"pkg/services/container/client.go":                      "third_party/terraform/services/container/client.go.tmpl",

		// tfplan2cai
		"pkg/tfplan2cai/converters/resource_converters.go": "templates/tgc_next/tfplan2cai/resource_converters.go.tmpl",

		// cai2hcl
		"pkg/cai2hcl/converters/resource_converters.go": "templates/tgc_next/cai2hcl/resource_converters.go.tmpl",
		"pkg/cai2hcl/converters/convert_resource.go":    "templates/tgc_next/cai2hcl/convert_resource.go.tmpl",
	}

	templateData := NewTemplateData(outputFolder, tgc.TargetVersionName, tgc.templateFS)
	filteredFiles := make(map[string]string)

	if tgc.Product != nil {
		for target, source := range resourceConverters {
			if strings.Contains(target, "/services/"+tgc.Product.ApiName+"/") {
				filteredFiles[target] = source
			}
		}
		tgc.CompileFileList(outputFolder, filteredFiles, *templateData, products)
	} else {
		// Shared compilation
		tgc.generateResourcesForVersion(products)
		for target, source := range resourceConverters {
			if !strings.Contains(target, "/services/") {
				filteredFiles[target] = source
			}
		}
		tgc.CompileFileList(outputFolder, filteredFiles, *templateData, products)
	}
}

func (tgc TerraformGoogleConversionNext) CompileFileList(outputFolder string, files map[string]string, fileTemplate TemplateData, products []*api.Product) {
	providerWithProducts := TgcWithProducts{
		TerraformGoogleConversionNext: tgc,
		Compiler:                      "terraformgoogleconversion-codegen",
		Products:                      products,
	}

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

		fileTemplate.GenerateFile(targetFile, source, providerWithProducts, formatFile, templates...)
		tgc.replaceImportPath(outputFolder, target)
	}
}

func (tgc TerraformGoogleConversionNext) CopyCommonFiles(outputFolder string, generateCode, generateDocs bool) {
	if !generateCode {
		return
	}

	google.LogVerbose("Copying common files for tgc.")

	if err := os.MkdirAll(outputFolder, os.ModePerm); err != nil {
		log.Println(fmt.Errorf("error creating output directory %v: %v", outputFolder, err))
	}

	filteredFiles := make(map[string]string)

	if tgc.Product != nil {
		// Service-specific copying
		for target, source := range tgcNextCopiedCommonFiles {
			if strings.Contains(target, "/services/"+tgc.Product.ApiName+"/") {
				filteredFiles[target] = source
			}
		}
		tgc.CopyFileList(outputFolder, filteredFiles)

		srcDir := filepath.Join("third_party/tgc_next/pkg/services", tgc.Product.ApiName)
		dstDir := filepath.Join(outputFolder, "pkg/services", tgc.Product.ApiName)
		if err := copyDir(srcDir, dstDir, nil); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Println(fmt.Errorf("error copying service directory %v: %v", srcDir, err))
		}
	} else {
		// Shared copying
		if err := copyDir("third_party/tgc_next", outputFolder, func(src string) bool {
			return strings.Contains(src, "pkg/services/")
		}); err != nil {
			log.Println(fmt.Errorf("error copying directory %v: %v", outputFolder, err))
		}

		for target, source := range tgcNextCopiedCommonFiles {
			if !strings.Contains(target, "/services/") {
				filteredFiles[target] = source
			}
		}
		tgc.CopyFileList(outputFolder, filteredFiles)
	}
}

func (tgc TerraformGoogleConversionNext) CopyTfToCaiCommonFiles(outputFolder string) {
	resourceConverters := map[string]string{
		"pkg/tfplan2cai/converters/services/compute/image.go":                             "third_party/terraform/services/compute/image.go",
		"pkg/tfplan2cai/converters/services/compute/disk_type.go":                         "third_party/terraform/services/compute/disk_type.go",
		"pkg/tfplan2cai/converters/services/bigtable/bigtable_app_profile_handwritten.go": "third_party/terraform/services/bigtable/bigtable_app_profile_handwritten.go",
	}
	tgc.CopyFileList(outputFolder, resourceConverters)
}

func (tgc TerraformGoogleConversionNext) CopyCaiToHclCommonFiles(outputFolder string) {
	resourceConverters := map[string]string{}
	tgc.CopyFileList(outputFolder, resourceConverters)
}

func (tgc TerraformGoogleConversionNext) CopyFileList(outputFolder string, files map[string]string) {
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

func (tgc TerraformGoogleConversionNext) replaceImportPath(outputFolder, target string) {
	// Replace import paths to reference the resources dir instead of the google provider
	targetFile := filepath.Join(outputFolder, target)
	sourceByte, err := os.ReadFile(targetFile)
	if err != nil {
		log.Fatalf("Cannot read file %s to replace import path: %s", targetFile, err)
	}

	// replace google to google-beta
	gaImportPath := ImportPathFromVersion("ga")
	sourceByte = bytes.Replace(sourceByte, []byte(gaImportPath), []byte(TGC_PROVIDER+"/"+RESOURCE_DIRECTORY_TGC), -1)
	sourceByte = bytes.Replace(sourceByte, []byte(TERRAFORM_PROVIDER_GA+"/version"), []byte(TGC_PROVIDER+"/"+RESOURCE_DIRECTORY_TGC+"/version"), -1)

	err = os.WriteFile(targetFile, sourceByte, 0644)
	if err != nil {
		log.Fatalf("Cannot write file %s to replace import path: %s", target, err)
	}
}

func (tgc TerraformGoogleConversionNext) addTestsFromSamples(object *api.Resource) {
	if object.Examples != nil {
		log.Fatalf("Examples block exists in %v", object.Name)
	}
	for _, sample := range object.TestSamples() {
		testName := "TestAcc" + sample.TestSampleSlug(object.ProductMetadata.Name, object.Name)
		if sample.SequentialTestGroup != "" {
			testName = sample.SequentialFullTestName(object.ProductMetadata.Name, object.Name)
		}
		object.TGCTests = append(object.TGCTests, resource.TGCTest{
			Name: testName,
			Skip: sample.TGCSkipTest,
		})
	}
}

func (tgc TerraformGoogleConversionNext) addTestsByTestNameMatch(object *api.Resource) error {
	if object.ProductMetadata == nil {
		return nil
	}
	productName := strings.ToLower(tgc.Product.Name)
	dirPath := fmt.Sprintf("third_party/terraform/services/%s", productName)

	entries, err := fs.ReadDir(tgc.templateFS, dirPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("error reading directory %s: %v", dirPath, err)
	}

	testNamesInYAML := make(map[string]struct{})
	for _, test := range object.TGCTests {
		if test.Name != "" {
			testNamesInYAML[test.Name] = struct{}{}
		}
	}

	testPrefix := strings.ToLower("TestAcc" + object.ProductMetadata.Name + object.Name)
	tests := make([]resource.TGCTest, 0)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, "_test.go") && !strings.HasSuffix(name, "_test.go.tmpl") {
			continue
		}

		filePath := path.Join(dirPath, name)
		data, err := fs.ReadFile(tgc.templateFS, filePath)
		if err != nil {
			return fmt.Errorf("error reading handwritten test file %s: %v", filePath, err)
		}

		matches := testRegex.FindAllSubmatch(data, -1)
		for _, match := range matches {
			if len(match) == 2 {
				testName := string(match[1])
				lowercasedTestName := strings.ToLower(testName)
				prefixWithUnderscore := testPrefix + "_"
				prefixWithSUnderscore := testPrefix + "s_"

				if !strings.HasPrefix(lowercasedTestName, prefixWithUnderscore) &&
					!strings.HasPrefix(lowercasedTestName, prefixWithSUnderscore) &&
					lowercasedTestName != testPrefix &&
					lowercasedTestName != testPrefix+"s" {
					continue
				}

				if _, ok := testNamesInYAML[testName]; ok {
					continue
				}

				tests = append(tests, resource.TGCTest{
					Name: testName,
				})
			}
		}
	}

	object.TGCTests = append(object.TGCTests, tests...)

	return nil
}

func (tgc TerraformGoogleConversionNext) addTestsFromHandwrittenTests(object *api.Resource) error {
	if object.ProductMetadata == nil {
		return nil
	}
	productName := strings.ToLower(tgc.Product.Name)
	resourceFullName := tgc.ResourceGoFilename(*object)
	handwrittenTestFilePath := fmt.Sprintf("third_party/terraform/services/%s/resource_%s_test.go", productName, resourceFullName)
	data, err := fs.ReadFile(tgc.templateFS, handwrittenTestFilePath)
	for err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if strings.HasSuffix(handwrittenTestFilePath, ".tmpl") {
				google.LogVerbose("no handwritten test file found at %s", handwrittenTestFilePath)
				return tgc.addTestsByTestNameMatch(object)
			}
			handwrittenTestFilePath += ".tmpl"
			data, err = fs.ReadFile(tgc.templateFS, handwrittenTestFilePath)
		} else {
			return fmt.Errorf("error reading handwritten test file %s: %v", handwrittenTestFilePath, err)
		}
	}

	// Skip adding handwritten tests that are already defined in yaml (because they have custom overrides etc.)
	testNamesInYAML := make(map[string]struct{})
	for _, test := range object.TGCTests {
		if test.Name != "" {
			testNamesInYAML[test.Name] = struct{}{}
		}
	}

	matches := testRegex.FindAllSubmatch(data, -1)
	tests := make([]resource.TGCTest, 0)
	for _, match := range matches {
		if len(match) == 2 {
			if _, ok := testNamesInYAML[string(match[1])]; ok {
				continue
			}
			tests = append(tests, resource.TGCTest{
				Name: string(match[1]),
			})
		}
	}

	object.TGCTests = append(object.TGCTests, tests...)

	return tgc.addTestsByTestNameMatch(object)
}

// Similar to FullResourceName, but override-aware to prevent things like ending in _test.
// Non-Go files should just use FullResourceName.
func (tgc *TerraformGoogleConversionNext) ResourceGoFilename(object api.Resource) string {
	// early exit if no override is set
	if object.FilenameOverride == "" {
		return tgc.FullResourceName(object)
	}

	resName := object.FilenameOverride

	var productName string
	if tgc.Product.LegacyName != "" {
		productName = tgc.Product.LegacyName
	} else {
		productName = google.Underscore(tgc.Product.Name)
	}

	return fmt.Sprintf("%s_%s", productName, resName)
}

func (tgc *TerraformGoogleConversionNext) FullResourceName(object api.Resource) string {
	// early exit- resource-level legacy names override the product too
	if object.LegacyName != "" {
		return strings.Replace(object.LegacyName, "google_", "", 1)
	}

	var productName string
	if tgc.Product.LegacyName != "" {
		productName = tgc.Product.LegacyName
	} else {
		productName = google.Underscore(tgc.Product.Name)
	}

	return fmt.Sprintf("%s_%s", productName, google.Underscore(object.Name))
}

// Generates the list of resources, and gets the count of resources.
// The resource object has the format
//
//	{
//	   terraform_name:
//	   resource_name:
//	}
//
// The variable resources_for_version is used to generate resources in file
// mmv1/templates/tgc_next/provider/provider_mmv1_resources.go.tmpl
func (tgc *TerraformGoogleConversionNext) generateResourcesForVersion(products []*api.Product) {
	resourcesByCaiResourceType := make(map[string][]ResourceIdentifier)

	for _, productDefinition := range products {
		service := strings.ToLower(productDefinition.Name)
		for _, object := range productDefinition.Objects {
			if object.ExcludeResource || object.NotInVersion(productDefinition.VersionObjOrClosest(tgc.TargetVersionName)) {
				continue
			}

			if !object.IncludeInTGCNext {
				continue
			}

			tgc.ResourceCount++

			resourceIdentifier := ResourceIdentifier{
				ServiceName:        service,
				TerraformName:      object.TerraformName(),
				ResourceName:       object.ResourceName(),
				AliasName:          object.ResourceName(),
				CaiAssetNameFormat: object.GetCaiAssetNameTemplate(),
				ImportFormats:      object.ImportFormat,
			}
			tgc.ResourcesForVersion = append(tgc.ResourcesForVersion, resourceIdentifier)

			caiResourceType := object.CaiAssetType()
			if _, ok := resourcesByCaiResourceType[caiResourceType]; !ok {
				resourcesByCaiResourceType[caiResourceType] = make([]ResourceIdentifier, 0)
			}
			resourcesByCaiResourceType[caiResourceType] = append(resourcesByCaiResourceType[caiResourceType], resourceIdentifier)
		}
	}

	for caiResourceType, resources := range resourcesByCaiResourceType {
		// If no other Terraform resources share the API resource type, override the alias name as "Default"
		if len(resources) == 1 {
			for _, resourceIdentifier := range resources {
				resourceIdentifier.AliasName = "Default"
				tgc.ResourcesByCaiResourceType[caiResourceType] = []ResourceIdentifier{resourceIdentifier}
			}
		} else {
			tgc.ResourcesByCaiResourceType[caiResourceType] = FindIdentityParams(resources)
		}
	}
}

// Analyzes a list of CAI asset names and finds all path segments
// that contain different values across all names, dropping only the segments
// that are identical across the entire group. This robustly retains identifying
// combinations of segments (e.g., ["projects", "global"] vs ["locations", "global"]).
// Example (simplest case, single unique segment):
// "folders/{{folder}}/feeds/{{feed_id}}" -> ["folders"]
// "organizations/{{org_id}}/feeds/{{feed_id}}" -> ["organizations"]
// "projects/{{project}}/feeds/{{feed_id}}" -> ["projects"]
func FindIdentityParams(rids []ResourceIdentifier) []ResourceIdentifier {
	segmentsList := make([][]string, len(rids))
	for i, rid := range rids {
		segmentsList[i] = processPathIntoSegments(rid.CaiAssetNameFormat)
	}

	segmentsList = removeSharedElements(segmentsList)

	for i, segments := range segmentsList {
		rids[i].IdentityParams = segments
	}

	// Check if we have multiple resources with the same IdentityParams
	identityParamsCounts := make(map[string]int)
	for _, rid := range rids {
		key := strings.Join(rid.IdentityParams, "|")
		identityParamsCounts[key]++
	}

	// If we have collisions or empty params, try using ImportFormats
	hasCollision := false
	for _, count := range identityParamsCounts {
		if count > 1 {
			hasCollision = true
			break
		}
	}

	if hasCollision {
		// Reset segmentsList using ImportFormats where available, else CaiAssetNameFormat
		for i, rid := range rids {
			if len(rid.ImportFormats) > 0 {
				segmentsList[i] = processPathIntoSegments(rid.ImportFormats[0])
			} else {
				segmentsList[i] = processPathIntoSegments(rid.CaiAssetNameFormat)
			}
		}

		segmentsList = removeSharedElements(segmentsList)

		for i, segments := range segmentsList {
			rids[i].IdentityParams = segments
		}
	}

	// Move the ids with empty IdentityParams to the end of the list
	var withParam []ResourceIdentifier
	var withoutParam []ResourceIdentifier
	for _, ids := range rids {
		if len(ids.IdentityParams) == 0 {
			withoutParam = append(withoutParam, ids)
		} else {
			withParam = append(withParam, ids)
		}
	}
	rids = append(withParam, withoutParam...)

	return rids
}

// processPathIntoSegments processes a URL path or import format string
// into a list of cleaned segments by removing variables and empty segments.
// It handles both standard variables {{var}} and import format variables {{%var}}.
func processPathIntoSegments(path string) []string {
	// ImportFormat often has {{%variable}}, remove strict format
	path = strings.ReplaceAll(path, "%", "")
	path = strings.Trim(path, "/")

	processedURL := regexp.MustCompile(`\{\{[a-zA-Z0-9_]+\}\}`).ReplaceAllString(path, "")
	segments := strings.Split(processedURL, "/")
	var cleanSegments []string
	for _, seg := range segments {
		if seg != "" {
			cleanSegments = append(cleanSegments, seg)
		}
	}
	return cleanSegments
}

// Finds elements common to ALL lists in a list of lists
// and returns a new list of lists with those common elements removed.
func removeSharedElements(list_of_lists [][]string) [][]string {
	if len(list_of_lists) <= 1 {
		return list_of_lists
	}

	sharedSet := make(map[string]bool)
	for _, element := range list_of_lists[0] {
		sharedSet[element] = true
	}

	for i := 1; i < len(list_of_lists); i++ {
		currentListSet := make(map[string]bool)
		for _, element := range list_of_lists[i] {
			currentListSet[element] = true
		}

		newSharedSet := make(map[string]bool)

		for element := range sharedSet {
			if currentListSet[element] {
				newSharedSet[element] = true
			}
		}

		sharedSet = newSharedSet

		if len(sharedSet) == 0 {
			break
		}
	}

	var new_list_of_lists [][]string

	for _, sublist := range list_of_lists {
		var newSublist []string
		for _, element := range sublist {
			if !sharedSet[element] {
				newSublist = append(newSublist, element)
			}
		}
		new_list_of_lists = append(new_list_of_lists, newSublist)
	}

	return new_list_of_lists
}

type TgcWithProducts struct {
	TerraformGoogleConversionNext
	Compiler string
	Products []*api.Product
}
