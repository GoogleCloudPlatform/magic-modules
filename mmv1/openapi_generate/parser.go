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

package openapi_generate

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"log"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/product"
	r "github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
	"github.com/GoogleCloudPlatform/magic-modules/mmv1/google"
	"github.com/getkin/kin-openapi/openapi3"
	"go.yaml.in/yaml/v3"

	_ "embed"
)

//go:embed header.txt
var header []byte

type Parser struct {
	Folder string
	Output string
}

func NewOpenapiParser(folder, output string) Parser {
	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("%v", err)
	}

	parser := Parser{
		Folder: path.Join(wd, folder),
		Output: path.Join(wd, output),
	}

	return parser
}

func (parser Parser) Run() {
	f, err := os.Open(parser.Folder)
	if err != nil {
		log.Fatalf("%v", err)
		return
	}
	defer f.Close()
	files, err := f.Readdirnames(0)
	if err != nil {
		log.Fatalf("%v", err)
	}

	// check if folder is empty
	if len(files) == 0 {
		log.Fatalf("No OpenAPI files found in %s", parser.Folder)
	}

	for _, file := range files {
		parser.WriteYaml(path.Join(parser.Folder, file))
	}
}

func (parser Parser) WriteYaml(filePath string) {
	log.Printf("Reading from file path %s", filePath)

	ctx := context.Background()
	loader := &openapi3.Loader{Context: ctx, IsExternalRefsAllowed: true}
	doc, _ := loader.LoadFromFile(filePath)
	_ = doc.Validate(ctx)

	resources := findResources(doc)
	productPath := buildProduct(filePath, parser.Output, doc, header)

	log.Printf("Generated product %+v/product.yaml", productPath)
	for name, resource := range resources {
		if resource.create == nil {
			if resource.update == nil {
				continue
			}
			singleton := buildSingleton(name, resource, doc)

			parser.writeResource(singleton, productPath)
		} else {
			resource := buildResource(name, resource, doc)

			parser.writeResource(resource, productPath)
		}
	}
}

func (parser Parser) writeResource(resource api.Resource, productPath string) {
	// marshal method
	var yamlContent bytes.Buffer
	resourceOutPathMarshal := filepath.Join(productPath, fmt.Sprintf("%s.yaml", resource.Name))
	encoder := yaml.NewEncoder(&yamlContent)
	encoder.SetIndent(2)

	err := encoder.Encode(&resource)
	if err != nil {
		log.Fatalf("Failed to encode: %v", err)
	}

	f, err := os.Create(resourceOutPathMarshal)
	if err != nil {
		log.Fatalf("error creating resource file %v", err)
	}
	_, err = f.Write(header)
	if err != nil {
		log.Fatalf("error writing resource file header %v", err)
	}
	_, err = f.Write(yamlContent.Bytes())
	if err != nil {
		log.Fatalf("error writing resource file %v", err)
	}
	err = f.Close()
	if err != nil {
		log.Fatalf("error closing resource file %v", err)
	}
	log.Printf("Generated resource %s", resourceOutPathMarshal)
}

type resourceOp struct {
	path  string
	async bool
}

type resource struct {
	// nil if not defined
	create, update, delete *resourceOp
}

func anyToBool(a any) bool {
	switch v := a.(type) {
	case bool:
		return v
	case string:
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
		panic(fmt.Sprintf("cannot parse expected boolean value, found string: %q", v))
	default:
		panic(fmt.Sprintf("unexpected type: %T", v))
	}
}

func buildOperation(resourcePath string, op *openapi3.Operation, prefix string) (string, *resourceOp) {
	if op == nil {
		return "", nil
	}
	if strings.HasPrefix(op.OperationID, prefix) {
		resourceName := strings.Replace(op.OperationID, prefix, "", 1)
		async := false
		if a, ok := op.Extensions["x-google-lro"]; ok {
			async = anyToBool(a)
		}
		return resourceName, &resourceOp{path: resourcePath, async: async}
	}
	return "", nil
}

func findResources(doc *openapi3.T) map[string]*resource {
	resources := make(map[string]*resource)
	getDefault := func(n string) *resource {
		r, ok := resources[n]
		if !ok {
			r = &resource{}
			resources[n] = r
		}
		return r
	}

	for key, pathValue := range doc.Paths.Map() {
		if name, op := buildOperation(key, pathValue.Post, "Create"); op != nil {
			getDefault(name).create = op
		}
		if name, op := buildOperation(key, pathValue.Delete, "Delete"); op != nil {
			getDefault(name).delete = op
		}
		if name, op := buildOperation(key, pathValue.Patch, "Update"); op != nil {
			getDefault(name).update = op
		} else if name, op := buildOperation(key, pathValue.Put, "Update"); op != nil {
			getDefault(name).update = op
		}
	}

	return resources
}

