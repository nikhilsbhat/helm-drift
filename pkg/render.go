package pkg

import (
	"fmt"
	"os"
	"strings"

	"github.com/nikhilsbhat/helm-drift/pkg/deviation"
	"github.com/olekukonko/tablewriter"
)

func (drift *Drift) render(drifts []*deviation.DriftedRelease) error {
	drift.write(addNewLine(""))

	release := deviation.DriftedReleases(drifts)

	if drift.json || drift.yaml {
		drift.flush()

		return drift.renderer.Render(drifts)
	}

	if drift.table {
		drift.toTABLE(drifts)
		drift.flush()

		return nil
	}

	drift.print(drifts)

	if release.Drifted() && !drift.DisableExitWithError {
		drift.flush()

		os.Exit(1)
	}

	drift.flush()

	return nil
}

func (drift *Drift) toTABLE(drifts []*deviation.DriftedRelease) {
	drift.log.Debug("rendering the drifts in table format")
	table := drift.tableSchema()

	var count, total int

	subject := "resources"

	if drift.All {
		drift.allTable(table, drifts)
		releases := deviation.DriftedReleases(drifts)
		count, total = releases.Count(), len(releases)
		subject = "releases"
	} else {
		drift.runTable(table, drifts)
		resources := tableResources(drifts)
		count, total = resources.Count(), len(resources)
	}

	if !drift.NoColor {
		table.SetHeaderColor(tablewriter.Colors{tablewriter.Bold}, tablewriter.Colors{tablewriter.Bold}, tablewriter.Colors{tablewriter.Bold})
	}

	table.Render()
	drift.write(addNewLine(fmt.Sprintf("%d of %d %s drifted", count, total, subject)))
	drift.write(addNewLine(fmt.Sprintf("Time spent in identifying drift: '%v'\n", drift.timeSpent)))
}

func tableResources(releases []*deviation.DriftedRelease) deviation.Deviations {
	if len(releases) == 0 {
		return nil
	}

	return releases[0].Deviations
}

func (drift *Drift) runTable(table *tablewriter.Table, deviations []*deviation.DriftedRelease) bool {
	resources := tableResources(deviations)

	table.SetHeader([]string{"kind", "name", "drift"})

	for _, dft := range resources {
		drift.appendTableRow(table, dft.HasDrift, []string{dft.Kind, dft.Resource, dft.Drifted()})
	}

	hasDrift := resources.Status()

	table.SetCaption(true, drift.getCaption())
	drift.setTableStatus(table, hasDrift)

	return hasDrift == deviation.Failed
}

func (drift *Drift) allTable(table *tablewriter.Table, deviations []*deviation.DriftedRelease) bool {
	table.SetHeader([]string{"release", "namespace", "drift"})

	for _, dvn := range deviations {
		drift.appendTableRow(table, dvn.HasDrift, []string{dvn.Release, dvn.Namespace, dvn.Drifted()})
	}

	dvn := deviation.DriftedReleases(deviations)
	dvnStatus := dvn.Status()

	drift.setTableStatus(table, dvnStatus)

	return dvnStatus == deviation.Failed
}

func (drift *Drift) setTableStatus(table *tablewriter.Table, status string) {
	table.SetFooter([]string{"", "Drift status", status})

	if drift.NoColor {
		return
	}

	color := tablewriter.FgGreenColor
	if status == deviation.Failed {
		color = tablewriter.FgRedColor
	}

	table.SetFooterColor(tablewriter.Colors{}, tablewriter.Colors{tablewriter.Bold}, tablewriter.Colors{color})
}

func (drift *Drift) appendTableRow(table *tablewriter.Table, hasDrift bool, row []string) {
	if drift.DriftOnly && !hasDrift {
		return
	}

	if drift.NoColor {
		table.Append(row)

		return
	}

	color := tablewriter.FgGreenColor
	if hasDrift {
		color = tablewriter.FgRedColor
	}

	table.Rich(row, []tablewriter.Colors{{}, {}, {color}})
}

