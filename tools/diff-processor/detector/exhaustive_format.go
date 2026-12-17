package detector

import (
	"fmt"
	"sort"
	"strings"
)

func formatTransitionCell(tr TransitionResult) string {
	switch tr.Status {
	case StatusCovered:
		if tr.CoveredBy != "" {
			if tr.UnsetMode != "" {
				return fmt.Sprintf("COVERED (%s, %s)", tr.CoveredBy, tr.UnsetMode)
			}
			return fmt.Sprintf("COVERED (%s)", tr.CoveredBy)
		}
		return "COVERED"
	case StatusExempt:
		if tr.ExemptCode != "" {
			return fmt.Sprintf("EXEMPT (%s)", tr.ExemptCode)
		}
		return "EXEMPT"
	default:
		if tr.MissingDetail != "" {
			if tr.CoveredBy != "" {
				return fmt.Sprintf("MISSING (%s; %s)", tr.MissingDetail, tr.CoveredBy)
			}
			return fmt.Sprintf("MISSING (%s)", tr.MissingDetail)
		}
		return "MISSING"
	}
}

func formatMissingTransition(t TransitionType, tr TransitionResult) string {
	if tr.MissingDetail != "" {
		return fmt.Sprintf("%s (%s)", t, tr.MissingDetail)
	}
	return string(t)
}

func buildSuggestedTestNote(
	resourceName string,
	fields map[string]*ExhaustiveFieldStatus,
	incompleteFields []string,
	skippedUpdateSteps []string,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Resource %q has %d field(s) with incomplete exhaustive lifecycle test coverage:\n", resourceName, len(incompleteFields))
	for _, fp := range incompleteFields {
		st := fields[fp]
		var missing []string
		if st.Set.Status == StatusMissing {
			missing = append(missing, formatMissingTransition(TransitionSet, st.Set))
		}
		if st.Modify.Status == StatusMissing {
			missing = append(missing, formatMissingTransition(TransitionModify, st.Modify))
		}
		if st.Unset.Status == StatusMissing {
			missing = append(missing, formatMissingTransition(TransitionUnset, st.Unset))
		}
		fmt.Fprintf(&b, "- %s: missing %s\n", fp, strings.Join(missing, ", "))
	}
	if len(skippedUpdateSteps) > 0 {
		fmt.Fprintf(&b, "Skipped step transition(s) without an in-place update plancheck: %s\n", strings.Join(skippedUpdateSteps, "; "))
	}
	return b.String()
}

// FormatExhaustiveMarkdown renders a human-readable Markdown table summarizing
// SET, MODIFY, and UNSET coverage and exemptions per resource and field path.
func FormatExhaustiveMarkdown(results map[string]*ExhaustiveMissingTestInfo) string {
	if len(results) == 0 {
		return "All target fields have exhaustive lifecycle test coverage.\n"
	}

	resourceNames := make([]string, 0, len(results))
	for r := range results {
		resourceNames = append(resourceNames, r)
	}
	sort.Strings(resourceNames)

	var b strings.Builder
	for i, resourceName := range resourceNames {
		if i > 0 {
			b.WriteString("\n")
		}
		info := results[resourceName]
		fmt.Fprintf(&b, "### `%s`\n\n", resourceName)
		b.WriteString("| Field Path | Kind | SET | MODIFY | UNSET |\n")
		b.WriteString("| :--- | :--- | :--- | :--- | :--- |\n")

		for _, fp := range sortedFieldPaths(info.Fields) {
			st := info.Fields[fp]
			kind := "Leaf"
			if st.IsNestedBlock {
				kind = "NestedBlock"
			}
			fmt.Fprintf(
				&b,
				"| `%s` | %s | %s | %s | %s |\n",
				fp,
				kind,
				formatTransitionCell(st.Set),
				formatTransitionCell(st.Modify),
				formatTransitionCell(st.Unset),
			)
		}
		if len(info.SkippedUpdateSteps) > 0 {
			b.WriteString("\n> **Note:** Skipped step transition(s) without an in-place update plancheck (`plancheck.ResourceActionUpdate` required):\n")
			for _, step := range info.SkippedUpdateSteps {
				fmt.Fprintf(&b, "> - `%s`\n", step)
			}
		}
	}
	return b.String()
}
