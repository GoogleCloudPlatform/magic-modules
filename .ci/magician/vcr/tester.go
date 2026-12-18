package vcr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"magician/provider"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

type Result struct {
	PassedTests     []string
	SkippedTests    []string
	FailedTests     []string
	PassedSubtests  []string
	SkippedSubtests []string
	FailedSubtests  []string
	Panics          []string
	BuildFailures   []string
}

type Mode int

const (
	Replaying Mode = iota
	Recording
)

const numModes = 2

func (m Mode) Lower() string {
	switch m {
	case Replaying:
		return "replaying"
	case Recording:
		return "recording"
	}
	return "unknown"
}

func (m Mode) Upper() string {
	return strings.ToUpper(m.Lower())
}

type logKey struct {
	mode    Mode
	version provider.Version
}

type Tester struct {
	env            map[string]string           // shared environment variables for running tests
	rnr            ExecRunner                  // for running commands and manipulating files
	cassetteBucket string                      // name of GCS bucket to store cassettes
	logBucket      string                      // name of GCS bucket to store logs
	baseDir        string                      // the directory in which this tester was created
	saKeyPath      string                      // where sa_key.json is relative to baseDir
	cassettePaths  map[provider.Version]string // where cassettes are relative to baseDir by version
	logPaths       map[logKey]string           // where logs are relative to baseDir by version and mode
	repoPaths      map[provider.Version]string // relative paths of already cloned repos by version

	// the following are for async upload cassettes
	enableAsyncUploadCassettes bool
	watcher                    *fsnotify.Watcher
	uploadFunc                 func(head string, version provider.Version, fileName string) error
}

const (
	replayingPackageParallelism = 16
	replayingTestParallelism    = 32
	recordingPackageParallelism = 4
	recordingTestParallelism    = 16
)

// maxTestsPerRun caps the number of test names in a single `-run=^(...)$` flag
// so the argument stays safely under Linux's 128 KiB MAX_ARG_STRLEN limit.
var maxTestsPerRun = 500

const testTimeout = "360m"

var featureBranchExpression = regexp.MustCompile(`^FEATURE-BRANCH-[a-zA-Z0-9._-]+$`)

var safeToLog = map[string]bool{
	"ACCTEST_PARALLELISM":                        true,
	"COMMIT_SHA":                                 true,
	"GITHUB_TOKEN":                               false,
	"GITHUB_TOKEN_CLASSIC":                       false,
	"GITHUB_TOKEN_DOWNSTREAMS":                   false,
	"GITHUB_TOKEN_MAGIC_MODULES":                 false,
	"GOCACHE":                                    true,
	"GOOGLE_APPLICATION_CREDENTIALS":             false,
	"GOOGLE_BILLING_ACCOUNT":                     false,
	"GOOGLE_CHRONICLE_INSTANCE_ID":               true,
	"GOOGLE_CREDENTIALS":                         false,
	"GOOGLE_CUST_ID":                             true,
	"GOOGLE_IDENTITY_USER":                       true,
	"GOOGLE_MASTER_BILLING_ACCOUNT":              false,
	"GOOGLE_ORG":                                 true,
	"GOOGLE_ORG_2":                               true,
	"GOOGLE_ORG_DOMAIN":                          true,
	"GOOGLE_PROJECT":                             true,
	"GOOGLE_PROJECT_NUMBER":                      true,
	"GOOGLE_PUBLIC_AVERTISED_PREFIX_DESCRIPTION": true,
	"GOOGLE_REGION":                              true,
	"GOOGLE_SERVICE_ACCOUNT":                     true,
	"GOOGLE_TEST_DIRECTORY":                      true,
	"GOOGLE_VMWAREENGINE_PROJECT":                true,
	"GOOGLE_ZONE":                                true,
	"GOPATH":                                     true,
	"HOME":                                       true,
	"PATH":                                       true,
	"SA_KEY":                                     false,
	"TF_ACC":                                     true,
	"TF_ACC_REFRESH_AFTER_APPLY":                 true,
	"TF_LOG":                                     true,
	"TF_LOG_CORE":                                true,
	"TF_LOG_PATH_MASK":                           true,
	"TF_LOG_SDK_FRAMEWORK":                       true,
	"TF_SCHEMA_PANIC_ON_ERROR":                   true,
	"USER":                                       true,
	"VCR_MODE":                                   true,
	"VCR_PATH":                                   true,
} // true if shown, false if hidden (default false)

