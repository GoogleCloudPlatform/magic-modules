package test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/caiasset"
	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/tfplan2cai"
	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-provider-google-beta/google-beta/registry"
	transport_tpg "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
	"go.uber.org/zap/zaptest"
)

func defaultCompareConverterOutput(t *testing.T, expected []caiasset.Asset, actual []caiasset.Asset, offline bool) {
	expectedAssets := normalizeAssets(t, expected, offline)
	actualAssets := normalizeAssets(t, actual, offline)
	if diff := cmp.Diff(expectedAssets, actualAssets); diff != "" {
		t.Errorf("%v diff(-want, +got):\n%s", t.Name(), diff)
	}
}

func testConvertCommand(t *testing.T, dir, tfplanName string, jsonName string, offline bool, withProject bool, compare compareConvertOutputFunc) {

	if compare == nil {
		compare = defaultCompareConverterOutput
	}

	// Load expected assets
	expected, err := readExpectedTestFile(filepath.Join(dir, jsonName+".json"))
	if err != nil {
		t.Fatal(err)
	}

	// Get converted assets
	fileNameToConvert := tfplanName + ".tfplan.json"
	actual := tfvConvert(t, dir, fileNameToConvert, offline, withProject)

	compare(t, expected, actual, offline)
}

type cachedTFPlan struct {
	once    sync.Once
	payload []byte
	err     error
}

var tfPlanCache sync.Map // map[[sha256.Size]byte]*cachedTFPlan

func terraformWorkflow(t *testing.T, dir, name string) {
	tfBytes, err := os.ReadFile(filepath.Join(dir, name+".tf"))
	if err != nil {
		t.Fatalf("error reading %s.tf: %v", name, err)
	}
	runDedupedTerraformWorkflow(t, dir, name, tfBytes)
}

func runDedupedTerraformWorkflow(t *testing.T, dir, name string, tfBytes []byte) {
	if dirHasUnexpectedTerraformInputs(dir, name) {
		runSingleTerraformWorkflow(t, dir, name, tfBytes)
		return
	}

	key := tfPlanCacheKey(tfBytes, os.Getenv("TF_CLI_CONFIG_FILE"))
	actual, _ := tfPlanCache.LoadOrStore(key, &cachedTFPlan{})
	entry := actual.(*cachedTFPlan)

	ran := false
	entry.once.Do(func() {
		ran = true
		entry.payload, entry.err = generateSingleTerraformPlan(name, tfBytes)
	})
	if entry.err != nil {
		t.Fatalf("generating terraform plan for %s: %v", name, entry.err)
	}
	if !ran {
		t.Logf("reused cached terraform plan for %s", name)
	}
	saveFile(t, dir, name+".tfplan.json", entry.payload)
}

func runSingleTerraformWorkflow(t *testing.T, dir, name string, tfBytes []byte) {
	if os.Getenv("TF_CLI_CONFIG_FILE") == "" || bytes.Contains(tfBytes, []byte("random_")) {
		terraformInit(t, "terraform", dir)
	}
	terraformPlan(t, "terraform", dir, name+".tfplan")
	payload := terraformShow(t, "terraform", dir, name+".tfplan")
	saveFile(t, dir, name+".tfplan.json", payload)
}

func generateSingleTerraformPlan(name string, tfBytes []byte) ([]byte, error) {
	workDir, err := os.MkdirTemp(tmpDir, "terraform-plan-")
	if err != nil {
		return nil, fmt.Errorf("creating temp dir: %w", err)
	}
	defer os.RemoveAll(workDir)

	if err := os.WriteFile(filepath.Join(workDir, name+".tf"), tfBytes, 0644); err != nil {
		return nil, fmt.Errorf("writing %s.tf: %w", name, err)
	}
	if os.Getenv("TF_CLI_CONFIG_FILE") == "" || bytes.Contains(tfBytes, []byte("random_")) {
		if _, err := execTerraform(workDir, "init", "-input=false"); err != nil {
			return nil, err
		}
	}
	if _, err := execTerraform(workDir, "plan", "-input=false", "-refresh=false", "-out", name+".tfplan"); err != nil {
		return nil, err
	}
	return execTerraform(workDir, "show", "--json", name+".tfplan")
}

