package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/nikhilsbhat/helm-drift/pkg/errors"
	"github.com/nikhilsbhat/helm-drift/version"
	"github.com/spf13/cobra"
)

var envSettings *EnvSettings

func getRootCommand() *cobra.Command {
	rootCommand := &cobra.Command{
		Use:   "drift [command]",
		Short: "A utility that helps in identifying drifts in infrastructure",
		Long:  `Identifies configuration drifts (mostly due to in-place edits) in the Kubernetes workloads provisioned via Helm charts.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Usage()
		},
	}
	rootCommand.SetUsageTemplate(getUsageTemplate())

	envSetting, err := envSettings.New()
	if err != nil {
		envSetting = &EnvSettings{}
	}

	envSettings = envSetting

	return rootCommand
}

func getVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version [flags]",
		Short: "Command to fetch the version of helm-drift installed",
		Long:  `This will help the user find what version of the helm-drift plugin he or she installed in her machine.`,
		RunE:  versionConfig,
	}
}

func getRunCommand() *cobra.Command {
	driftRunCommand := &cobra.Command{
		Use:   "run [RELEASE] [CHART] [flags]",
		Short: "Identifies drifts from a selected chart or release.",
		Long: `It lists all configuration drifts that are part of the specified chart or release, if one exists.
Use --diff-backend=go to compare either manifest source without kubectl or system diff.
The Go backend is experimental; kubectl remains the default.
Both backends report undeclared keys in Secrets and ConfigMaps, even if an apply would preserve them.`,
		Example: `helm drift run prometheus-standalone path/to/chart/prometheus-standalone -f ~/path/to/override-config.yaml
helm drift run prometheus-standalone --from-release
helm drift run prometheus-standalone ./chart -n monitoring -f values.yaml --diff-backend=go
helm drift run prometheus-standalone -n monitoring --from-release --diff-backend=go`,
		Args:    validateAndSetArgs,
		PreRunE: validateTableFlags,
		RunE: func(cmd *cobra.Command, _ []string) error {
			drifts.SetLogger(drifts.LogLevel)
			drifts.SetWriter(os.Stdout)
			drifts.SetOutputFormats()
			drifts.SetRenderer()

			cmd.SilenceUsage = true

			drifts.SetKubeConfig(envSettings.KubeConfig)
			drifts.SetKubeContext(envSettings.KubeContext)
			drifts.SetNamespace(envSettings.Namespace)

			if err := drifts.ValidateDiffBackend(); err != nil {
				return err
			}

			if !drifts.SkipValidation {
				if !drifts.ValidatePrerequisite() {
					return &errors.PreValidationError{Message: "validation failed, please address the prerequisite errors to identify drifts"}
				}
			}

			drifts.GetDrift()

			return nil
		},
	}

	driftRunCommand.SilenceErrors = true
	registerCommonFlags(driftRunCommand)
	registerDriftFlags(driftRunCommand)

	return driftRunCommand
}

func getAllCommand() *cobra.Command {
	driftAllCommand := &cobra.Command{
		Use:   "all",
		Short: "Identifies drifts from all releases from the cluster.",
		Long: `It lists all configuration drifts that are part of various releases present in the cluster.
Checking many releases can issue Kubernetes API requests in parallel.
Use --diff-backend=go to compare releases without kubectl or system diff.
The Go backend is experimental; kubectl remains the default.
Both backends report undeclared keys in Secrets and ConfigMaps, even if an apply would preserve them.`,
		Example: `helm drift all --kube-context k3d-sample
helm drift all --kube-context k3d-sample -n sample
helm drift all -n monitoring --diff-backend=go`,
		Args:    cobra.NoArgs,
		PreRunE: validateTableFlags,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true

			drifts.SetLogger(drifts.LogLevel)
			drifts.SetWriter(os.Stdout)
			drifts.SetOutputFormats()
			drifts.SetRenderer()

			if err := drifts.SetReleasesToSkips(); err != nil {
				return err
			}

			drifts.SetKubeConfig(envSettings.KubeConfig)
			drifts.SetKubeContext(envSettings.KubeContext)
			drifts.SetNamespace(envSettings.Namespace)

			if err := drifts.ValidateDiffBackend(); err != nil {
				return err
			}

			if !drifts.SkipValidation {
				if !drifts.ValidatePrerequisite() {
					return &errors.PreValidationError{Message: "validation failed, please address the prerequisite errors to identify drifts"}
				}
			}

			drifts.All = true

			drifts.GetAllDrift()

			return nil
		},
	}

	driftAllCommand.SilenceErrors = true
	registerCommonFlags(driftAllCommand)
	registerDriftAllFlags(driftAllCommand)
	driftAllCommand.PersistentFlags().StringArrayVar(&drifts.SkipReleases, "skip-release", nil,
		"list of helm releases to be skipped for identifying helm drifts, ex: ReleaseName=Namespace | ReleaseName=Namespace")

	return driftAllCommand
}

func validateTableFlags(cmd *cobra.Command, _ []string) error {
	output := strings.ToLower(drifts.OutputFormat)
	if drifts.DriftOnly && output != "table" && output != "t" {
		cmd.SilenceUsage = true

		return &errors.PreValidationError{Message: "--drift-only requires --output table (or -o t)"}
	}

	return nil
}

func versionConfig(_ *cobra.Command, _ []string) error {
	buildInfo, err := json.Marshal(version.GetBuildInfo())
	if err != nil {
		cliLogger.Fatalf("fetching version of helm-version failed with: %v", err)
	}

	writer := bufio.NewWriter(os.Stdout)
	versionInfo := fmt.Sprintf("%s \n", strings.Join([]string{"drift version", string(buildInfo)}, ": "))

	if _, err = writer.WriteString(versionInfo); err != nil {
		cliLogger.Fatalln(err)
	}

	defer func(writer *bufio.Writer) {
		err = writer.Flush()
		if err != nil {
			cliLogger.Fatalln(err)
		}
	}(writer)

	return nil
}