// Create a new tester in the current working directory and write the service account key file.
func NewTester(env map[string]string, cassetteBucket, logBucket string, rnr ExecRunner, enableAsyncUpload bool) (*Tester, error) {
	var saKeyPath string
	if saKeyVal, ok := env["SA_KEY"]; ok {
		saKeyPath = "sa_key.json"
		if err := rnr.WriteFile(saKeyPath, saKeyVal); err != nil {
			return nil, err
		}
	}
	vt := &Tester{
		env:            env,
		rnr:            rnr,
		cassetteBucket: cassetteBucket,
		logBucket:      logBucket,
		baseDir:        rnr.GetCWD(),
		saKeyPath:      saKeyPath,
		cassettePaths:  make(map[provider.Version]string, provider.NumVersions),
		logPaths:       make(map[logKey]string, provider.NumVersions*numModes),
		repoPaths:      make(map[provider.Version]string, provider.NumVersions),
	}

	if enableAsyncUpload {
		vt.enableAsyncUploadCassettes = true
		vt.uploadFunc = vt.uploadOneCassetteFile
	}
	return vt, nil
}

func (vt *Tester) SetRepoPath(version provider.Version, repoPath string) {
	vt.repoPaths[version] = repoPath
}

// Fetch the cassettes for the current version if not already fetched.
// Should be run from the base dir.
func (vt *Tester) FetchCassettes(version provider.Version, baseBranch, head string) error {
	if baseBranch != "main" && !featureBranchExpression.MatchString(baseBranch) {
		return fmt.Errorf("unsupported base branch %q", baseBranch)
	}
	if _, cassettesAlreadyFetched := vt.cassettePaths[version]; cassettesAlreadyFetched {
		return nil
	}
	cassettePath := filepath.Join(vt.baseDir, "cassettes", version.String())
	vt.rnr.Mkdir(cassettePath)
	if baseBranch != "FEATURE-BRANCH-major-release-6.0.0" {
		// pull main cassettes (major release uses branch specific casssettes as primary ones)
		bucketPath := fmt.Sprintf("gs://%s/%sfixtures/*", vt.cassetteBucket, version.BucketPath())
		if err := vt.fetchBucketPath(bucketPath, cassettePath); err != nil {
			fmt.Println("Error fetching cassettes: ", err)
		}
	}
	if featureBranchExpression.MatchString(baseBranch) {
		bucketPath := fmt.Sprintf("gs://%s/%srefs/branches/%s/fixtures/*", vt.cassetteBucket, version.BucketPath(), baseBranch)
		if err := vt.fetchBucketPath(bucketPath, cassettePath); err != nil {
			fmt.Println("Error fetching cassettes: ", err)
		}
	}
	if head != "" {
		bucketPath := fmt.Sprintf("gs://%s/%srefs/heads/%s/fixtures/*", vt.cassetteBucket, version.BucketPath(), head)
		if err := vt.fetchBucketPath(bucketPath, cassettePath); err != nil {
			fmt.Println("Error fetching cassettes: ", err)
		}
	}
	vt.cassettePaths[version] = cassettePath
	return nil
}

func (vt *Tester) fetchBucketPath(bucketPath, cassettePath string) error {
	// Fetch the cassettes.
	args := []string{"storage", "cp", bucketPath, cassettePath}
	fmt.Println("Fetching cassettes:\n", "gcloud", strings.Join(args, " "))
	if _, err := vt.rnr.Run("gcloud", args, nil); err != nil {
		return fmt.Errorf("error running gcloud: %v", err)
	}
	return nil
}

