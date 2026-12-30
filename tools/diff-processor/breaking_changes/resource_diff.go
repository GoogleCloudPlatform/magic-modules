package breaking_changes

import (
	"fmt"
	"sort"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceDiffRule is a rule that operates on an entire ResourceDiff
type ResourceDiffRule struct {
	Identifier string
	Messages   func(resource string, resourceDiff diff.ResourceDiff) []string
}

// ResourceDiffRules is a list of all ResourceDiff rules
var ResourceDiffRules = []ResourceDiffRule{RemovingAField, AddingExactlyOneOf, AddingConflictsWith}

var RemovingAField = ResourceDiffRule{
	Identifier: "resource-schema-field-removal-or-rename",
	Messages:   RemovingAFieldMessages,
}

// TODO: Make field removal a FieldDiffRule b/300124253
func RemovingAFieldMessages(resource string, resourceDiff diff.ResourceDiff) []string {
	fieldsRemoved := []string{}
	for field, fieldDiff := range resourceDiff.Fields {
		if fieldDiff.Old != nil && fieldDiff.New == nil {
			// SDKv2's CoreConfigSchema() implicitly adds a top-level "id" attribute
			// (TypeString, Optional+Computed) whenever a resource omits it from
			// Schema, so removing an explicit top-level "id" entry does not remove
			// the attribute from the Terraform schema.
			if field == "id" {
				continue
			}
			fieldsRemoved = append(fieldsRemoved, field)
		}
	}

	tmpl := "Field `%s` within resource `%s` was either removed or renamed"
	var messages []string
	for _, field := range fieldsRemoved {
		messages = append(messages, fmt.Sprintf(tmpl, field, resource))
	}
	return messages
}

var AddingExactlyOneOf = ResourceDiffRule{
	Identifier: "resource-schema-field-addition-of-exactly-one-of",
	Messages:   AddingExactlyOneOfMessages,
}

func AddingExactlyOneOfMessages(resource string, resourceDiff diff.ResourceDiff) []string {
	messages := []string{}

	for newKey, newSet := range resourceDiff.FieldSets.New.ExactlyOneOf {
		if _, ok := resourceDiff.FieldSets.Old.ExactlyOneOf[newKey]; ok {
			continue // Unchanged EOO.
		}

		// Determine the type of change.
		isSimpleModification := false
		var simpleAddedFields diff.FieldSet

		for _, oldSet := range resourceDiff.FieldSets.Old.ExactlyOneOf {
			if oldSet.IsSubsetOf(newSet) {
				isSimpleModification = true
				simpleAddedFields = newSet.Difference(oldSet)
				break
			}
		}

		if isSimpleModification {
			// Simple modification: only added fields to an existing EOO.
			// Only added *existing* optional fields are breaking.
			for field := range simpleAddedFields {
				if !isNewField(field, resourceDiff) && !isExistingFieldRequired(field, resourceDiff) {
					messages = append(messages, fmt.Sprintf("Field `%s` within resource `%s` was added to exactly one of", field, resource))
				}
			}
		} else if isComplexModification(newSet, resourceDiff) {
			// Complex modification: e.g., add and remove.
			// Any existing, optional field in the new set is breaking. New fields are not.
			for field := range newSet {
				if !isNewField(field, resourceDiff) && !isExistingFieldRequired(field, resourceDiff) {
					messages = append(messages, fmt.Sprintf("Field `%s` within resource `%s` was added to exactly one of", field, resource))
				}
			}
		} else {
			// Brand new EOO.
			// Not breaking if it relaxes a previously required field.
			isRelaxingRequired := false
			for field := range newSet {
				if isExistingFieldRequired(field, resourceDiff) {
					isRelaxingRequired = true
					break
				}
			}
			if isRelaxingRequired {
				continue
			}

			// Not breaking if all fields are in a new optional ancestor.
			isContained := true
			if len(newSet) == 0 {
				isContained = false
			}
			for field := range newSet {
				if !isContainedInNewOptionalAncestor(field, resourceDiff) {
					isContained = false
					break
				}
			}
			if isContained {
				continue
			}

			// Otherwise, all fields are breaking.
			for field := range newSet {
				messages = append(messages, fmt.Sprintf("Field `%s` within resource `%s` was added to exactly one of", field, resource))
			}
		}
	}
	return messages
}

func isComplexModification(newSet diff.FieldSet, resourceDiff diff.ResourceDiff) bool {
	for _, oldSet := range resourceDiff.FieldSets.Old.ExactlyOneOf {
		if len(newSet.Intersection(oldSet)) > 0 {
			return true
		}
	}
	return false
}

func isNewField(field string, diff diff.ResourceDiff) bool {
	fieldDiff, ok := diff.Fields[field]
	return !ok || fieldDiff.Old == nil
}

func isExistingFieldRequired(field string, diff diff.ResourceDiff) bool {
	fieldDiff, ok := diff.Fields[field]
	return ok && fieldDiff.Old != nil && fieldDiff.Old.Required
}

func isContainedInNewOptionalAncestor(field string, diff diff.ResourceDiff) bool {
	parts := strings.Split(field, ".")
	if len(parts) < 2 {
		return false
	}
	for i := len(parts) - 1; i >= 1; i-- {
		ancestorName := strings.Join(parts[:i], ".")
		ancestorDiff, ok := diff.Fields[ancestorName]
		if !ok {
			continue
		}

		isAncestorNew := ancestorDiff.Old == nil && ancestorDiff.New != nil
		isAncestorOptional := ancestorDiff.New != nil && ancestorDiff.New.Optional
		if isAncestorNew && isAncestorOptional {
			return true
		}
	}
	return false
}

var AddingConflictsWith = ResourceDiffRule{
	Identifier: "resource-schema-field-addition-of-conflicts-with",
	Messages:   AddingConflictsWithMessages,
}

type fieldPair struct {
	a string
	b string
}

func canonicalFieldPair(f1, f2 string) fieldPair {
	if f1 < f2 {
		return fieldPair{a: f1, b: f2}
	}
	return fieldPair{a: f2, b: f1}
}

func oldFieldSchema(field string, resourceDiff diff.ResourceDiff) *schema.Schema {
	if s, ok := resourceDiff.FlattenedSchema.Old[field]; ok {
		return s
	}
	if fd, ok := resourceDiff.Fields[field]; ok {
		return fd.Old
	}
	return nil
}

func isConfigurableInOld(field string, resourceDiff diff.ResourceDiff) bool {
	s := oldFieldSchema(field, resourceDiff)
	if s == nil || (!s.Optional && !s.Required) {
		return false
	}
	return !resourceDiff.HasOldComputedOnlyAncestor(field)
}

func hasConflict(s *schema.Schema, target string) bool {
	if s == nil {
		return false
	}
	for _, rawOther := range s.ConflictsWith {
		if strings.ReplaceAll(rawOther, ".0", "") == target {
			return true
		}
	}
	return false
}

func AddingConflictsWithMessages(resource string, resourceDiff diff.ResourceDiff) []string {
	violatingPairs := make(map[fieldPair]struct{})

	for field, fd := range resourceDiff.Fields {
		if fd.New == nil || len(fd.New.ConflictsWith) == 0 {
			continue
		}
		if !isConfigurableInOld(field, resourceDiff) {
			continue
		}
		for _, rawOther := range fd.New.ConflictsWith {
			other := strings.ReplaceAll(rawOther, ".0", "")
			if other == "" || other == field {
				continue
			}
			if !isConfigurableInOld(other, resourceDiff) {
				continue
			}
			if hasConflict(oldFieldSchema(field, resourceDiff), other) || hasConflict(oldFieldSchema(other, resourceDiff), field) {
				continue
			}
			violatingPairs[canonicalFieldPair(field, other)] = struct{}{}
		}
	}

	if len(violatingPairs) == 0 {
		return nil
	}

	pairs := make([]fieldPair, 0, len(violatingPairs))
	for pair := range violatingPairs {
		pairs = append(pairs, pair)
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].a != pairs[j].a {
			return pairs[i].a < pairs[j].a
		}
		return pairs[i].b < pairs[j].b
	})

	messages := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		messages = append(messages, fmt.Sprintf("Fields `%s` and `%s` within resource `%s` now conflict with each other", pair.a, pair.b, resource))
	}
	return messages
}
