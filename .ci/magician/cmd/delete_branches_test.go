package cmd

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFetchPRNumber(t *testing.T) {
	sb := newSandbox(t)
	sb.AllowPassthrough("git")
	sb.RequireAllowlist()

	commit := func(t *testing.T, msg string) string {
		t.Helper()
		sb.Runner.MustRun("git", []string{"commit", "--allow-empty", "-m", msg}, nil)
		return strings.TrimSpace(sb.Runner.MustRun("git", []string{"rev-parse", "HEAD"}, nil))
	}

	testCases := []struct {
		name      string
		commitMsg string
		sha       string
		wantPR    string
		wantErr   bool
	}{
		{
			name:      "standard squash PR",
			commitMsg: "Add `additional_group_keys` attribute to `google_cloud_identity_group` resource (#9217)\n\n* Add `additional_group_keys` attribute to `google_cloud_identity_group` resource\n\n* Update acceptance test to check for attribute\n\n* Fix test check\n\n* Add `output: true` to nested properties in output field\n\nSigned-off-by: Modular Magician <magic-modules@google.com>",
			wantPR:    "9217",
		},
		{
			name:      "revert PR with nested PR number and second line without blank line",
			commitMsg: "Revert \"Original change (#18442)\" (#18672)\nSecond line",
			wantPR:    "18672",
		},
		{
			name:      "trailing-number non-PR",
			commitMsg: "Bump version to 2026",
			wantErr:   true,
		},
		{
			name:      "fixes issue reference without parens",
			commitMsg: "Fixes #20600",
			wantErr:   true,
		},
		{
			name:      "direct revert without outer PR",
			commitMsg: "Revert \"Original (#18442)\"",
			wantErr:   true,
		},
		{
			name:    "invalid SHA",
			sha:     "0000000000000000000000000000000000000000",
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sha := tc.sha
			if sha == "" {
				sha = commit(t, tc.commitMsg)
			}
			got, err := fetchPRNumber(sha, sb.Runner)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("fetchPRNumber(%q) = %q, nil; want error", sha, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("fetchPRNumber(%q) unexpected error: %v", sha, err)
			}
			if got != tc.wantPR {
				t.Errorf("fetchPRNumber(%q) = %q, want %q", sha, got, tc.wantPR)
			}
		})
	}
}

func TestDeleteBranchesRunE(t *testing.T) {
	testCases := []struct {
		name        string
		envVars     map[string]string
		wantErrText string
	}{
		{
			name:        "unset token fails fast",
			envVars:     map[string]string{},
			wantErrText: "did not provide GITHUB_TOKEN_DOWNSTREAMS or GITHUB_TOKEN",
		},
		{
			name: "only GITHUB_TOKEN_CLASSIC set fails fast",
			envVars: map[string]string{
				"GITHUB_TOKEN_CLASSIC": "classic-token",
			},
			wantErrText: "did not provide GITHUB_TOKEN_DOWNSTREAMS or GITHUB_TOKEN",
		},
		{
			name: "empty GITHUB_TOKEN_DOWNSTREAMS fails fast",
			envVars: map[string]string{
				"GITHUB_TOKEN_DOWNSTREAMS": "",
			},
			wantErrText: "did not provide GITHUB_TOKEN_DOWNSTREAMS or GITHUB_TOKEN",
		},
		{
			name: "whitespace-only GITHUB_TOKEN_DOWNSTREAMS fails fast",
			envVars: map[string]string{
				"GITHUB_TOKEN_DOWNSTREAMS": "  \t\n ",
			},
			wantErrText: "did not provide GITHUB_TOKEN_DOWNSTREAMS or GITHUB_TOKEN",
		},
		{
			name: "whitespace-only GITHUB_TOKEN fallback fails fast",
			envVars: map[string]string{
				"GITHUB_TOKEN": " \n ",
			},
			wantErrText: "did not provide GITHUB_TOKEN_DOWNSTREAMS or GITHUB_TOKEN",
		},
		{
			name: "GITHUB_TOKEN_DOWNSTREAMS passes token validation",
			envVars: map[string]string{
				"GITHUB_TOKEN_DOWNSTREAMS": "test-token\n",
			},
			wantErrText: "error getting commit message:",
		},
		{
			name: "GITHUB_TOKEN fallback passes token validation",
			envVars: map[string]string{
				"GITHUB_TOKEN": "fallback-token",
			},
			wantErrText: "error getting commit message:",
		},
	}

	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range []string{"GITHUB_TOKEN_DOWNSTREAMS", "GITHUB_TOKEN", "GITHUB_TOKEN_CLASSIC"} {
				t.Setenv(k, "")
				os.Unsetenv(k)
			}
			for k, v := range tc.envVars {
				t.Setenv(k, v)
			}

			err := deleteBranchesCmd.RunE(deleteBranchesCmd, []string{"deadbeef", "main"})
			if err == nil || !strings.Contains(err.Error(), tc.wantErrText) {
				t.Fatalf("deleteBranchesCmd.RunE() error = %v, want substring %q", err, tc.wantErrText)
			}
		})
	}
}

