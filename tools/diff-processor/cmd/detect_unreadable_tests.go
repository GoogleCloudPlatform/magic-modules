package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/GoogleCloudPlatform/magic-modules/tools/diff-processor/detector"
	"github.com/spf13/cobra"
)

const detectUnreadableTestsDesc = "Report acceptance tests in the given services that the test reader can't read and that aren't known to be unreadable"

type detectUnreadableTestsOptions struct {
	rootOptions      *rootOptions
	readServiceTests func(serviceDir string) ([]string, map[string]error, error)
	knownTests       []string
	stdout           io.Writer
}

func newDetectUnreadableTestsCmd(rootOptions *rootOptions) *cobra.Command {
	o := &detectUnreadableTestsOptions{
		rootOptions:      rootOptions,
		readServiceTests: detector.ReadServiceTests,
		knownTests:       detector.KnownUnreadableTests,
		stdout:           os.Stdout,
	}
	return &cobra.Command{
		Use:   "detect-unreadable-tests SERVICES_DIR [SERVICE...]",
		Short: detectUnreadableTestsDesc,
		Long:  detectUnreadableTestsDesc,
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return o.run(args)
		},
	}
}

func (o *detectUnreadableTestsOptions) run(args []string) error {
	servicesDir, services := args[0], args[1:]
	var allTestNames []string
	allErrs := make(map[string]error)
	for _, service := range services {
		testNames, errs, err := o.readServiceTests(filepath.Join(servicesDir, service))
		if err != nil {
			return fmt.Errorf("error reading tests for service %s: %w", service, err)
		}
		allTestNames = append(allTestNames, testNames...)
		for name, err := range errs {
			allErrs[name] = err
		}
	}
	report := detector.DetectUnreadableTests(allTestNames, allErrs, o.knownTests)
	if err := json.NewEncoder(o.stdout).Encode(report); err != nil {
		return fmt.Errorf("error encoding json: %w", err)
	}
	return nil
}
