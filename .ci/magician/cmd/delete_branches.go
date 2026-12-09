/*
* Copyright 2024 Google LLC. All Rights Reserved.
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
	"magician/exec"
	"magician/source"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var deleteBranchesCmd = &cobra.Command{
	Use:   "delete-branches",
	Short: "Delete the auto pr branches after pushing the given commit",
	Long: `This command deletes auto pr branches after pushing the given commit SHA to downstreams.

	It expects the following parameters:
	1. COMMIT_SHA
	2. BASE_BRANCH

	It also expects the following environment variables:
	1. GITHUB_TOKEN_DOWNSTREAMS (or GITHUB_TOKEN)
	2. GOPATH`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		sha := args[0]

		githubToken, ok := lookupGithubTokenOrFallback("GITHUB_TOKEN_DOWNSTREAMS")
		githubToken = strings.TrimSpace(githubToken)
		if !ok || githubToken == "" {
			return fmt.Errorf("did not provide GITHUB_TOKEN_DOWNSTREAMS or GITHUB_TOKEN environment variables")
		}

		rnr, err := exec.NewRunner()
		if err != nil {
			return fmt.Errorf("error creating Runner: %s", err)
		}

		return execDeleteBranchesCmd(sha, githubToken, rnr)
	},
}

func execDeleteBranchesCmd(sha, githubToken string, runner ExecRunner) error {
	prNumber, err := fetchPRNumber(sha, runner)
	if err != nil {
		return err
	}

	return deleteBranches(prNumber, githubToken, runner)
}

func fetchPRNumber(sha string, runner ExecRunner) (string, error) {
	message, err := runner.Run("git", []string{"show", "-s", "--format=%B", sha}, nil)
	if err != nil {
		return "", fmt.Errorf("error getting commit message: %s", err)
	}

	prNumber := parsePRNumberFromCommitMessage(message)
	if prNumber == "" {
		return "", fmt.Errorf("error parsing PR number: no PR number found in commit message for %s", sha)
	}

	return prNumber, nil
}

var repoList = []string{
	"terraform-provider-google",
	"terraform-provider-google-beta",
	"terraform-google-conversion",
	"docs-examples",
}

func deleteBranches(prNumber, githubToken string, runner source.Runner) error {
	for _, repo := range repoList {
		remote := fmt.Sprintf("https://modular-magician:%s@github.com/modular-magician/%s", githubToken, repo)
		for _, branch := range []string{
			fmt.Sprintf(":auto-pr-%s", prNumber),
			fmt.Sprintf(":auto-pr-%s-old", prNumber),
		} {
			if err := deleteBranchWithRetry(runner, remote, branch); err != nil {
				return err
			}
		}
	}

	return nil
}

func deleteBranchWithRetry(runner source.Runner, remote, branch string) error {
	var err error
	for attempt := 0; ; attempt++ {
		_, err = runner.Run("git", []string{"push", remote, branch}, nil)
		if err == nil || strings.Contains(err.Error(), "does not exist") {
			return nil
		}
		if attempt >= len(pushRetryBackoffs) {
			break
		}
		fmt.Printf("Deletion of branch %s failed (attempt %d of %d), retrying in %s: %v\n", branch, attempt+1, len(pushRetryBackoffs)+1, pushRetryBackoffs[attempt], err)
		time.Sleep(pushRetryBackoffs[attempt])
	}
	return fmt.Errorf("deletion of branch %s failed after %d attempts: %w", branch, len(pushRetryBackoffs)+1, err)
}

func init() {
	rootCmd.AddCommand(deleteBranchesCmd)
}
