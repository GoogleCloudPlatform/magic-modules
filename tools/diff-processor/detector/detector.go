package detector

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/documentparser"
	"github.com/GoogleCloudPlatform/magic-modules/tools/test-reader/reader"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zclconf/go-cty/cty"
)

type MissingTestInfo struct {
	UntestedFields []string
	SuggestedTest  string
	Tests          []string
}

type FieldSet map[string]struct{}

// ResourceChanges is a nested map with field names as keys and Field objects
// as bottom-level values.
// Fields are assumed not to be covered until detected in a test.
type ResourceChanges map[string]*Field

type Field struct {
	// Added is true when the field is newly added between oldProvider and newProvider.
	Added bool
	// Changed is true when the field type has changed between oldProvider and newProvider.
	Changed bool
	// Tested is true when a test has been found that includes the field.
	Tested bool
}

// MissingDocDetails denotes the doc file path and the fields that are not shown up in the corresponding doc.
type MissingDocDetails struct {
	Name     string
	FilePath string
	Fields   []string
}

// Detect missing tests for the given resource changes map in the given slice of tests.
// Return a map of resource names to missing test info about that resource.
func DetectMissingTests(schemaDiff diff.SchemaDiff, allTests []*reader.Test) (map[string]*MissingTestInfo, error) {
	changedFields := getChangedFieldsFromSchemaDiff(schemaDiff)
	return getMissingTestsForChanges(changedFields, allTests)
}

// Convert SchemaDiff object to map of ResourceChanges objects.
// Also remove parent fields and output-only fields.
func getChangedFieldsFromSchemaDiff(schemaDiff diff.SchemaDiff) map[string]ResourceChanges {
	changedFields := make(map[string]ResourceChanges)
	for resource, resourceDiff := range schemaDiff {
		resourceChanges := make(ResourceChanges)
		for field, fieldDiff := range resourceDiff.Fields {
			if field == "project" {
				// Skip the project field.
				continue
			}
			if field == "deletion_policy" {
				//Skip tests for deletion policy.
				//With the addition of the universal policy, these don't need to be detected on a resource basis.
				//
				//To-Do: don't skip if `deletion_policy_exclude` is flagged
				continue
			}
			// Ignore condition fields on iam resources because we always generate them whether or not
			// they're supported.
			// Longer-term fix tracked at https://github.com/hashicorp/terraform-provider-google/issues/18412
			if strings.HasPrefix(field, "condition.") {
				switch {
				case strings.HasSuffix(resource, "_iam_member"),
					strings.HasSuffix(resource, "_iam_policy"),
					strings.HasSuffix(resource, "_iam_binding"):
					continue
				}
			}
			if fieldDiff.New == nil {
				// Skip deleted fields.
				continue
			}
			if fieldDiff.New.Computed && !fieldDiff.New.Optional {
				// Skip output-only fields.
				continue
			}
			if _, ok := fieldDiff.New.Elem.(*schema.Resource); ok {
				// Skip parent fields.
				continue
			}
			if fieldDiff.Old == nil {
				resourceChanges[field] = &Field{Added: true}
			} else {
				resourceChanges[field] = &Field{Changed: true}
			}
		}
		if len(resourceChanges) > 0 {
			changedFields[resource] = resourceChanges
		}
	}
	return changedFields
}

func getMissingTestsForChanges(changedFields map[string]ResourceChanges, allTests []*reader.Test) (map[string]*MissingTestInfo, error) {
	resourceNamesToTests := make(map[string][]string)
	for _, test := range allTests {
		for _, step := range test.Steps {
			// Only managed resource blocks count towards coverage here.
			// changedFields is derived from the provider's managed resource
			// map, and a data source, list resource or ephemeral resource can
			// share a type label with a managed resource while having a
			// different schema, so testing a field on one says nothing about
			// whether the managed resource's field of that name is tested.
			for resourceName, resourceMap := range step[reader.ResourceBlock] {
				if changedResourceFields, ok := changedFields[resourceName]; ok {
					// This resource type has changed fields.
					resourceNamesToTests[resourceName] = append(resourceNamesToTests[resourceName], test.Name)
					for _, resourceConfig := range resourceMap {
						if err := markCoverage(changedResourceFields, resourceConfig); err != nil {
							return nil, err
						}
					}
				}
			}
		}
	}
	missingTests := make(map[string]*MissingTestInfo)
	for resourceName, fieldCoverage := range changedFields {
		untested := untestedFields(fieldCoverage)
		sort.Strings(untested)
		if len(untested) > 0 {
			missingTests[resourceName] = &MissingTestInfo{
				UntestedFields: untested,
				SuggestedTest:  suggestedTest(resourceName, untested),
				Tests:          resourceNamesToTests[resourceName],
			}
		}
	}
	return missingTests, nil
}

