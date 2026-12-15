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
