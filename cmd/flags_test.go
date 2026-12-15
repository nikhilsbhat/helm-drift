package cmd

import (
	"testing"

	"github.com/nikhilsbhat/helm-drift/pkg"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShowSecretsFlag(t *testing.T) {
	t.Cleanup(func() { drifts = pkg.Drift{} })

	for _, newCommand := range []func() *cobra.Command{getRunCommand, getAllCommand} {
		newCmd := newCommand()
		t.Run(newCmd.Name(), func(t *testing.T) {
			assert.False(t, drifts.ShowSecrets)
			require.NoError(t, newCmd.ParseFlags([]string{"--show-secrets"}))
			assert.True(t, drifts.ShowSecrets)
			require.NoError(t, newCmd.ParseFlags([]string{"--show-secrets=false"}))
			assert.False(t, drifts.ShowSecrets)
		})
	}
}

func TestDiffBackendFlag(t *testing.T) {
	t.Cleanup(func() { drifts = pkg.Drift{} })

	for _, newCommand := range []func() *cobra.Command{getRunCommand, getAllCommand} {
		newCmd := newCommand()
		t.Run(newCmd.Name(), func(t *testing.T) {
			assert.Equal(t, pkg.DiffBackendKubectl, drifts.DiffBackend)
			require.NoError(t, newCmd.ParseFlags([]string{"--diff-backend=go"}))
			assert.Equal(t, pkg.DiffBackendGo, drifts.DiffBackend)
			require.NoError(t, drifts.ValidateDiffBackend())
			require.NoError(t, newCmd.ParseFlags([]string{"--diff-backend=unknown"}))
			require.ErrorContains(t, drifts.ValidateDiffBackend(), "invalid diff backend")
		})
	}
}

func TestDriftOnlyRequiresTableOutput(t *testing.T) {
	t.Cleanup(func() { drifts = pkg.Drift{} })

	for _, newCommand := range []func() *cobra.Command{getRunCommand, getAllCommand} {
		for _, output := range []string{"", "json", "yaml", "table", "t", "TABLE"} {
			command := newCommand()
			t.Run(command.Name()+"/"+output, func(t *testing.T) {
				args := []string{"--drift-only", "--output", output, "--skip-validation"}
				if command.Name() == "run" {
					args = append(args, "release", "chart")
				}

				command.SetArgs(args)

				ran := false
				command.RunE = func(_ *cobra.Command, _ []string) error {
					ran = true

					return nil
				}

				err := command.Execute()

				switch output {
				case "table", "t", "TABLE":
					require.NoError(t, err)
					assert.True(t, ran)
				default:
					require.ErrorContains(t, err, "--drift-only requires --output table")
					assert.False(t, ran)
				}
			})
		}
	}
}