func buildProduct(filePath, output string, root *openapi3.T, header []byte) string {

	version := root.Info.Version
	server := root.Servers[0].URL

	productName := strings.Split(filepath.Base(filePath), "_")[0]
	productPath := filepath.Join(output, productName)

	if err := os.MkdirAll(productPath, os.ModePerm); err != nil {
		log.Fatalf("error creating product output directory %v: %v", productPath, err)
	}

	apiProduct := &api.Product{}
	apiVersion := &product.Version{}

	apiVersion.BaseUrl = fmt.Sprintf("%s/%s/", server, version)
	apiVersion.RepUrl = repUrl(root.Servers, version)
	// TODO figure out how to tell the API version
	apiVersion.Name = "ga"
	apiProduct.Versions = []*product.Version{apiVersion}

	// Standard titling is "Service Name API"
	displayName := strings.Replace(root.Info.Title, " API", "", 1)
	apiProduct.Name = strings.ReplaceAll(displayName, " ", "")
	apiProduct.DisplayName = displayName

	//Scopes should be added soon to OpenAPI, until then use global scope
	apiProduct.Scopes = []string{"https://www.googleapis.com/auth/cloud-platform"}

	productOutPathMarshal := filepath.Join(output, fmt.Sprintf("/%s/product.yaml", productName))

	// Default yaml marshaller
	bytes, err := yaml.Marshal(apiProduct)
	if err != nil {
		log.Fatalf("error marshalling yaml %v: %v", productOutPathMarshal, err)
	}

	f, err := os.Create(productOutPathMarshal)
	if err != nil {
		log.Fatalf("error creating product file %v", err)
	}
	_, err = f.Write(header)
	if err != nil {
		log.Fatalf("error writing product file header %v", err)
	}
	_, err = f.Write(bytes)
	if err != nil {
		log.Fatalf("error writing product file %v", err)
	}
	err = f.Close()
	if err != nil {
		log.Fatalf("error closing product file %v", err)
	}
	return productPath
}

func repUrl(servers openapi3.Servers, version string) string {
	for _, s := range servers {
		if s == nil {
			continue
		}
		if dep, ok := s.Extensions["x-google-deprecated"]; ok && anyToBool(dep) {
			continue
		}
		if s.Description == "Regional Endpoint" || strings.Contains(s.URL, ".rep.") {
			u := strings.TrimSuffix(s.URL, "/")
			if loc, ok := s.Extensions["x-google-endpoint-location"].(string); ok && loc != "" {
				if strings.Contains(u, "."+loc+".") {
					u = strings.Replace(u, "."+loc+".", ".{{location}}.", 1)
				} else {
					u = strings.Replace(u, loc, "{{location}}", 1)
				}
			} else if !strings.Contains(u, "{{location}}") {
				re := regexp.MustCompile(`\.[^.]+\.rep\.`)
				u = re.ReplaceAllString(u, ".{{location}}.rep.")
			}
			return fmt.Sprintf("%s/%s/", u, version)
		}
	}
	return ""
}

func baseUrl(resourcePath string) string {
	base := strings.ReplaceAll(resourcePath, "{", "{{")
	base = strings.ReplaceAll(base, "}", "}}")
	// Some APIs use projectsId and locationsId, but we have standardized on these
	base = strings.ReplaceAll(base, "projectsId", "project")
	base = strings.ReplaceAll(base, "locationsId", "location")
	base = stripVersion(base)
	r := regexp.MustCompile(`\{\{(\w+)\}\}`)
	matches := r.FindStringSubmatch(base)
	for i := 0; i < len(matches); i++ {
		match := matches[i]
		base = strings.ReplaceAll(base, match, google.Underscore(match))
	}
	return base
}

// OpenAPI paths are prefixed with the version of the API, which already exists
// in the product. Strip it out here
func stripVersion(path string) string {
	pattern := `^(/.*v\d[^/]*/)`
	re := regexp.MustCompile(pattern)
	return re.ReplaceAllString(path, "")
}

