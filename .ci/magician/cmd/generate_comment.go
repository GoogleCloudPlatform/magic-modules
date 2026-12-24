/*
* Copyright 2023 Google LLC. All Rights Reserved.
*
* Licensed under the Apache License, Version 2.0 (the "License");
* you may not use this file except in compliance with the License.
* You may obtain a copy of the License at
*
*     http://www.apache.org/licenses/LICENSE-2.0
*
* Unless required by applicable law or agreed to in writing, software
* distributed under the License is distributed on an "AS IS" BASIS,
* WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
* See the License for the specific language governing permissions and
* limitations under the License.
 */
package cmd

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"magician/exec"
	"magician/github"
	"magician/provider"
	"magician/source"

	"github.com/GoogleCloudPlatform/magic-modules/tools/issue-labeler/labeler"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	_ "embed"
)

var (
	//go:embed templates/DIFF_COMMENT.md.tmpl
	diffComment string
)

type Diff struct {
	Title        string
	Repo         string
	ShortStat    string
	CommitSHA    string
	OldCommitSHA string
}

type BreakingChange struct {
	Message                string
	DocumentationReference string
}

type MissingTestInfo struct {
	SuggestedTest string
	Tests         []string
}

// ExhaustiveTransitionResult represents coverage for a single SET/MODIFY/UNSET
// transition returned by `diff-processor detect-missing-tests --exhaustive`.
type ExhaustiveTransitionResult struct {
	Status        string `json:"status"`
	CoveredBy     string `json:"coveredBy,omitempty"`
	UnsetMode     string `json:"unsetMode,omitempty"`
	ExemptCode    string `json:"exemptCode,omitempty"`
	MissingDetail string `json:"missingDetail,omitempty"`
}

// IsMissing reports whether the transition is neither covered nor exempt.
func (tr ExhaustiveTransitionResult) IsMissing() bool {
	return tr.Status != "COVERED" && tr.Status != "EXEMPT"
}

// FormatCell formats a transition result for a GitHub Markdown table cell,
// visually distinguishing action needed (MISSING) from covered and exempt.
func (tr ExhaustiveTransitionResult) FormatCell() string {
	switch tr.Status {
	case "COVERED":
		if tr.CoveredBy != "" {
			if tr.UnsetMode != "" {
				return fmt.Sprintf("✅ Covered<br><sub>%s, %s</sub>", tr.CoveredBy, tr.UnsetMode)
			}
			return fmt.Sprintf("✅ Covered<br><sub>%s</sub>", tr.CoveredBy)
		}
		return "✅ Covered"
	case "EXEMPT":
		if tr.ExemptCode != "" {
			return fmt.Sprintf("➖ *Exempt*<br><sub><code>%s</code></sub>", tr.ExemptCode)
		}
		return "➖ *Exempt*"
	default:
		if tr.MissingDetail != "" {
			if tr.CoveredBy != "" {
				return fmt.Sprintf("❌ **MISSING**<br><sub>%s; %s</sub>", tr.MissingDetail, tr.CoveredBy)
			}
			return fmt.Sprintf("❌ **MISSING**<br><sub>%s</sub>", tr.MissingDetail)
		}
		return "❌ **MISSING**"
	}
}

type ExhaustiveFieldStatus struct {
	FieldPath     string                     `json:"fieldPath"`
	IsNestedBlock bool                       `json:"isNestedBlock"`
	Set           ExhaustiveTransitionResult `json:"set"`
	Modify        ExhaustiveTransitionResult `json:"modify"`
	Unset         ExhaustiveTransitionResult `json:"unset"`
}

// Kind returns "NestedBlock" or "Leaf" for the Markdown table Kind column.
func (f *ExhaustiveFieldStatus) Kind() string {
	if f.IsNestedBlock {
		return "NestedBlock"
	}
	return "Leaf"
}

// HasMissing reports whether any transition on the field requires action.
func (f *ExhaustiveFieldStatus) HasMissing() bool {
	return f.Set.IsMissing() || f.Modify.IsMissing() || f.Unset.IsMissing()
}

// StatusIcon returns ❌ if any transition on the field is missing, or ✅ otherwise.
func (f *ExhaustiveFieldStatus) StatusIcon() string {
	if f.HasMissing() {
		return "❌"
	}
	return "✅"
}

// The output of `diff-processor detect-missing-tests --exhaustive`.
type ExhaustiveMissingTestInfo struct {
	Fields             map[string]*ExhaustiveFieldStatus `json:"fields"`
	IncompleteFields   []string                          `json:"incompleteFields"`
	SkippedUpdateSteps []string                          `json:"skippedUpdateSteps,omitempty"`
	SuggestedTestNote  string                            `json:"suggestedTestNote,omitempty"`
}

