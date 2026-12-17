package vcr

import (
	"encoding/json"
	"errors"
	"fmt"
	"magician/exec"
	"magician/provider"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

func TestCollectResults(t *testing.T) {
	const pkg = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/svc"
	const coreBillingPkg = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/corebilling"

	for _, test := range []struct {
		name     string
		output   string
		expected Result
	}{
		{
			name: "no compound tests",
			output: jsonLines(t,
				testEvent{Action: "fail", Package: pkg, Test: "TestAccServiceOneResourceOne"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceOneResourceTwo"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceOne"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceTwo"},
				testEvent{Action: "skip", Package: pkg, Test: "TestAccServiceTwoSkipped"},
				// Non-TestAcc helper test should be ignored.
				testEvent{Action: "pass", Package: pkg, Test: "TestUnitHelper"},
				testEvent{Action: "fail", Package: pkg},
			),
			expected: Result{
				PassedTests:  []string{"TestAccServiceOneResourceTwo", "TestAccServiceTwoResourceOne", "TestAccServiceTwoResourceTwo"},
				SkippedTests: []string{"TestAccServiceTwoSkipped"},
				FailedTests:  []string{"TestAccServiceOneResourceOne"},
			},
		},
		{
			name: "compound tests and nested subtests",
			output: jsonLines(t,
				testEvent{Action: "fail", Package: pkg, Test: "TestAccServiceOneResourceOne"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceOneResourceTwo/test_one"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccServiceOneResourceTwo/test_two"},
				// Deeply nested subtests should not break compoundTest's 2-part "__" invariant.
				testEvent{Action: "fail", Package: pkg, Test: "TestAccServiceOneResourceTwo/test_two/nested"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccServiceOneResourceTwo"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceOne/test_one"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceOne/test_two"},
				testEvent{Action: "skip", Package: pkg, Test: "TestAccServiceTwoResourceOne/test_three"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceOne"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceTwo"},
				testEvent{Action: "fail", Package: pkg},
			),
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
				SkippedSubtests: []string{"TestAccServiceTwoResourceOne__test_three"},
				FailedSubtests:  []string{"TestAccServiceOneResourceTwo__test_two"},
			},
		},
		{
			name: "build failure alongside passing package",
			output: jsonLines(t,
				testEvent{Action: "build-output", ImportPath: coreBillingPkg + " [" + coreBillingPkg + ".test]", Output: "# " + coreBillingPkg + "\n"},
				testEvent{Action: "build-output", ImportPath: coreBillingPkg + " [" + coreBillingPkg + ".test]", Output: "foo_test.go:10: undefined: bar\n"},
				testEvent{Action: "build-fail", ImportPath: coreBillingPkg + " [" + coreBillingPkg + ".test]"},
				testEvent{Action: "output", Package: coreBillingPkg, Output: "FAIL\t" + coreBillingPkg + " [build failed]\n"},
				testEvent{Action: "fail", Package: coreBillingPkg, FailedBuild: coreBillingPkg + " [" + coreBillingPkg + ".test]"},
				testEvent{Action: "pass", Package: pkg, Test: "TestAccServiceTwoResourceOne"},
				testEvent{Action: "pass", Package: pkg},
			),
			expected: Result{
				PassedTests:   []string{"TestAccServiceTwoResourceOne"},
				BuildFailures: []string{"corebilling"},
			},
		},
		{
			name: "panic in test",
			output: jsonLines(t,
				testEvent{Action: "run", Package: pkg, Test: "TestAccPanic"},
				testEvent{Action: "output", Package: pkg, Test: "TestAccPanic", Output: "=== RUN   TestAccPanic\n"},
				testEvent{Action: "output", Package: pkg, Test: "TestAccPanic", Output: "--- FAIL: TestAccPanic (0.00s)\n"},
				testEvent{Action: "output", Package: pkg, Test: "TestAccPanic", Output: "panic: kaboom [recovered, repanicked]\n"},
				testEvent{Action: "output", Package: pkg, Test: "TestAccPanic", Output: "goroutine 7 [running]:\n"},
				testEvent{Action: "fail", Package: pkg, Test: "TestAccPanic"},
				testEvent{Action: "fail", Package: pkg},
			),
			expected: Result{
				FailedTests: []string{"TestAccPanic"},
				Panics:      []string{"panic: kaboom [recovered, repanicked]"},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if diff := cmp.Diff(test.expected, collectResult(test.output)); diff != "" {
				t.Errorf("collectResult() got unexpected diff (-want +got):\n%s", diff)
			}
		})
	}
}

func TestJSONResultCollector_LogReconstructionAndDemux(t *testing.T) {
	const (
		pkgA         = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute"
		pkgB         = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/vertexai"
		pkgNoMatch   = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/storage"
		pkgNoFiles   = "github.com/hashicorp/terraform-provider-google-beta/version"
		pkgBuildFail = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/corebilling"
	)

	// Interleave events from multiple packages just like `go test -json -p 16`.
	stream := jsonLines(t,
		testEvent{Action: "build-output", ImportPath: pkgBuildFail + " [" + pkgBuildFail + ".test]", Output: "# corebilling\n"},
		testEvent{Action: "build-output", ImportPath: pkgBuildFail + " [" + pkgBuildFail + ".test]", Output: "broken.go:3: undefined: nope\n"},
		testEvent{Action: "build-fail", ImportPath: pkgBuildFail + " [" + pkgBuildFail + ".test]"},
		testEvent{Action: "output", Package: pkgA, Test: "TestAccCompute_basic", Output: "=== RUN   TestAccCompute_basic\n"},
		testEvent{Action: "output", Package: pkgB, Test: "TestAccVertex_compound", Output: "=== RUN   TestAccVertex_compound\n"},
		testEvent{Action: "output", Package: pkgNoFiles, Output: "?   \t" + pkgNoFiles + "\t[no test files]\n"},
		testEvent{Action: "skip", Package: pkgNoFiles},
		testEvent{Action: "output", Package: pkgNoMatch, Output: "testing: warning: no tests to run\n"},
		testEvent{Action: "output", Package: pkgB, Test: "TestAccVertex_compound/step1", Output: "=== RUN   TestAccVertex_compound/step1\n"},
		testEvent{Action: "output", Package: pkgA, Test: "TestAccCompute_basic", Output: "--- PASS: TestAccCompute_basic (1.00s)\n"},
		testEvent{Action: "pass", Package: pkgA, Test: "TestAccCompute_basic"},
		testEvent{Action: "output", Package: pkgNoMatch, Output: "ok  \t" + pkgNoMatch + "\t0.01s [no tests to run]\n"},
		testEvent{Action: "pass", Package: pkgNoMatch},
		testEvent{Action: "output", Package: pkgA, Output: "ok  \t" + pkgA + "\t1.01s\n"},
		testEvent{Action: "pass", Package: pkgA},
		testEvent{Action: "output", Package: pkgB, Test: "TestAccVertex_compound/step1", Output: "--- FAIL: TestAccVertex_compound/step1 (0.50s)\n"},
		testEvent{Action: "fail", Package: pkgB, Test: "TestAccVertex_compound/step1"},
		testEvent{Action: "output", Package: pkgB, Test: "TestAccVertex_compound", Output: "--- FAIL: TestAccVertex_compound (0.50s)\n"},
		testEvent{Action: "fail", Package: pkgB, Test: "TestAccVertex_compound"},
		testEvent{Action: "output", Package: pkgB, Output: "FAIL\t" + pkgB + "\t0.51s\n"},
		testEvent{Action: "fail", Package: pkgB},
		testEvent{Action: "output", Package: pkgBuildFail, Output: "FAIL\t" + pkgBuildFail + " [build failed]\n"},
		testEvent{Action: "fail", Package: pkgBuildFail, FailedBuild: pkgBuildFail + " [" + pkgBuildFail + ".test]"},
	)

	t.Run("untargeted keeps all packages un-interleaved", func(t *testing.T) {
		c := newJSONResultCollector(false)
		if !c.consume(stream) {
			t.Fatal("consume() returned sawJSON=false, want true")
		}
		wantLog := strings.Join([]string{
			"# corebilling",
			"broken.go:3: undefined: nope",
			"?   \t" + pkgNoFiles + "\t[no test files]",
			"testing: warning: no tests to run",
			"ok  \t" + pkgNoMatch + "\t0.01s [no tests to run]",
			"=== RUN   TestAccCompute_basic",
			"--- PASS: TestAccCompute_basic (1.00s)",
			"ok  \t" + pkgA + "\t1.01s",
			"=== RUN   TestAccVertex_compound",
			"=== RUN   TestAccVertex_compound/step1",
			"--- FAIL: TestAccVertex_compound/step1 (0.50s)",
			"--- FAIL: TestAccVertex_compound (0.50s)",
			"FAIL\t" + pkgB + "\t0.51s",
			"FAIL\t" + pkgBuildFail + " [build failed]",
			"",
		}, "\n")
		if diff := cmp.Diff(wantLog, c.buildLog.String()); diff != "" {
			t.Errorf("buildLog diff (-want +got):\n%s", diff)
		}
		if len(c.testLogs) != 0 {
			t.Errorf("expected no per-test logs when untargeted, got %d", len(c.testLogs))
		}
	})

	t.Run("targeted omits no-op packages and demuxes per-test logs by root test", func(t *testing.T) {
		c := newJSONResultCollector(true)
		if !c.consume(stream) {
			t.Fatal("consume() returned sawJSON=false, want true")
		}
		gotLog := c.buildLog.String()
		if strings.Contains(gotLog, "[no tests to run]") {
			t.Errorf("targeted buildLog should omit [no tests to run], got:\n%s", gotLog)
		}
		if strings.Contains(gotLog, "[no test files]") {
			t.Errorf("targeted buildLog should omit [no test files], got:\n%s", gotLog)
		}
		if !strings.Contains(gotLog, "broken.go:3: undefined: nope") || !strings.Contains(gotLog, "[build failed]") {
			t.Errorf("targeted buildLog should preserve build failures, got:\n%s", gotLog)
		}

		wantComputeLog := "=== RUN   TestAccCompute_basic\n--- PASS: TestAccCompute_basic (1.00s)\n"
		if diff := cmp.Diff(wantComputeLog, c.testLogs["TestAccCompute_basic"].String()); diff != "" {
			t.Errorf("TestAccCompute_basic log diff (-want +got):\n%s", diff)
		}
		wantVertexLog := "=== RUN   TestAccVertex_compound\n=== RUN   TestAccVertex_compound/step1\n--- FAIL: TestAccVertex_compound/step1 (0.50s)\n--- FAIL: TestAccVertex_compound (0.50s)\n"
		if diff := cmp.Diff(wantVertexLog, c.testLogs["TestAccVertex_compound"].String()); diff != "" {
			t.Errorf("TestAccVertex_compound log diff (-want +got):\n%s", diff)
		}
		if len(c.testLogs) != 2 {
			t.Errorf("expected 2 demuxed per-test logs, got %d", len(c.testLogs))
		}
	})
}

func TestBuildRunPatterns(t *testing.T) {
	if diff := cmp.Diff([]string{"-run=TestAcc"}, buildRunPatterns(nil, maxRunArgBytes)); diff != "" {
		t.Errorf("buildRunPatterns(nil) diff (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"-run=^(TestAccA)$"}, buildRunPatterns([]string{"TestAccA"}, maxRunArgBytes)); diff != "" {
		t.Errorf("buildRunPatterns(single) diff (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"-run=^(TestAccA|TestAccB)$"}, buildRunPatterns([]string{"TestAccA", "TestAccB"}, maxRunArgBytes)); diff != "" {
		t.Errorf("buildRunPatterns(two) diff (-want +got):\n%s", diff)
	}

	// Verify exact boundary chunking with a small cap.
	// "-run=^(TestAcc1|TestAcc2)$" is 26 bytes.
	gotSmall := buildRunPatterns([]string{"TestAcc1", "TestAcc2", "TestAcc3"}, 26)
	wantSmall := []string{"-run=^(TestAcc1|TestAcc2)$", "-run=^(TestAcc3)$"}
	if diff := cmp.Diff(wantSmall, gotSmall); diff != "" {
		t.Errorf("buildRunPatterns(small cap) diff (-want +got):\n%s", diff)
	}

	// Verify >64 KiB test list chunks safely below maxRunArgBytes without losing tests.
	const numTests = 1500
	manyTests := make([]string, numTests)
	for i := range manyTests {
		manyTests[i] = fmt.Sprintf("TestAccComputeInstance_veryLongAcceptanceTestName_%04d", i)
	}
	patterns := buildRunPatterns(manyTests, maxRunArgBytes)
	if len(patterns) < 2 {
		t.Fatalf("expected >= 2 batches for %d long tests, got %d", numTests, len(patterns))
	}
	var seen []string
	for i, p := range patterns {
		if len(p) > maxRunArgBytes {
			t.Errorf("batch %d length %d exceeds maxRunArgBytes %d", i, len(p), maxRunArgBytes)
		}
		if !strings.HasPrefix(p, "-run=^(") || !strings.HasSuffix(p, ")$") {
			t.Errorf("batch %d has unexpected format: %q", i, p)
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(p, "-run=^("), ")$")
		seen = append(seen, strings.Split(inner, "|")...)
	}
	if diff := cmp.Diff(manyTests, seen); diff != "" {
		t.Errorf("round-tripped tests across batches diff (-want +got):\n%s", diff)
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
	mu      sync.Mutex
	cwd     string
	runArgs [][]string
	runEnvs []map[string]string
	runFunc func(name string, args []string, env map[string]string) (string, error)
	files   map[string]string
	mkdirs  []string
	removed []string
	popped  int
	pushed  int
}

func (f *fakeExecRunner) GetCWD() string              { return f.cwd }
func (f *fakeExecRunner) Copy(src, dest string) error { return nil }
func (f *fakeExecRunner) Mkdir(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mkdirs = append(f.mkdirs, path)
	return nil
}
func (f *fakeExecRunner) RemoveAll(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, path)
	for k := range f.files {
		if k == path || strings.HasPrefix(k, path+string(filepath.Separator)) {
			delete(f.files, k)
		}
	}
	return nil
}
func (f *fakeExecRunner) PushDir(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushed++
	return nil
}
func (f *fakeExecRunner) PopDir() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.popped++
	return nil
}
func (f *fakeExecRunner) Walk(root string, fn filepath.WalkFunc) error { return nil }
func (f *fakeExecRunner) ReadFile(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files == nil {
		return "", nil
	}
	return f.files[name], nil
}
func (f *fakeExecRunner) WriteFile(name, data string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	call := append([]string{name}, args...)
	envCopy := make(map[string]string, len(env))
	for k, v := range env {
		envCopy[k] = v
	}
	f.mu.Lock()
	f.runArgs = append(f.runArgs, call)
	f.runEnvs = append(f.runEnvs, envCopy)
	fn := f.runFunc
	f.mu.Unlock()
	if fn != nil {
		return fn(name, args, envCopy)
	}
	return "", nil
}

func TestGoogleTestDirectory(t *testing.T) {
	rnr := &fakeExecRunner{
		cwd: "/base",
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			return strings.Join([]string{
				"github.com/hashicorp/terraform-provider-google-beta",
				"github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute",
				"github.com/hashicorp/terraform-provider-google-beta/scripts/tools",
				"   ",
				"github.com/hashicorp/terraform-provider-google-beta/google-beta/services/storage",
				"",
			}, "\n"), nil
		},
	}
	vt, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", rnr, false)
	if err != nil {
		t.Fatalf("NewTester() error: %v", err)
	}
	got, err := vt.googleTestDirectory()
	if err != nil {
		t.Fatalf("googleTestDirectory() error: %v", err)
	}
	want := []string{
		"github.com/hashicorp/terraform-provider-google-beta",
		"github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute",
		"github.com/hashicorp/terraform-provider-google-beta/google-beta/services/storage",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("googleTestDirectory() diff (-want +got):\n%s", diff)
	}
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
				return pkgCompute + "\n" + pkgStorage + "\n", nil
			}
			if name == "go" && len(args) > 0 && args[0] == "test" {
				switch {
				case env["VCR_MODE"] == "REPLAYING" && slices.Contains(args, "-run=TestAcc"):
					out := jsonLines(t,
						testEvent{Action: "output", Package: pkgStorage, Output: "ok  \t" + pkgStorage + "\t0.01s [no tests to run]\n"},
						testEvent{Action: "pass", Package: pkgStorage},
						testEvent{Action: "output", Package: pkgCompute, Test: "TestAccCompute_basic", Output: "=== RUN   TestAccCompute_basic\n--- FAIL: TestAccCompute_basic (1.00s)\n"},
						testEvent{Action: "fail", Package: pkgCompute, Test: "TestAccCompute_basic"},
						testEvent{Action: "output", Package: pkgCompute, Output: "FAIL\t" + pkgCompute + "\t1.01s\n"},
						testEvent{Action: "fail", Package: pkgCompute},
					)
					return out, fmt.Errorf("error running go: exit status 1\nstdout:\n%sstderr:\n", out)
				case env["VCR_MODE"] == "RECORDING":
					return jsonLines(t,
						testEvent{Action: "output", Package: pkgStorage, Output: "ok  \t" + pkgStorage + "\t0.01s [no tests to run]\n"},
						testEvent{Action: "pass", Package: pkgStorage},
						testEvent{Action: "output", Package: pkgCompute, Test: "TestAccCompute_basic", Output: "=== RUN   TestAccCompute_basic\n--- PASS: TestAccCompute_basic (2.00s)\n"},
						testEvent{Action: "pass", Package: pkgCompute, Test: "TestAccCompute_basic"},
						testEvent{Action: "output", Package: pkgCompute, Output: "ok  \t" + pkgCompute + "\t2.01s\n"},
						testEvent{Action: "pass", Package: pkgCompute},
					), nil
				case env["VCR_MODE"] == "REPLAYING":
					return jsonLines(t,
						testEvent{Action: "output", Package: pkgStorage, Output: "ok  \t" + pkgStorage + "\t0.01s [no tests to run]\n"},
						testEvent{Action: "pass", Package: pkgStorage},
						testEvent{Action: "output", Package: pkgCompute, Test: "TestAccCompute_basic", Output: "=== RUN   TestAccCompute_basic\n--- PASS: TestAccCompute_basic (0.50s)\n"},
						testEvent{Action: "pass", Package: pkgCompute, Test: "TestAccCompute_basic"},
						testEvent{Action: "output", Package: pkgCompute, Output: "ok  \t" + pkgCompute + "\t0.51s\n"},
						testEvent{Action: "pass", Package: pkgCompute},
					), nil
				}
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

	// Step 1: Full Replaying (-p 16 -parallel 32 -run=TestAcc).
	replayRes, replayErr := vt.Run(RunOptions{Mode: Replaying, Version: provider.Beta})
	if replayErr == nil {
		t.Fatal("expected replay error for failing test")
	}
	if diff := cmp.Diff(Result{FailedTests: []string{"TestAccCompute_basic"}}, replayRes); diff != "" {
		t.Errorf("Step 1 result diff (-want +got):\n%s", diff)
	}
	step1Log := rnr.files["/base/testlogs/replaying_test.log"]
	if !strings.Contains(step1Log, "[no tests to run]") || !strings.Contains(step1Log, "--- FAIL: TestAccCompute_basic") {
		t.Errorf("unexpected Step 1 replaying_test.log:\n%s", step1Log)
	}

	// Step 2: Targeted Recording (-p 4 -parallel 16 -run=^(TestAccCompute_basic)$).
	recRes, recErr := vt.Run(RunOptions{
		Mode:    Recording,
		Version: provider.Beta,
		Tests:   replayRes.FailedTests,
	})
	if recErr != nil {
		t.Fatalf("Step 2 unexpected error: %v", recErr)
	}
	if diff := cmp.Diff(Result{PassedTests: []string{"TestAccCompute_basic"}}, recRes); diff != "" {
		t.Errorf("Step 2 result diff (-want +got):\n%s", diff)
	}
	recLog := rnr.files["/base/testlogs/recording_test.log"]
	if strings.Contains(recLog, "[no tests to run]") {
		t.Errorf("Step 2 recording_test.log should omit no-op packages, got:\n%s", recLog)
	}
	perTestRecLog := rnr.files["/base/testlogs/recording_build/TestAccCompute_basic_recording_test.log"]
	if !strings.Contains(perTestRecLog, "--- PASS: TestAccCompute_basic (2.00s)") {
		t.Errorf("unexpected per-test recording build log: %q", perTestRecLog)
	}

	// Step 2b: Targeted Replaying-after-recording (-p 16 -parallel 32) overwrites replaying_test.log.
	rarRes, rarErr := vt.Run(RunOptions{
		Mode:    Replaying,
		Version: provider.Beta,
		Tests:   recRes.PassedTests,
	})
	if rarErr != nil {
		t.Fatalf("Step 2b unexpected error: %v", rarErr)
	}
	if diff := cmp.Diff(Result{PassedTests: []string{"TestAccCompute_basic"}}, rarRes); diff != "" {
		t.Errorf("Step 2b result diff (-want +got):\n%s", diff)
	}
	rarLog := rnr.files["/base/testlogs/replaying_test.log"]
	if strings.Contains(rarLog, "--- FAIL: TestAccCompute_basic") || strings.Contains(rarLog, "[no tests to run]") {
		t.Errorf("Step 2b should overwrite Step 1 replaying_test.log and omit no-op packages, got:\n%s", rarLog)
	}
	perTestRarLog := rnr.files["/base/testlogs/replaying_build/TestAccCompute_basic_replaying_test.log"]
	if !strings.Contains(perTestRarLog, "--- PASS: TestAccCompute_basic (0.50s)") {
		t.Errorf("unexpected per-test replaying build log: %q", perTestRarLog)
	}

	// Verify exact go test flags and ACCTEST_PARALLELISM for all 3 phases.
	type goTestCall struct {
		args []string
		env  map[string]string
	}
	var goTestCalls []goTestCall
	for i, call := range rnr.runArgs {
		if len(call) >= 2 && call[0] == "go" && call[1] == "test" {
			goTestCalls = append(goTestCalls, goTestCall{args: call, env: rnr.runEnvs[i]})
		}
	}
	if len(goTestCalls) != 3 {
		t.Fatalf("expected 3 go test calls across all 3 phases, got %d: %v", len(goTestCalls), goTestCalls)
	}
	assertCallFlags := func(idx int, wantP, wantParallel, wantRun string) {
		t.Helper()
		args := goTestCalls[idx].args
		if !slices.Contains(args, "-json") {
			t.Errorf("call %d missing -json: %v", idx, args)
		}
		if slices.Contains(args, "-v") {
			t.Errorf("call %d should not pass redundant -v alongside -json: %v", idx, args)
		}
		if pIdx := slices.Index(args, "-p"); pIdx < 0 || args[pIdx+1] != wantP {
			t.Errorf("call %d -p = got %v, want %s", idx, args, wantP)
		}
		if parIdx := slices.Index(args, "-parallel"); parIdx < 0 || args[parIdx+1] != wantParallel {
			t.Errorf("call %d -parallel = got %v, want %s", idx, args, wantParallel)
		}
		if !slices.Contains(args, wantRun) {
			t.Errorf("call %d missing %s in %v", idx, wantRun, args)
		}
		if gotEnv := goTestCalls[idx].env["ACCTEST_PARALLELISM"]; gotEnv != wantParallel {
			t.Errorf("call %d ACCTEST_PARALLELISM = %q, want %q", idx, gotEnv, wantParallel)
		}
	}
	assertCallFlags(0, "16", "32", "-run=TestAcc")
	assertCallFlags(1, "4", "16", "-run=^(TestAccCompute_basic)$")
	assertCallFlags(2, "16", "32", "-run=^(TestAccCompute_basic)$")

	if rnr.pushed != rnr.popped {
		t.Errorf("unbalanced PushDir/PopDir: pushed=%d popped=%d", rnr.pushed, rnr.popped)
	}
}

func TestRun_MultiBatchAndErrorFallback(t *testing.T) {
	const pkg = "github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute"
	const numTests = 1500
	manyTests := make([]string, numTests)
	for i := range manyTests {
		manyTests[i] = fmt.Sprintf("TestAccComputeInstance_veryLongAcceptanceTestName_%04d", i)
	}

	batchIdx := 0
	rnr := &fakeExecRunner{
		cwd: "/base",
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			if name == "go" && len(args) > 0 && args[0] == "test" {
				batchIdx++
				if batchIdx == 1 {
					out := jsonLines(t,
						testEvent{Action: "output", Package: pkg, Test: manyTests[0], Output: "--- FAIL: " + manyTests[0] + " (1.00s)\n"},
						testEvent{Action: "fail", Package: pkg, Test: manyTests[0]},
						testEvent{Action: "output", Package: pkg, Output: "FAIL\t" + pkg + "\t1.01s\n"},
						testEvent{Action: "fail", Package: pkg},
					)
					return out, fmt.Errorf("error running go: exit status 1\nstdout:\n%sstderr:\nwarning from stderr\n", out)
				}
				return jsonLines(t,
					testEvent{Action: "output", Package: pkg, Test: manyTests[numTests-1], Output: "--- PASS: " + manyTests[numTests-1] + " (1.00s)\n"},
					testEvent{Action: "pass", Package: pkg, Test: manyTests[numTests-1]},
					testEvent{Action: "output", Package: pkg, Output: "ok  \t" + pkg + "\t1.01s\n"},
					testEvent{Action: "pass", Package: pkg},
				), nil
			}
			return "", nil
		},
	}

	vt, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", rnr, false)
	if err != nil {
		t.Fatalf("NewTester() error: %v", err)
	}
	vt.SetRepoPath(provider.Beta, "/repo")

	res, runErr := vt.Run(RunOptions{
		Mode:     Recording,
		Version:  provider.Beta,
		TestDirs: []string{pkg},
		Tests:    manyTests,
	})
	if runErr == nil {
		t.Fatal("expected error from batch 1 failure")
	}
	if batchIdx < 2 {
		t.Fatalf("expected >= 2 go test batches, got %d", batchIdx)
	}
	wantRes := Result{
		PassedTests: []string{manyTests[numTests-1]},
		FailedTests: []string{manyTests[0]},
	}
	if diff := cmp.Diff(wantRes, res); diff != "" {
		t.Errorf("merged Result diff (-want +got):\n%s", diff)
	}
	buildLog := rnr.files["/base/testlogs/recording_test.log"]
	if !strings.Contains(buildLog, "warning from stderr") {
		t.Errorf("expected stderr to be preserved in recording_test.log, got:\n%s", buildLog)
	}
	if strings.Contains(buildLog, `"Action":`) {
		t.Errorf("recording_test.log should not contain raw JSON, got:\n%s", buildLog)
	}

	// Verify non-JSON exec failure writes the error to the log file.
	rnrErr := &fakeExecRunner{
		cwd: "/base",
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			return "", errors.New("path error running go: exec not found")
		},
	}
	vtErr, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", rnrErr, false)
	if err != nil {
		t.Fatalf("NewTester() error: %v", err)
	}
	vtErr.SetRepoPath(provider.Beta, "/repo")
	_, err = vtErr.Run(RunOptions{Mode: Recording, Version: provider.Beta, TestDirs: []string{pkg}, Tests: []string{"TestAccA"}})
	if err == nil {
		t.Fatal("expected error when go fails to exec")
	}
	if gotLog := rnrErr.files["/base/testlogs/recording_test.log"]; !strings.Contains(gotLog, "Error recording tests:") {
		t.Errorf("expected error log on non-JSON failure, got %q", gotLog)
	}
}

