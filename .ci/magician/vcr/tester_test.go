package vcr

import (
	"magician/provider"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestCollectResults(t *testing.T) {
	for _, test := range []struct {
		name     string
		output   string
		expected Result
	}{
		{
			name: "no compound tests",
			output: `--- FAIL: TestAccServiceOneResourceOne (100.00s)
--- PASS: TestAccServiceOneResourceTwo (100.00s)
--- PASS: TestAccServiceTwoResourceOne (100.00s)
--- PASS: TestAccServiceTwoResourceTwo (100.00s)
`,
			expected: Result{
				PassedTests: []string{"TestAccServiceOneResourceTwo", "TestAccServiceTwoResourceOne", "TestAccServiceTwoResourceTwo"},
				FailedTests: []string{"TestAccServiceOneResourceOne"},
			},
		},
		{
			name: "compound tests",
			output: `--- FAIL: TestAccServiceOneResourceOne (100.00s)
--- FAIL: TestAccServiceOneResourceTwo (100.00s)
    --- PASS: TestAccServiceOneResourceTwo/test_one (100.00s)
    --- FAIL: TestAccServiceOneResourceTwo/test_two (100.00s)
--- PASS: TestAccServiceTwoResourceOne (100.00s)
    --- PASS: TestAccServiceTwoResourceOne/test_one (100.00s)
    --- PASS: TestAccServiceTwoResourceOne/test_two (100.00s)
--- PASS: TestAccServiceTwoResourceTwo (100.00s)
`,
			expected: Result{
				PassedTests: []string{
					"TestAccServiceTwoResourceOne",
					"TestAccServiceTwoResourceTwo",
				},
				FailedTests: []string{"TestAccServiceOneResourceOne", "TestAccServiceOneResourceTwo"},
				PassedSubtests: []string{
					"TestAccServiceOneResourceTwo__test_one",
					"TestAccServiceTwoResourceOne__test_one",
					"TestAccServiceTwoResourceOne__test_two",
				},
				FailedSubtests: []string{"TestAccServiceOneResourceTwo__test_two"},
			},
		},
		{
			name: "build failure",
			output: `FAIL	github.com/hashicorp/terraform-provider-google-beta/google-beta/services/corebilling [build failed]
--- PASS: TestAccServiceTwoResourceOne (100.00s)
`,
			expected: Result{
				PassedTests:   []string{"TestAccServiceTwoResourceOne"},
				BuildFailures: []string{"corebilling"},
			},
		},
		{
			name: "build failure in middle",
			output: `Error replaying tests:
error running go: exit status 1
stdout:
FAIL	github.com/hashicorp/terraform-provider-google-beta/google-beta/services/corebilling [build failed]
FAIL
stderr:
go: downloading ...
`,
			expected: Result{
				BuildFailures: []string{"corebilling"},
			},
		},
	} {
		if diff := cmp.Diff(test.expected, collectResult(test.output)); diff != "" {
			t.Errorf("collectResult(%q) got unexpected diff (-want +got):\n%s", test.output, diff)
		}
	}

}

func TestAsyncCassetteUploadPath(t *testing.T) {
	vt := &Tester{
		cassetteBucket: "ci-vcr-cassettes",
	}

	wantNightly := "gs://ci-vcr-cassettes/beta/fixtures/"
	if got := vt.asyncCassetteUploadPath("main", provider.Beta); got != wantNightly {
		t.Errorf("asyncCassetteUploadPath(\"main\", Beta) = %q; want %q", got, wantNightly)
	}

	wantFallback := "gs://ci-vcr-cassettes/beta/refs/heads//fixtures/"
	if got := vt.asyncCassetteUploadPath("", provider.Beta); got != wantFallback {
		t.Errorf("asyncCassetteUploadPath(\"\", Beta) = %q; want %q", got, wantFallback)
	}

	wantPR := "gs://ci-vcr-cassettes/beta/refs/heads/auto-pr-123/fixtures/"
	if got := vt.asyncCassetteUploadPath("auto-pr-123", provider.Beta); got != wantPR {
		t.Errorf("asyncCassetteUploadPath(\"auto-pr-123\", Beta) = %q; want %q", got, wantPR)
	}
}

type recordingExecRunner struct {
	mu          sync.Mutex
	cwd         string
	written     map[string]string
	runCommands []recordedRun
}

type recordedRun struct {
	name string
	args []string
	env  map[string]string
}

func newRecordingExecRunner(cwd string) *recordingExecRunner {
	return &recordingExecRunner{
		cwd:     cwd,
		written: make(map[string]string),
	}
}

func (r *recordingExecRunner) GetCWD() string                               { return r.cwd }
func (r *recordingExecRunner) Copy(src, dest string) error                  { return nil }
func (r *recordingExecRunner) Mkdir(path string) error                      { return nil }
func (r *recordingExecRunner) RemoveAll(path string) error                  { return nil }
func (r *recordingExecRunner) PushDir(path string) error                    { return nil }
func (r *recordingExecRunner) PopDir() error                                { return nil }
func (r *recordingExecRunner) Walk(root string, fn filepath.WalkFunc) error { return nil }
func (r *recordingExecRunner) ReadFile(name string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.written[name], nil
}
func (r *recordingExecRunner) WriteFile(name, data string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.written[name] = data
	return nil
}
func (r *recordingExecRunner) Run(name string, args []string, env map[string]string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	envCopy := make(map[string]string, len(env))
	for k, v := range env {
		envCopy[k] = v
	}
	r.runCommands = append(r.runCommands, recordedRun{name: name, args: args, env: envCopy})
	return "--- PASS: TestAccExample (1.00s)\n", nil
}
func (r *recordingExecRunner) MustRun(name string, args []string, env map[string]string) string {
	out, _ := r.Run(name, args, env)
	return out
}

func TestSubprocessEnvScrubbing(t *testing.T) {
	baseEnv := map[string]string{
		"GITHUB_TOKEN":                   "ghp_generic",
		"GITHUB_TOKEN_CLASSIC":           "ghp_classic",
		"GITHUB_TOKEN_DOWNSTREAMS":       "ghp_downstreams",
		"GITHUB_TOKEN_MAGIC_MODULES":     "ghp_magic_modules",
		"GOOGLE_APPLICATION_CREDENTIALS": "/should/be/scrubbed",
		"GOOGLE_CREDENTIALS":             "should-be-scrubbed",
		"GOOGLE_PROJECT":                 "ci-test-project",
		"GOPATH":                         "/go",
		"SA_KEY":                         `{"type":"service_account","private_key":"secret"}`,
	}

	secretKeys := []string{
		"GITHUB_TOKEN",
		"GITHUB_TOKEN_CLASSIC",
		"GITHUB_TOKEN_DOWNSTREAMS",
		"GITHUB_TOKEN_MAGIC_MODULES",
		"SA_KEY",
	}

	for _, tc := range []struct {
		name         string
		mode         Mode
		parallel     bool
		wantCreds    bool
		wantSAKeyDoc bool
	}{
		{
			name:         "Run Replaying scrubs PATs and SA credentials",
			mode:         Replaying,
			parallel:     false,
			wantCreds:    false,
			wantSAKeyDoc: false,
		},
		{
			name:         "RunParallel Replaying scrubs PATs and SA credentials",
			mode:         Replaying,
			parallel:     true,
			wantCreds:    false,
			wantSAKeyDoc: false,
		},
		{
			name:         "Run Recording scrubs PATs and SA_KEY but sets GOOGLE_CREDENTIALS",
			mode:         Recording,
			parallel:     false,
			wantCreds:    true,
			wantSAKeyDoc: true,
		},
		{
			name:         "RunParallel Recording scrubs PATs and SA_KEY but sets GOOGLE_CREDENTIALS",
			mode:         Recording,
			parallel:     true,
			wantCreds:    true,
			wantSAKeyDoc: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rnr := newRecordingExecRunner("/workspace")
			vt, err := NewTester(baseEnv, "ci-vcr-cassettes", "ci-vcr-logs", rnr, false)
			if err != nil {
				t.Fatalf("NewTester() error = %v", err)
			}
			vt.SetRepoPath(provider.Beta, "/workspace/tpgb")
			vt.cassettePaths[provider.Beta] = "/workspace/cassettes/beta"

			opts := RunOptions{
				Mode:     tc.mode,
				Version:  provider.Beta,
				TestDirs: []string{"./google-beta/services/example"},
				Tests:    []string{"TestAccExample"},
			}
			if tc.parallel {
				_, err = vt.RunParallel(opts)
			} else {
				_, err = vt.Run(opts)
			}
			if err != nil {
				t.Fatalf("Run error = %v", err)
			}

			saKeyFile := filepath.Join("/workspace", "sa_key.json")
			_, saKeyWritten := rnr.written[saKeyFile]
			if saKeyWritten != tc.wantSAKeyDoc {
				t.Errorf("sa_key.json written = %v; want %v", saKeyWritten, tc.wantSAKeyDoc)
			}

			if len(rnr.runCommands) != 1 {
				t.Fatalf("expected 1 recorded command, got %d", len(rnr.runCommands))
			}
			gotEnv := rnr.runCommands[0].env

			for _, k := range secretKeys {
				if _, ok := gotEnv[k]; ok {
					t.Errorf("expected secret env var %q to be scrubbed, but it was present", k)
				}
			}

			if tc.wantCreds {
				if gotEnv["GOOGLE_CREDENTIALS"] != baseEnv["SA_KEY"] {
					t.Errorf("GOOGLE_CREDENTIALS = %q; want SA_KEY value", gotEnv["GOOGLE_CREDENTIALS"])
				}
				if gotEnv["GOOGLE_APPLICATION_CREDENTIALS"] != saKeyFile {
					t.Errorf("GOOGLE_APPLICATION_CREDENTIALS = %q; want %q", gotEnv["GOOGLE_APPLICATION_CREDENTIALS"], saKeyFile)
				}
				if _, ok := gotEnv["GOOGLE_USE_DEFAULT_CREDENTIALS"]; ok {
					t.Errorf("expected GOOGLE_USE_DEFAULT_CREDENTIALS to be omitted in Recording mode")
				}
			} else {
				if _, ok := gotEnv["GOOGLE_CREDENTIALS"]; ok {
					t.Errorf("expected GOOGLE_CREDENTIALS to be omitted in Replaying mode")
				}
				if _, ok := gotEnv["GOOGLE_APPLICATION_CREDENTIALS"]; ok {
					t.Errorf("expected GOOGLE_APPLICATION_CREDENTIALS to be omitted in Replaying mode")
				}
				if gotEnv["GOOGLE_USE_DEFAULT_CREDENTIALS"] != "true" {
					t.Errorf("GOOGLE_USE_DEFAULT_CREDENTIALS = %q; want %q", gotEnv["GOOGLE_USE_DEFAULT_CREDENTIALS"], "true")
				}
			}

			if gotEnv["GOOGLE_PROJECT"] != "ci-test-project" {
				t.Errorf("GOOGLE_PROJECT = %q; want %q", gotEnv["GOOGLE_PROJECT"], "ci-test-project")
			}
			if gotEnv["GOPATH"] != "/go" {
				t.Errorf("GOPATH = %q; want %q", gotEnv["GOPATH"], "/go")
			}
		})
	}
}
