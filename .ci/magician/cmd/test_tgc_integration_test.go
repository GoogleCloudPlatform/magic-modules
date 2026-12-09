/*
* Copyright 2026 Google LLC. All Rights Reserved.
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
	"container/list"
	"magician/source"
	"testing"
)

func TestShouldRunTests(t *testing.T) {
	cases := []struct {
		name         string
		changedFiles []string
		expected     bool
	}{
		{
			name:         "empty diff",
			changedFiles: []string{""},
			expected:     false,
		},
		{
			name:         "relevant go file",
			changedFiles: []string{"test/services/alloydb/alloydb_cluster_generated_test.go"},
			expected:     true,
		},
		{
			name:         "non-go file",
			changedFiles: []string{"docs/supported_resources.md"},
			expected:     false,
		},
		{
			name:         "ignored directory cai2hcl",
			changedFiles: []string{"cai2hcl/services/certificatemanager/certificate.go"},
			expected:     false,
		},
		{
			name:         "ignored directory tfplan2cai",
			changedFiles: []string{"tfplan2cai/converters/google/resources/services/biglakeiceberg"},
			expected:     false,
		},
		{
			name:         "pkg/services file (ignored by default)",
			changedFiles: []string{"pkg/services/compute/compute_disk.go"},
			expected:     false,
		},
		{
			name:         "pkg/provider/provider_register_services.go file (ignored by default)",
			changedFiles: []string{"pkg/provider/provider_register_services.go"},
			expected:     false,
		},
		{
			name:         "pkg/services cai2hcl file (no longer exception)",
			changedFiles: []string{"pkg/services/compute/compute_disk_cai2hcl.go"},
			expected:     false,
		},
		{
			name:         "pkg/services tfplan2cai file (no longer exception)",
			changedFiles: []string{"pkg/services/compute/compute_disk_tfplan2cai.go"},
			expected:     false,
		},
		{
			name:         "pkg/cai2hcl file",
			changedFiles: []string{"pkg/cai2hcl/converters/convert_resource.go"},
			expected:     true,
		},
		{
			name:         "pkg/tfplan2cai file",
			changedFiles: []string{"pkg/tfplan2cai/converters/cai/convert.go"},
			expected:     true,
		},
		{
			name:         "pkg/caiasset file",
			changedFiles: []string{"pkg/caiasset/asset.go"},
			expected:     true,
		},
		{
			name:         "multiple files, one relevant",
			changedFiles: []string{"README.md", "caiasset/asset.go", "pkg/cai2hcl/converters/convert_resource.go"},
			expected:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := shouldRunTests(tc.changedFiles)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestExecTestTGCIntegration(t *testing.T) {
	const (
		prNumber       = "20679"
		mmCommit       = "6368ff0f0f9798d6b9bbc2009255d58bb33f3546"
		buildID        = "build-123"
		projectID      = "graphite-docker-images"
		buildStep      = "16"
		ghRepo         = "terraform-google-conversion"
		githubUsername = "modular-magician"
		startDir       = "/mock/dir/magic-modules/.ci/magician"
		repoPath       = "/go/src/github.com/modular-magician/terraform-google-conversion"
		repoURL        = "https://modular-magician:tok@github.com/modular-magician/terraform-google-conversion"
	)

	cloneCmd := startDir + " git [clone -b auto-pr-20679 " + repoURL + " " + repoPath + "] map[]"
	fetchCmd := repoPath + " git [fetch origin auto-pr-20679-old] map[]"
	diffCmd := repoPath + " git [diff origin/auto-pr-20679-old origin/auto-pr-20679 --name-only] map[]"
	modEditCmd := repoPath + " go [mod edit -replace github.com/hashicorp/terraform-provider-google-beta=github.com/modular-magician/terraform-provider-google-beta@auto-pr-20679] map[]"
	modTidyCmd := repoPath + " go [mod tidy] map[]"
	makeBuildCmd := repoPath + " make [build] map[]"
	makeTestCmd := repoPath + " make [test-integration] map[]"

	cases := []struct {
		name             string
		fileContents     map[string]string
		diffOutput       string
		expectClone      bool
		expectRunTests   bool
		expectStatusCnt  int
		expectFinalState string
	}{
		{
			name: "skips without cloning when head and base commit SHAs match",
			fileContents: map[string]string{
				"/workspace/commitSHA_modular-magician_terraform-google-conversion.txt":     "0ba86f86fd\n",
				"/workspace/commitSHA_modular-magician_terraform-google-conversion-old.txt": "0ba86f86fd\n",
			},
			expectClone:     false,
			expectRunTests:  false,
			expectStatusCnt: 0,
		},
		{
			name: "skips when head and base SHAs differ but diff between old and new branches is empty",
			fileContents: map[string]string{
				"/workspace/commitSHA_modular-magician_terraform-google-conversion.txt":     "3cea4e21b7\n",
				"/workspace/commitSHA_modular-magician_terraform-google-conversion-old.txt": "64e42dd6f0\n",
			},
			diffOutput:      "",
			expectClone:     true,
			expectRunTests:  false,
			expectStatusCnt: 0,
		},
		{
			name:            "skips when only ignored files differ between old and new branches",
			diffOutput:      "pkg/services/compute/compute_disk.go\ntfplan2cai/converters/google/resources/services/compute/compute_disk.go\n",
			expectClone:     true,
			expectRunTests:  false,
			expectStatusCnt: 0,
		},
		{
			name:             "runs integration tests when relevant go file differs between old and new branches",
			diffOutput:       "test/services/compute/compute_backend_service_generated_test.go\n",
			expectClone:      true,
			expectRunTests:   true,
			expectStatusCnt:  2,
			expectFinalState: "success",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmdResults := map[string]string{}
			if tc.expectClone {
				cmdResults[cloneCmd] = ""
				cmdResults[fetchCmd] = ""
				cmdResults[diffCmd] = tc.diffOutput
			}
			if tc.expectRunTests {
				cmdResults[modEditCmd] = ""
				cmdResults[modTidyCmd] = ""
				cmdResults[makeBuildCmd] = ""
				cmdResults[makeTestCmd] = ""
			}

			mr := &mockRunner{
				calledMethods: make(map[string][]ParameterList),
				cmdResults:    cmdResults,
				cwd:           startDir,
				dirStack:      list.New(),
				notifyError:   true,
				fileContents:  tc.fileContents,
			}
			gh := &mockGithub{
				calledMethods: make(map[string][][]any),
			}
			ctlr := source.NewController("/go", githubUsername, "tok", mr)

			if err := execTestTGCIntegration(prNumber, mmCommit, buildID, projectID, buildStep, ghRepo, githubUsername, mr, ctlr, gh); err != nil {
				t.Fatalf("execTestTGCIntegration() unexpected error: %v", err)
			}

			if mr.GetCWD() != startDir {
				t.Errorf("cwd = %q, want %q", mr.GetCWD(), startDir)
			}

			runCalls, _ := mr.Calls("Run")
			wantRuns := 0
			if tc.expectClone {
				wantRuns += 3 // clone, fetch old, diff old..new
			}
			if tc.expectRunTests {
				wantRuns += 4 // go mod edit, go mod tidy, make build, make test-integration
			}
			if len(runCalls) != wantRuns {
				t.Errorf("Run calls = %d, want %d; calls = %v", len(runCalls), wantRuns, runCalls)
			}

			statusCalls := gh.calledMethods["PostBuildStatus"]
			if len(statusCalls) != tc.expectStatusCnt {
				t.Fatalf("PostBuildStatus calls = %d, want %d", len(statusCalls), tc.expectStatusCnt)
			}
			if tc.expectStatusCnt == 2 {
				if got := statusCalls[0][2]; got != "pending" {
					t.Errorf("first status state = %v, want pending", got)
				}
				if got := statusCalls[1][2]; got != tc.expectFinalState {
					t.Errorf("final status state = %v, want %s", got, tc.expectFinalState)
				}
			}
		})
	}
}