func TestRun_AsyncUploadCassettes(t *testing.T) {
	baseDir := t.TempDir()
	uploaded := make(chan string, 1)

	rnr := &fakeExecRunner{
		cwd: baseDir,
		runFunc: func(name string, args []string, env map[string]string) (string, error) {
			if name == "go" && len(args) > 0 && args[0] == "test" {
				cassetteFile := filepath.Join(env["VCR_PATH"], "TestAccAsync.yaml")
				if err := os.WriteFile(cassetteFile, []byte("recorded: true\n"), 0644); err != nil {
					return "", err
				}
				select {
				case <-uploaded:
				case <-time.After(3 * time.Second):
					return "", errors.New("timed out waiting for async cassette upload")
				}
				return jsonLines(t,
					testEvent{Action: "pass", Package: "pkg/a", Test: "TestAccAsync"},
					testEvent{Action: "pass", Package: "pkg/a"},
				), nil
			}
			return "", nil
		},
	}

	vt, err := NewTester(map[string]string{}, "ci-vcr-cassettes", "ci-vcr-logs", &realDirFakeRunner{fakeExecRunner: rnr}, true)
	if err != nil {
		t.Fatalf("NewTester() error: %v", err)
	}
	vt.SetRepoPath(provider.Beta, baseDir)
	var gotHead string
	var gotVersion provider.Version
	var gotFile string
	vt.uploadFunc = func(head string, version provider.Version, fileName string) error {
		gotHead = head
		gotVersion = version
		gotFile = fileName
		uploaded <- fileName
		return nil
	}

	res, err := vt.Run(RunOptions{
		Mode:             Recording,
		Version:          provider.Beta,
		TestDirs:         []string{"pkg/a"},
		Tests:            []string{"TestAccAsync"},
		UploadBranchName: "auto-pr-42",
	})
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if diff := cmp.Diff(Result{PassedTests: []string{"TestAccAsync"}}, res); diff != "" {
		t.Errorf("Run() result diff (-want +got):\n%s", diff)
	}
	if gotHead != "auto-pr-42" || gotVersion != provider.Beta || filepath.Base(gotFile) != "TestAccAsync.yaml" {
		t.Errorf("unexpected async upload args: head=%q version=%v file=%q", gotHead, gotVersion, gotFile)
	}
}