// CassettePath returns the local cassette path.
func (vt *Tester) CassettePath(version provider.Version) string {
	return vt.cassettePaths[version]
}

// LogPath returns the local log path.
func (vt *Tester) LogPath(mode Mode, version provider.Version) string {
	lgky := logKey{mode, version}
	return vt.logPaths[lgky]
}

type RunOptions struct {
	Mode             Mode
	Version          provider.Version
	TestDirs         []string
	Tests            []string
	UploadBranchName string
}

// Run the vcr tests in the given mode and provider version and return the result.
// This will overwrite any existing logs for the given mode and version.
func (vt *Tester) Run(opt RunOptions) (Result, error) {
	logPath, err := vt.makeLogPath(opt.Mode, opt.Version)
	if err != nil {
		return Result{}, err
	}
	targeted := len(opt.Tests) > 0
	var perTestBuildLogDir string
	if targeted {
		perTestBuildLogDir = filepath.Join(vt.baseDir, "testlogs", opt.Mode.Lower()+"_build")
		if err := vt.rnr.RemoveAll(perTestBuildLogDir); err != nil {
			return Result{}, err
		}
		if err := vt.rnr.Mkdir(perTestBuildLogDir); err != nil {
			return Result{}, err
		}
	}

	repoPath, ok := vt.repoPaths[opt.Version]
	if !ok {
		return Result{}, fmt.Errorf("no repo cloned for version %s in %v", opt.Version, vt.repoPaths)
	}
	if err := vt.rnr.PushDir(repoPath); err != nil {
		return Result{}, err
	}
	defer vt.rnr.PopDir()

	if len(opt.TestDirs) == 0 {
		var err error
		opt.TestDirs, err = vt.googleTestDirectory()
		if err != nil {
			return Result{}, err
		}
	}

	cassettePath := filepath.Join(vt.baseDir, "cassettes", opt.Version.String())
	switch opt.Mode {
	case Replaying:
		cassettePath, ok = vt.cassettePaths[opt.Version]
		if !ok {
			return Result{}, fmt.Errorf("cassettes not fetched for version %s", opt.Version)
		}
	case Recording:
		if err := vt.rnr.RemoveAll(cassettePath); err != nil {
			return Result{}, fmt.Errorf("error removing cassettes: %v", err)
		}
		if err := vt.rnr.Mkdir(cassettePath); err != nil {
			return Result{}, fmt.Errorf("error creating cassette dir: %v", err)
		}
		vt.cassettePaths[opt.Version] = cassettePath

		if vt.enableAsyncUploadCassettes {
			w, err := fsnotify.NewWatcher()
			if err != nil {
				return Result{}, fmt.Errorf("failed to create watcher: %w", err)
			}
			defer w.Close()
			if err := w.Add(cassettePath); err != nil {
				return Result{}, fmt.Errorf("failed to add cassette path into watcher: %w", err)
			}
			vt.watcher = w
			go vt.asyncUploadCassettes(opt.Version, opt.UploadBranchName, w)
		}
	}

	pkgParallelism := replayingPackageParallelism
	testParallelism := replayingTestParallelism
	if opt.Mode == Recording {
		pkgParallelism = recordingPackageParallelism
		testParallelism = recordingTestParallelism
	}

	env := map[string]string{
		"VCR_PATH":                   cassettePath,
		"VCR_MODE":                   opt.Mode.Upper(),
		"ACCTEST_PARALLELISM":        strconv.Itoa(testParallelism),
		"GOOGLE_CREDENTIALS":         vt.env["SA_KEY"],
		"GOOGLE_TEST_DIRECTORY":      strings.Join(opt.TestDirs, " "),
		"TF_LOG":                     "DEBUG",
		"TF_LOG_CORE":                "WARN",
		"TF_LOG_SDK_FRAMEWORK":       "INFO",
		"TF_LOG_PATH_MASK":           filepath.Join(logPath, "%s.log"),
		"TF_ACC":                     "1",
		"TF_ACC_REFRESH_AFTER_APPLY": "1",
		"TF_SCHEMA_PANIC_ON_ERROR":   "1",
	}
	if vt.saKeyPath != "" {
		env["GOOGLE_APPLICATION_CREDENTIALS"] = filepath.Join(vt.baseDir, vt.saKeyPath)
	}
	for ev, val := range vt.env {
		env[ev] = val
	}
	var printedEnv string
	for ev, val := range env {
		if !safeToLog[ev] {
			val = "{hidden}"
		}
		printedEnv += fmt.Sprintf("%s=%s\n", ev, val)
	}

	runPatterns := []string{"-run=TestAcc"}
	if targeted {
		runPatterns = nil
		for chunk := range slices.Chunk(opt.Tests, maxTestsPerRun) {
			runPatterns = append(runPatterns, "-run=^("+strings.Join(chunk, "|")+")$")
		}
	}

	var allOut strings.Builder
	var testErr error
	for _, runPattern := range runPatterns {
		args := []string{"test"}
		args = append(args, opt.TestDirs...)
		// Explicitly cap -p (package parallelism) and -parallel (in-package test parallelism)
		// to prevent OOM during replay and excessive concurrent API traffic during recording.
		args = append(args,
			"-json",
			"-p",
			strconv.Itoa(pkgParallelism),
			"-parallel",
			strconv.Itoa(testParallelism),
			runPattern,
			"-timeout",
			testTimeout,
			"-ldflags=-X=github.com/hashicorp/terraform-provider-google-beta/version.ProviderVersion=acc",
			"-vet=off",
		)
		fmt.Printf(`Running go:
	env:
%v
	args:
%s
`, printedEnv, strings.Join(args, " "))
		rawOut, batchErr := vt.rnr.Run("go", args, env)
		if batchErr != nil {
			testErr = errors.Join(testErr, batchErr)
			if strings.TrimSpace(rawOut) == "" {
				rawOut = fmt.Sprintf("Error %s tests:\n%v\n", opt.Mode.Lower(), batchErr)
			}
		}
		if rawOut != "" {
			if allOut.Len() > 0 && !strings.HasSuffix(allOut.String(), "\n") {
				allOut.WriteByte('\n')
			}
			allOut.WriteString(rawOut)
		}
	}

	result, buildLog, perTestLogs := parseTestJSON(allOut.String(), targeted)
	logFileName := filepath.Join(vt.baseDir, "testlogs", fmt.Sprintf("%s_test.log", opt.Mode.Lower()))
	if err := vt.rnr.WriteFile(logFileName, buildLog); err != nil {
		return Result{}, fmt.Errorf("error writing log: %v, test output: %v", err, buildLog)
	}
	for _, testName := range slices.Sorted(maps.Keys(perTestLogs)) {
		perTestLog := filepath.Join(perTestBuildLogDir, fmt.Sprintf("%s_%s_test.log", testName, opt.Mode.Lower()))
		if err := vt.rnr.WriteFile(perTestLog, perTestLogs[testName]); err != nil {
			return Result{}, fmt.Errorf("error writing log for %s: %v", testName, err)
		}
	}
	return result, testErr
}

