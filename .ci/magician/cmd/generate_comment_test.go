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
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"magician/source"

	"github.com/stretchr/testify/assert"
)

func TestExecGenerateComment(t *testing.T) {
	mr := NewMockRunner()
	gh := &mockGithub{
		calledMethods: make(map[string][][]any),
	}
	ctlr := source.NewController("/mock/dir/go", "modular-magician", "*******", mr)
	diffProcessorEnv := map[string]string{
		"NEW_REF": "auto-pr-123456",
		"OLD_REF": "auto-pr-123456-old",
		"PATH":    os.Getenv("PATH"),
		"GOPATH":  os.Getenv("GOPATH"),
		"HOME":    os.Getenv("HOME"),
	}
	for _, repo := range []string{
		"terraform-provider-google",
		"terraform-provider-google-beta",
		"terraform-google-conversion",
		"docs-examples",
	} {
		variablePathOld := fmt.Sprintf("/workspace/commitSHA_modular-magician_%s-old.txt", repo)
		variablePath := fmt.Sprintf("/workspace/commitSHA_modular-magician_%s.txt", repo)
		err := mr.WriteFile(variablePathOld, "1a2a3a4a")
		if err != nil {
			t.Errorf("Error writing file: %s", err)
		}
		err = mr.WriteFile(variablePath, "1a2a3a4b")
		if err != nil {
			t.Errorf("Error writing file: %s", err)
		}
	}
	execGenerateComment(
		123456,
		"*******",
		"build1",
		"17",
		"project1",
		"sha1",
		gh,
		mr,
		ctlr,
	)

	for method, expectedCalls := range map[string][]ParameterList{
		"Copy": {
			{"/mock/dir/tpg", "/mock/dir/magic-modules/tools/diff-processor/old"},
			{"/mock/dir/tpg", "/mock/dir/magic-modules/tools/diff-processor/new"},
			{"/mock/dir/tpgb", "/mock/dir/magic-modules/tools/diff-processor/old"},
			{"/mock/dir/tpgb", "/mock/dir/magic-modules/tools/diff-processor/new"},
		},
		"RemoveAll": {
			{"/mock/dir/magic-modules/tools/diff-processor/old"},
			{"/mock/dir/magic-modules/tools/diff-processor/new"},
			{"/mock/dir/magic-modules/tools/diff-processor/bin"},
			{"/mock/dir/magic-modules/tools/diff-processor/old"},
			{"/mock/dir/magic-modules/tools/diff-processor/new"},
			{"/mock/dir/magic-modules/tools/diff-processor/bin"},
		},
		"Run": {
			{"/mock/dir/magic-modules/.ci/magician", "git", []string{"clone", "-b", "auto-pr-123456", "https://modular-magician:*******@github.com/modular-magician/terraform-provider-google", "/mock/dir/tpg"}, map[string]string(nil)},
			{"/mock/dir/tpg", "git", []string{"fetch", "origin", "auto-pr-123456-old"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/.ci/magician", "git", []string{"clone", "-b", "auto-pr-123456", "https://modular-magician:*******@github.com/modular-magician/terraform-provider-google-beta", "/mock/dir/tpgb"}, map[string]string(nil)},
			{"/mock/dir/tpgb", "git", []string{"fetch", "origin", "auto-pr-123456-old"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/.ci/magician", "git", []string{"clone", "-b", "auto-pr-123456", "https://modular-magician:*******@github.com/modular-magician/terraform-google-conversion", "/mock/dir/tgc"}, map[string]string(nil)},
			{"/mock/dir/tgc", "git", []string{"fetch", "origin", "auto-pr-123456-old"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/.ci/magician", "git", []string{"clone", "-b", "auto-pr-123456", "https://modular-magician:*******@github.com/modular-magician/docs-examples", "/mock/dir/tfoics"}, map[string]string(nil)},
			{"/mock/dir/tfoics", "git", []string{"fetch", "origin", "auto-pr-123456-old"}, map[string]string(nil)},
			{"/mock/dir/tpg", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--shortstat"}, map[string]string(nil)},
			{"/mock/dir/tpg", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--name-only"}, map[string]string(nil)},
			{"/mock/dir/tpgb", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--shortstat"}, map[string]string(nil)},
			{"/mock/dir/tpgb", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--name-only"}, map[string]string(nil)},
			{"/mock/dir/tgc", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--shortstat"}, map[string]string(nil)},
			{"/mock/dir/tgc", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--name-only"}, map[string]string(nil)},
			{"/mock/dir/tfoics", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--shortstat"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "make", []string{"build"}, diffProcessorEnv},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"breaking-changes"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"schema-diff"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "make", []string{"build"}, diffProcessorEnv},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"breaking-changes"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-tests", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-tests", "--exhaustive", "--include-covered", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-unreadable-tests", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-docs", "/mock/dir/tpgb"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-identity", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"schema-diff"}, map[string]string(nil)},
		},
	} {
		if actualCalls, ok := mr.Calls(method); !ok {
			t.Fatalf("Found no calls for %s", method)
		} else if len(actualCalls) != len(expectedCalls) {
			t.Fatalf("Unexpected number of calls for %s, got %d, expected %d", method, len(actualCalls), len(expectedCalls))
		} else {
			for i, actualParams := range actualCalls {
				if expectedParams := expectedCalls[i]; !reflect.DeepEqual(actualParams, expectedParams) {
					t.Fatalf("Wrong params for call %d to %s, got %v, expected %v", i, method, actualParams, expectedParams)
				}
			}
		}
	}

	for method, expectedCalls := range map[string][][]any{
		"PostBuildStatus": {
			{"123456", "terraform-provider-multiple-resources", "success", "https://console.cloud.google.com/cloud-build/builds;region=global/build1;step=17?project=project1", "sha1"},
			{"123456", "terraform-provider-breaking-change-test", "success", "https://console.cloud.google.com/cloud-build/builds;region=global/build1;step=17?project=project1", "sha1"},
			{"123456", "terraform-provider-missing-service-labels", "success", "https://console.cloud.google.com/cloud-build/builds;region=global/build1;step=17?project=project1", "sha1"},
		},
		"PostComment": {{"123456", "Hi there, I'm the Modular magician. I've detected the following information about your changes for commit sha1:\n\n## Diff report\n\nYour PR generated the following diffs in downstream repositories:\n\n| Repository | Diff Link | Changes |\n| :--- | :--- | :--- |\n| `google` provider | [View Diff](https://github.com/modular-magician/terraform-provider-google/compare/1a2a3a4a..1a2a3a4b) |  2 files changed, 40 insertions(+) |\n| `google-beta` provider | [View Diff](https://github.com/modular-magician/terraform-provider-google-beta/compare/1a2a3a4a..1a2a3a4b) |  2 files changed, 40 insertions(+) |\n| `terraform-google-conversion` | [View Diff](https://github.com/modular-magician/terraform-google-conversion/compare/1a2a3a4a..1a2a3a4b) |  1 file changed, 10 insertions(+) |\n\n\n\n## Missing test report\nYour PR includes resource fields which are not covered by any test.\n\nResource: `google_folder_access_approval_settings` (3 total tests)\nPlease add an acceptance test which includes these fields. The test should include the following:\n\n```hcl\nresource \"google_folder_access_approval_settings\" \"primary\" {\n  uncovered_field = # value needed\n}\n\n```\n\n\n"}},
		"AddLabels":   {{"123456", []string{"service/alloydb"}}},
	} {
		if actualCalls, ok := gh.calledMethods[method]; !ok {
			t.Fatalf("Found no calls for %s", method)
		} else if len(actualCalls) != len(expectedCalls) {
			t.Fatalf("Unexpected number of calls for %s, got %d, expected %d", method, len(actualCalls), len(expectedCalls))
		} else {
			for i, actualParams := range actualCalls {
				if expectedParams := expectedCalls[i]; !reflect.DeepEqual(actualParams, expectedParams) {
					t.Fatalf("Wrong params for call %d to %s, got %v, expected %v", i, method, actualParams, expectedParams)
				}
			}
		}
	}
}

func TestExecGenerateComment_SkipUnchangedRepos(t *testing.T) {
	t.Run("all repos unchanged skips all clones", func(t *testing.T) {
		mr := NewMockRunner()
		gh := &mockGithub{
			calledMethods: make(map[string][][]any),
		}
		ctlr := source.NewController("/mock/dir/go", "modular-magician", "*******", mr)
		for _, repo := range []string{
			"terraform-provider-google",
			"terraform-provider-google-beta",
			"terraform-google-conversion",
			"docs-examples",
		} {
			variablePathOld := fmt.Sprintf("/workspace/commitSHA_modular-magician_%s-old.txt", repo)
			variablePath := fmt.Sprintf("/workspace/commitSHA_modular-magician_%s.txt", repo)
			if err := mr.WriteFile(variablePathOld, "1a2a3a4a\n"); err != nil {
				t.Fatalf("Error writing file: %s", err)
			}
			if err := mr.WriteFile(variablePath, "1a2a3a4a"); err != nil {
				t.Fatalf("Error writing file: %s", err)
			}
		}

		err := execGenerateComment(
			123456,
			"*******",
			"build1",
			"17",
			"project1",
			"sha1",
			gh,
			mr,
			ctlr,
		)
		assert.NoError(t, err)

		for _, method := range []string{"Run", "Copy", "RemoveAll"} {
			if actualCalls, ok := mr.Calls(method); ok {
				t.Fatalf("Expected no calls for %s when all SHAs match, got %v", method, actualCalls)
			}
		}

		for method, expectedCalls := range map[string][][]any{
			"PostBuildStatus": {
				{"123456", "terraform-provider-multiple-resources", "success", "https://console.cloud.google.com/cloud-build/builds;region=global/build1;step=17?project=project1", "sha1"},
				{"123456", "terraform-provider-breaking-change-test", "success", "https://console.cloud.google.com/cloud-build/builds;region=global/build1;step=17?project=project1", "sha1"},
				{"123456", "terraform-provider-missing-service-labels", "success", "https://console.cloud.google.com/cloud-build/builds;region=global/build1;step=17?project=project1", "sha1"},
			},
			"PostComment": {{"123456", "Hi there, I'm the Modular magician. I've detected the following information about your changes for commit sha1:\n\n## Diff report\n\nYour PR hasn't generated any diffs, but I'll let you know if a future commit does.\n\n\n\n\n"}},
		} {
			if actualCalls, ok := gh.calledMethods[method]; !ok {
				t.Fatalf("Found no calls for %s", method)
			} else if !reflect.DeepEqual(actualCalls, expectedCalls) {
				t.Fatalf("Wrong calls for %s, got %v, expected %v", method, actualCalls, expectedCalls)
			}
		}
	})

	t.Run("only changed repos are cloned", func(t *testing.T) {
		mr := NewMockRunner()
		gh := &mockGithub{
			calledMethods: make(map[string][][]any),
		}
		ctlr := source.NewController("/mock/dir/go", "modular-magician", "*******", mr)
		diffProcessorEnv := map[string]string{
			"NEW_REF": "auto-pr-123456",
			"OLD_REF": "auto-pr-123456-old",
			"PATH":    os.Getenv("PATH"),
			"GOPATH":  os.Getenv("GOPATH"),
			"HOME":    os.Getenv("HOME"),
		}
		for _, repo := range []string{
			"terraform-provider-google",
			"terraform-google-conversion",
			"docs-examples",
		} {
			if err := mr.WriteFile(fmt.Sprintf("/workspace/commitSHA_modular-magician_%s-old.txt", repo), "1a2a3a4a"); err != nil {
				t.Fatalf("Error writing file: %s", err)
			}
			if err := mr.WriteFile(fmt.Sprintf("/workspace/commitSHA_modular-magician_%s.txt", repo), "1a2a3a4a"); err != nil {
				t.Fatalf("Error writing file: %s", err)
			}
		}
		if err := mr.WriteFile("/workspace/commitSHA_modular-magician_terraform-provider-google-beta-old.txt", "1a2a3a4a"); err != nil {
			t.Fatalf("Error writing file: %s", err)
		}
		if err := mr.WriteFile("/workspace/commitSHA_modular-magician_terraform-provider-google-beta.txt", "1a2a3a4b"); err != nil {
			t.Fatalf("Error writing file: %s", err)
		}

		err := execGenerateComment(
			123456,
			"*******",
			"build1",
			"17",
			"project1",
			"sha1",
			gh,
			mr,
			ctlr,
		)
		assert.NoError(t, err)

		expectedRunCalls := []ParameterList{
			{"/mock/dir/magic-modules/.ci/magician", "git", []string{"clone", "-b", "auto-pr-123456", "https://modular-magician:*******@github.com/modular-magician/terraform-provider-google-beta", "/mock/dir/tpgb"}, map[string]string(nil)},
			{"/mock/dir/tpgb", "git", []string{"fetch", "origin", "auto-pr-123456-old"}, map[string]string(nil)},
			{"/mock/dir/tpgb", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--shortstat"}, map[string]string(nil)},
			{"/mock/dir/tpgb", "git", []string{"diff", "origin/auto-pr-123456-old", "origin/auto-pr-123456", "--name-only"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "make", []string{"build"}, diffProcessorEnv},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"breaking-changes"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-tests", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-tests", "--exhaustive", "--include-covered", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-unreadable-tests", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-docs", "/mock/dir/tpgb"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"detect-missing-identity", "/mock/dir/tpgb/google-beta/services"}, map[string]string(nil)},
			{"/mock/dir/magic-modules/tools/diff-processor", "bin/diff-processor", []string{"schema-diff"}, map[string]string(nil)},
		}
		actualRunCalls, ok := mr.Calls("Run")
		if !ok {
			t.Fatalf("Found no calls for Run")
		}
		assert.Equal(t, expectedRunCalls, actualRunCalls)
	})

	t.Run("missing commit SHA file skips clone and records error", func(t *testing.T) {
		mr := NewMockRunner()
		gh := &mockGithub{
			calledMethods: make(map[string][][]any),
		}
		ctlr := source.NewController("/mock/dir/go", "modular-magician", "*******", mr)
		// terraform-provider-google is missing commitSHA .txt file.
		// terraform-provider-google-beta has .txt file but is missing -old.txt file.
		if err := mr.WriteFile("/workspace/commitSHA_modular-magician_terraform-provider-google-beta.txt", "1a2a3a4a"); err != nil {
			t.Fatalf("Error writing file: %s", err)
		}
		for _, repo := range []string{
			"terraform-google-conversion",
			"docs-examples",
		} {
			if err := mr.WriteFile(fmt.Sprintf("/workspace/commitSHA_modular-magician_%s-old.txt", repo), "1a2a3a4a"); err != nil {
				t.Fatalf("Error writing file: %s", err)
			}
			if err := mr.WriteFile(fmt.Sprintf("/workspace/commitSHA_modular-magician_%s.txt", repo), "1a2a3a4a"); err != nil {
				t.Fatalf("Error writing file: %s", err)
			}
		}

		err := execGenerateComment(
			123456,
			"*******",
			"build1",
			"17",
			"project1",
			"sha1",
			gh,
			mr,
			ctlr,
		)
		assert.NoError(t, err)

		for _, method := range []string{"Run", "Copy", "RemoveAll"} {
			if actualCalls, ok := mr.Calls(method); ok {
				t.Fatalf("Expected no calls for %s when SHA files are missing or unchanged, got %v", method, actualCalls)
			}
		}

		postCommentCalls, ok := gh.calledMethods["PostComment"]
		if !ok || len(postCommentCalls) != 1 {
			t.Fatalf("Expected 1 call to PostComment, got %v", postCommentCalls)
		}
		comment, _ := postCommentCalls[0][1].(string)
		assert.Contains(t, comment, "## Errors")
		assert.Contains(t, comment, "`google` provider:\n- Failed to read commit sha from file")
		assert.Contains(t, comment, "`google-beta` provider:\n- Failed to read old commit sha from file")
	})
}

func TestFormatDiffComment(t *testing.T) {
	cases := map[string]struct {
		data               diffCommentData
		expectedStrings    []string
		notExpectedStrings []string
	}{
		"basic message": {
			data:            diffCommentData{},
			expectedStrings: []string{"## Diff report", "hasn't generated any diffs"},
			notExpectedStrings: []string{
				"generated some diffs",
				"## Breaking Change(s) Detected",
				"## Errors",
				"## Missing test report",
				"## Exhaustive test report",
				"## Unreadable test report",
			},
		},
		"errors are displayed": {
			data: diffCommentData{
				Errors: []Errors{
					{
						Title:  "`google` provider",
						Errors: []string{"Provider 1"},
					},
					{
						Title:  "Other",
						Errors: []string{"Error 1", "Error 2"},
					},
				},
			},
			expectedStrings: []string{"## Diff report", "## Errors", "`google` provider:\n- Provider 1\n\nOther:\n- Error 1\n- Error 2\n"},
			notExpectedStrings: []string{
				"generated some diffs",
				"## Breaking Change(s) Detected",
				"## Missing test report",
			},
		},
		"diffs are displayed": {
			data: diffCommentData{
				Diffs: []Diff{
					{
						Title:        "Repo 1",
						Repo:         "repo-1",
						ShortStat:    "+1 added, -1 removed",
						CommitSHA:    "1a2a3a4b",
						OldCommitSHA: "1a2a3a4a",
					},
					{
						Title:        "Repo 2",
						Repo:         "repo-2",
						ShortStat:    "+2 added, -2 removed",
						CommitSHA:    "1a2a3a4d",
						OldCommitSHA: "1a2a3a4c",
					},
				},
			},
			expectedStrings: []string{
				"## Diff report",
				"generated the following diffs",
				"| Repository | Diff Link | Changes |",
				"| Repo 1 | [View Diff](https://github.com/modular-magician/repo-1/compare/1a2a3a4a..1a2a3a4b) | +1 added, -1 removed |",
				"| Repo 2 | [View Diff](https://github.com/modular-magician/repo-2/compare/1a2a3a4c..1a2a3a4d) | +2 added, -2 removed |",
			},
			notExpectedStrings: []string{
				"hasn't generated any diffs",
				"## Breaking Change(s) Detected",
				"## Errors",
				"## Missing test report",
			},
		},
		"breaking changes are displayed": {
			data: diffCommentData{
				BreakingChanges: []BreakingChange{
					{
						Message:                "Breaking change 1",
						DocumentationReference: "doc1",
					},
					{
						Message:                "Breaking change 2",
						DocumentationReference: "doc2",
					},
				},
			},
			expectedStrings: []string{
				"## Diff report",
				"## Breaking Change(s) Detected",
				"major release",
				"`override-breaking-change`",
				"- Breaking change 1 - [reference](doc1)\n- Breaking change 2 - [reference](doc2)\n",
			},
			notExpectedStrings: []string{
				"generated some diffs",
				"## Errors",
				"## Missing test report",
			},
		},
		"multiple resources are displayed": {
			data: diffCommentData{
				MultipleResources: []string{"google_redis_instance", "google_alloydb_cluster"},
			},
			expectedStrings: []string{
				"## Diff report",
				"## Multiple resources added",
				"`override-multiple-resources`",
				"split it into multiple PRs",
				"`google_redis_instance`, `google_alloydb_cluster`.",
			},
			notExpectedStrings: []string{
				"generated some diffs",
				"## Errors",
				"## Missing test report",
				"## Missing doc report",
				"## Breaking Change(s) Detected",
			},
		},
		"missing tests are displayed": {
			data: diffCommentData{
				MissingTests: map[string]*MissingTestInfo{
					"resource": {
						Tests:         []string{"test-a", "test-b"},
						SuggestedTest: "x",
					},
				},
			},
			expectedStrings: []string{
				"## Diff report",
				"## Missing test report",
			},
			notExpectedStrings: []string{
				"generated some diffs",
				"## Breaking Change(s) Detected",
				"## Exhaustive test report",
				"## Errors",
			},
		},
		"exhaustive missing tests are displayed in collapsible menu": {
			data: diffCommentData{
				ExhaustiveMissingTests: map[string]*ExhaustiveMissingTestInfo{
					"google_example_resource": {
						Fields: map[string]*ExhaustiveFieldStatus{
							"description": {
								FieldPath:     "description",
								IsNestedBlock: false,
								Set: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 1)",
								},
								Modify: ExhaustiveTransitionResult{
									Status: "MISSING",
								},
								Unset: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 2)",
									UnsetMode: "null",
								},
							},
							"nested": {
								FieldPath:     "nested",
								IsNestedBlock: true,
								Set: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 1)",
								},
								Modify: ExhaustiveTransitionResult{
									Status:     "EXEMPT",
									ExemptCode: "force_new",
								},
								Unset: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_basic (step 1)",
									UnsetMode: "omitted",
								},
							},
						},
						IncompleteFields: []string{"description"},
						SkippedUpdateSteps: []string{
							"TestAccExample_full (step 1 -> 2: missing plancheck.ResourceActionUpdate on google_example_resource.default)",
						},
					},
				},
			},
			expectedStrings: []string{
				"## Exhaustive test report\n\n<details>\n<summary>❌ Click here to see exhaustive test results</summary>\n\n",
				"Your PR includes newly added resource fields with incomplete exhaustive lifecycle test coverage",
				"https://googlecloudplatform.github.io/magic-modules/test/exhaustive-testing/",
				"**Legend:** ✅ Covered (no action needed) · ➖ *Exempt* (no action needed) · ❌ **MISSING** (action needed)",
				"### `google_example_resource`\n\n| Status | Field Path | Kind | SET | MODIFY | UNSET |\n| :---: | :--- | :--- | :--- | :--- | :--- |\n",
				"| ❌ | `description` | Leaf | ✅ Covered<br><sub>TestAccExample_full (step 1)</sub> | ❌ **MISSING** | ✅ Covered<br><sub>TestAccExample_full (step 2), null</sub> |",
				"| ✅ | `nested` | NestedBlock | ✅ Covered<br><sub>TestAccExample_full (step 1)</sub> | ➖ *Exempt*<br><sub><code>force_new</code></sub> | ✅ Covered<br><sub>TestAccExample_basic (step 1), omitted</sub> |",
				"> **Note:** Skipped step transition(s) without an in-place update plancheck (`plancheck.ResourceActionUpdate` required):\n> - `TestAccExample_full (step 1 -> 2: missing plancheck.ResourceActionUpdate on google_example_resource.default)`\n\n</details>",
			},
			notExpectedStrings: []string{
				"<details open",
				"<summary>✅",
				"All newly added resource fields have exhaustive lifecycle test coverage",
				"## Missing test report",
				"## Breaking Change(s) Detected",
				"## Errors",
			},
		},
		"passing exhaustive tests display green check in collapsible menu": {
			data: diffCommentData{
				ExhaustiveMissingTests: map[string]*ExhaustiveMissingTestInfo{
					"google_example_resource": {
						Fields: map[string]*ExhaustiveFieldStatus{
							"description": {
								FieldPath:     "description",
								IsNestedBlock: false,
								Set: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 1)",
								},
								Modify: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 1 -> 2)",
								},
								Unset: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 2 -> 3)",
									UnsetMode: "null",
								},
							},
							"immutable_flag": {
								FieldPath:     "immutable_flag",
								IsNestedBlock: false,
								Set: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_full (step 1)",
								},
								Modify: ExhaustiveTransitionResult{
									Status:     "EXEMPT",
									ExemptCode: "force_new",
								},
								Unset: ExhaustiveTransitionResult{
									Status:    "COVERED",
									CoveredBy: "TestAccExample_basic (step 1)",
									UnsetMode: "omitted",
								},
							},
						},
					},
				},
			},
			expectedStrings: []string{
				"## Exhaustive test report\n\n<details>\n<summary>✅ Click here to see exhaustive test results</summary>\n\n",
				"All newly added resource fields have exhaustive lifecycle test coverage",
				"**Legend:** ✅ Covered (no action needed) · ➖ *Exempt* (no action needed) · ❌ **MISSING** (action needed)",
				"| ✅ | `description` | Leaf | ✅ Covered<br><sub>TestAccExample_full (step 1)</sub> | ✅ Covered<br><sub>TestAccExample_full (step 1 -> 2)</sub> | ✅ Covered<br><sub>TestAccExample_full (step 2 -> 3), null</sub> |",
				"| ✅ | `immutable_flag` | Leaf | ✅ Covered<br><sub>TestAccExample_full (step 1)</sub> | ➖ *Exempt*<br><sub><code>force_new</code></sub> | ✅ Covered<br><sub>TestAccExample_basic (step 1), omitted</sub> |",
			},
			notExpectedStrings: []string{
				"<details open",
				"<summary>❌",
				"| ❌ |",
				"incomplete exhaustive lifecycle test coverage",
			},
		},
		"exhaustive missing tests followed by unreadable tests has blank line after details": {
			data: diffCommentData{
				ExhaustiveMissingTests: map[string]*ExhaustiveMissingTestInfo{
					"google_example_resource": {
						Fields: map[string]*ExhaustiveFieldStatus{
							"field_one": {
								FieldPath: "field_one",
								Set:       ExhaustiveTransitionResult{Status: "COVERED", CoveredBy: "TestAccExample (step 1)"},
								Modify:    ExhaustiveTransitionResult{Status: "MISSING"},
								Unset:     ExhaustiveTransitionResult{Status: "MISSING"},
							},
						},
						IncompleteFields: []string{"field_one"},
					},
				},
				UnreadableTests: &UnreadableTestsReport{
					NewUnreadableTests: map[string]string{
						"TestAccA": "errors parsing hcl",
					},
				},
			},
			expectedStrings: []string{
				"</details>\n\n## Unreadable test report",
			},
		},
		"exhaustive missing tests are not displayed when empty": {
			data: diffCommentData{
				ExhaustiveMissingTests: map[string]*ExhaustiveMissingTestInfo{},
			},
			notExpectedStrings: []string{
				"## Exhaustive test report",
				"<details>",
			},
		},
		"exhaustive missing tests are not displayed when nil": {
			data: diffCommentData{},
			notExpectedStrings: []string{
				"## Exhaustive test report",
				"<details>",
			},
		},
		"new unreadable tests are displayed": {
			data: diffCommentData{
				UnreadableTests: &UnreadableTestsReport{
					NewUnreadableTests: map[string]string{
						"TestAccB": "failed to find variable declaration config",
						"TestAccA": "errors parsing hcl",
					},
					StaleUnreadableTests: []string{},
				},
			},
			expectedStrings: []string{
				"## Unreadable test report",
				"Missing test detection may be incomplete",
				"- `TestAccA`: errors parsing hcl\n- `TestAccB`: failed to find variable declaration config",
			},
			notExpectedStrings: []string{
				"These tests can now be read",
				"## Errors",
			},
		},
		"stale unreadable tests are displayed": {
			data: diffCommentData{
				UnreadableTests: &UnreadableTestsReport{
					NewUnreadableTests:   map[string]string{},
					StaleUnreadableTests: []string{"TestAccA", "TestAccB"},
				},
			},
			expectedStrings: []string{
				"## Unreadable test report",
				"`KnownUnreadableTests` in `tools/diff-processor/detector/unreadable_tests.go`",
				"`tools/diff-processor/detector/unreadable_tests.go`.\n\n- `TestAccA`\n- `TestAccB`",
			},
			notExpectedStrings: []string{
				"Missing test detection may be incomplete",
				"## Errors",
			},
		},
		"empty unreadable test report is not displayed": {
			data: diffCommentData{
				UnreadableTests: &UnreadableTestsReport{
					NewUnreadableTests:   map[string]string{},
					StaleUnreadableTests: []string{},
				},
			},
			notExpectedStrings: []string{
				"## Unreadable test report",
			},
		},
		"missing docs are displayed": {
			data: diffCommentData{
				MissingDocs: &MissingDocsSummary{
					Resource: []MissingDocInfo{
						{
							Name:     "resource-a",
							FilePath: "website/docs/r/resource-a.html.markdown",
							Fields:   []string{"field-a", "field-b"},
						},
						{
							Name:     "resource-b",
							FilePath: "website/docs/r/resource-b.html.markdown",
							Fields:   []string{"field-a", "field-b"},
						},
					},
					DataSource: []MissingDocInfo{
						{
							Name:     "resource-a",
							FilePath: "website/docs/d/resource-a.html.markdown",
						},
						{
							Name:     "resource-b",
							FilePath: "website/docs/d/resource-b.html.markdown",
						},
					},
				},
			},
			expectedStrings: []string{
				"## Diff report",
				"## Missing doc report",
			},
		},
		"missing docs should not be displayed": {
			data: diffCommentData{
				MissingDocs: &MissingDocsSummary{
					Resource:   []MissingDocInfo{},
					DataSource: []MissingDocInfo{},
				},
			},
			notExpectedStrings: []string{
				"## Missing doc report",
			},
		},
		"missing docs should not be displayed when MissingDocs is nil": {
			data: diffCommentData{},
			notExpectedStrings: []string{
				"## Missing doc report",
			},
		},
		"missing identity is displayed": {
			data: diffCommentData{
				MissingIdentity: map[string]*MissingIdentityInfo{
					"google_example_resource": {
						MissingCRUD:       []string{"Create", "Update"},
						MissingImportTest: true,
					},
				},
			},
			expectedStrings: []string{
				"## Missing ResourceIdentity coverage",
				"`google_example_resource`",
				"`Create`",
				"`Update`",
				"Missing import identity test",
				"override-missing-identity",
			},
			notExpectedStrings: []string{
				"## Breaking Change(s) Detected",
				"## Errors",
			},
		},
		"missing identity is not displayed when empty": {
			data: diffCommentData{
				MissingIdentity: map[string]*MissingIdentityInfo{},
			},
			notExpectedStrings: []string{
				"## Missing ResourceIdentity coverage",
			},
		},
		"missing identity is not displayed when nil": {
			data: diffCommentData{},
			notExpectedStrings: []string{
				"## Missing ResourceIdentity coverage",
			},
		},
	}

	for tn, tc := range cases {
		tc := tc
		t.Run(tn, func(t *testing.T) {
			t.Parallel()

			comment, err := formatDiffComment(tc.data)
			assert.Nil(t, err)

			for _, s := range tc.expectedStrings {
				assert.Contains(t, comment, s)
			}

			for _, s := range tc.notExpectedStrings {
				assert.NotContains(t, comment, s)
			}
		})
	}
}