// The output of `diff-processor detect-unreadable-tests`.
type UnreadableTestsReport struct {
	NewUnreadableTests   map[string]string
	StaleUnreadableTests []string
}

type MissingIdentityInfo struct {
	MissingCRUD       []string `json:"MissingCRUD"`
	MissingImportTest bool     `json:"MissingImportTest"`
}

type MissingDocInfo struct {
	Name     string
	FilePath string
	Fields   []string
}

type MissingDocsSummary struct {
	Resource   []MissingDocInfo
	DataSource []MissingDocInfo
}

type Errors struct {
	Title  string
	Errors []string
}

type diffCommentData struct {
	CommitSHA              string
	Diffs                  []Diff
	BreakingChanges        []BreakingChange
	MissingServiceLabels   []string
	MissingTests           map[string]*MissingTestInfo
	ExhaustiveMissingTests map[string]*ExhaustiveMissingTestInfo
	UnreadableTests        *UnreadableTestsReport
	MissingDocs            *MissingDocsSummary
	MissingIdentity        map[string]*MissingIdentityInfo
	MultipleResources      []string
	Errors                 []Errors
}

// HasIncompleteExhaustiveTests reports whether any evaluated resource has
// incomplete exhaustive lifecycle test coverage.
func (d diffCommentData) HasIncompleteExhaustiveTests() bool {
	for _, info := range d.ExhaustiveMissingTests {
		if info == nil {
			continue
		}
		if len(info.IncompleteFields) > 0 {
			return true
		}
		for _, field := range info.Fields {
			if field != nil && field.HasMissing() {
				return true
			}
		}
	}
	return false
}

type simpleSchemaDiff struct {
	AddedResources, ModifiedResources, RemovedResources []string
}

const allowBreakingChangesLabel = "override-breaking-change"
const allowMissingServiceLabelsLabel = "override-missing-service-labels"
const allowMultipleResourcesLabel = "override-multiple-resources"

// enableMissingServiceLabelsCheck controls whether added resources are checked
// for missing service labels. When disabled, the
// terraform-provider-missing-service-labels status is still posted (always as
// "success") so that it never blocks PRs. Set to true to re-enable the check.
const enableMissingServiceLabelsCheck = false

var gcEnvironmentVariables = [...]string{
	"BUILD_ID",
	"BUILD_STEP",
	"COMMIT_SHA",
	"GOPATH",
	"HOME",
	"PATH",
	"PR_NUMBER",
	"PROJECT_ID",
}

var generateCommentCmd = &cobra.Command{
	Use:   "generate-comment",
	Short: "Run presubmit generate comment",
	Long: `This command processes pull requests and performs various validations and actions based on the PR's metadata and author.

	The following PR details are expected as environment variables:
` + listGCEnvironmentVariables() + `

	The command performs the following steps:
	1. Clone the tpg, tpgb, tfc, and tfoics repos from modular-magician.
	2. Compute the diffs between auto-pr-# and auto-pr-#-old branches.
	3. Run the diff processor to detect breaking changes.
	4. Run the missing test detector to detect missing tests for fields changed.
	5. Report the results in a PR comment.
	6. Run unit tests for the missing test detector.
	`,
	RunE: func(cmd *cobra.Command, args []string) error {
		env := make(map[string]string, len(gcEnvironmentVariables))
		for _, ev := range gcEnvironmentVariables {
			val, ok := os.LookupEnv(ev)
			if !ok {
				return fmt.Errorf("did not provide %s environment variable", ev)
			}
			env[ev] = val
		}

		for _, tokenName := range []string{"GITHUB_TOKEN_DOWNSTREAMS", "GITHUB_TOKEN_MAGIC_MODULES"} {
			val, ok := lookupGithubTokenOrFallback(tokenName)
			if !ok {
				return fmt.Errorf("did not provide %s or GITHUB_TOKEN environment variable", tokenName)
			}
			env[tokenName] = val
		}
		gh := github.NewClient(env["GITHUB_TOKEN_MAGIC_MODULES"])
		rnr, err := exec.NewRunner()
		if err != nil {
			return fmt.Errorf("error creating a runner: %w", err)
		}
		ctlr := source.NewController(filepath.Join("workspace", "go"), "modular-magician", env["GITHUB_TOKEN_DOWNSTREAMS"], rnr)
		prNumber, err := strconv.Atoi(env["PR_NUMBER"])
		if err != nil {
			return fmt.Errorf("error parsing PR_NUMBER: %w", err)
		}
		return execGenerateComment(
			prNumber,
			env["GITHUB_TOKEN_MAGIC_MODULES"],
			env["BUILD_ID"],
			env["BUILD_STEP"],
			env["PROJECT_ID"],
			env["COMMIT_SHA"],
			gh,
			rnr,
			ctlr,
		)
	},
}