func (vt *Tester) makeLogPath(mode Mode, version provider.Version) (string, error) {
	lgky := logKey{mode, version}
	logPath, ok := vt.logPaths[lgky]
	if !ok {
		// We've never run this mode and version.
		logPath = filepath.Join(vt.baseDir, "testlogs", mode.Lower(), version.String())
		if err := vt.rnr.Mkdir(logPath); err != nil {
			return "", err
		}
		vt.logPaths[lgky] = logPath
	}
	return logPath, nil
}

type UploadLogsOptions struct {
	Head           string
	BuildID        string
	Parallel       bool // upload per-test build logs from <mode>_build/
	AfterRecording bool
	Mode           Mode
	Version        provider.Version
}

func (vt *Tester) UploadLogs(opts UploadLogsOptions) error {
	bucketPath := fmt.Sprintf("gs://%s/%s/", vt.logBucket, opts.Version)
	if opts.Head != "" {
		bucketPath += fmt.Sprintf("refs/heads/%s/", opts.Head)
	}
	if opts.BuildID != "" {
		bucketPath += fmt.Sprintf("artifacts/%s/", opts.BuildID)
	}
	lgky := logKey{opts.Mode, opts.Version}
	logPath, ok := vt.logPaths[lgky]
	if !ok {
		return fmt.Errorf("no log path found for mode %s and version %s", opts.Mode.Lower(), opts.Version)
	}
	var suffix string
	if opts.AfterRecording {
		suffix = "_after_recording"
	}
	args := []string{
		"storage",
		"cp",
		"--recursive",
		"--content-type=text/plain",
		filepath.Join(vt.baseDir, "testlogs", fmt.Sprintf("%s_test.log", opts.Mode.Lower())),
		fmt.Sprintf("%sbuild-log/%s_test%s.log", bucketPath, opts.Mode.Lower(), suffix),
	}
	fmt.Println("Uploading build log:\n", "gcloud", strings.Join(args, " "))
	if out, err := vt.rnr.Run("gcloud", args, nil); err != nil {
		fmt.Println("Error uploading build log: ", err)
	} else {
		fmt.Println("gcloud output: ", out)
	}
	if opts.Parallel {
		args := []string{
			"storage",
			"cp",
			"--recursive",
			"--content-type=text/plain",
			filepath.Join(vt.baseDir, "testlogs", opts.Mode.Lower()+"_build", "*"),
			fmt.Sprintf("%sbuild-log/%s_build%s/", bucketPath, opts.Mode.Lower(), suffix),
		}
		fmt.Println("Uploading build logs:\n", "gcloud", strings.Join(args, " "))
		if _, err := vt.rnr.Run("gcloud", args, nil); err != nil {
			fmt.Println("Error uploading build logs: ", err)
		}
	}
	args = []string{
		"storage",
		"cp",
		"--recursive",
		"--content-type=text/plain",
		filepath.Join(logPath, "*"),
		fmt.Sprintf("%s%s%s/", bucketPath, opts.Mode.Lower(), suffix),
	}
	fmt.Println("Uploading logs:\n", "gcloud", strings.Join(args, " "))
	if out, err := vt.rnr.Run("gcloud", args, nil); err != nil {
		fmt.Println("Error uploading logs: ", err)
		vt.printLogs(logPath)
	} else {
		fmt.Println("gcloud output: ", out)
	}
	return nil
}