func TestDetectExhaustiveMissingTests(t *testing.T) {
	t.Run("parses json output and restores working directory", func(t *testing.T) {
		mr := NewMockRunner().(*mockRunner)
		mr.cmdResults["/mock/dir/magic-modules/tools/diff-processor bin/diff-processor [detect-missing-tests --exhaustive --include-covered /mock/dir/tpgb/google-beta/services] map[]"] = `{
			"google_example_resource": {
				"fields": {
					"field_one": {
						"fieldPath": "field_one",
						"isNestedBlock": false,
						"set": {"status": "COVERED", "coveredBy": "TestAccExample (step 1)"},
						"modify": {"status": "MISSING", "coveredBy": "true -> false: TestAccExample (step 1 -> 2)", "missingDetail": "missing false -> true"},
						"unset": {"status": "EXEMPT", "exemptCode": "required"}
					}
				},
				"incompleteFields": ["field_one"],
				"skippedUpdateSteps": ["TestAccExample (step 1 -> 2: missing plancheck.ResourceActionUpdate on google_example_resource.default)"],
				"suggestedTestNote": "Resource \"google_example_resource\" has 1 field(s)"
			}
		}`
		initialCWD := mr.GetCWD()

		got, err := detectExhaustiveMissingTests("/mock/dir/magic-modules/tools/diff-processor", "/mock/dir/tpgb", mr)
		assert.NoError(t, err)
		assert.Equal(t, initialCWD, mr.GetCWD())
		assert.Len(t, got, 1)
		info := got["google_example_resource"]
		assert.NotNil(t, info)
		assert.Equal(t, []string{"field_one"}, info.IncompleteFields)
		assert.Equal(t, "✅ Covered<br><sub>TestAccExample (step 1)</sub>", info.Fields["field_one"].Set.FormatCell())
		assert.Equal(t, "❌ **MISSING**<br><sub>missing false -> true; true -> false: TestAccExample (step 1 -> 2)</sub>", info.Fields["field_one"].Modify.FormatCell())
		assert.Equal(t, "➖ *Exempt*<br><sub><code>required</code></sub>", info.Fields["field_one"].Unset.FormatCell())
		assert.Equal(t, []string{"TestAccExample (step 1 -> 2: missing plancheck.ResourceActionUpdate on google_example_resource.default)"}, info.SkippedUpdateSteps)
	})

	t.Run("restores working directory on command error", func(t *testing.T) {
		mr := NewMockRunner().(*mockRunner)
		mr.notifyError = true
		delete(mr.cmdResults, "/mock/dir/magic-modules/tools/diff-processor bin/diff-processor [detect-missing-tests --exhaustive --include-covered /mock/dir/tpgb/google-beta/services] map[]")
		initialCWD := mr.GetCWD()

		got, err := detectExhaustiveMissingTests("/mock/dir/magic-modules/tools/diff-processor", "/mock/dir/tpgb", mr)
		assert.Error(t, err)
		assert.Nil(t, got)
		assert.Equal(t, initialCWD, mr.GetCWD())
	})

	t.Run("restores working directory on invalid json", func(t *testing.T) {
		mr := NewMockRunner().(*mockRunner)
		mr.cmdResults["/mock/dir/magic-modules/tools/diff-processor bin/diff-processor [detect-missing-tests --exhaustive --include-covered /mock/dir/tpgb/google-beta/services] map[]"] = "not-json"
		initialCWD := mr.GetCWD()

		got, err := detectExhaustiveMissingTests("/mock/dir/magic-modules/tools/diff-processor", "/mock/dir/tpgb", mr)
		assert.Error(t, err)
		assert.Nil(t, got)
		assert.Equal(t, initialCWD, mr.GetCWD())
	})
}

