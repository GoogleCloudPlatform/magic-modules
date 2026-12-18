package vcr

import (
	"encoding/json"
	"errors"
	"magician/exec"
	"magician/provider"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func jsonLines(t *testing.T, events ...testEvent) string {
	t.Helper()
	var sb strings.Builder
	for _, ev := range events {
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatalf("json.Marshal(%+v): %v", ev, err)
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	return sb.String()
}

func TestParseTestJSON(t *testing.T) {
	const (
		pkg          = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/svc"
		pkgNoMatch   = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/storage"
		pkgNoFiles   = "github.com/hashicorp/terraform-provider-google-beta/version"
		pkgBuildFail = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/corebilling"
	)

	interleavedStream := jsonLines(t,
		testEvent{Action: "build-output", Output: "broken.go:3: undefined: nope\n"},
		testEvent{Action: "output", Package: pkg, Test: "TestAccOne", Output: "=== RUN   TestAccOne\n"},
		testEvent{Action: "output", Package: pkgNoFiles, Output: "?   \t" + pkgNoFiles + "\t[no test files]\n"},
		testEvent{Action: "skip", Package: pkgNoFiles},
		testEvent{Action: "output", Package: pkgNoMatch, Output: "ok  \t" + pkgNoMatch + "\t0.01s [no tests to run]\n"},
		testEvent{Action: "pass", Package: pkgNoMatch},
		testEvent{Action: "output", Package: pkg, Test: "TestAccCompound/step1", Output: "--- FAIL: TestAccCompound/step1 (0.50s)\n"},
		testEvent{Action: "fail", Package: pkg, Test: "TestAccCompound/step1"},
		testEvent{Action: "output", Package: pkg, Test: "TestAccCompound", Output: "--- FAIL: TestAccCompound (0.50s)\n"},
		testEvent{Action: "fail", Package: pkg, Test: "TestAccCompound"},
		testEvent{Action: "output", Package: pkg, Test: "TestAccOne", Output: "--- PASS: TestAccOne (1.00s)\n"},
		testEvent{Action: "pass", Package: pkg, Test: "TestAccOne"},
		testEvent{Action: "output", Package: pkg, Output: "FAIL\t" + pkg + "\t1.50s\n"},
		testEvent{Action: "fail", Package: pkg},
		testEvent{Action: "output", Package: pkgBuildFail, Output: "FAIL\t" + pkgBuildFail + " [build failed]\n"},
		testEvent{Action: "fail", Package: pkgBuildFail, FailedBuild: pkgBuildFail},
	)

	for _, tc := range []struct {
		name         string
		output       string
		targeted     bool
		wantResult   Result
		wantLogParts []string
		wantNoLog    []string
		wantTestLogs map[string]string
	}{
		{
			name: "pass fail skip compound nested subtests and non-TestAcc",
			output: jsonLines(t,
				testEvent{Action: "fail", Package: pkg, Test: "TestAccOne"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccTwo"},
				testEvent{Action: "skip", Package: pkg, Test: "TestAccThree"},
				testEvent{Action: "pass", Package: pkg, Test: "TestUnitHelper"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccCompound/test_one"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccCompound/test_two"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccCompound/test_two/nested"},
				testEvent{Action: "skip", Package: pkg, Test: "TestAccCompound/test_three"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccCompound"},
				testEvent{Action: "fail", Package: pkg},
			),
			wantResult: Result{
				PassedTests:     []string{"TestAccTwo"},
				SkippedTests:    []string{"TestAccThree"},
				FailedTests:     []string{"TestAccCompound", "TestAccOne"},
				PassedSubtests:  []string{"TestAccCompound__test_one"},
				SkippedSubtests: []string{"TestAccCompound__test_three"},
				FailedSubtests:  []string{"TestAccCompound__test_two"},
			},
		},
		{
			name: "panic in test output",
			output: jsonLines(t,
				testEvent{Action: "output", Package: pkg, Test: "TestAccPanic", Output: "panic: kaboom [recovered, repanicked]\n"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccPanic"},
				testEvent{Action: "fail", Package: pkg},
			),
			wantResult: Result{
				FailedTests: []string{"TestAccPanic"},
				Panics:      []string{"panic: kaboom [recovered, repanicked]"},
			},
		},
		{
			name:     "untargeted reconstructs un-interleaved log including no-op packages",
			output:   interleavedStream,
			targeted: false,
			wantResult: Result{
				PassedTests:    []string{"TestAccOne"},
				FailedTests:    []string{"TestAccCompound"},
				FailedSubtests: []string{"TestAccCompound__step1"},
				BuildFailures:  []string{"corebilling"},
			},
			wantLogParts: []string{
				"broken.go:3: undefined: nope",
				"[no test files]",
				"[no tests to run]",
				"=== RUN   TestAccOne\n--- FAIL: TestAccCompound/step1 (0.50s)\n--- FAIL: TestAccCompound (0.50s)\n--- PASS: TestAccOne (1.00s)\nFAIL\t" + pkg,
				"[build failed]",
			},
		},
		{
			name:     "targeted omits no-op packages and demuxes per-test logs by root test",
			output:   interleavedStream,
			targeted: true,
			wantResult: Result{
				PassedTests:    []string{"TestAccOne"},
				FailedTests:    []string{"TestAccCompound"},
				FailedSubtests: []string{"TestAccCompound__step1"},
				BuildFailures:  []string{"corebilling"},
			},
			wantLogParts: []string{"broken.go:3: undefined: nope", "[build failed]", "TestAccOne"},
			wantNoLog:    []string{"[no test files]", "[no tests to run]"},
			wantTestLogs: map[string]string{
				"TestAccOne":      "=== RUN   TestAccOne\n--- PASS: TestAccOne (1.00s)\n",
				"TestAccCompound": "--- FAIL: TestAccCompound/step1 (0.50s)\n--- FAIL: TestAccCompound (0.50s)\n",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotRes, gotLog, gotTestLogs := parseTestJSON(tc.output, tc.targeted)
			if diff := cmp.Diff(tc.wantResult, gotRes); diff != "" {
				t.Errorf("Result diff (-want +got):\n%s", diff)
			}
			for _, part := range tc.wantLogParts {
				if !strings.Contains(gotLog, part) {
					t.Errorf("buildLog missing %q:\n%s", part, gotLog)
				}
			}
			for _, bad := range tc.wantNoLog {
				if strings.Contains(gotLog, bad) {
					t.Errorf("buildLog should not contain %q:\n%s", bad, gotLog)
				}
			}
			if diff := cmp.Diff(tc.wantTestLogs, gotTestLogs); diff != "" {
				t.Errorf("perTestLogs diff (-want +got):\n%s", diff)
			}
		})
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

type fakeExecRunner struct {
	cwd     string
	runArgs [][]string
	runEnvs []map[string]string
	runFunc func(name string, args []string, env map[string]string) (string, error)
	files   map[string]string
	realFS  bool
	pushed  int
	popped  int
}

func (f *fakeExecRunner) GetCWD() string                               { return f.cwd }
func (f *fakeExecRunner) Copy(src, dest string) error                  { return nil }
func (f *fakeExecRunner) PushDir(path string) error                    { f.pushed++; return nil }
func (f *fakeExecRunner) PopDir() error                                { f.popped++; return nil }
func (f *fakeExecRunner) Walk(root string, fn filepath.WalkFunc) error { return nil }
func (f *fakeExecRunner) Mkdir(path string) error {
	if f.realFS {
		return os.MkdirAll(path, 0755)
	}
	return nil
}
func (f *fakeExecRunner) RemoveAll(path string) error {
	if f.realFS {
		return os.RemoveAll(path)
	}
	for k := range f.files {
		if k == path || strings.HasPrefix(k, path+string(filepath.Separator)) {
			delete(f.files, k)
		}
	}
	return nil
}
func (f *fakeExecRunner) ReadFile(name string) (string, error) { return f.files[name], nil }
func (f *fakeExecRunner) WriteFile(name, data string) error {
	if f.files == nil {
		f.files = make(map[string]string)
	}
	f.files[name] = data
	return nil
}
func (f *fakeExecRunner) MustRun(name string, args []string, env map[string]string) string {
	out, _ := f.Run(name, args, env)
	return out
}
func (f *fakeExecRunner) Run(name string, args []string, env map[string]string) (string, error) {
	f.runArgs = append(f.runArgs, append([]string{name}, args...))
	f.runEnvs = append(f.runEnvs, env)
	if f.runFunc != nil {
		return f.runFunc(name, args, env)
	}
	return "", nil
}

func TestRun_UnifiedModesAndLogs(t *testing.T) {
	const (
		pkgCompute = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute"
		pkgStorage = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/storage"
	)

	rnr := &fakeExecRunner{
		cwd: "/base",
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			if name == "go" && len(args) > 0 && args[0] == "list" {
				return pkgCompute + "\ngithub.com/hashicorp/terraform-provider-google-beta/scripts/tools\n\n" + pkgStorage + "\n", nil
			}
			if name == "go" && len(args) > 0 && args[0] == "test" {
				action, label := "pass", "--- PASS: TestAccCompute_basic\n"
				var runErr error
				if env["VCR_MODE"] == "REPLAYING" && slices.Contains(args, "-run=TestAcc") {
					action, label = "fail", "--- FAIL: TestAccCompute_basic\n"
					runErr = errors.New("exit status 1")
				}
				return jsonLines(t,
					testEvent{Action: "output", Package: pkgStorage, Output: "ok  \t" + pkgStorage + "\t0.01s [no tests to run]\n"},
					testEvent{Action: "pass", Package: pkgStorage},
					testEvent{Action: "output", Package: pkgCompute, Test: "TestAccCompute_basic", Output: label},
					testEvent{Action: action, Package: pkgCompute, Test: "TestAccCompute_basic"},
					testEvent{Action: action, Package: pkgCompute},
				), runErr
			}
			return "", nil
		},
	}

	vt, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", rnr, false)
	if err != nil {
		t.Fatalf("NewTester() error: %v", err)
	}
	vt.SetRepoPath(provider.Beta, "/repo")
	if err := vt.FetchCassettes(provider.Beta, "main", ""); err != nil {
		t.Fatalf("FetchCassettes() error: %v", err)
	}

	// Step 1: Full Replaying, Step 2: Targeted Recording, Step 2b: Targeted Replaying-after-recording.
	replayRes, replayErr := vt.Run(RunOptions{Mode: Replaying, Version: provider.Beta})
	if replayErr == nil || len(replayRes.FailedTests) != 1 {
		t.Fatalf("Step 1 got (%+v, %v), want 1 failed test + error", replayRes, replayErr)
	}
	recRes, recErr := vt.Run(RunOptions{Mode: Recording, Version: provider.Beta, Tests: replayRes.FailedTests})
	if recErr != nil || len(recRes.PassedTests) != 1 {
		t.Fatalf("Step 2 got (%+v, %v), want 1 passed test", recRes, recErr)
	}
	rarRes, rarErr := vt.Run(RunOptions{Mode: Replaying, Version: provider.Beta, Tests: recRes.PassedTests})
	if rarErr != nil || len(rarRes.PassedTests) != 1 {
		t.Fatalf("Step 2b got (%+v, %v), want 1 passed test", rarRes, rarErr)
	}

	// Verify Step 2b overwrote Step 1's replaying_test.log and per-test logs were demuxed.
	if rarLog := rnr.files["/base/testlogs/replaying_test.log"]; strings.Contains(rarLog, "--- FAIL:") || strings.Contains(rarLog, "[no tests to run]") {
		t.Errorf("Step 2b replaying_test.log should overwrite Step 1 and omit no-op packages, got:\n%s", rarLog)
	}
	for _, p := range []string{
		"/base/testlogs/recording_build/TestAccCompute_basic_recording_test.log",
		"/base/testlogs/replaying_build/TestAccCompute_basic_replaying_test.log",
	} {
		if !strings.Contains(rnr.files[p], "--- PASS: TestAccCompute_basic") {
			t.Errorf("expected per-test build log %s, got %q", p, rnr.files[p])
		}
	}

	// Verify go test flags, googleTestDirectory filtering, and balanced PushDir/PopDir.
	wantPhases := []struct{ p, par, run string }{
		{"16", "32", "-run=TestAcc"},
		{"4", "16", "-run=^(TestAccCompute_basic)$"},
		{"16", "32", "-run=^(TestAccCompute_basic)$"},
	}
	phase := 0
	for i, call := range rnr.runArgs {
		if len(call) < 2 || call[0] != "go" || call[1] != "test" {
			continue
		}
		if phase >= len(wantPhases) {
			t.Fatalf("unexpected extra go test call: %v", call)
		}
		w := wantPhases[phase]
		wantPrefix := []string{"go", "test", pkgCompute, pkgStorage, "-json", "-p", w.p, "-parallel", w.par, w.run}
		if diff := cmp.Diff(wantPrefix, call[:len(wantPrefix)]); diff != "" {
			t.Errorf("phase %d args diff (-want +got):\n%s", phase, diff)
		}
		if got := rnr.runEnvs[i]["ACCTEST_PARALLELISM"]; got != w.par {
			t.Errorf("phase %d ACCTEST_PARALLELISM = %q, want %q", phase, got, w.par)
		}
		phase++
	}
	if phase != len(wantPhases) || rnr.pushed != rnr.popped {
		t.Errorf("phases=%d (want %d), pushed=%d popped=%d", phase, len(wantPhases), rnr.pushed, rnr.popped)
	}
}

func TestRun_BatchingAndExecError(t *testing.T) {
	orig := maxTestsPerRun
	maxTestsPerRun = 2
	defer func() { maxTestsPerRun = orig }()

	const pkg = "pkg/compute"
	var runFlags []string
	rnr := &fakeExecRunner{
		cwd: "/base",
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			for _, a := range args {
				if strings.HasPrefix(a, "-run=") {
					runFlags = append(runFlags, a)
				}
			}
			if len(runFlags) == 1 {
				return jsonLines(t,
					testEvent{Action: "fail", Package: pkg, Test: "TestAccA"},
					testEvent{Action: "pass", Package: pkg, Test: "TestAccB"},
					testEvent{Action: "fail", Package: pkg},
				), errors.New("exit status 1")
			}
			return jsonLines(t,
				testEvent{Action: "pass", Package: pkg, Test: "TestAccC"},
				testEvent{Action: "pass", Package: pkg},
			), nil
		},
	}
	vt, _ := NewTester(map[string]string{}, "c", "l", rnr, false)
	vt.SetRepoPath(provider.Beta, "/repo")

	res, err := vt.Run(RunOptions{Mode: Recording, Version: provider.Beta, TestDirs: []string{pkg}, Tests: []string{"TestAccA", "TestAccB", "TestAccC"}})
	if err == nil {
		t.Fatal("expected error from batch 1")
	}
	if diff := cmp.Diff([]string{"-run=^(TestAccA|TestAccB)$", "-run=^(TestAccC)$"}, runFlags); diff != "" {
		t.Errorf("batch -run flags diff (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(Result{PassedTests: []string{"TestAccB", "TestAccC"}, FailedTests: []string{"TestAccA"}}, res); diff != "" {
		t.Errorf("merged Result diff (-want +got):\n%s", diff)
	}

	// Non-JSON exec failure writes error text to build log.
	rnrErr := &fakeExecRunner{cwd: "/base", runFunc: func(string, []string, map[string]string) (string, error) { return "", errors.New("exec not found") }}
	vtErr, _ := NewTester(map[string]string{}, "c", "l", rnrErr, false)
	vtErr.SetRepoPath(provider.Beta, "/repo")
	if _, err := vtErr.Run(RunOptions{Mode: Recording, Version: provider.Beta, TestDirs: []string{pkg}, Tests: []string{"TestAccA"}}); err == nil {
		t.Fatal("expected exec error")
	}
	if !strings.Contains(rnrErr.files["/base/testlogs/recording_test.log"], "Error recording tests:") {
		t.Errorf("expected error text in log, got %q", rnrErr.files["/base/testlogs/recording_test.log"])
	}
}

func TestRun_AsyncUploadCassettes(t *testing.T) {
	baseDir := t.TempDir()
	uploaded := make(chan string, 1)

	rnr := &fakeExecRunner{
		cwd:    baseDir,
		realFS: true,
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			if err := os.WriteFile(filepath.Join(env["VCR_PATH"], "TestAccAsync.yaml"), []byte("ok\n"), 0644); err != nil {
				return "", err
			}
			select {
			case <-uploaded:
			case <-time.After(3 * time.Second):
				return "", errors.New("timed out waiting for async upload")
			}
			return jsonLines(t, testEvent{Action: "pass", Package: "pkg/a", Test: "TestAccAsync"}, testEvent{Action: "pass", Package: "pkg/a"}), nil
		},
	}

	vt, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", rnr, true)
	if err != nil {
		t.Fatalf("NewTester() error: %v", err)
	}
	vt.SetRepoPath(provider.Beta, baseDir)
	var gotHead, gotFile string
	vt.uploadFunc = func(head string, version provider.Version, fileName string) error {
		gotHead, gotFile = head, fileName
		uploaded <- fileName
		return nil
	}

	res, err := vt.Run(RunOptions{Mode: Recording, Version: provider.Beta, TestDirs: []string{"pkg/a"}, Tests: []string{"TestAccAsync"}, UploadBranchName: "auto-pr-42"})
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if diff := cmp.Diff(Result{PassedTests: []string{"TestAccAsync"}}, res); diff != "" {
		t.Fatalf("Run() result diff (-want +got):\n%s", diff)
	}
	if gotHead != "auto-pr-42" || filepath.Base(gotFile) != "TestAccAsync.yaml" {
		t.Errorf("unexpected async upload: head=%q file=%q", gotHead, gotFile)
	}
}

func TestRun_RealGoTestJSON(t *testing.T) {
	baseDir := t.TempDir()
	repoDir := filepath.Join(baseDir, "repo")
	files := map[string]string{
		"go.mod":              "module example.com/vcrprobe\n\ngo 1.26.0\n",
		"notest/a.go":         "package notest\nfunc F() {}\n",
		"nomatch/a_test.go":   "package nomatch\nimport \"testing\"\nfunc TestOther(t *testing.T) {}\n",
		"panicpkg/a_test.go":  "package panicpkg\nimport \"testing\"\nfunc TestAccPanic(t *testing.T) { panic(\"kaboom\") }\n",
		"buildfail/a_test.go": "package buildfail\nimport \"testing\"\nfunc TestAccBroken(t *testing.T) { undefinedFn() }\n",
		"okpkg/a_test.go": `package okpkg
import "testing"
func TestAccPass(t *testing.T) { t.Log("ok") }
func TestAccCompound(t *testing.T) {
	t.Run("sub_pass", func(t *testing.T) {})
	t.Run("sub_fail", func(t *testing.T) { t.Errorf("sub boom") })
}
`,
	}
	for rel, content := range files {
		full := filepath.Join(repoDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	rnr, err := exec.NewRunner()
	if err != nil {
		t.Fatal(err)
	}
	if err := rnr.PushDir(baseDir); err != nil {
		t.Fatal(err)
	}
	defer rnr.PopDir()

	vt, err := NewTester(map[string]string{
		"PATH": os.Getenv("PATH"), "HOME": os.Getenv("HOME"),
		"GOPATH": os.Getenv("GOPATH"), "GOCACHE": os.Getenv("GOCACHE"), "GOWORK": "off",
	}, "c", "l", rnr, false)
	if err != nil {
		t.Fatal(err)
	}
	vt.SetRepoPath(provider.Beta, repoDir)

	res, runErr := vt.Run(RunOptions{
		Mode: Recording, Version: provider.Beta,
		TestDirs: []string{"./okpkg", "./nomatch", "./notest"},
		Tests:    []string{"TestAccPass", "TestAccCompound"},
	})
	if runErr == nil {
		t.Fatal("expected error due to sub_fail")
	}
	want := Result{
		PassedTests: []string{"TestAccPass"}, FailedTests: []string{"TestAccCompound"},
		PassedSubtests: []string{"TestAccCompound__sub_pass"}, FailedSubtests: []string{"TestAccCompound__sub_fail"},
	}
	if diff := cmp.Diff(want, res); diff != "" {
		t.Errorf("Result diff (-want +got):\n%s", diff)
	}
	recLog, _ := os.ReadFile(filepath.Join(baseDir, "testlogs", "recording_test.log"))
	if strings.Contains(string(recLog), "[no tests to run]") || strings.Contains(string(recLog), "[no test files]") {
		t.Errorf("recording_test.log should omit no-op packages:\n%s", recLog)
	}
	compoundLog, err := os.ReadFile(filepath.Join(baseDir, "testlogs", "recording_build", "TestAccCompound_recording_test.log"))
	if err != nil || !strings.Contains(string(compoundLog), "sub boom") || strings.Contains(string(compoundLog), "TestAccPass") {
		t.Errorf("unexpected per-test compound log (err=%v):\n%s", err, compoundLog)
	}

	errRes, _ := vt.Run(RunOptions{Mode: Recording, Version: provider.Beta, TestDirs: []string{"./panicpkg", "./buildfail"}})
	if len(errRes.Panics) != 1 || !strings.HasPrefix(errRes.Panics[0], "panic: kaboom") {
		t.Errorf("expected panic: kaboom, got %v", errRes.Panics)
	}
	if diff := cmp.Diff([]string{"buildfail"}, errRes.BuildFailures); diff != "" {
		t.Errorf("BuildFailures diff (-want +got):\n%s", diff)
	}
}

func TestFetchCassettes_BaseBranchValidation(t *testing.T) {
	for _, tc := range []struct {
		baseBranch string
		wantErr    bool
		wantCalls  [][]string
	}{
		{
			baseBranch: "main",
			wantCalls: [][]string{
				{"gcloud", "storage", "cp", "gs://ci-vcr-cassettes/beta/fixtures/*", "/base/cassettes/beta"},
				{"gcloud", "storage", "cp", "gs://ci-vcr-cassettes/beta/refs/heads/auto-pr-123/fixtures/*", "/base/cassettes/beta"},
			},
		},
		{
			baseBranch: "FEATURE-BRANCH-major-release-8.0.0",
			wantCalls: [][]string{
				{"gcloud", "storage", "cp", "gs://ci-vcr-cassettes/beta/fixtures/*", "/base/cassettes/beta"},
				{"gcloud", "storage", "cp", "gs://ci-vcr-cassettes/beta/refs/branches/FEATURE-BRANCH-major-release-8.0.0/fixtures/*", "/base/cassettes/beta"},
				{"gcloud", "storage", "cp", "gs://ci-vcr-cassettes/beta/refs/heads/auto-pr-123/fixtures/*", "/base/cassettes/beta"},
			},
		},
		{baseBranch: "FEATURE-BRANCH-foo/*", wantErr: true},
		{baseBranch: "--evil", wantErr: true},
		{baseBranch: "arbitrary-branch", wantErr: true},
	} {
		t.Run(tc.baseBranch, func(t *testing.T) {
			rnr := &fakeExecRunner{cwd: "/base"}
			vt, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", rnr, false)
			if err != nil {
				t.Fatalf("NewTester() error: %v", err)
			}
			err = vt.FetchCassettes(provider.Beta, tc.baseBranch, "auto-pr-123")
			if (err != nil) != tc.wantErr {
				t.Fatalf("FetchCassettes(%q) error = %v, wantErr %v", tc.baseBranch, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.wantCalls, rnr.runArgs); diff != "" {
				t.Errorf("FetchCassettes(%q) commands diff (-want +got):\n%s", tc.baseBranch, diff)
			}
		})
	}
}
