package runner

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/breaking_changes"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/detector"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/diff"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/snapshot"
	"github.com/GoogleCloudPlatform/magic-modules/tools/test-reader/reader"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Options configures a single-pass execution of all 5 diff-processor checks
// against deserialized old and new ProviderSnapshots.
type Options struct {
	Old             snapshot.ProviderSnapshot
	New             snapshot.ProviderSnapshot
	NewProviderDir  string
	ServicesDir     string
	ChangedServices []string
	Exhaustive      bool
	KnownUnreadable []string
}

// CheckOutput holds the structured result of one validation check.
type CheckOutput struct {
	Name    string          `json:"name"`
	Status  string          `json:"status"` // "pass", "fail", "error"
	RawJSON json.RawMessage `json:"findings,omitempty"`
	Error   string          `json:"error,omitempty"`
}

// MissingDocsSummary mirrors cmd.MissingDocsSummary for JSON parity.
type MissingDocsSummary struct {
	Resource   []detector.MissingDocDetails
	DataSource []detector.MissingDocDetails
}

// RunAll decodes the old/new snapshots once, computes resource and datasource
// schema diffs once, and runs all 5 diff-processor checks in-process.
func RunAll(opts Options) ([]CheckOutput, error) {
	oldRes, oldDS, err := snapshot.DecodeProvider(opts.Old)
	if err != nil {
		return nil, fmt.Errorf("decode old snapshot: %w", err)
	}
	newRes, newDS, err := snapshot.DecodeProvider(opts.New)
	if err != nil {
		return nil, fmt.Errorf("decode new snapshot: %w", err)
	}

	known := opts.KnownUnreadable
	if known == nil {
		known = detector.KnownUnreadableTests
	}

	resourceDiff := diff.ComputeSchemaDiff(oldRes, newRes)
	datasourceDiff := diff.ComputeSchemaDiff(oldDS, newDS)

	return []CheckOutput{
		runBreakingChanges(resourceDiff),
		runMissingTests(resourceDiff, newRes, opts.ServicesDir, opts.Exhaustive),
		runUnreadableTests(opts.ServicesDir, opts.ChangedServices, known),
		runMissingDocs(resourceDiff, datasourceDiff, opts.NewProviderDir),
		runMissingIdentity(resourceDiff, opts.ServicesDir),
	}, nil
}

func runBreakingChanges(resourceDiff diff.SchemaDiff) CheckOutput {
	const name = "breaking-changes"
	if len(resourceDiff) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	bcs := breaking_changes.ComputeBreakingChanges(resourceDiff)
	if len(bcs) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	sort.Slice(bcs, func(i, j int) bool {
		return bcs[i].Message < bcs[j].Message
	})
	return marshalFinding(name, bcs)
}

func runMissingTests(resourceDiff diff.SchemaDiff, newRes map[string]*schema.Resource, servicesDir string, exhaustive bool) CheckOutput {
	const name = "detect-missing-tests"
	if len(resourceDiff) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	allTests, _ := reader.ReadAllTests(servicesDir)
	if exhaustive {
		res, err := detector.DetectExhaustiveTests(resourceDiff, newRes, allTests, detector.ExhaustiveOptions{})
		if err != nil {
			return CheckOutput{Name: name, Status: "error", Error: err.Error()}
		}
		if len(res) == 0 {
			return CheckOutput{Name: name, Status: "pass"}
		}
		return marshalFinding(name, res)
	}
	res, err := detector.DetectMissingTests(resourceDiff, allTests)
	if err != nil {
		return CheckOutput{Name: name, Status: "error", Error: err.Error()}
	}
	if len(res) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	return marshalFinding(name, res)
}

func runUnreadableTests(servicesDir string, changedServices, known []string) CheckOutput {
	const name = "detect-unreadable-tests"
	if len(changedServices) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	var allTestNames []string
	allErrs := make(map[string]error)
	for _, svc := range changedServices {
		testNames, errs, err := detector.ReadServiceTests(filepath.Join(servicesDir, svc))
		if err != nil {
			return CheckOutput{Name: name, Status: "error", Error: fmt.Sprintf("read tests for service %s: %v", svc, err)}
		}
		allTestNames = append(allTestNames, testNames...)
		for k, v := range errs {
			allErrs[k] = v
		}
	}
	report := detector.DetectUnreadableTests(allTestNames, allErrs, known)
	if len(report.NewUnreadableTests) == 0 && len(report.StaleUnreadableTests) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	return marshalFinding(name, report)
}

func runMissingDocs(resourceDiff, datasourceDiff diff.SchemaDiff, newProviderDir string) CheckOutput {
	const name = "detect-missing-docs"
	if len(resourceDiff) == 0 && len(datasourceDiff) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	resDocs, err := detector.DetectMissingDocs(resourceDiff, newProviderDir)
	if err != nil {
		return CheckOutput{Name: name, Status: "error", Error: err.Error()}
	}
	dsDocs, err := detector.DetectMissingDocsForDatasource(datasourceDiff, newProviderDir)
	if err != nil {
		return CheckOutput{Name: name, Status: "error", Error: err.Error()}
	}
	sum := MissingDocsSummary{
		Resource:   sortMissingDocDetails(resDocs),
		DataSource: sortMissingDocDetails(dsDocs),
	}
	if len(sum.Resource) == 0 && len(sum.DataSource) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	return marshalFinding(name, sum)
}

func runMissingIdentity(resourceDiff diff.SchemaDiff, servicesDir string) CheckOutput {
	const name = "detect-missing-identity"
	if len(resourceDiff) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	changedResources := slices.Sorted(maps.Keys(resourceDiff))
	res, err := detector.DetectMissingIdentityCoverage(servicesDir, changedResources)
	if err != nil {
		return CheckOutput{Name: name, Status: "error", Error: err.Error()}
	}
	if len(res) == 0 {
		return CheckOutput{Name: name, Status: "pass"}
	}
	return marshalFinding(name, res)
}

func sortMissingDocDetails(m map[string]detector.MissingDocDetails) []detector.MissingDocDetails {
	out := make([]detector.MissingDocDetails, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		d := m[k]
		out = append(out, detector.MissingDocDetails{
			Name:     k,
			FilePath: d.FilePath,
			Fields:   d.Fields,
		})
	}
	return out
}

func marshalFinding(name string, v any) CheckOutput {
	raw, err := json.Marshal(v)
	if err != nil {
		return CheckOutput{Name: name, Status: "error", Error: fmt.Sprintf("marshal json: %v", err)}
	}
	return CheckOutput{Name: name, Status: "fail", RawJSON: raw}
}