func TestExhaustiveTransitionResultFormatCell(t *testing.T) {
	cases := []struct {
		name string
		tr   ExhaustiveTransitionResult
		want string
	}{
		{
			name: "covered with test and unset mode",
			tr:   ExhaustiveTransitionResult{Status: "COVERED", CoveredBy: "TestAccFoo (step 2)", UnsetMode: "omitted"},
			want: "✅ Covered<br><sub>TestAccFoo (step 2), omitted</sub>",
		},
		{
			name: "covered with test only",
			tr:   ExhaustiveTransitionResult{Status: "COVERED", CoveredBy: "TestAccFoo (step 1)"},
			want: "✅ Covered<br><sub>TestAccFoo (step 1)</sub>",
		},
		{
			name: "covered bare",
			tr:   ExhaustiveTransitionResult{Status: "COVERED"},
			want: "✅ Covered",
		},
		{
			name: "exempt with code",
			tr:   ExhaustiveTransitionResult{Status: "EXEMPT", ExemptCode: "force_new"},
			want: "➖ *Exempt*<br><sub><code>force_new</code></sub>",
		},
		{
			name: "exempt bare",
			tr:   ExhaustiveTransitionResult{Status: "EXEMPT"},
			want: "➖ *Exempt*",
		},
		{
			name: "missing",
			tr:   ExhaustiveTransitionResult{Status: "MISSING"},
			want: "❌ **MISSING**",
		},
		{
			name: "missing with detail only",
			tr:   ExhaustiveTransitionResult{Status: "MISSING", MissingDetail: "missing true, false"},
			want: "❌ **MISSING**<br><sub>missing true, false</sub>",
		},
		{
			name: "missing with detail and partial coverage",
			tr:   ExhaustiveTransitionResult{Status: "MISSING", MissingDetail: "missing false", CoveredBy: "true: TestAccFoo (step 1)"},
			want: "❌ **MISSING**<br><sub>missing false; true: TestAccFoo (step 1)</sub>",
		},
		{
			name: "empty defaults to missing",
			tr:   ExhaustiveTransitionResult{},
			want: "❌ **MISSING**",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, tc.tr.FormatCell())
		})
	}
}

