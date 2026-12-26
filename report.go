package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/pkg/twwidth"
	"github.com/olekukonko/tablewriter/tw"
)

// displayTestResult writes the detailed report tables for one test to w.
func displayTestResult(w io.Writer, result TestResult) {
	if result.Status == "FAILED" {
		table := newReportTable("Metric", "Value")
		table.aligns = []tw.Align{tw.AlignLeft, tw.AlignLeft}
		table.Append([]string{"Status", fmt.Sprintf("❌ %s", result.Status)})
		if result.Error != nil {
			table.Append([]string{"Error", result.Error.Error()})
		}
		table.Render(w)
		return
	}

	job := result.FioJob

	// Test Info
	fmt.Fprintln(w, "Test Information")
	infoTable := newReportTable("Metric", "Value")
	infoTable.aligns = []tw.Align{tw.AlignLeft, tw.AlignLeft}
	infoTable.Append([]string{"Status", "✅ PASSED"})
	infoTable.Append([]string{"Test Name", result.TestName})
	infoTable.Append([]string{"Description", result.Description})
	infoTable.Append([]string{"Duration", result.Duration.Round(time.Second).String()})
	if result.JobCount > 1 {
		infoTable.Append([]string{"Jobs", fmt.Sprintf("%d, reported as one (see README)", result.JobCount)})
	}
	infoTable.Render(w)
	fmt.Fprintln(w)

	// IOPS Statistics
	fmt.Fprintln(w, "IOPS Statistics")
	iopsTable := newReportTable("", "Read", "Write", "Total")
	iopsTable.Append([]string{"IOPS", fmt.Sprintf("%.0f", result.ReadIOPS), fmt.Sprintf("%.0f", result.WriteIOPS), fmt.Sprintf("%.0f", result.TotalIOPS)})
	if job != nil {
		iopsTable.Append([]string{"IOPS Min", fmt.Sprintf("%.0f", job.Read.IOPSMin), fmt.Sprintf("%.0f", job.Write.IOPSMin), "-"})
		iopsTable.Append([]string{"IOPS Max", fmt.Sprintf("%.0f", job.Read.IOPSMax), fmt.Sprintf("%.0f", job.Write.IOPSMax), "-"})
		iopsTable.Append([]string{"IOPS Avg", fmt.Sprintf("%.0f", job.Read.IOPSMean), fmt.Sprintf("%.0f", job.Write.IOPSMean), "-"})
		iopsTable.Append([]string{"IOPS StdDev", fmt.Sprintf("%.0f", job.Read.IOPSStddev), fmt.Sprintf("%.0f", job.Write.IOPSStddev), "-"})
	}
	iopsTable.Render(w)
	fmt.Fprintln(w)

	// Bandwidth Statistics
	fmt.Fprintln(w, "Bandwidth Statistics")
	bwTable := newReportTable("", "Read (MB/s)", "Write (MB/s)", "Total (MB/s)")
	bwTable.Append([]string{"Bandwidth", fmt.Sprintf("%.2f", result.ReadBWMBps), fmt.Sprintf("%.2f", result.WriteBWMBps), fmt.Sprintf("%.2f", result.TotalBWMBps)})
	if job != nil {
		bwTable.Append([]string{"BW Min", fmt.Sprintf("%.2f", job.Read.BWMin/1024), fmt.Sprintf("%.2f", job.Write.BWMin/1024), "-"})
		bwTable.Append([]string{"BW Max", fmt.Sprintf("%.2f", job.Read.BWMax/1024), fmt.Sprintf("%.2f", job.Write.BWMax/1024), "-"})
		bwTable.Append([]string{"BW Avg", fmt.Sprintf("%.2f", job.Read.BWMean/1024), fmt.Sprintf("%.2f", job.Write.BWMean/1024), "-"})
	}
	bwTable.Render(w)
	fmt.Fprintln(w)

	// Latency Statistics
	fmt.Fprintln(w, "Latency Statistics (microseconds)")
	latTable := newReportTable("", "Read", "Write")
	if job != nil {
		latTable.Append([]string{"Submission Lat (slat) Min", fmt.Sprintf("%.2f", job.Read.Slat.Min/1000), fmt.Sprintf("%.2f", job.Write.Slat.Min/1000)})
		latTable.Append([]string{"Submission Lat (slat) Max", fmt.Sprintf("%.2f", job.Read.Slat.Max/1000), fmt.Sprintf("%.2f", job.Write.Slat.Max/1000)})
		latTable.Append([]string{"Submission Lat (slat) Avg", fmt.Sprintf("%.2f", job.Read.Slat.Mean/1000), fmt.Sprintf("%.2f", job.Write.Slat.Mean/1000)})
		latTable.Append([]string{"Submission Lat (slat) StdDev", fmt.Sprintf("%.2f", job.Read.Slat.Stddev/1000), fmt.Sprintf("%.2f", job.Write.Slat.Stddev/1000)})
		latTable.Append([]string{"", "", ""})
		latTable.Append([]string{"Completion Lat (clat) Min", fmt.Sprintf("%.2f", job.Read.Clat.Min/1000), fmt.Sprintf("%.2f", job.Write.Clat.Min/1000)})
		latTable.Append([]string{"Completion Lat (clat) Max", fmt.Sprintf("%.2f", job.Read.Clat.Max/1000), fmt.Sprintf("%.2f", job.Write.Clat.Max/1000)})
		latTable.Append([]string{"Completion Lat (clat) Avg", fmt.Sprintf("%.2f", job.Read.Clat.Mean/1000), fmt.Sprintf("%.2f", job.Write.Clat.Mean/1000)})
		latTable.Append([]string{"Completion Lat (clat) StdDev", fmt.Sprintf("%.2f", job.Read.Clat.Stddev/1000), fmt.Sprintf("%.2f", job.Write.Clat.Stddev/1000)})
		latTable.Append([]string{"", "", ""})
		latTable.Append([]string{"Total Lat Min", fmt.Sprintf("%.2f", job.Read.LatNs.Min/1000), fmt.Sprintf("%.2f", job.Write.LatNs.Min/1000)})
		latTable.Append([]string{"Total Lat Max", fmt.Sprintf("%.2f", job.Read.LatNs.Max/1000), fmt.Sprintf("%.2f", job.Write.LatNs.Max/1000)})
		latTable.Append([]string{"Total Lat Avg", fmt.Sprintf("%.2f", job.Read.LatNs.Mean/1000), fmt.Sprintf("%.2f", job.Write.LatNs.Mean/1000)})
		latTable.Append([]string{"Total Lat StdDev", fmt.Sprintf("%.2f", job.Read.LatNs.Stddev/1000), fmt.Sprintf("%.2f", job.Write.LatNs.Stddev/1000)})
	}
	latTable.Render(w)
	fmt.Fprintln(w)

	// Completion Latency Percentiles
	if job != nil {
		displayPercentiles(w, job)
	}

	// CPU Usage
	if job != nil {
		fmt.Fprintln(w, "CPU Usage")
		cpuTable := newReportTable("Metric", "Value")
		cpuTable.aligns = []tw.Align{tw.AlignLeft, tw.AlignRight}
		cpuTable.Append([]string{"User CPU", fmt.Sprintf("%.2f%%", job.UsrCPU)})
		cpuTable.Append([]string{"System CPU", fmt.Sprintf("%.2f%%", job.SysCPU)})
		cpuTable.Append([]string{"Context Switches", fmt.Sprintf("%d", job.Ctx)})
		cpuTable.Append([]string{"Major Faults", fmt.Sprintf("%d", job.MajF)})
		cpuTable.Append([]string{"Minor Faults", fmt.Sprintf("%d", job.MinF)})
		cpuTable.Render(w)
		fmt.Fprintln(w)
	}

	// Disk Utilization
	if len(result.DiskUtil) > 0 {
		fmt.Fprintln(w, "Disk Utilization")
		diskTable := newReportTable("Device", "Rd IOPS", "Wr IOPS", "Rd Sectors", "Wr Sectors", "Util%")
		diskTable.aligns = []tw.Align{tw.AlignLeft, tw.AlignRight, tw.AlignRight, tw.AlignRight, tw.AlignRight, tw.AlignRight}
		for _, disk := range result.DiskUtil {
			diskTable.Append([]string{
				disk.Name,
				fmt.Sprintf("%d", disk.ReadIOs),
				fmt.Sprintf("%d", disk.WriteIOs),
				fmt.Sprintf("%d", disk.ReadSectors),
				fmt.Sprintf("%d", disk.WriteSectors),
				fmt.Sprintf("%.2f%%", disk.Util),
			})
		}
		diskTable.Render(w)
		fmt.Fprintln(w)
	}
}

