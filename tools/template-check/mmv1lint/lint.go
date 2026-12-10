package mmv1lint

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
	unguardedBetaTestRule,
	timeSleepInTestRule,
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