func listGCEnvironmentVariables() string {
	var result string
	for i, ev := range gcEnvironmentVariables {
		result += fmt.Sprintf("\t%2d. %s\n", i+1, ev)
	}
	return result
}

func execGenerateComment(prNumber int, ghTokenMagicModules, buildId, buildStep, projectId, commitSha string, gh GithubClient, rnr ExecRunner, ctlr *source.Controller) error {
	errors := map[string][]string{"Other": []string{}}

	// TODO - temporary fix to ensure the label is removed.
	// Once we migrate to the new trigger there is an explicit task
	// for this and this line can be removed.
	gh.RemoveLabel(fmt.Sprint(prNumber), "awaiting-approval")
	// ------------------------------------------------------------

	pullRequest, err := gh.GetPullRequest(strconv.Itoa(prNumber))
	if err != nil {
		fmt.Printf("Error getting pull request: %v\n", err)
		errors["Other"] = append(errors["Other"], "Failed to fetch PR data")
	}

	newBranch := fmt.Sprintf("auto-pr-%d", prNumber)
	oldBranch := fmt.Sprintf("auto-pr-%d-old", prNumber)
	wd := rnr.GetCWD()
	mmLocalPath := filepath.Join(wd, "..", "..")

	tpgRepo := source.Repo{
		Name:    "terraform-provider-google",
		Title:   "`google` provider",
		Path:    filepath.Join(mmLocalPath, "..", "tpg"),
		Version: provider.GA,
	}
	tpgbRepo := source.Repo{
		Name:    "terraform-provider-google-beta",
		Title:   "`google-beta` provider",
		Path:    filepath.Join(mmLocalPath, "..", "tpgb"),
		Version: provider.Beta,
	}
	tgcRepo := source.Repo{
		Name:    "terraform-google-conversion",
		Title:   "`terraform-google-conversion`",
		Path:    filepath.Join(mmLocalPath, "..", "tgc"),
		Version: provider.Beta,
	}
	tfoicsRepo := source.Repo{
		Name:  "docs-examples",
		Title: "Open in Cloud Shell",
		Path:  filepath.Join(mmLocalPath, "..", "tfoics"),
	}

	// Initialize repos
	data := diffCommentData{
		CommitSHA: commitSha,
	}
	var repos []*source.Repo
	var providerRepos []*source.Repo
	commitSHAs := map[string]string{}
	oldCommitSHAs := map[string]string{}
	for _, repo := range []*source.Repo{&tpgRepo, &tpgbRepo, &tgcRepo, &tfoicsRepo} {
		errors[repo.Title] = []string{}
		variablePath := fmt.Sprintf("/workspace/commitSHA_modular-magician_%s.txt", repo.Name)
		oldVariablePath := fmt.Sprintf("/workspace/commitSHA_modular-magician_%s-old.txt", repo.Name)
		commitSHA, err := rnr.ReadFile(variablePath)
		if err != nil {
			errors[repo.Title] = append(errors[repo.Title], "Failed to read commit sha from file")
			continue
		}
		oldCommitSHA, err := rnr.ReadFile(oldVariablePath)
		if err != nil {
			errors[repo.Title] = append(errors[repo.Title], "Failed to read old commit sha from file")
			continue
		}
		if strings.TrimSpace(commitSHA) != "" && strings.TrimSpace(commitSHA) == strings.TrimSpace(oldCommitSHA) {
			fmt.Printf("Skipping clone of %q; new and old commit SHAs match\n", repo.Name)
			continue
		}
		commitSHAs[repo.Name] = commitSHA
		oldCommitSHAs[repo.Name] = oldCommitSHA
		repos = append(repos, repo)
		if repo == &tpgRepo || repo == &tpgbRepo {
			providerRepos = append(providerRepos, repo)
		}
	}
	for _, repo := range repos {
		repo.Branch = newBranch
		repo.Cloned = true
		if err := ctlr.Clone(repo); err != nil {
			fmt.Printf("Failed to clone repo %q at branch %q: %s\n", repo.Name, newBranch, err)
			errors[repo.Title] = append(errors[repo.Title], "Failed to clone repo at new branch")
			repo.Cloned = false
		}
		if err := ctlr.Fetch(repo, oldBranch); err != nil {
			fmt.Printf("Failed to fetch branch %q for repo %q: %s\n", oldBranch, repo.Name, err)
			errors[repo.Title] = append(errors[repo.Title], "Failed to clone repo at old branch")
			repo.Cloned = false
		}
	}

	diffs := []Diff{}
	for _, repo := range repos {
		if !repo.Cloned {
			fmt.Println("Skipping diff; repo failed to clone: ", repo.Name)
			continue
		}
		shortStat, err := ctlr.DiffShortStat(repo, oldBranch, newBranch)
		if err != nil {
			fmt.Println("Failed to compute repo diff --shortstat: ", err)
			errors[repo.Title] = append(errors[repo.Title], "Failed to compute repo diff shortstats")
		}
		if shortStat != "" {
			diffs = append(diffs, Diff{
				Title:        repo.Title,
				Repo:         repo.Name,
				ShortStat:    shortStat,
				CommitSHA:    commitSHAs[repo.Name],
				OldCommitSHA: oldCommitSHAs[repo.Name],
			})
			repo.ChangedFiles, err = ctlr.DiffNameOnly(repo, oldBranch, newBranch)
			if err != nil {
				fmt.Println("Failed to compute repo diff --name-only: ", err)
				errors[repo.Title] = append(errors[repo.Title], "Failed to compute repo changed filenames")
			}
		}
	}
	data.Diffs = diffs

	// The breaking changes are unique across both provider versions
	uniqueAddedResources := map[string]struct{}{}
	uniqueAffectedResources := map[string]struct{}{}
	uniqueBreakingChanges := map[string]BreakingChange{}
	diffProcessorPath := filepath.Join(mmLocalPath, "tools", "diff-processor")
	diffProcessorEnv := map[string]string{
		"OLD_REF": oldBranch,
		"NEW_REF": newBranch,
		// Passthrough vars required for a valid build environment.
		"PATH":   os.Getenv("PATH"),
		"GOPATH": os.Getenv("GOPATH"),
		"HOME":   os.Getenv("HOME"),
	}
	for _, repo := range providerRepos {
		if !repo.Cloned {
			fmt.Println("Skipping diff processor; repo failed to clone: ", repo.Name)
			continue
		}
		if len(repo.ChangedFiles) == 0 {
			fmt.Println("Skipping diff processor; no diff: ", repo.Name)
			continue
		}
		err = buildDiffProcessor(diffProcessorPath, repo.Path, diffProcessorEnv, rnr)
		if err != nil {
			fmt.Println("building diff processor: ", err)
			errors[repo.Title] = append(errors[repo.Title], "The diff processor failed to build. This is usually due to the downstream provider failing to compile.")
			continue
		}

		breakingChanges, err := computeBreakingChanges(diffProcessorPath, rnr)
		if err != nil {
			fmt.Println("computing breaking changes: ", err)
			errors[repo.Title] = append(errors[repo.Title], "The diff processor crashed while computing breaking changes. This is usually due to the downstream provider failing to compile.")
		}
		for _, breakingChange := range breakingChanges {
			uniqueBreakingChanges[breakingChange.Message] = breakingChange
		}

		if repo.Name == "terraform-provider-google-beta" {
			// Run missing test detector (currently only for beta)
			missingTests, err := detectMissingTests(diffProcessorPath, repo.Path, rnr)
			if err != nil {
				fmt.Println("Error running missing test detector: ", err)
				errors[repo.Title] = append(errors[repo.Title], "The missing test detector failed to run.")
			}
			data.MissingTests = missingTests

			exhaustiveMissingTests, err := detectExhaustiveMissingTests(diffProcessorPath, repo.Path, rnr)
			if err != nil {
				fmt.Println("Error running exhaustive missing test detector: ", err)
				errors[repo.Title] = append(errors[repo.Title], "The exhaustive missing test detector failed to run.")
			}
			data.ExhaustiveMissingTests = exhaustiveMissingTests

			unreadableTests, err := detectUnreadableTests(diffProcessorPath, repo.Path, changedServices(repo.ChangedFiles), rnr)
			if err != nil {
				fmt.Println("Error running unreadable test detector: ", err)
				errors[repo.Title] = append(errors[repo.Title], "The unreadable test detector failed to run.")
			}
			data.UnreadableTests = unreadableTests

			missingDocs, err := detectMissingDocs(diffProcessorPath, repo.Path, rnr)
			if err != nil {
				fmt.Println("Error running missing doc detector: ", err)
				errors[repo.Title] = append(errors[repo.Title], "The missing doc detector failed to run.")
			}
			data.MissingDocs = missingDocs

			missingIdentity, err := detectMissingIdentity(diffProcessorPath, repo.Path, rnr)
			if err != nil {
				fmt.Println("Error running missing identity detector: ", err)
				errors[repo.Title] = append(errors[repo.Title], "The missing identity detector failed to run.")
			}
			data.MissingIdentity = missingIdentity

			errStrs := checkDocumentFrontmatter(*repo)
			if len(errStrs) > 0 {
				errors[repo.Title] = append(errors[repo.Title], errStrs...)
			}
		}

		simpleDiff, err := computeAffectedResources(diffProcessorPath, rnr, *repo)
		if err != nil {
			fmt.Println("computing changed resource schemas: ", err)
			errors[repo.Title] = append(errors[repo.Title], "The diff processor crashed while computing changed resource schemas.")
		}
		for _, resource := range simpleDiff.AddedResources {
			uniqueAddedResources[resource] = struct{}{}
			uniqueAffectedResources[resource] = struct{}{}
		}
		for _, resource := range append(simpleDiff.ModifiedResources, simpleDiff.RemovedResources...) {
			uniqueAffectedResources[resource] = struct{}{}
		}
	}
	breakingChangesSlice := slices.Collect(maps.Values(uniqueBreakingChanges))
	sort.Slice(breakingChangesSlice, func(i, j int) bool {
		return breakingChangesSlice[i].Message < breakingChangesSlice[j].Message
	})
	data.BreakingChanges = breakingChangesSlice

	// Check if multiple resources were added.
	multipleResourcesState := "success"
	data.MultipleResources = multipleResources(slices.Collect(maps.Keys(uniqueAddedResources)))
	if len(data.MultipleResources) > 1 {
		multipleResourcesState = "failure"
		for _, label := range pullRequest.Labels {
			if label.Name == allowMultipleResourcesLabel {
				multipleResourcesState = "success"
				break
			}
		}
	}
	targetURL := fmt.Sprintf("https://console.cloud.google.com/cloud-build/builds;region=global/%s;step=%s?project=%s", buildId, buildStep, projectId)
	if err = gh.PostBuildStatus(strconv.Itoa(prNumber), "terraform-provider-multiple-resources", multipleResourcesState, targetURL, commitSha); err != nil {
		fmt.Printf("Error posting terraform-provider-multiple-resources build status for pr %d commit %s: %v\n", prNumber, commitSha, err)
		errors["Other"] = append(errors["Other"], "Failed to update missing-service-labels status check with state: "+multipleResourcesState)
	}

	// Compute affected resources based on changed files
	changedFilesAffectedResources := map[string]struct{}{}
	for _, repo := range providerRepos {
		if !repo.Cloned {
			fmt.Println("Skipping changed file service labels; repo failed to clone: ", repo.Name)
			continue
		}
		for _, path := range repo.ChangedFiles {
			if r := fileToResource(path); r != "" {
				uniqueAffectedResources[r] = struct{}{}
				changedFilesAffectedResources[r] = struct{}{}
			}
		}
	}
	fmt.Printf("affected resources based on changed files: %v\n", slices.Collect(maps.Keys(changedFilesAffectedResources)))

	// Compute service labels based on affected resources
	uniqueServiceLabels := map[string]struct{}{}
	regexpLabels, err := labeler.BuildRegexLabels(labeler.EnrolledTeamsYaml)
	if err != nil {
		fmt.Println("error building regexp labels: ", err)
		errors["Other"] = append(errors["Other"], "Failed to parse service label mapping")
	}
	if len(regexpLabels) > 0 {
		for _, label := range labeler.ComputeLabels(slices.Collect(maps.Keys(uniqueAffectedResources)), regexpLabels) {
			uniqueServiceLabels[label] = struct{}{}
		}
	}

	// Add service labels to PR if it doesn't already have service labels
	if len(uniqueServiceLabels) > 0 {
		// short-circuit if service labels have already been added to the PR
		hasServiceLabels := false
		for _, label := range pullRequest.Labels {
			if strings.HasPrefix(label.Name, "service/") {
				hasServiceLabels = true
			}
		}
		if !hasServiceLabels {
			serviceLabelsSlice := slices.Collect(maps.Keys(uniqueServiceLabels))
			sort.Strings(serviceLabelsSlice)
			if len(serviceLabelsSlice) > 3 {
				// Treat this as a cross-provider change
				serviceLabelsSlice = []string{"service/terraform"}
			}
			if err = gh.AddLabels(strconv.Itoa(prNumber), serviceLabelsSlice); err != nil {
				fmt.Printf("Error posting new service labels %q: %s", serviceLabelsSlice, err)
				errors["Other"] = append(errors["Other"], "Failed to update service labels")
			}
		}
	}

	// Update breaking changes status on PR
	breakingState := "success"
	if len(uniqueBreakingChanges) > 0 {
		breakingState = "failure"
		// If fetching the PR failed, Labels will be empty
		for _, label := range pullRequest.Labels {
			if label.Name == allowBreakingChangesLabel {
				breakingState = "success"
				break
			}
		}
	}
	if err = gh.PostBuildStatus(strconv.Itoa(prNumber), "terraform-provider-breaking-change-test", breakingState, targetURL, commitSha); err != nil {
		fmt.Printf("Error posting terraform-provider-breaking-change-test build status for pr %d commit %s: %v\n", prNumber, commitSha, err)
		errors["Other"] = append(errors["Other"], "Failed to update breaking-change status check with state: "+breakingState)
	}

	// Flag missing service labels for added resources
	missingServiceLabels := []string{}
	if len(regexpLabels) > 0 {
		for resource, _ := range uniqueAddedResources {
			if !enableMissingServiceLabelsCheck {
				break
			}
			found := false
			for _, rl := range regexpLabels {
				if rl.Regexp.MatchString(resource) {
					found = true
					break
				}
			}
			if !found {
				missingServiceLabels = append(missingServiceLabels, resource)
			}
		}
		missingServiceLabelsState := "success"
		if len(missingServiceLabels) > 0 {
			missingServiceLabelsState = "failure"
			for _, label := range pullRequest.Labels {
				if label.Name == allowMissingServiceLabelsLabel {
					missingServiceLabelsState = "success"
					break
				}
			}
		}
		if err = gh.PostBuildStatus(strconv.Itoa(prNumber), "terraform-provider-missing-service-labels", missingServiceLabelsState, targetURL, commitSha); err != nil {
			fmt.Printf("Error posting terraform-provider-missing-service-labels build status for pr %d commit %s: %v\n", prNumber, commitSha, err)
			errors["Other"] = append(errors["Other"], "Failed to update missing-service-labels status check with state: "+missingServiceLabelsState)
		}
	}
	sort.Strings(missingServiceLabels)
	data.MissingServiceLabels = missingServiceLabels

	// Add errors to data as an ordered list
	errorsList := []Errors{}
	for _, repo := range []source.Repo{tpgRepo, tpgbRepo, tgcRepo, tfoicsRepo} {
		if len(errors[repo.Title]) > 0 {
			errorsList = append(errorsList, Errors{
				Title:  repo.Title,
				Errors: errors[repo.Title],
			})
		}
	}
	if len(errors["Other"]) > 0 {
		errorsList = append(errorsList, Errors{
			Title:  "Other",
			Errors: errors["Other"],
		})
	}
	data.Errors = errorsList

	// Post diff comment
	message, err := formatDiffComment(data)
	if err != nil {
		fmt.Printf("Data: %v\n", data)
		return fmt.Errorf("error formatting message: %w", err)
	}
	commentId, err := gh.PostComment(strconv.Itoa(prNumber), message)
	if err != nil {
		fmt.Println("Comment: ", message)
		return fmt.Errorf("error posting comment to PR %d: %w", prNumber, err)
	}

	if err := rnr.WriteFile("/workspace/diff_comment_id.txt", strconv.Itoa(commentId)); err != nil {
		fmt.Printf("Warning: failed to save comment ID to file: %v\n", err)
	}
	return nil
}

