package pkg

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKubeDiffArgs(t *testing.T) {
	drift := Drift{Concurrency: 2}
	argsWithSecrets := []string{"--show-managed-fields=false", "--concurrency=2", "-f=manifest.yaml", "--show-secrets"}

	assert.Equal(t, argsWithSecrets[:3], drift.kubeDiffArgs("manifest.yaml"))

	drift.ShowSecrets = true
	assert.Equal(t, argsWithSecrets, drift.kubeDiffArgs("manifest.yaml"))
}
