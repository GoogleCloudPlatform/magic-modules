package mmv1lint

import "strings"

// ChangedFile holds the before and after contents of a modified or added file.
// Before is nil for newly added or untracked files.
type ChangedFile struct {
	Path   string
	Before []byte
	After  []byte
}

// Finding represents a single lint violation.
type Finding struct {
	Rule    string
	File    string
	LineNum int // 1-based line number in After (0 if unknown)
	Line    string
	Message string
}

// Rule defines an independent lint check and the git pathspecs it inspects.
type Rule struct {
	Name      string
	Pathspecs []string
	Check     func(files []ChangedFile) ([]Finding, error)
}

// allRules lists every enabled mmv1-lint rule.
var allRules = []Rule{
	unspecifiedEnumRule,
	unjustifiedSkipYAMLRule,
	yamlAnchorRule,
	exactVersionBetaRule,
	redundantBehaviorPrefixRule,
	emptyObjectRule,
	protobufDurationRule,
	unguardedBetaTestRule,
	timeSleepInTestRule,
	goDurationParseRule,
	unjustifiedSkipGoRule,
	defaultLoggingMutationRule,
	testFuncNamingRule,
	directResourceTestRule,
	fragmentPackageDeclRule,
	duplicateConstantFuncRule,
}

// Pathspecs returns the deduplicated git pathspecs required by all registered rules.
func Pathspecs() []string {
	return collectPathspecs(allRules)
}

func collectPathspecs(rules []Rule) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, r := range rules {
		for _, p := range r.Pathspecs {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// CheckFiles runs all registered lint rules against the given changed files.
func CheckFiles(files []ChangedFile) ([]Finding, error) {
	return runRules(allRules, files)
}

func runRules(rules []Rule, files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, rule := range rules {
		ruleFindings, err := rule.Check(files)
		if err != nil {
			return nil, err
		}
		findings = append(findings, ruleFindings...)
	}
	return findings, nil
}

// filterAddedItems returns items in after that exceed the pre-existing count
// for their key in before. When a key has both pre-existing and newly added
// items, items on unchanged lines are matched to before first so findings land
// on the newly added lines rather than pre-existing ones.
func filterAddedItems[T any, K comparable](
	before, after []T,
	beforeSrc, afterSrc []byte,
	keyFn func(T) K,
	lineFn func(T) int,
) []T {
	if len(before) == 0 {
		return after
	}
	beforeCounts := make(map[K]int, len(before))
	for _, item := range before {
		beforeCounts[keyFn(item)]++
	}
	afterCounts := make(map[K]int, len(after))
	needsLineMatch := false
	for _, item := range after {
		k := keyFn(item)
		afterCounts[k]++
		if beforeCounts[k] > 0 && afterCounts[k] > beforeCounts[k] {
			needsLineMatch = true
		}
	}

	skipped := make([]bool, len(after))
	if needsLineMatch {
		unchanged := unchangedAfterLines(beforeSrc, afterSrc)
		for i, item := range after {
			k := keyFn(item)
			if unchanged[lineFn(item)] && beforeCounts[k] > 0 {
				beforeCounts[k]--
				skipped[i] = true
			}
		}
	}

	var added []T
	for i, item := range after {
		if skipped[i] {
			continue
		}
		k := keyFn(item)
		if beforeCounts[k] > 0 {
			beforeCounts[k]--
			continue
		}
		added = append(added, item)
	}
	return added
}

// unchangedAfterLines returns 1-based line numbers in after that align to an
// identical trimmed line in before via LCS (after stripping common prefix/suffix).
func unchangedAfterLines(before, after []byte) map[int]bool {
	bLines := trimmedLines(before)
	aLines := trimmedLines(after)
	unchanged := make(map[int]bool, len(aLines))

	pre := 0
	for pre < len(bLines) && pre < len(aLines) && bLines[pre] == aLines[pre] {
		unchanged[pre+1] = true
		pre++
	}
	bEnd, aEnd := len(bLines), len(aLines)
	for bEnd > pre && aEnd > pre && bLines[bEnd-1] == aLines[aEnd-1] {
		unchanged[aEnd] = true
		bEnd--
		aEnd--
	}

	bMid, aMid := bLines[pre:bEnd], aLines[pre:aEnd]
	if len(bMid) == 0 || len(aMid) == 0 || len(aMid) > 4_000_000/len(bMid) {
		return unchanged
	}

	cols := len(aMid) + 1
	dp := make([]int, (len(bMid)+1)*cols)
	for i := len(bMid) - 1; i >= 0; i-- {
		for j := len(aMid) - 1; j >= 0; j-- {
			if bMid[i] == aMid[j] {
				dp[i*cols+j] = dp[(i+1)*cols+j+1] + 1
			} else {
				dp[i*cols+j] = max(dp[(i+1)*cols+j], dp[i*cols+j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(bMid) && j < len(aMid); {
		if bMid[i] == aMid[j] {
			unchanged[pre+j+1] = true
			i++
			j++
		} else if dp[(i+1)*cols+j] >= dp[i*cols+j+1] {
			i++
		} else {
			j++
		}
	}
	return unchanged
}

func trimmedLines(src []byte) []string {
	lines := strings.Split(string(src), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return lines
}