type realDirFakeRunner struct {
	*fakeExecRunner
}

func (r *realDirFakeRunner) Mkdir(path string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}
	return r.fakeExecRunner.Mkdir(path)
}

func (r *realDirFakeRunner) RemoveAll(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	return r.fakeExecRunner.RemoveAll(path)
}

func TestRun_RealGoTestJSON(t *testing.T) {
	baseDir := t.TempDir()
	repoDir := filepath.Join(baseDir, "repo")
	for _, sub := range []string{"okpkg", "nomatch", "notest", "panicpkg", "buildfail"} {
		if err := os.MkdirAll(filepath.Join(repoDir, sub), 0755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	writeFile := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repoDir, rel), []byte(content), 0644); err != nil {
			t.Fatalf("WriteFile(%s): %v", rel, err)
		}
	}
	writeFile("go.mod", "module example.com/vcrprobe\n\ngo 1.26.0\n")
	writeFile("notest/a.go", "package notest\nfunc F() {}\n")
	writeFile("nomatch/a_test.go", "package nomatch\nimport \"testing\"\nfunc TestOther(t *testing.T) {}\n")
	writeFile("okpkg/a_test.go", `package okpkg
import "testing"
func TestAccPass(t *testing.T) { t.Log("ok") }
func TestAccFail(t *testing.T) { t.Errorf("boom") }
func TestAccSkip(t *testing.T) { t.Skip("skip") }
func TestAccCompound(t *testing.T) {
	t.Run("sub_pass", func(t *testing.T) {})
	t.Run("sub_fail", func(t *testing.T) { t.Errorf("sub boom") })
}
`)
	writeFile("panicpkg/a_test.go", "package panicpkg\nimport \"testing\"\nfunc TestAccPanic(t *testing.T) { panic(\"kaboom\") }\n")
	writeFile("buildfail/a_test.go", "package buildfail\nimport \"testing\"\nfunc TestAccBroken(t *testing.T) { undefinedFn() }\n")

	rnr, err := exec.NewRunner()
	if err != nil {
		t.Fatalf("exec.NewRunner(): %v", err)
	}
	if err := rnr.PushDir(baseDir); err != nil {
		t.Fatalf("PushDir(baseDir): %v", err)
	}
	defer rnr.PopDir()

	env := map[string]string{
		"PATH":    os.Getenv("PATH"),
		"HOME":    os.Getenv("HOME"),
		"GOPATH":  os.Getenv("GOPATH"),
		"GOCACHE": os.Getenv("GOCACHE"),
		"GOWORK":  "off",
	}
	vt, err := NewTester(env, "ci-vcr-cassettes", "ci-vcr-logs", rnr, false)
	if err != nil {
		t.Fatalf("NewTester(): %v", err)
	}
	vt.SetRepoPath(provider.Beta, repoDir)

	// Run targeted Recording across okpkg, nomatch, notest.
	res, runErr := vt.Run(RunOptions{
		Mode:     Recording,
		Version:  provider.Beta,
		TestDirs: []string{"./okpkg", "./nomatch", "./notest"},
		Tests:    []string{"TestAccPass", "TestAccCompound"},
	})
	if runErr == nil {
		t.Fatal("expected error due to TestAccCompound/sub_fail")
	}
	wantRes := Result{
		PassedTests:    []string{"TestAccPass"},
		FailedTests:    []string{"TestAccCompound"},
		PassedSubtests: []string{"TestAccCompound__sub_pass"},
		FailedSubtests: []string{"TestAccCompound__sub_fail"},
	}
	if diff := cmp.Diff(wantRes, res); diff != "" {
		t.Errorf("real go test -json Result diff (-want +got):\n%s", diff)
	}
	recLog, err := os.ReadFile(filepath.Join(baseDir, "testlogs", "recording_test.log"))
	if err != nil {
		t.Fatalf("ReadFile(recording_test.log): %v", err)
	}
	if strings.Contains(string(recLog), "[no tests to run]") || strings.Contains(string(recLog), "[no test files]") {
		t.Errorf("recording_test.log should omit no-op packages, got:\n%s", string(recLog))
	}
	compoundLog, err := os.ReadFile(filepath.Join(baseDir, "testlogs", "recording_build", "TestAccCompound_recording_test.log"))
	if err != nil {
		t.Fatalf("ReadFile(TestAccCompound_recording_test.log): %v", err)
	}
	if !strings.Contains(string(compoundLog), "sub boom") || strings.Contains(string(compoundLog), "TestAccPass") {
		t.Errorf("unexpected per-test compound log:\n%s", string(compoundLog))
	}

	// Run panic + buildfail packages to verify Go 1.26 JSON detection end-to-end.
	errRes, _ := vt.Run(RunOptions{
		Mode:     Recording,
		Version:  provider.Beta,
		TestDirs: []string{"./panicpkg", "./buildfail"},
	})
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