func (drift *Drift) print(drifts []*deviation.DriftedRelease) {
	if len(drifts) == 0 {
		drift.flush()
		os.Exit(0)
	}

	drft := drifts[0]
	deviations := deviation.Deviations(drft.Deviations)
	release := deviation.DriftedReleases(drifts)

	for _, dft := range drifts {
		if !dft.HasDrift {
			continue
		}

		drift.write(addNewLine("------------------------------------------------------------------------------------"))
		drift.write(addNewLine(fmt.Sprintf("Release                                : %s", dft.Release)))

		if len(dft.Chart) != 0 {
			drift.write(addNewLine(fmt.Sprintf("Chart                                  : %s", dft.Chart)))
		}

		for _, dvn := range dft.Deviations {
			if dvn.HasDrift {
				drift.write(addNewLine("------------------------------------------------------------------------------------"))
				drift.write(addNewLine(fmt.Sprintf("Identified drifts in: '%s' '%s'", dvn.Kind, dvn.Resource)))
				drift.write(addNewLine("-----------"))
				drift.write(addNewLine(""))
				drift.write(dvn.Deviations)
				drift.write(addNewLine(addNewLine("-----------")))
			}
		}

		drift.write(addNewLine("------------------------------------------------------------------------------------"))
	}

	switch !release.Drifted() {
	case true:
		drift.write(addNewLine("YAY...! NO DRIFTS FOUND"))
	default:
		drift.write(addNewLine("OOPS...! DRIFTS FOUND"))
	}

	drift.write(addNewLine("------------------------------------------------------------------------------------"))
	drift.write(addNewLine(fmt.Sprintf("Total time spent on identifying drifts : %v", drift.timeSpent)))

	if drift.All {
		drift.write(addNewLine(fmt.Sprintf("Total number of drifts found           : %v", deviations.Count())))
		drift.write(addNewLine(fmt.Sprintf("Status                                 : %s", deviations.Status())))
	} else {
		drift.write(addNewLine(fmt.Sprintf("Total number of drifts found           : %v", release.Count())))
		drift.write(addNewLine(fmt.Sprintf("Status                                 : %s", release.Status())))
	}

	drift.write(addNewLine("------------------------------------------------------------------------------------"))
}

func (drift *Drift) write(data string) {
	_, err := drift.writer.Write([]byte(data))
	if err != nil {
		drift.log.Fatalln(err)
	}
}

func (drift *Drift) flush() {
	if err := drift.writer.Flush(); err != nil {
		drift.log.Fatalln(err)
	}
}

func addNewLine(message string) string {
	return fmt.Sprintf("%s\n", message)
}

//nolint:nosnakecase
func (drift *Drift) tableSchema() *tablewriter.Table {
	table := tablewriter.NewWriter(drift.writer)
	table.SetAutoFormatHeaders(true)
	table.SetHeaderAlignment(tablewriter.ALIGN_CENTER)
	table.SetColMinWidth(1, 1)
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetBorder(false)
	table.SetHeaderLine(true)
	table.SetNoWhiteSpace(false)
	table.SetTablePadding("\t")
	table.SetAutoWrapText(true)
	table.SetCenterSeparator("|")
	table.SetRowSeparator("-")
	table.SetAutoMergeCells(false)

	return table
}

func (drift *Drift) getCaption() string {
	return fmt.Sprintf("Namespace: '%s'\nRelease: '%s'", drift.namespace, drift.release)
}

func (drift *Drift) SetOutputFormats() {
	switch strings.ToLower(drift.OutputFormat) {
	case "yaml", "y":
		drift.yaml = true
	case "json", "j":
		drift.json = true
	case "table", "t":
		drift.table = true
	default:
		if len(drift.OutputFormat) != 0 {
			drift.log.Fatalf("helm drift does not support format '%s', switching to default", drift.OutputFormat)
		}
	}
}