func (vt *Tester) asyncUploadCassettes(version provider.Version, branch string, w *fsnotify.Watcher) error {
	var (
		waitFor = 100 * time.Millisecond
		mu      sync.Mutex
		timers  = make(map[string]*time.Timer)

		// Callback we run.
		cb = func(e fsnotify.Event) {
			err := vt.uploadFunc(branch, version, e.Name)
			if err != nil {
				fmt.Println("upload failed: ", err)
			}
			mu.Lock()
			delete(timers, e.Name)
			mu.Unlock()
		}
	)

	for {
		select {
		case err, ok := <-w.Errors:
			if !ok { // Channel was closed (i.e. Watcher.Close() was called).
				return nil
			}
			fmt.Println(err)
		case e, ok := <-w.Events:
			if !ok { // Channel was closed (i.e. Watcher.Close() was called).
				return nil
			}
			// ignore everything outside of Create and Write.
			if !e.Has(fsnotify.Create) && !e.Has(fsnotify.Write) {
				continue
			}

			// Get timer.
			mu.Lock()
			t, ok := timers[e.Name]
			mu.Unlock()

			// No timer yet, so create one.
			if !ok {
				t = time.AfterFunc(math.MaxInt64, func() { cb(e) })
				t.Stop()

				mu.Lock()
				timers[e.Name] = t
				mu.Unlock()
			}

			// Reset the timer for this path, so it will start from 100ms again.
			t.Reset(waitFor)
		}
	}
}