// reportedPercentiles are the completion latency percentiles shown in the
// report, as keyed in fio's output.
var reportedPercentiles = []string{"1.000000", "5.000000", "10.000000", "20.000000", "30.000000", "40.000000",
	"50.000000", "60.000000", "70.000000", "80.000000", "90.000000", "95.000000",
	"99.000000", "99.500000", "99.900000", "99.950000", "99.990000"}

// displayPercentiles writes the completion latency percentiles of the
// directions that did IO: one value column for a read-only or write-only
// job, a read and a write column for a mixed one. A job without percentiles
// gets no table.
func displayPercentiles(w io.Writer, job *FioJobResult) {
	read, write := job.Read.Clat.Percentile, job.Write.Clat.Percentile
	cell := func(percentiles map[string]float64, p string) string {
		if val, ok := percentiles[p]; ok {
			return fmt.Sprintf("%.2f", val/1000)
		}
		return "-"
	}

	var table *reportTable
	switch {
	case len(read) > 0 && len(write) > 0:
		fmt.Fprintln(w, "Completion Latency Percentiles (microseconds)")
		table = newReportTable("Percentile", "Read (μs)", "Write (μs)")
		for _, p := range reportedPercentiles {
			_, inRead := read[p]
			_, inWrite := write[p]
			if inRead || inWrite {
				table.Append([]string{percentileLabel(p), cell(read, p), cell(write, p)})
			}
		}
	case len(read) > 0 || len(write) > 0:
		direction, percentiles := "Read", read
		if len(read) == 0 {
			direction, percentiles = "Write", write
		}
		fmt.Fprintf(w, "Completion Latency Percentiles (microseconds) - %s\n", direction)
		table = newReportTable("Percentile", "Latency (μs)")
		for _, p := range reportedPercentiles {
			if _, ok := percentiles[p]; ok {
				table.Append([]string{percentileLabel(p), cell(percentiles, p)})
			}
		}
	default:
		return
	}
	table.Render(w)
	fmt.Fprintln(w)
}