func markCoverage(fieldCoverage ResourceChanges, config reader.Block) error {
	for fieldName, val := range config {
		if reader.IsNullValue(val) {
			continue
		}
		if field, ok := fieldCoverage[fieldName]; ok {
			field.Tested = true
		}
	}
	return nil
}

func untestedFields(fieldCoverage ResourceChanges) []string {
	fields := make([]string, 0)
	for key, field := range fieldCoverage {
		if !field.Tested {
			fields = append(fields, key)
		}
	}
	return fields
}

func suggestedTest(resourceName string, untested []string) string {
	f := hclwrite.NewEmptyFile()
	rootBody := f.Body()
	resourceBlock := rootBody.AppendNewBlock("resource", []string{resourceName, "primary"})
	for _, field := range untested {
		body := resourceBlock.Body()
		path := strings.Split(field, ".")
		for i, step := range path {
			if i < len(path)-1 {
				block := body.FirstMatchingBlock(step, nil)
				if block == nil {
					block = body.AppendNewBlock(step, nil)
				}
				body = block.Body()
			} else {
				body.SetAttributeValue(step, cty.StringVal("VALUE"))
			}
		}
	}
	return strings.ReplaceAll(string(f.Bytes()), `"VALUE"`, "# value needed")
}

// DetectMissingDocs detect new fields that are missing docs given the schema diffs.
// Return a map of resource names to missing doc info.
// It parses the document to see if the field is present within the resource document file,
// and is therefore heavily reliant on the document being written in the expected format.
// Should avoid printing to stdout since the output will be consumed in generate_comment.go.
func DetectMissingDocs(schemaDiff diff.SchemaDiff, repoPath string) (map[string]MissingDocDetails, error) {
	ret := make(map[string]MissingDocDetails)
	for resource, resourceDiff := range schemaDiff {
		fieldsInDoc, docFilePath, err := documentedFields(resource, repoPath, 0)
		if err != nil {
			return nil, err
		}
		var newFields []string
		for field, fieldDiff := range resourceDiff.Fields {
			if !isNewField(fieldDiff) {
				continue
			}
			// Ignore condition fields on IAM resources because the shared IAM schema
			// always includes them whether or not the resource supports IAM conditions,
			// whereas mmv1/templates/terraform/resource_iam.html.markdown.tmpl only
			// documents them when IamConditionsRequestType is set.
			// Longer-term fix tracked at https://github.com/hashicorp/terraform-provider-google/issues/18412
			if isIAMResource(resource) && (field == "condition" || strings.HasPrefix(field, "condition.")) {
				continue
			}
			if !fieldsInDoc[field] {
				newFields = append(newFields, field)
			}
		}
		if len(newFields) > 0 {
			sort.Strings(newFields)
			ret[resource] = MissingDocDetails{
				Name:     resource,
				FilePath: strings.ReplaceAll(docFilePath, repoPath, ""),
				Fields:   newFields,
			}

		}
	}
	return ret, nil
}

// A docReference says that the fields of a resource under Prefix are
// documented in another resource's doc, under DocPrefix.
type docReference struct {
	Prefix    string
	Resource  string
	DocPrefix string
}

// resourceDocReferences lists the resources whose docs refer to other
// resources' docs for some of their fields.
var resourceDocReferences = map[string][]docReference{
	// "In addition to these, all arguments from `google_compute_instance` are supported"
	"google_compute_instance_from_machine_image": {{Resource: "google_compute_instance"}},
	"google_compute_instance_from_template":      {{Resource: "google_compute_instance"}},
	// "See google_container_node_pool for exact schema."
	"google_container_cluster": {{Prefix: "node_pool.", Resource: "google_container_node_pool"}},
	// "See google_container_cluster for exact schema."
	"google_container_node_pool": {{Prefix: "node_config.", Resource: "google_container_cluster", DocPrefix: "node_config."}},
}

// How many hops a chain of doc references can follow before stopping to
// prevent cycles. A depth of 2 is needed because google_container_cluster
// delegates node_pool.* to google_container_node_pool (hop 1), which in turn
// delegates node_config.* back to google_container_cluster (hop 2) to
// populate node_pool.node_config.*.
const maxDocReferenceDepth = 2