func buildSingleton(resourceName string, in *resource, root *openapi3.T) api.Resource {
	resource := api.Resource{}
	resourcePath := in.update.path

	op := root.Paths.Find(resourcePath).Patch
	verb := "PATCH"
	if op == nil {
		op = root.Paths.Find(resourcePath).Put
		verb = "PUT"
	}
	parsedObjects := parseOpenApi(resourcePath, resourceName, op)

	parameters := parsedObjects[0].([]*api.Type)
	properties := parsedObjects[1].([]*api.Type)

	baseUrl := baseUrl(resourcePath)
	selfLink := baseUrl

	resource.Name = resourceName
	resource.BaseUrl = baseUrl
	resource.Parameters = parameters
	resource.Properties = properties
	resource.SelfLink = selfLink
	resource.CreateUrl = fmt.Sprintf("%s=?updateMask=*", baseUrl)

	resource.CreateVerb = verb

	resource.UpdateVerb = verb
	resource.UpdateMask = true
	if in.update.async {
		resource.AutogenAsync = true
		async := api.NewAsync()
		async.Operation.BaseUrl = "{{op_id}}"
		async.Result.ResourceInsideResponse = true
		// Clear the default, we will attach the right values below
		async.Actions = nil
		resource.Async = async
		resource.Async.Actions = append(resource.Async.Actions, "update")
	}

	resource.ExcludeDelete = true

	resource = attachStandardFunctionality(resource)

	return resource
}

func buildResource(resourceName string, in *resource, root *openapi3.T) api.Resource {
	resource := api.Resource{}
	resourcePath := in.create.path

	op := root.Paths.Find(resourcePath).Post
	parsedObjects := parseOpenApi(resourcePath, resourceName, op)

	parameters := parsedObjects[0].([]*api.Type)
	properties := parsedObjects[1].([]*api.Type)
	queryParam := parsedObjects[2].(string)

	baseUrl := baseUrl(resourcePath)
	selfLink := fmt.Sprintf("%s/{{%s}}", baseUrl, google.Underscore(queryParam))

	resource.Name = resourceName
	resource.BaseUrl = baseUrl
	resource.Parameters = parameters
	resource.Properties = properties
	resource.SelfLink = selfLink
	resource.CreateUrl = fmt.Sprintf("%s?%s={{%s}}", baseUrl, queryParam, google.Underscore(queryParam))

	resource.AutogenAsync = true
	async := api.NewAsync()
	async.Operation.BaseUrl = "{{op_id}}"
	async.Result.ResourceInsideResponse = true
	// Clear the default, we will attach the right values below
	async.Actions = nil
	resource.Async = async
	if in.create.async {
		resource.Async.Actions = append(resource.Async.Actions, "create")
	}

	if in.update != nil {
		resource.UpdateVerb = "PATCH"
		resource.UpdateMask = true
		if in.update.async {
			resource.Async.Actions = append(resource.Async.Actions, "update")
		}
	} else {
		resource.Immutable = true
	}
	if in.delete != nil && in.delete.async {
		resource.Async.Actions = append(resource.Async.Actions, "delete")
	}

	resource = attachStandardFunctionality(resource)

	return resource
}

// Standard functionality between regular and singleton resources
func attachStandardFunctionality(resource api.Resource) api.Resource {
	resource.Description = "Description"

	resource.IdFormat = resource.SelfLink
	resource.ImportFormat = []string{resource.SelfLink}

	sample := r.Sample{}
	sample.Name = "name_of_sample_file"
	sample.PrimaryResourceId = "example"

	step := r.Step{}
	step.Name = "name_of_sample_file"
	step.Vars = map[string]string{"resource_name": "test-resource"}

	sample.Steps = []*r.Step{&step}

	resource.Samples = []*r.Sample{&sample}

	resourceNameBytes := []byte(resource.Name)
	// Write the status as an encoded string to flag when a YAML file has been
	// copy and pasted without actually using this tool
	resource.AutogenStatus = base64.StdEncoding.EncodeToString(resourceNameBytes)

	return resource
}

