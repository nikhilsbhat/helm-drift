package pkg

import (
	"bytes"
	"testing"

	"github.com/nikhilsbhat/helm-drift/pkg/deviation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunTableAndAllTable(t *testing.T) {
	drift := Drift{NoColor: true}
	drift.SetLogger("error")
	drift.SetWriter(new(bytes.Buffer))

	table := drift.tableSchema()
	hasDrift := drift.runTable(table, []*deviation.DriftedRelease{{
		Release: "release",
		Deviations: []*deviation.Deviation{
			{Kind: "Deployment", Resource: "sample", HasDrift: true},
			{Kind: "Service", Resource: "sample"},
		},
	}})

	assert.True(t, hasDrift)

	table = drift.tableSchema()
	hasDrift = drift.allTable(table, []*deviation.DriftedRelease{
		{Release: "clean", Namespace: "sample"},
		{Release: "drifted", Namespace: "sample", HasDrift: true},
	})

	assert.True(t, hasDrift)
}

func TestTableDriftSummary(t *testing.T) {
	releases := []*deviation.DriftedRelease{
		{
			Release: "changed-release", HasDrift: true,
			Deviations: []*deviation.Deviation{
				{Kind: "Deployment", Resource: "changed-resource", HasDrift: true},
				{Kind: "Service", Resource: "clean-resource"},
			},
		},
		{Release: "clean-release"},
	}

	for _, test := range []struct {
		name, summary, changed, clean string
		all                           bool
	}{
		{name: "run", summary: "1 of 2 resources drifted", changed: "changed-resource", clean: "clean-resource"},
		{name: "all", summary: "1 of 2 releases drifted", changed: "changed-release", clean: "clean-release", all: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, filter := range []bool{false, true} {
				buffer := new(bytes.Buffer)
				drift := Drift{NoColor: true, All: test.all, DriftOnly: filter, table: true}
				drift.SetLogger("error")
				drift.SetWriter(buffer)

				require.NoError(t, drift.render(releases))

				output := buffer.String()
				assert.Contains(t, output, test.summary)
				assert.Contains(t, output, test.changed)
				assert.Contains(t, output, "DRIFT ")
				assert.NotContains(t, output, "DRIFTED")
				assert.Contains(t, output, "DRIFT STATUS")
				assert.Contains(t, output, deviation.Failed)
				assert.NotContains(t, output, "\x1b")

				if filter {
					assert.NotContains(t, output, test.clean)
				} else {
					assert.Contains(t, output, test.clean)
				}
			}
		})
	}
}

func TestTableDriftColors(t *testing.T) {
	releases := []*deviation.DriftedRelease{
		{
			Release: "changed", HasDrift: true,
			Deviations: []*deviation.Deviation{
				{Kind: "Deployment", Resource: "changed", HasDrift: true},
				{Kind: "Service", Resource: "clean"},
			},
		},
		{Release: "clean"},
	}

	for _, all := range []bool{false, true} {
		buffer := new(bytes.Buffer)
		drift := Drift{All: all, table: true}
		drift.SetLogger("error")
		drift.SetWriter(buffer)

		require.NoError(t, drift.render(releases))

		output := buffer.String()
		assert.Contains(t, output, "\x1b[31mYES\x1b[0m")
		assert.Contains(t, output, "\x1b[31mFAILED")
		assert.Contains(t, output, "\x1b[32mNO\x1b[0m")
	}
}

func TestWriteAndFlush(t *testing.T) {
	buffer := new(bytes.Buffer)
	drift := Drift{}
	drift.SetLogger("error")
	drift.SetWriter(buffer)

	drift.write("hello")
	drift.flush()

	assert.Equal(t, "hello", buffer.String())
}