// Build the diff processor for tpg or tpgb
func buildDiffProcessor(diffProcessorPath, providerLocalPath string, env map[string]string, rnr ExecRunner) error {
	for _, path := range []string{"old", "new", "bin"} {
		if err := rnr.RemoveAll(filepath.Join(diffProcessorPath, path)); err != nil {
			return err
		}
	}
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return err
	}
	for _, path := range []string{"old", "new"} {
		if err := rnr.Copy(providerLocalPath, filepath.Join(diffProcessorPath, path)); err != nil {
			return err
		}
	}
	if _, err := rnr.Run("make", []string{"build"}, env); err != nil {
		return fmt.Errorf("error running make build in %s: %v", diffProcessorPath, err)
	}
	return rnr.PopDir()
}

func computeBreakingChanges(diffProcessorPath string, rnr ExecRunner) ([]BreakingChange, error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return nil, err
	}
	output, err := rnr.Run("bin/diff-processor", []string{"breaking-changes"}, nil)
	if err != nil {
		return nil, err
	}

	if output == "" {
		return nil, nil
	}

	var changes []BreakingChange
	if err = json.Unmarshal([]byte(output), &changes); err != nil {
		return nil, err
	}
	return changes, rnr.PopDir()
}

func computeAffectedResources(diffProcessorPath string, rnr ExecRunner, repo source.Repo) (simpleSchemaDiff, error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return simpleSchemaDiff{}, err
	}

	output, err := rnr.Run("bin/diff-processor", []string{"schema-diff"}, nil)
	if err != nil {
		return simpleSchemaDiff{}, err
	}

	fmt.Printf("Schema diff for %q: %s\n", repo.Name, output)

	var simpleDiff simpleSchemaDiff
	if err = json.Unmarshal([]byte(output), &simpleDiff); err != nil {
		return simpleSchemaDiff{}, err
	}

	if err = rnr.PopDir(); err != nil {
		return simpleSchemaDiff{}, err
	}
	return simpleDiff, nil
}