func percentileLabel(key string) string {
	return fmt.Sprintf("p%.2f", parseFloat(key))
}

// truncateName shortens name to at most max characters without splitting a
// multi-byte character.
func truncateName(name string, max int) string {
	runes := []rune(name)
	if len(runes) <= max {
		return name
	}
	return string(runes[:max])
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// Minimum content widths per column count, chosen so that every table ends up
// with the same total width (~115 characters).
var reportColumnWidths = map[int][]int{
	2: {40, 66},                 // Test Info, CPU Usage, Percentiles
	3: {40, 32, 31},             // Latency, Highlights
	4: {40, 20, 20, 20},         // IOPS, Bandwidth
	6: {40, 11, 11, 11, 11, 10}, // Details, Disk Utilization
}

// ANSI styles for table headers.
const (
	headerGreen   = "\033[1;32m"
	headerYellow  = "\033[1;33m"
	headerMagenta = "\033[1;35m"
	ansiReset     = "\033[0m"
)

// reportTable collects rows and renders them as a bordered table with a
// line between rows. Columns never shrink below their minimum width and grow
// to fit longer content.
type reportTable struct {
	headers     []string
	minWidths   []int
	aligns      []tw.Align
	headerColor string
	rows        [][]string
}

// newReportTable creates a table whose first column is left-aligned and the
// remaining columns right-aligned.
func newReportTable(headers ...string) *reportTable {
	aligns := make([]tw.Align, len(headers))
	for i := range aligns {
		aligns[i] = tw.AlignRight
	}
	if len(aligns) > 0 {
		aligns[0] = tw.AlignLeft
	}
	return &reportTable{
		headers:   headers,
		minWidths: reportColumnWidths[len(headers)],
		aligns:    aligns,
	}
}

func (t *reportTable) Append(row []string) {
	t.rows = append(t.rows, row)
}

// Render writes the table to w.
func (t *reportTable) Render(w io.Writer) {
	// Column width is the widest cell, but never below the minimum.
	widths := tw.NewMapper[int, int]()
	for col, header := range t.headers {
		width := twwidth.Width(header)
		if col < len(t.minWidths) && t.minWidths[col] > width {
			width = t.minWidths[col]
		}
		for _, row := range t.rows {
			if col < len(row) && twwidth.Width(row[col]) > width {
				width = twwidth.Width(row[col])
			}
		}
		widths.Set(col, width+2) // one space of padding on each side
	}

	headers := make([]string, len(t.headers))
	for i, header := range t.headers {
		headers[i] = strings.ToUpper(header)
		if t.headerColor != "" && header != "" {
			headers[i] = t.headerColor + headers[i] + ansiReset
		}
	}

	table := tablewriter.NewTable(w,
		tablewriter.WithRendition(tw.Rendition{
			Symbols:  tw.NewSymbols(tw.StyleLight),
			Settings: tw.Settings{Separators: tw.Separators{BetweenRows: tw.On}},
		}),
		tablewriter.WithColumnWidths(widths),
		tablewriter.WithHeaderAutoFormat(tw.Off),
		tablewriter.WithHeaderAlignment(tw.AlignCenter),
		tablewriter.WithHeaderAutoWrap(tw.WrapNone),
		tablewriter.WithRowAutoWrap(tw.WrapNone),
		tablewriter.WithRowAlignmentConfig(tw.CellAlignment{PerColumn: t.aligns}),
	)
	table.Header(headers)
	for _, row := range t.rows {
		if err := table.Append(row); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not add table row: %v\n", err)
		}
	}
	if err := table.Render(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not render table: %v\n", err)
	}
}

