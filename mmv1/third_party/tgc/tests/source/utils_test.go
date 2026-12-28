package test

import (
	"bytes"
	"context"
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
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

func newTestLogger(t *testing.T) *zap.Logger {
	if testing.Verbose() {
		return zaptest.NewLogger(t)
	}
	return zaptest.NewLogger(t, zaptest.Level(zap.ErrorLevel))
}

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

var tfPlanCache sync.Map // map[string]*cachedTFPlan

func terraformWorkflow(t *testing.T, dir, name string) {
	tfBytes, err := os.ReadFile(filepath.Join(dir, name+".tf"))
	if err != nil {
		t.Fatalf("error reading %s.tf: %v", name, err)
	}
	runCachedTerraformWorkflow(t, dir, name, tfBytes)
}

func runCachedTerraformWorkflow(t *testing.T, dir, name string, tfBytes []byte) {
	if _, err := os.Stat(filepath.Join(dir, "terraform.tfstate")); err == nil {
		payload, err := runTerraformPlan(dir, name, tfBytes)
		if err != nil {
			t.Fatal(err)
		}
		saveFile(t, dir, name+".tfplan.json", payload)
		return
	}

	actual, _ := tfPlanCache.LoadOrStore(string(tfBytes), &cachedTFPlan{})
	entry := actual.(*cachedTFPlan)
	entry.once.Do(func() {
		entry.payload, entry.err = runTerraformPlan(dir, name, tfBytes)
	})
	if entry.err != nil {
		t.Fatal(entry.err)
	}
	saveFile(t, dir, name+".tfplan.json", entry.payload)
}

func runTerraformPlan(dir, name string, tfBytes []byte) ([]byte, error) {
	if os.Getenv("TF_CLI_CONFIG_FILE") == "" || bytes.Contains(tfBytes, []byte("random_")) {
		if _, err := execTerraform(dir, "init", "-input=false"); err != nil {
			return nil, err
		}
	}
	if _, err := execTerraform(dir, "plan", "-input=false", "-refresh=false", "-out", name+".tfplan"); err != nil {
		return nil, err
	}
	return execTerraform(dir, "show", "--json", name+".tfplan")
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
		ErrorLogger:      newTestLogger(t),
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

func execTerraform(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("terraform", args...)
	cmd.Env = terraformEnv(dir)
	cmd.Dir = dir
	var stderr, stdout bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, &stdout
	err := cmd.Run()
	if err != nil {
		if stderr.Len() > 0 && !testing.Verbose() {
			return nil, fmt.Errorf("running %s:\nerror=%v\nstderr=%s", cmdToString(cmd), err, stderr.String())
		}
		return nil, fmt.Errorf("running %s:\nerror=%v\nstderr=%s\nstdout=%s", cmdToString(cmd), err, stderr.String(), stdout.String())
	}
	return stdout.Bytes(), nil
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