func (vt *Tester) asyncCassetteUploadPath(head string, version provider.Version) string {
	if head == "main" {
		return fmt.Sprintf("gs://%s/%s/fixtures/", vt.cassetteBucket, version)
	}
	return fmt.Sprintf("gs://%s/%s/refs/heads/%s/fixtures/", vt.cassetteBucket, version, head)
}

func (vt *Tester) uploadOneCassetteFile(head string, version provider.Version, fileName string) error {
	uploadPath := vt.asyncCassetteUploadPath(head, version)
	args := []string{
		"storage",
		"cp",
		fileName,
		uploadPath,
	}
	fmt.Printf("Uploading %s to %s: %v\n", fileName, uploadPath, "gcloud "+strings.Join(args, " "))
	if _, err := vt.rnr.Run("gcloud", args, nil); err != nil {
		return fmt.Errorf("error uploading file %s: %s", fileName, err)
	}
	return nil
}

func (vt *Tester) UploadCassettes(head string, version provider.Version) error {
	cassettePath, ok := vt.cassettePaths[version]
	if !ok {
		return fmt.Errorf("no cassettes found for version %s", version)
	}
	args := []string{
		"storage",
		"cp",
		filepath.Join(cassettePath, "*"),
		fmt.Sprintf("gs://%s/%s/refs/heads/%s/fixtures/", vt.cassetteBucket, version, head),
	}
	fmt.Println("Uploading cassettes:\n", "gcloud", strings.Join(args, " "))
	if _, err := vt.rnr.Run("gcloud", args, nil); err != nil {
		fmt.Println("Error uploading cassettes: ", err)
	}
	return nil
}

// Deletes the service account key.
func (vt *Tester) Cleanup() error {
	if vt.saKeyPath == "" {
		return nil
	}
	if err := vt.rnr.RemoveAll(vt.saKeyPath); err != nil {
		return err
	}
	return nil
}

// Returns a list of all directories to run tests in.
// Must be called after changing into the provider dir.
func (vt *Tester) googleTestDirectory() ([]string, error) {
	allPackages, err := vt.rnr.Run("go", []string{"list", "./..."}, nil)
	if err != nil {
		return nil, err
	}
	var testDirs []string
	for _, dir := range strings.Fields(allPackages) {
		if !strings.Contains(dir, "github.com/hashicorp/terraform-provider-google-beta/scripts") {
			testDirs = append(testDirs, dir)
		}
	}
	return testDirs, nil
}

// Print all log file names and contents, except for all_tests.log.
// Must be called after running tests.
func (vt *Tester) printLogs(logPath string) {
	vt.rnr.Walk(logPath, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.Name() == "all_tests.log" {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		fmt.Println("======= ", info.Name(), " =======")
		if logContent, err := vt.rnr.ReadFile(path); err == nil {
			fmt.Println(logContent)
		}
		return nil
	})
}

// testEvent matches the JSON event schema emitted by `go test -json` (cmd/test2json).
type testEvent struct {
	Action      string `json:"Action"`
	Package     string `json:"Package"`
	Test        string `json:"Test"`
	Output      string `json:"Output"`
	FailedBuild string `json:"FailedBuild"`
}