func parseOpenApi(resourcePath, resourceName string, op *openapi3.Operation) []any {
	if op == nil {
		log.Fatalf("error parsing nil OpenAPI operation for resource: %v", resourceName)
	}
	returnArray := []any{}

	seenRefs := make(map[string]bool)
	seenPointers := make(map[*openapi3.Schema]bool)

	parameters := []*api.Type{}
	var idParam string
	for _, param := range op.Parameters {
		if strings.Contains(strings.ToLower(param.Value.Name), strings.ToLower(resourceName)) {
			idParam = param.Value.Name
		}
		paramObj := WriteObject(param.Value.Name, param.Value.Schema, propType(param.Value.Schema), true, seenRefs, seenPointers)
		description := param.Value.Description
		if strings.TrimSpace(description) == "" {
			description = "No description"
		}
		paramObj.Description = trimDescription(description)

		if strings.HasPrefix(paramObj.Description, "Deprecated.") {
			continue
		}

		if param.Value.Name == "requestId" || param.Value.Name == "validateOnly" || paramObj.Name == "" || paramObj.Name == "updateMask" {
			continue
		}

		// All parameters are immutable
		paramObj.Immutable = true
		parameters = append(parameters, &paramObj)
	}

	var properties []*api.Type
	if op.RequestBody != nil && op.RequestBody.Value != nil && op.RequestBody.Value.Content != nil {
		if mediaType, ok := op.RequestBody.Value.Content["application/json"]; ok && mediaType != nil && mediaType.Schema != nil && mediaType.Schema.Value != nil {
			properties = buildProperties(mediaType.Schema.Value.Properties, mediaType.Schema.Value.Required, seenRefs, seenPointers)
		}
	}

	returnArray = append(returnArray, parameters)
	returnArray = append(returnArray, properties)
	returnArray = append(returnArray, idParam)

	return returnArray
}

func propType(prop *openapi3.SchemaRef) openapi3.Types {
	if prop.Value == nil {
		return openapi3.Types{"object"}
	}
	if len(prop.Value.AllOf) > 0 && prop.Value.AllOf[0].Value != nil && prop.Value.AllOf[0].Value.Type != nil {
		return *prop.Value.AllOf[0].Value.Type
	}
	if prop.Value.Type == nil {
		if len(prop.Value.Properties) > 0 {
			return openapi3.Types{"object"}
		}
		if prop.Value.Items != nil {
			return openapi3.Types{"array"}
		}
		return openapi3.Types{"object"}
	}
	return *prop.Value.Type
}

func WriteObject(name string, obj *openapi3.SchemaRef, objType openapi3.Types, urlParam bool, seenRefs map[string]bool, seenPointers map[*openapi3.Schema]bool) api.Type {
	var field api.Type

	switch name {
	case "projectsId", "project":
		// projectsId and project are omitted in MMv1 as they are inferred from
		// the presence of {{project}} in the URL
		return field
	case "locationsId":
		name = "location"
	}
	additionalDescription := ""

	if obj.Ref != "" {
		if seenRefs[obj.Ref] {
			var field api.Type
			field.Name = name
			field.Type = "JsonValue"
			field.Description = "Recursive field represented as JSON"
			return field
		}
		// Copy map to isolate branches
		newSeenRefs := make(map[string]bool)
		for k, v := range seenRefs {
			newSeenRefs[k] = v
		}
		newSeenRefs[obj.Ref] = true
		seenRefs = newSeenRefs
	}

	if obj.Value != nil {
		if seenPointers[obj.Value] {
			var field api.Type
			field.Name = name
			field.Type = "JsonValue"
			field.Description = "Recursive field represented as JSON"
			return field
		}
		// Copy map to isolate branches
		newSeenPointers := make(map[*openapi3.Schema]bool)
		for k, v := range seenPointers {
			newSeenPointers[k] = v
		}
		newSeenPointers[obj.Value] = true
		seenPointers = newSeenPointers
	}

	if len(obj.Value.AllOf) > 0 {
		obj = obj.Value.AllOf[0]
		objType = *obj.Value.Type
	}

	field.Name = name
	switch objType[0] {
	case "string":
		field.Type = "String"
		if len(obj.Value.Enum) > 0 {
			var enums []string
			for _, enum := range obj.Value.Enum {
				if strings.HasSuffix(fmt.Sprintf("%v", enum), "_UNSPECIFIED") {
					continue
				}
				enums = append(enums, fmt.Sprintf("%v", enum))
			}
			additionalDescription = fmt.Sprintf("\n Possible values:\n %s", strings.Join(enums, "\n"))
		}
	case "integer":
		field.Type = "Integer"
	case "number":
		field.Type = "Double"
	case "boolean":
		field.Type = "Boolean"
	case "object":
		if field.Name == "labels" {
			// Standard labels implementation
			field.Type = "KeyValueLabels"
			break
		}

		if field.Name == "annotations" {
			// Standard annotations implementation
			field.Type = "KeyValueAnnotations"
			break
		}

		if obj.Value.AdditionalProperties.Schema != nil && obj.Value.AdditionalProperties.Schema.Value.Type.Is("string") {
			// AdditionalProperties with type string is a string -> string map
			field.Type = "KeyValuePairs"
			break
		}

		field.Type = "NestedObject"
		if obj.Value.AdditionalProperties.Schema != nil {
			field.Type = "Map"
			field.KeyName = "TODO: CHANGEME"
			var valueType api.Type
			valueType.Type = "NestedObject"
			valueType.Properties = buildProperties(obj.Value.AdditionalProperties.Schema.Value.Properties, obj.Value.AdditionalProperties.Schema.Value.Required, seenRefs, seenPointers)
			field.ValueType = &valueType
		} else if len(obj.Value.Properties) == 0 && obj.Value.AdditionalProperties.Has != nil && *obj.Value.AdditionalProperties.Has {
			field.Type = "JsonValue"
		} else if isEmptyObjectSchema(obj.Value) {
			field.Type = "EmptyObject"
		} else {
			field.Properties = buildProperties(obj.Value.Properties, obj.Value.Required, seenRefs, seenPointers)
		}
	case "array":
		field.Type = "Array"
		var subField api.Type
		typ := propType(obj.Value.Items)
		switch typ[0] {
		case "string":
			subField.Type = "String"
		case "integer":
			subField.Type = "Integer"
		case "number":
			subField.Type = "Double"
		case "boolean":
			subField.Type = "Boolean"
		case "object":
			subField.Type = "NestedObject"
			subField.Properties = buildProperties(obj.Value.Items.Value.Properties, obj.Value.Items.Value.Required, seenRefs, seenPointers)
		}
		field.ItemType = &subField
	default:
		panic(fmt.Sprintf("Failed to identify field type for %s %s", field.Name, objType[0]))
	}

	description := fmt.Sprintf("%s %s", obj.Value.Description, additionalDescription)
	if strings.TrimSpace(description) == "" {
		description = "No description"
	}

	field.Description = trimDescription(description)

	if urlParam {
		field.UrlParamOnly = true
		field.Required = true
	}

	// These methods are only available when the field is set
	if obj.Value.ReadOnly {
		field.Output = true
	}

	// x-google-identifier fields are described by AIP 203 and are represented
	// as output only in Terraform.
	xGoogleId, err := obj.JSONLookup("x-google-identifier")
	if err == nil && xGoogleId != nil {
		field.Output = true
	}

	xGoogleImmutable, err := obj.JSONLookup("x-google-immutable")
	if err == nil && xGoogleImmutable != nil {
		field.Immutable = true
	}

	if field.Output {
		makeOutputOnly(&field)
	}

	return field
}