// Run the missing test detector and return the results.
// Returns an empty string unless there are missing tests.
// Error will be nil unless an error occurs during setup.
func detectMissingTests(diffProcessorPath, tpgbLocalPath string, rnr ExecRunner) (map[string]*MissingTestInfo, error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return nil, err
	}

	output, err := rnr.Run("bin/diff-processor", []string{"detect-missing-tests", fmt.Sprintf("%s/google-beta/services", tpgbLocalPath)}, nil)
	if err != nil {
		return nil, err
	}

	var missingTests map[string]*MissingTestInfo
	if err = json.Unmarshal([]byte(output), &missingTests); err != nil {
		return nil, err
	}
	return missingTests, rnr.PopDir()
}

// Run the exhaustive missing test detector and return the results.
func detectExhaustiveMissingTests(diffProcessorPath, tpgbLocalPath string, rnr ExecRunner) (results map[string]*ExhaustiveMissingTestInfo, err error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return nil, err
	}
	defer func() {
		if popErr := rnr.PopDir(); popErr != nil && err == nil {
			err = popErr
		}
	}()

	output, err := rnr.Run("bin/diff-processor", []string{"detect-missing-tests", "--exhaustive", "--include-covered", fmt.Sprintf("%s/google-beta/services", tpgbLocalPath)}, nil)
	if err != nil {
		return nil, err
	}

	if err = json.Unmarshal([]byte(output), &results); err != nil {
		return nil, err
	}
	return results, nil
}