func TestMultipleResources(t *testing.T) {
	cases := []struct {
		name      string
		resources []string
		want      []string
	}{
		{
			name: "no resources",
		},
		{
			name:      "single non-iam",
			resources: []string{"google_redis_instance"},
			want:      []string{"google_redis_instance"},
		},
		{
			name:      "multiple non-iam",
			resources: []string{"google_redis_instance", "google_alloydb_cluster"},
			want:      []string{"google_alloydb_cluster", "google_redis_instance"},
		},
		{
			name:      "single iam only",
			resources: []string{"google_redis_instance_iam_member", "google_redis_instance_iam_policy", "google_redis_instance_iam_binding"},
			want:      []string{"google_redis_instance_iam_*"},
		},
		{
			name:      "single iam with parent",
			resources: []string{"google_redis_instance_iam_member", "google_redis_instance_iam_policy", "google_redis_instance_iam_binding", "google_redis_instance"},
			want:      []string{"google_redis_instance"},
		},
		{
			name: "multiple iam",
			resources: []string{
				"google_redis_instance_iam_member",
				"google_redis_instance_iam_policy",
				"google_redis_instance_iam_binding",
				"google_alloydb_cluster_iam_member",
				"google_alloydb_cluster_iam_policy",
				"google_alloydb_cluster_iam_binding",
			},
			want: []string{"google_alloydb_cluster_iam_*", "google_redis_instance_iam_*"},
		},
		{
			name: "multiple iam with parent",
			resources: []string{
				"google_redis_instance_iam_member",
				"google_redis_instance_iam_policy",
				"google_redis_instance_iam_binding",
				"google_alloydb_cluster_iam_member",
				"google_alloydb_cluster_iam_policy",
				"google_alloydb_cluster_iam_binding",
				"google_redis_instance",
			},
			want: []string{"google_alloydb_cluster_iam_*", "google_redis_instance"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := multipleResources(tc.resources)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestFileToResource(t *testing.T) {
	cases := map[string]struct {
		path string
		want string
	}{
		// Resource go files
		"files outside services directory are not resources": {
			path: "/google-beta/tpgiamresource/resource_iam_binding.go",
			want: "",
		},
		"non-go files in service directories are not resources": {
			path: "/google-beta/services/firebaserules/resource_firebaserules_release.html.markdown",
			want: "",
		},
		"resource file": {
			path: "/google-beta/services/firebaserules/resource_firebaserules_release.go",
			want: "google_firebaserules_release",
		},
		"resource iam file": {
			path: "/google/services/kms/iam_kms_crypto_key.go",
			want: "google_kms_crypto_key",
		},
		"resource generated test file": {
			path: "/google-beta/services/containeraws/resource_container_aws_node_pool_generated_test.go",
			want: "google_container_aws_node_pool",
		},
		"resource handwritten test file": {
			path: "/google-beta/services/oslogin/resource_os_login_ssh_public_key_test.go",
			want: "google_os_login_ssh_public_key",
		},
		"resource internal_test file": {
			path: "/google/services/redis/resource_redis_instance_internal_test.go",
			want: "google_redis_instance",
		},
		"resource sweeper file": {
			path: "/google-beta/services/sql/resource_sql_source_representation_instance_sweeper.go",
			want: "google_sql_source_representation_instance",
		},
		"resource iam handwritten test file": {
			path: "/google-beta/services/bigtable/resource_bigtable_instance_iam_test.go",
			want: "google_bigtable_instance",
		},
		"resource iam generated test file": {
			path: "/google-beta/services/privateca/iam_privateca_ca_pool_generated_test.go",
			want: "google_privateca_ca_pool",
		},
		"resource ignore google_ prefix": {
			path: "/google-beta/services/resourcemanager/resource_google_project_sweeper.go",
			want: "google_project",
		},
		"resource starting with iam_": {
			path: "/google-beta/services/iam2/resource_iam_access_boundary_policy.go",
			want: "google_iam_access_boundary_policy",
		},
		"resource file without starting slash": {
			path: "google-beta/services/firebaserules/resource_firebaserules_release.go",
			want: "google_firebaserules_release",
		},

		// Datasource files
		"datasource file": {
			path: "/google/services/dns/data_source_dns_keys.go",
			want: "google_dns_keys",
		},
		"datasource handwritten test file": {
			path: "/google-beta/services/monitoring/data_source_monitoring_service_test.go",
			want: "google_monitoring_service",
		},
		// Future-proofing
		"datasource generated test file": {
			path: "/google-beta/services/alloydb/data_source_alloydb_locations_generated_test.go",
			want: "google_alloydb_locations",
		},
		"datasource internal_test file": {
			path: "/google/services/storage/data_source_storage_object_signed_url_internal_test.go",
			want: "google_storage_object_signed_url",
		},
		"datasource ignore google_ prefix": {
			path: "/google-beta/services/certificatemanager/data_source_google_certificate_manager_certificate_map_test.go",
			want: "google_certificate_manager_certificate_map",
		},
		"datasource starting with iam_": {
			path: "/google-beta/services/resourcemanager/data_source_iam_policy_test.go",
			want: "google_iam_policy",
		},
		"datasource file without starting slash": {
			path: "google/services/dns/data_source_dns_keys.go",
			want: "google_dns_keys",
		},

		// Resource documentation
		"files outside /r or /d directories are not resources": {
			path: "/website/docs/guides/common_issues.html.markdown",
			want: "",
		},
		"non-markdown files are not resources": {
			path: "/website/docs/r/access_context_manager_access_level.go",
			want: "",
		},
		"resource docs": {
			path: "/website/docs/r/firestore_document.html.markdown",
			want: "google_firestore_document",
		},
		"resource docs ignore google_ prefix": {
			path: "/website/docs/r/google_project_service.html.markdown",
			want: "google_project_service",
		},
		"resource docs starting with iam_": {
			path: "/website/docs/r/iam_deny_policy.html.markdown",
			want: "google_iam_deny_policy",
		},
		"resource docs without starting slash": {
			path: "website/docs/d/cloudbuild_trigger.html.markdown",
			want: "google_cloudbuild_trigger",
		},

		// Datasource documentation
		"datasource docs": {
			path: "/website/docs/d/beyondcorp_app_gateway.html.markdown",
			want: "google_beyondcorp_app_gateway",
		},
		"datasource docs ignore google_ prefix": {
			path: "/website/docs/d/google_vertex_ai_index.html.markdown",
			want: "google_vertex_ai_index",
		},
		"datasource docs starting with iam_": {
			path: "/website/docs/d/iam_role.html.markdown",
			want: "google_iam_role",
		},
		"datasource docs without starting slash": {
			path: "website/docs/d/beyondcorp_app_gateway.html.markdown",
			want: "google_beyondcorp_app_gateway",
		},
	}

	for tn, tc := range cases {
		tc := tc
		t.Run(tn, func(t *testing.T) {
			t.Parallel()

			got := fileToResource(tc.path)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestChangedServices(t *testing.T) {
	got := changedServices([]string{
		"google-beta/services/compute/resource_compute_instance.go",
		"google-beta/services/container/resource_container_cluster_test.go",
		"google-beta/services/compute/resource_compute_disk_test.go",
		"google-beta/provider/provider.go",
		"website/docs/r/compute_instance.html.markdown",
		"google-beta/services/README.md",
		"",
	})
	if want := []string{"compute", "container"}; !reflect.DeepEqual(got, want) {
		t.Errorf("changedServices() = %v, want %v", got, want)
	}
	if got := changedServices(nil); len(got) != 0 {
		t.Errorf("changedServices(nil) = %v, want no services", got)
	}
}

func TestPathChanged(t *testing.T) {
	cases := map[string]struct {
		path         string
		changedFiles []string
		want         bool
	}{
		"no changed files": {
			path:         "path/to/folder/file.go",
			changedFiles: []string{},
			want:         false,
		},
		"path matches exactly": {
			path:         "path/to/folder/file.go",
			changedFiles: []string{"path/to/folder/file.go"},
			want:         true,
		},
		"path matches files in a folder": {
			path:         "path/to/folder/",
			changedFiles: []string{"path/to/folder/file.go"},
			want:         true,
		},
		"path matches partial folder name": {
			path:         "path/to/folder",
			changedFiles: []string{"path/to/folder2/file.go"},
			want:         true,
		},
		"path matches second item in list": {
			path:         "path/to/folder/",
			changedFiles: []string{"path/to/folder2/file.go", "path/to/folder/file.go"},
			want:         true,
		},
		"path doesn't match files in a different folder": {
			path:         "path/to/folder/",
			changedFiles: []string{"path/to/folder2/file.go"},
			want:         false,
		},
		"path doesn't match multiple items": {
			path:         "path/to/folder/",
			changedFiles: []string{"path/to/folder2/file.go", "path/to/folder3"},
			want:         false,
		},
	}

	for tn, tc := range cases {
		tc := tc
		t.Run(tn, func(t *testing.T) {
			t.Parallel()

			got := pathChanged(tc.path, tc.changedFiles)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestCheckDocumentFrontmatter(t *testing.T) {
	tmpDir := t.TempDir()
	files := map[string]string{
		"malformed.markdown": `
subcategory: Example Subcategory
---	
`,
		"missingclosing.markdown": `
---
subcategory: Example Subcategory
`,
		"invalidyaml.markdown": `
---
subcategory: [unclosed
---
`,
		"crlf.markdown": "\r\n---\r\nsubcategory: Example Subcategory\r\n--- \t\r\n",
		"sample.markdown": `
---
subcategory: Example Subcategory
---	
`,
		"missingsubcategory.markdown": `
---
random: Example Subcategory
---	
`,
	}

	folderPath := filepath.Join(tmpDir, "website", "docs", "r")
	if err := os.MkdirAll(folderPath, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		fullPath := filepath.Join(folderPath, name)
		err := os.WriteFile(fullPath, []byte(content), 0644)
		if err != nil {
			t.Fatalf("Failed to create file %s: %v", name, err)
		}
	}

	// write a file in other folders
	if err := os.WriteFile(filepath.Join(tmpDir, "abc.md"), []byte("random"), 0644); err != nil {
		t.Fatalf("Failed to create file %s: %v", filepath.Join(tmpDir, "abc.md"), err)
	}

	tests := []struct {
		name         string
		changedFiles []string
		wantErr      bool
	}{
		{
			name:         "not in relevant doc folder",
			changedFiles: []string{"abc.md"},
			wantErr:      false,
		},
		{
			name:         "not markdown files",
			changedFiles: []string{"website/docs/r/abc.txt"},
			wantErr:      false,
		},
		{
			name:         "malformed markdown",
			changedFiles: []string{"website/docs/r/malformed.markdown"},
			wantErr:      true,
		},
		{
			name:         "missing closing delimiter",
			changedFiles: []string{"website/docs/r/missingclosing.markdown"},
			wantErr:      true,
		},
		{
			name:         "invalid yaml frontmatter",
			changedFiles: []string{"website/docs/r/invalidyaml.markdown"},
			wantErr:      true,
		},
		{
			name:         "markdown not exist",
			changedFiles: []string{"website/docs/d/sample.markdown"},
			wantErr:      true,
		},
		{
			name:         "correct format",
			changedFiles: []string{"website/docs/r/sample.markdown"},
			wantErr:      false,
		},
		{
			name:         "correct format with CRLF",
			changedFiles: []string{"website/docs/r/crlf.markdown"},
			wantErr:      false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := source.Repo{
				Path:         tmpDir,
				ChangedFiles: tc.changedFiles,
			}
			got := checkDocumentFrontmatter(repo)
			if tc.wantErr && len(got) == 0 {
				t.Errorf("checkDocumentFrontmatter() = %v, want error", got)
			}
			if !tc.wantErr && len(got) > 0 {
				t.Errorf("checkDocumentFrontmatter() = %v, want no error", got)
			}
		})
	}
}