func tfPlanCacheKey(tfBytes []byte, tfCLIConfig string) [sha256.Size]byte {
	h := sha256.New()
	h.Write([]byte(tfCLIConfig))
	h.Write([]byte{0})
	h.Write([]byte(data.Provider["project"]))
	h.Write([]byte{0})
	h.Write([]byte(data.FolderID))
	h.Write([]byte{0})
	h.Write([]byte(data.OrgID))
	h.Write([]byte{0})
	h.Write(tfBytes)
	var key [sha256.Size]byte
	h.Sum(key[:0])
	return key
}

func dirHasUnexpectedTerraformInputs(dir, name string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	expectedTF := name + ".tf"
	for _, entry := range entries {
		en := entry.Name()
		if en == expectedTF {
			continue
		}
		if en == "terraform.tfstate" ||
			strings.HasSuffix(en, ".tf") ||
			strings.HasSuffix(en, ".tf.json") ||
			strings.HasSuffix(en, ".tfvars") ||
			strings.HasSuffix(en, ".tfvars.json") {
			return true
		}
	}
	return false
}

func terraformInit(t *testing.T, executable, dir string) {
	terraformExec(t, executable, dir, "init", "-input=false")
}

func terraformPlan(t *testing.T, executable, dir, tfplan string) {
	terraformExec(t, executable, dir, "plan", "-input=false", "-refresh=false", "-out", tfplan)
}

func terraformShow(t *testing.T, executable, dir, tfplan string) []byte {
	return terraformExec(t, executable, dir, "show", "--json", tfplan)
}

func terraformEnv(dir string) []string {
	env := []string{
		"HOME=" + filepath.Join(dir, "fakehome"),
		"GOOGLE_PROJECT=" + data.Provider["project"],
		"GOOGLE_FOLDER=" + data.FolderID,
		"GOOGLE_ORG=" + data.OrgID,
		"GOOGLE_OAUTH_ACCESS_TOKEN=fake-token", // GOOGLE_OAUTH_ACCESS_TOKEN is required so terraform plan does not require the google authentication cert
	}
	if tfCLIConfig := os.Getenv("TF_CLI_CONFIG_FILE"); tfCLIConfig != "" {
		env = append(env, "TF_CLI_CONFIG_FILE="+tfCLIConfig)
	}
	return env
}

func execTerraform(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("terraform", args...)
	cmd.Env = terraformEnv(dir)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("running %s: \nerror=%v \nstderr=%s \nstdout=%s", cmdToString(cmd), err, stderr.String(), stdout.String())
	}
	return stdout.Bytes(), nil
}

func terraformExec(t *testing.T, executable, dir string, args ...string) []byte {
	cmd := exec.Command(executable, args...)
	cmd.Env = terraformEnv(dir)
	cmd.Dir = dir
	wantError := false
	payload, _ := run(t, cmd, wantError)
	return payload
}

func saveFile(t *testing.T, dir, filename string, payload []byte) {
	fullpath := filepath.Join(dir, filename)
	if err := os.WriteFile(fullpath, payload, 0644); err != nil {
		t.Fatalf("error while writing to file %s, error %v", fullpath, err)
	}
}

func tfvConvert(t *testing.T, dir, tfPlanFile string, offline bool, withProject bool) []caiasset.Asset {
	jsonPlan, err := os.ReadFile(filepath.Join(dir, tfPlanFile))
	if err != nil {
		t.Fatalf("Error parsing %s: %s", tfPlanFile, err)
	}
	ctx := context.Background()
	opts := &tfplan2cai.Options{
		ConvertUnchanged: false,
		ErrorLogger:      zaptest.NewLogger(t),
		Offline:          offline,
		DefaultRegion:    "",
		DefaultZone:      "",
		UserAgent:        "",
	}
	if withProject {
		opts.DefaultProject = data.Provider["project"]
		opts.AncestryCache = map[string]string{
			data.Provider["project"]: data.Ancestry,
		}
	}
	got, err := tfplan2cai.Convert(ctx, jsonPlan, opts)
	if err != nil {
		t.Fatalf("Error converting %s: %s", tfPlanFile, err)
	}
	return got
}

// run a command and call t.Fatal on non-zero exit.
func run(t *testing.T, cmd *exec.Cmd, wantError bool) ([]byte, []byte) {
	var stderr, stdout bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, &stdout
	err := cmd.Run()
	if gotError := (err != nil); gotError != wantError {
		t.Fatalf("running %s: \nerror=%v \nstderr=%s \nstdout=%s", cmdToString(cmd), err, stderr.String(), stdout.String())
	}
	// Print env, stdout and stderr if verbose flag is used.
	if len(cmd.Env) != 0 {
		t.Logf("=== Environment Variable of %s ===", cmdToString(cmd))
		t.Log(strings.Join(cmd.Env, "\n"))
	}
	if stdout.String() != "" {
		t.Logf("=== STDOUT of %s ===", cmdToString(cmd))
		t.Log(stdout.String())
	}
	if stderr.String() != "" {
		t.Logf("=== STDERR of %s ===", cmdToString(cmd))
		t.Log(stderr.String())
	}
	return stdout.Bytes(), stderr.Bytes()
}