// Run the unreadable test detector on the given services and return the
// results: acceptance tests the missing test detector can't read that aren't
// known to be unreadable, and tests known to be unreadable that it can now read.
func detectUnreadableTests(diffProcessorPath, tpgbLocalPath string, services []string, rnr ExecRunner) (*UnreadableTestsReport, error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return nil, err
	}

	args := append([]string{"detect-unreadable-tests", fmt.Sprintf("%s/google-beta/services", tpgbLocalPath)}, services...)
	output, err := rnr.Run("bin/diff-processor", args, nil)
	if err != nil {
		return nil, err
	}

	var unreadableTests *UnreadableTestsReport
	if err = json.Unmarshal([]byte(output), &unreadableTests); err != nil {
		return nil, err
	}
	return unreadableTests, rnr.PopDir()
}

// Run the missing doc detector and return the results.
func detectMissingDocs(diffProcessorPath, tpgbLocalPath string, rnr ExecRunner) (*MissingDocsSummary, error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return nil, err
	}

	output, err := rnr.Run("bin/diff-processor", []string{"detect-missing-docs", tpgbLocalPath}, nil)
	if err != nil {
		return nil, err
	}

	var missingDocs *MissingDocsSummary
	if err = json.Unmarshal([]byte(output), &missingDocs); err != nil {
		return nil, err
	}
	return missingDocs, rnr.PopDir()
}