// Return the fields documented for a resource, including those documented in
// other resources' docs that its doc refers to, and the path of its doc. A
// resource without a doc has no documented fields.
func documentedFields(resource, repoPath string, depth int) (map[string]bool, string, error) {
	fields := make(map[string]bool)
	docFilePath, err := resourceToDocFile(resource, repoPath)
	if err != nil {
		return fields, docFilePath, nil
	}
	content, err := os.ReadFile(docFilePath)
	if err != nil {
		return nil, docFilePath, fmt.Errorf("failed to read resource doc %s: %w", docFilePath, err)
	}
	parser := documentparser.NewParser()
	if err := parser.Parse(content); err != nil {
		return nil, docFilePath, fmt.Errorf("failed to parse document %s: %w", docFilePath, err)
	}
	fields = listToMap(parser.FlattenFields())
	// for iam resource
	if v, ok := fields["member/members"]; ok {
		fields["member"] = v
		fields["members"] = v
	}
	if refs, ok := resourceDocReferences[resource]; ok && depth < maxDocReferenceDepth {
		for _, ref := range refs {
			refFields, _, err := documentedFields(ref.Resource, repoPath, depth+1)
			if err != nil {
				return nil, docFilePath, err
			}
			for field := range refFields {
				if ref.DocPrefix == "" {
					fields[ref.Prefix+field] = true
				} else if suffix, ok := strings.CutPrefix(field, ref.DocPrefix); ok {
					fields[ref.Prefix+suffix] = true
				}
			}
		}
	}
	return fields, docFilePath, nil
}

// DetectMissingDocsForDatasource detect new fields that are missing docs given the schema diffs.
// Return a map of resource names to missing doc info.
// It only checks whether the data source doc file exists.
// Should avoid printing to stdout since the output will be consumed in generate_comment.go.
func DetectMissingDocsForDatasource(schemaDiff diff.SchemaDiff, repoPath string) (map[string]MissingDocDetails, error) {
	ret := make(map[string]MissingDocDetails)
	for resource, resourceDiff := range schemaDiff {
		docFilePath, err := dataSourceToDocFile(resource, repoPath)
		if err != nil {
			var newFields []string
			for field, fieldDiff := range resourceDiff.Fields {
				if !isNewField(fieldDiff) {
					continue
				}
				newFields = append(newFields, field)
			}
			if len(newFields) > 0 {
				sort.Strings(newFields)
				ret[resource] = MissingDocDetails{
					Name:     resource,
					FilePath: strings.ReplaceAll(docFilePath, repoPath, ""),
					Fields:   newFields,
				}
			}
		}
	}
	return ret, nil
}

func isNewField(fieldDiff diff.FieldDiff) bool {
	return fieldDiff.Old == nil && fieldDiff.New != nil
}

func resourceToDocFile(resource string, repoPath string) (string, error) {
	baseNameOptions := []string{
		strings.TrimPrefix(resource, "google_") + ".html.markdown",
		resource + ".html.markdown",
	}
	suffix := []string{"_iam_policy", "_iam_binding", "_iam_member", "_iam_audit_config"}
	for _, s := range suffix {
		if strings.HasSuffix(resource, s) {
			iamName := strings.TrimSuffix(resource, s) + "_iam"
			baseNameOptions = append(baseNameOptions, iamName+".html.markdown")
			baseNameOptions = append(baseNameOptions, strings.TrimPrefix(iamName, "google_")+".html.markdown")
		}
	}
	for _, baseName := range baseNameOptions {
		fullPath := filepath.Join(repoPath, "website", "docs", "r", baseName)
		_, err := os.ReadFile(fullPath)
		if !os.IsNotExist(err) {
			return fullPath, nil
		}
	}
	return filepath.Join(repoPath, "website", "docs", "r", baseNameOptions[0]), fmt.Errorf("no document files found in %s for resource %q", baseNameOptions, resource)
}

func dataSourceToDocFile(resource string, repoPath string) (string, error) {
	baseNameOptions := []string{
		strings.TrimPrefix(resource, "google_"),
		resource,
	}
	// There are only iam_policy files, no iam_binding, iam_member, iam_audit_config.
	suffix := []string{"_iam_binding", "_iam_member", "_iam_audit_config"}
	for _, s := range suffix {
		if strings.HasSuffix(resource, s) {
			iamName := strings.ReplaceAll(resource, s, "_iam_policy")
			baseNameOptions = append(baseNameOptions, iamName)
			baseNameOptions = append(baseNameOptions, strings.TrimPrefix(iamName, "google_"))
		}
	}
	for _, baseName := range baseNameOptions {
		// some file only has .markdown
		for _, suffix := range []string{".html.markdown", ".markdown"} {
			fullPath := filepath.Join(repoPath, "website", "docs", "d", baseName+suffix)
			_, err := os.ReadFile(fullPath)
			if !os.IsNotExist(err) {
				return fullPath, nil
			}
		}
	}
	return filepath.Join(repoPath, "website", "docs", "d", baseNameOptions[0]+".html.markdown"), fmt.Errorf("no document files found in %s for resource %q", baseNameOptions, resource)
}

func listToMap(items []string) map[string]bool {
	m := make(map[string]bool)
	for _, item := range items {
		m[item] = true
	}
	return m
}