// cmdToString clones the logic of https://golang.org/pkg/os/exec/#Cmd.String.
func cmdToString(c *exec.Cmd) string {
	// report the exact executable path (plus args)
	b := new(strings.Builder)
	b.WriteString(c.Path)
	for _, a := range c.Args[1:] {
		b.WriteByte(' ')
		b.WriteString(a)
	}
	return b.String()
}

func generateTFVconvertedAsset(t *testing.T, testDir, testSlug string) {
	// Get converted assets
	fileNameToConvert := testSlug + ".tfplan.json"
	assets := tfvConvert(t, testDir, fileNameToConvert, true, true)
	dstDir := "../testdata/generatedconvert"
	if _, err := os.Stat(dstDir); os.IsNotExist(err) {
		os.MkdirAll(dstDir, 0700)
	}

	conversionRaw, err := json.Marshal(assets)
	if err != nil {
		t.Fatalf("Failed to convert asset: %s", err)
	}

	conversionPretty := &bytes.Buffer{}
	if err := json.Indent(conversionPretty, conversionRaw, "", "  "); err != nil {
		panic(err)
	}

	dstFile := path.Join(dstDir, testSlug+".json")
	err = os.WriteFile(dstFile, conversionPretty.Bytes(), 0666)
	if err != nil {
		t.Fatalf("error while writing to file %s, error %v", dstFile, err)
	}

	fmt.Println("created file : " + dstFile)
}

// newTestConfig create a config using the http test server.
func newTestConfig(server *httptest.Server) *transport_tpg.Config {
	cfg := &transport_tpg.Config{
		Project:         data.Provider["project"],
		CustomEndpoints: map[string]string{},
	}
	cfg.Client = server.Client()
	configureTestBasePaths(cfg, server.URL)
	return cfg
}

func configureTestBasePaths(c *transport_tpg.Config, url string) {
	if !strings.HasSuffix(url, "/") {
		url = url + "/"
	}
	for _, p := range registry.ListProducts() {
		c.CustomEndpoints[p.CustomEndpointField] = url
		if p.VersionedCustomEndpointField != "" {
			c.CustomEndpoints[p.VersionedCustomEndpointField] = url
		}
	}
	// Compatibility shim while there are still direct
	// references to BasePath fields.
	typ := reflect.ValueOf(c).Elem().Type()
	val := reflect.ValueOf(c).Elem()

	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Name
		if strings.HasSuffix(name, "BasePath") {
			val.Field(i).SetString(url)
		}
	}
}

func TestTFPlanCacheKey(t *testing.T) {
	t.Parallel()
	tfA := []byte(`resource "google_compute_address" "a" {}`)
	tfB := []byte(`resource "google_compute_address" "b" {}`)
	if tfPlanCacheKey(tfA, "/tmp/a.tfrc") != tfPlanCacheKey(tfA, "/tmp/a.tfrc") {
		t.Fatal("expected identical inputs to produce identical cache keys")
	}
	if tfPlanCacheKey(tfA, "/tmp/a.tfrc") == tfPlanCacheKey(tfB, "/tmp/a.tfrc") {
		t.Fatal("expected distinct tf contents to produce distinct cache keys")
	}
	if tfPlanCacheKey(tfA, "/tmp/a.tfrc") == tfPlanCacheKey(tfA, "/tmp/b.tfrc") {
		t.Fatal("expected distinct TF_CLI_CONFIG_FILE values to produce distinct cache keys")
	}
}

func TestDirHasUnexpectedTerraformInputs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fix.tf"), []byte(""), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fix.json"), []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	if dirHasUnexpectedTerraformInputs(dir, "fix") {
		t.Fatal("expected clean fixture dir to be eligible")
	}
	for _, extra := range []string{"terraform.tfstate", "extra.tf", "vars.tfvars"} {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "fix.tf"), []byte(""), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, extra), []byte(""), 0644); err != nil {
			t.Fatal(err)
		}
		if !dirHasUnexpectedTerraformInputs(d, "fix") {
			t.Fatalf("expected dir containing %s to be ineligible", extra)
		}
	}
}