// Run the missing identity detector and return the results.
func detectMissingIdentity(diffProcessorPath, tpgbLocalPath string, rnr ExecRunner) (map[string]*MissingIdentityInfo, error) {
	if err := rnr.PushDir(diffProcessorPath); err != nil {
		return nil, err
	}

	output, err := rnr.Run("bin/diff-processor", []string{"detect-missing-identity", fmt.Sprintf("%s/google-beta/services", tpgbLocalPath)}, nil)
	if err != nil {
		return nil, err
	}

	var missingIdentity map[string]*MissingIdentityInfo
	if err = json.Unmarshal([]byte(output), &missingIdentity); err != nil {
		return nil, err
	}
	return missingIdentity, rnr.PopDir()
}

func formatDiffComment(data diffCommentData) (string, error) {
	tmpl, err := template.New("DIFF_COMMENT.md.tmpl").Parse(diffComment)
	if err != nil {
		return "", fmt.Errorf("unable to parse template DIFF_COMMENT.md.tmpl: %s", err)
	}
	sb := new(strings.Builder)
	err = tmpl.Execute(sb, data)
	if err != nil {
		return "", err
	}
	return sb.String(), nil
}

// addedMultipleResources returns a sorted slice of resource names that are considered "separate" resources.
// In particular, IAM resources are merged with the parent resource as part of this check.
func multipleResources(resources []string) []string {
	if len(resources) == 0 {
		return nil
	}
	iam := map[string]struct{}{}
	final := map[string]struct{}{}

	for _, r := range resources {
		if k, found := strings.CutSuffix(r, "_iam_member"); found {
			iam[k] = struct{}{}
		} else if k, found := strings.CutSuffix(r, "_iam_binding"); found {
			iam[k] = struct{}{}
		} else if k, found := strings.CutSuffix(r, "_iam_policy"); found {
			iam[k] = struct{}{}
		} else {
			final[k] = struct{}{}
		}
	}

	for r, _ := range iam {
		if _, ok := final[r]; !ok {
			final[r+"_iam_*"] = struct{}{}
		}
	}

	ret := slices.Sorted(maps.Keys(final))
	return ret
}