func TestDeleteBranchWithRetry(t *testing.T) {
	oldBackoffs := pushRetryBackoffs
	pushRetryBackoffs = []time.Duration{0, 0, 0}
	defer func() { pushRetryBackoffs = oldBackoffs }()

	t.Run("succeeds first try", func(t *testing.T) {
		rnr := &flakyPushRunner{MockRunner: NewMockRunner(), failures: 0}
		if err := deleteBranchWithRetry(rnr, "https://example.com/repo", ":auto-pr-19408"); err != nil {
			t.Fatalf("deleteBranchWithRetry() unexpected error: %v", err)
		}
		if rnr.pushCalls != 1 {
			t.Errorf("got %d push calls, want 1", rnr.pushCalls)
		}
	})

	t.Run("succeeds after transient failures", func(t *testing.T) {
		rnr := &flakyPushRunner{MockRunner: NewMockRunner(), failures: 2}
		if err := deleteBranchWithRetry(rnr, "https://example.com/repo", ":auto-pr-19408"); err != nil {
			t.Fatalf("deleteBranchWithRetry() unexpected error: %v", err)
		}
		if rnr.pushCalls != 3 {
			t.Errorf("got %d push calls, want 3", rnr.pushCalls)
		}
	})

	t.Run("ignores remote ref does not exist without retrying", func(t *testing.T) {
		rnr := &missingBranchPushRunner{MockRunner: NewMockRunner()}
		if err := deleteBranchWithRetry(rnr, "https://example.com/repo", ":auto-pr-19408"); err != nil {
			t.Fatalf("deleteBranchWithRetry() unexpected error: %v", err)
		}
		if rnr.pushCalls != 1 {
			t.Errorf("got %d push calls, want 1", rnr.pushCalls)
		}
	})

	t.Run("fails after exhausting retries", func(t *testing.T) {
		rnr := &flakyPushRunner{MockRunner: NewMockRunner(), failures: 10}
		err := deleteBranchWithRetry(rnr, "https://example.com/repo", ":auto-pr-19408")
		if err == nil || !strings.Contains(err.Error(), "commit_refs") {
			t.Fatalf("expected commit_refs error, got: %v", err)
		}
		if rnr.pushCalls != 4 {
			t.Errorf("got %d push calls, want 4", rnr.pushCalls)
		}
	})
}

type missingBranchPushRunner struct {
	MockRunner
	pushCalls int
}

func (r *missingBranchPushRunner) Run(name string, args []string, env map[string]string) (string, error) {
	if name == "git" && len(args) > 0 && args[0] == "push" {
		r.pushCalls++
		return "", errors.New("error: unable to delete 'auto-pr-19408': remote ref does not exist")
	}
	return r.MockRunner.Run(name, args, env)
}