// parseTestJSON parses a `go test -json` stdout stream, returning structured
// test outcomes, an un-interleaved human-readable build log, and (when targeted)
// per-test build logs keyed by top-level test name.
func parseTestJSON(output string, targeted bool) (Result, string, map[string]string) {
	tests := map[string]map[string]struct{}{"pass": {}, "fail": {}, "skip": {}}
	subtests := map[string]map[string]struct{}{"pass": {}, "fail": {}, "skip": {}}
	buildFailures := make(map[string]struct{})
	var panics []string

	var buildLog strings.Builder
	pkgBuf := make(map[string]*strings.Builder)
	pkgHadTests := make(map[string]bool)
	testLogs := make(map[string]*strings.Builder)

	appendBuf := func(m map[string]*strings.Builder, key, s string) {
		b, ok := m[key]
		if !ok {
			b = &strings.Builder{}
			m[key] = b
		}
		b.WriteString(s)
	}

	for rawLine := range strings.SplitSeq(output, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		var ev testEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil || ev.Action == "" {
			buildLog.WriteString(line)
			buildLog.WriteByte('\n')
			if strings.HasPrefix(line, "panic: ") {
				panics = append(panics, line)
			}
			continue
		}

		switch ev.Action {
		case "build-output":
			buildLog.WriteString(ev.Output)
		case "output":
			for outLine := range strings.SplitSeq(ev.Output, "\n") {
				if outLine = strings.TrimRight(outLine, "\r"); strings.HasPrefix(outLine, "panic: ") {
					panics = append(panics, outLine)
				}
			}
			if ev.Package != "" {
				appendBuf(pkgBuf, ev.Package, ev.Output)
			} else {
				buildLog.WriteString(ev.Output)
			}
			if ev.Test != "" {
				if ev.Package != "" {
					pkgHadTests[ev.Package] = true
				}
				if targeted {
					rootTest, _, _ := strings.Cut(ev.Test, "/")
					appendBuf(testLogs, rootTest, ev.Output)
				}
			}
		case "pass", "fail", "skip":
			if ev.Test != "" {
				if ev.Package != "" {
					pkgHadTests[ev.Package] = true
				}
				parent, sub, hasSub := strings.Cut(ev.Test, "/")
				if !strings.HasPrefix(parent, "TestAcc") {
					continue
				}
				if !hasSub {
					tests[ev.Action][parent] = struct{}{}
				} else if !strings.Contains(sub, "/") {
					subtests[ev.Action][parent+"__"+sub] = struct{}{}
				}
				continue
			}

			// Package-level completion event (ev.Test == "").
			if ev.Action == "fail" && ev.FailedBuild != "" && ev.Package != "" {
				buildFailures[filepath.Base(ev.Package)] = struct{}{}
			}
			if b, ok := pkgBuf[ev.Package]; ok {
				if !targeted || pkgHadTests[ev.Package] || ev.Action == "fail" {
					buildLog.WriteString(b.String())
				}
				delete(pkgBuf, ev.Package)
			}
			delete(pkgHadTests, ev.Package)
		}
	}

	for _, pkg := range slices.Sorted(maps.Keys(pkgBuf)) {
		buildLog.WriteString(pkgBuf[pkg].String())
	}
	slices.Sort(panics)

	var perTestLogs map[string]string
	if len(testLogs) > 0 {
		perTestLogs = make(map[string]string, len(testLogs))
		for k, b := range testLogs {
			perTestLogs[k] = b.String()
		}
	}
	return Result{
		PassedTests:     slices.Sorted(maps.Keys(tests["pass"])),
		SkippedTests:    slices.Sorted(maps.Keys(tests["skip"])),
		FailedTests:     slices.Sorted(maps.Keys(tests["fail"])),
		PassedSubtests:  slices.Sorted(maps.Keys(subtests["pass"])),
		SkippedSubtests: slices.Sorted(maps.Keys(subtests["skip"])),
		FailedSubtests:  slices.Sorted(maps.Keys(subtests["fail"])),
		Panics:          panics,
		BuildFailures:   slices.Sorted(maps.Keys(buildFailures)),
	}, buildLog.String(), perTestLogs
}