var resourceFileRegexp = regexp.MustCompile(`^.*/services/[^/]+/(?:data_source_|resource_|iam_)(.*?)(?:_test|_sweeper|_iam_test|_generated_test|_internal_test)?.go`)
var resourceDocsRegexp = regexp.MustCompile(`^.*website/docs/(?:r|d)/(.*).html.markdown`)

func fileToResource(path string) string {
	var submatches []string
	if strings.HasSuffix(path, ".go") {
		submatches = resourceFileRegexp.FindStringSubmatch(path)
	} else if strings.HasSuffix(path, ".html.markdown") {
		submatches = resourceDocsRegexp.FindStringSubmatch(path)
	}

	if len(submatches) == 0 {
		return ""
	}

	// The regexes will each return the resource name as the first
	// submatch, stripping any prefixes or suffixes.
	resource := submatches[1]

	if !strings.HasPrefix(resource, "google_") {
		resource = "google_" + resource
	}
	return resource
}

// Return the sorted names of the beta provider services containing changed files.
func changedServices(changedFiles []string) []string {
	services := map[string]struct{}{}
	for _, path := range changedFiles {
		if rest, ok := strings.CutPrefix(path, "google-beta/services/"); ok {
			if service, _, ok := strings.Cut(rest, "/"); ok {
				services[service] = struct{}{}
			}
		}
	}
	return slices.Sorted(maps.Keys(services))
}

func pathChanged(path string, changedFiles []string) bool {
	for _, f := range changedFiles {
		if strings.HasPrefix(f, path) {
			return true
		}
	}
	return false
}

func init() {
	rootCmd.AddCommand(generateCommentCmd)
}

// checkDocumentFrontmatter checks changed markdown files' frontmatter
// structure in the repo and returns error strings when applicable.
func checkDocumentFrontmatter(repo source.Repo) []string {
	var errs []string
	for _, f := range repo.ChangedFiles {
		if !strings.HasPrefix(f, "website/docs/r/") && !strings.HasPrefix(f, "website/docs/d/") {
			continue
		}
		if !strings.HasSuffix(f, ".markdown") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(repo.Path, f))
		if err != nil {
			errs = append(errs, "Error reading file "+f)
			continue
		}

		fm, ok := extractFrontmatter(string(src))
		if !ok {
			errs = append(errs, fmt.Sprintf("No frontmatter found in file %s. This is usually due to an incorrect structure in the frontmatter.", f))
			continue
		}

		var metadata struct {
			Subcategory string
		}
		if err := yaml.Unmarshal([]byte(fm), &metadata); err != nil {
			errs = append(errs, fmt.Sprintf("Failed to decode frontmatter in file %s. This is usually due to an incorrect structure in the frontmatter.", f))
		}
	}
	return errs
}

func extractFrontmatter(content string) (string, bool) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	trimmed := strings.TrimLeft(normalized, "\n")
	lines := strings.Split(trimmed, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return "", false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t") == "---" {
			return strings.Join(lines[1:i], "\n"), true
		}
	}
	return "", false
}
