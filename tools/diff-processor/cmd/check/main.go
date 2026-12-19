package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/runner"
	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/snapshot"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		oldSchemaPath  string
		newSchemaPath  string
		newProviderDir string
		servicesDir    string
		exhaustive     bool
	)
	fs.StringVar(&oldSchemaPath, "old-schema", "", "path to old provider snapshot JSON")
	fs.StringVar(&newSchemaPath, "new-schema", "", "path to new provider snapshot JSON")
	fs.StringVar(&newProviderDir, "new-provider-dir", "", "path to new provider root directory (for docs)")
	fs.StringVar(&servicesDir, "services-dir", "", "path to new provider services directory (for tests/identity)")
	fs.BoolVar(&exhaustive, "exhaustive", false, "enable exhaustive missing-test analysis")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	if oldSchemaPath == "" || newSchemaPath == "" || newProviderDir == "" || servicesDir == "" {
		fmt.Fprintln(stderr, "Error: --old-schema, --new-schema, --new-provider-dir, and --services-dir are required")
		return 1
	}

	oldSnap, err := snapshot.ReadFile(oldSchemaPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error reading old schema: %v\n", err)
		return 1
	}
	newSnap, err := snapshot.ReadFile(newSchemaPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error reading new schema: %v\n", err)
		return 1
	}

	checks, err := runner.RunAll(runner.Options{
		Old:             oldSnap,
		New:             newSnap,
		NewProviderDir:  newProviderDir,
		ServicesDir:     servicesDir,
		ChangedServices: fs.Args(),
		Exhaustive:      exhaustive,
	})
	if err != nil {
		fmt.Fprintf(stderr, "Error running checks: %v\n", err)
		return 1
	}

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(checks); err != nil {
		fmt.Fprintf(stderr, "Error encoding JSON: %v\n", err)
		return 1
	}

	for _, c := range checks {
		if c.Status != "pass" {
			return 1
		}
	}
	return 0
}