// displaySummary writes the overall summary of all tests to w.
func displaySummary(w io.Writer, results []TestResult) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, strings.Repeat("=", 80))
	fmt.Fprintln(w, "=== OVERALL SUMMARY ===")
	fmt.Fprintln(w, strings.Repeat("=", 80))
	fmt.Fprintln(w)

	// Summary statistics
	passed := 0
	failed := 0
	var totalDuration time.Duration

	for _, r := range results {
		if r.Status == "PASSED" {
			passed++
		} else {
			failed++
		}
		totalDuration += r.Duration
	}

	// Display statistics
	statsTable := newReportTable("Metric", "Value")
	statsTable.aligns = []tw.Align{tw.AlignLeft, tw.AlignRight}
	statsTable.headerColor = headerGreen
	statsTable.Append([]string{"Total Tests", strconv.Itoa(len(results))})
	statsTable.Append([]string{"Passed", strconv.Itoa(passed)})
	statsTable.Append([]string{"Failed", strconv.Itoa(failed)})
	statsTable.Append([]string{"Total Duration", totalDuration.String()})
	statsTable.Render(w)

	fmt.Fprintln(w)

	// Detailed results table
	detailsTable := newReportTable("Test Name", "Status", "IOPS", "BW (MB/s)", "Lat (μs)", "Duration")
	detailsTable.aligns = []tw.Align{tw.AlignLeft, tw.AlignCenter, tw.AlignRight, tw.AlignRight, tw.AlignRight, tw.AlignLeft}
	detailsTable.headerColor = headerYellow

	for _, r := range results {
		status := "❌"
		if r.Status == "PASSED" {
			status = "✅"
		}

		iops := "-"
		bw := "-"
		lat := "-"

		if r.Status == "PASSED" {
			iops = fmt.Sprintf("%.0f", r.TotalIOPS)
			bw = fmt.Sprintf("%.2f", r.TotalBWMBps)
			lat = fmt.Sprintf("%.2f", r.AvgLatencyUs)
		}

		detailsTable.Append([]string{
			r.TestName,
			status,
			iops,
			bw,
			lat,
			r.Duration.Round(time.Second).String(),
		})
	}

	detailsTable.Render(w)

	// Performance summary
	fmt.Fprintln(w)
	fmt.Fprintln(w, "=== Performance Highlights ===")

	var maxIOPS, maxBW, minLatency TestResult
	maxIOPS.TotalIOPS = 0
	maxBW.TotalBWMBps = 0
	minLatency.AvgLatencyUs = 999999999

	for _, r := range results {
		if r.Status == "PASSED" {
			if r.TotalIOPS > maxIOPS.TotalIOPS {
				maxIOPS = r
			}
			if r.TotalBWMBps > maxBW.TotalBWMBps {
				maxBW = r
			}
			if r.AvgLatencyUs < minLatency.AvgLatencyUs && r.AvgLatencyUs > 0 {
				minLatency = r
			}
		}
	}

	highlightsTable := newReportTable("Category", "Test", "Value")
	highlightsTable.aligns = []tw.Align{tw.AlignLeft, tw.AlignLeft, tw.AlignRight}
	highlightsTable.headerColor = headerMagenta

	if maxIOPS.TotalIOPS > 0 {
		testName := truncateName(maxIOPS.TestName, 32)
		highlightsTable.Append([]string{
			"Highest IOPS",
			testName,
			fmt.Sprintf("%.0f", maxIOPS.TotalIOPS),
		})
	}

	if maxBW.TotalBWMBps > 0 {
		testName := truncateName(maxBW.TestName, 32)
		highlightsTable.Append([]string{
			"Highest Bandwidth",
			testName,
			fmt.Sprintf("%.2f MB/s", maxBW.TotalBWMBps),
		})
	}

	if minLatency.AvgLatencyUs < 999999999 {
		testName := truncateName(minLatency.TestName, 32)
		highlightsTable.Append([]string{
			"Lowest Latency",
			testName,
			fmt.Sprintf("%.2f μs", minLatency.AvgLatencyUs),
		})
	}

	highlightsTable.Render(w)

	fmt.Fprintln(w)
	fmt.Fprintln(w, strings.Repeat("=", 80))
	fmt.Fprintln(w, "Testing completed!")
	fmt.Fprintln(w, strings.Repeat("=", 80))
}