func isEmptyObjectSchema(s *openapi3.Schema) bool {
	if s == nil || s.Type == nil || !s.Type.Is("object") {
		return false
	}
	if len(s.Properties) > 0 || len(s.OneOf) > 0 || len(s.AnyOf) > 0 || len(s.AllOf) > 0 {
		return false
	}
	if s.AdditionalProperties.Schema != nil {
		return false
	}
	if s.AdditionalProperties.Has != nil && *s.AdditionalProperties.Has {
		return false
	}
	return true
}

func makeOutputOnly(t *api.Type) {
	if t == nil {
		return
	}
	t.Output = true
	t.SendEmptyValue = false
	for _, p := range t.Properties {
		makeOutputOnly(p)
	}
	if t.ItemType != nil {
		makeOutputOnly(t.ItemType)
	}
	if t.ValueType != nil {
		makeOutputOnly(t.ValueType)
	}
}

func buildProperties(props openapi3.Schemas, required []string, seenRefs map[string]bool, seenPointers map[*openapi3.Schema]bool) []*api.Type {
	properties := []*api.Type{}
	for _, k := range slices.Sorted(maps.Keys(props)) {
		prop := props[k]
		propObj := WriteObject(k, prop, propType(prop), false, seenRefs, seenPointers)
		if slices.Contains(required, k) {
			propObj.Required = true
		}
		properties = append(properties, &propObj)
	}
	return properties
}

// Trims whitespace from the ends of lines in a description to force multiline
// formatting for strings with newlines present
// Also trim "Output only." and "Required." from descriptions as this gets duplicated
func trimDescription(description string) string {
	description, _ = strings.CutPrefix(description, "Optional. ")
	description, _ = strings.CutPrefix(description, "Output only. ")
	description, _ = strings.CutPrefix(description, "Required. ")
	description, _ = strings.CutPrefix(description, "Immutable. ")
	lines := strings.Split(description, "\n")
	var trimmedDescription []string
	for _, line := range lines {
		trimmedDescription = append(trimmedDescription, strings.Trim(line, " "))
	}

	return strings.Join(trimmedDescription, "\n")
}
