package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

func getPercentile(percentiles map[string]float64, key string) float64 {
	if val, ok := percentiles[key]; ok {
		return val
	}
	return 0
}

// JSONResults represents the complete test results in JSON format
type JSONResults struct {
	Summary               JSONSummary               `json:"summary"`
	TestResults           []JSONTestResult          `json:"test_results"`
	PerformanceHighlights JSONPerformanceHighlights `json:"performance_highlights"`
}

// JSONSummary represents the overall summary statistics. TotalTests counts
// the tests that were started; after an interrupt (SIGINT, SIGTERM or SIGHUP)
// Interrupted is true and TestsNotRun tells how many more were planned.
type JSONSummary struct {
	TotalTests    int    `json:"total_tests"`
	Passed        int    `json:"passed"`
	Failed        int    `json:"failed"`
	TotalDuration string `json:"total_duration"`
	Interrupted   bool   `json:"interrupted"`
	TestsNotRun   int    `json:"tests_not_run"`
}

// JSONTestResult represents a single test result for JSON output. The
// percentiles and the CPU usage are left out for a test that produced no fio
// statistics, such as a failed one, and so is JobCount: the number of fio
// jobs the figures cover, which were combined by aggregateJobs when it is
// above 1. Interrupted marks the test that a signal stopped.
type JSONTestResult struct {
	TestName         string             `json:"test_name"`
	Description      string             `json:"description"`
	Status           string             `json:"status"`
	Duration         string             `json:"duration"`
	IOPS             float64            `json:"iops"`
	BandwidthMBps    float64            `json:"bandwidth_mbps"`
	LatencyUs        float64            `json:"latency_us"`
	IOPSStats        JSONIOPSStats      `json:"iops_stats"`
	BandwidthStats   JSONBandwidthStats `json:"bandwidth_stats"`
	LatencyStats     JSONLatencyStats   `json:"latency_stats"`
	Percentiles      *JSONPercentiles   `json:"latency_percentiles,omitempty"`
	WritePercentiles *JSONPercentiles   `json:"latency_percentiles_write,omitempty"`
	CPUUsage         *JSONCPUUsage      `json:"cpu_usage,omitempty"`
	DiskUtil         []JSONDiskUtil     `json:"disk_utilization,omitempty"`
	JobCount         int                `json:"job_count,omitempty"`
	Error            string             `json:"error,omitempty"`
	Interrupted      bool               `json:"interrupted,omitempty"`
}

// JSONIOPSStats represents IOPS statistics
type JSONIOPSStats struct {
	Read  JSONIOPSDetail `json:"read"`
	Write JSONIOPSDetail `json:"write"`
	Total float64        `json:"total"`
}

// JSONIOPSDetail represents detailed IOPS metrics
type JSONIOPSDetail struct {
	IOPS   float64 `json:"iops"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Avg    float64 `json:"avg"`
	StdDev float64 `json:"stddev"`
}

// JSONBandwidthStats represents bandwidth statistics
type JSONBandwidthStats struct {
	Read  JSONBandwidthDetail `json:"read"`
	Write JSONBandwidthDetail `json:"write"`
	Total float64             `json:"total_mbps"`
}

// JSONBandwidthDetail represents detailed bandwidth metrics
type JSONBandwidthDetail struct {
	BandwidthMBps float64 `json:"bandwidth_mbps"`
	Min           float64 `json:"min_mbps"`
	Max           float64 `json:"max_mbps"`
	Avg           float64 `json:"avg_mbps"`
}

// JSONLatencyStats represents latency statistics
type JSONLatencyStats struct {
	Read  JSONLatencyDetail `json:"read"`
	Write JSONLatencyDetail `json:"write"`
}

// JSONLatencyDetail represents detailed latency metrics
type JSONLatencyDetail struct {
	SubmissionLat JSONLatencyMetric `json:"submission_latency_us"`
	CompletionLat JSONLatencyMetric `json:"completion_latency_us"`
	TotalLat      JSONLatencyMetric `json:"total_latency_us"`
}

// JSONLatencyMetric represents latency metric values
type JSONLatencyMetric struct {
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Avg    float64 `json:"avg"`
	StdDev float64 `json:"stddev"`
}

// JSONPercentiles represents completion latency percentiles in microseconds.
// In a test result "latency_percentiles" holds those of the reads, as it
// always has, and "latency_percentiles_write" those of the writes; the latter
// is left out when the test wrote nothing.
type JSONPercentiles struct {
	P1     float64 `json:"p1"`
	P5     float64 `json:"p5"`
	P10    float64 `json:"p10"`
	P20    float64 `json:"p20"`
	P30    float64 `json:"p30"`
	P40    float64 `json:"p40"`
	P50    float64 `json:"p50"`
	P60    float64 `json:"p60"`
	P70    float64 `json:"p70"`
	P80    float64 `json:"p80"`
	P90    float64 `json:"p90"`
	P95    float64 `json:"p95"`
	P99    float64 `json:"p99"`
	P99_5  float64 `json:"p99_5"`
	P99_9  float64 `json:"p99_9"`
	P99_95 float64 `json:"p99_95"`
	P99_99 float64 `json:"p99_99"`
}

// JSONCPUUsage represents CPU usage statistics
type JSONCPUUsage struct {
	UserCPU         float64 `json:"user_cpu_percent"`
	SystemCPU       float64 `json:"system_cpu_percent"`
	ContextSwitches int64   `json:"context_switches"`
	MajorFaults     int64   `json:"major_faults"`
	MinorFaults     int64   `json:"minor_faults"`
}

// JSONDiskUtil represents disk utilization
type JSONDiskUtil struct {
	Device       string  `json:"device"`
	ReadIOs      int64   `json:"read_ios"`
	WriteIOs     int64   `json:"write_ios"`
	ReadSectors  int64   `json:"read_sectors"`
	WriteSectors int64   `json:"write_sectors"`
	Utilization  float64 `json:"utilization_percent"`
}

// JSONPerformanceHighlights represents the performance highlights
type JSONPerformanceHighlights struct {
	HighestIOPS      JSONHighlight `json:"highest_iops"`
	HighestBandwidth JSONHighlight `json:"highest_bandwidth"`
	LowestLatency    JSONHighlight `json:"lowest_latency"`
}

// JSONHighlight represents a single performance highlight
type JSONHighlight struct {
	TestName string  `json:"test_name"`
	Value    float64 `json:"value"`
	Unit     string  `json:"unit"`
}

// percentilesUs converts fio's completion latency percentiles from
// nanoseconds to microseconds.
func percentilesUs(ns map[string]float64) JSONPercentiles {
	us := func(key string) float64 { return getPercentile(ns, key) / 1000 }
	return JSONPercentiles{
		P1:     us("1.000000"),
		P5:     us("5.000000"),
		P10:    us("10.000000"),
		P20:    us("20.000000"),
		P30:    us("30.000000"),
		P40:    us("40.000000"),
		P50:    us("50.000000"),
		P60:    us("60.000000"),
		P70:    us("70.000000"),
		P80:    us("80.000000"),
		P90:    us("90.000000"),
		P95:    us("95.000000"),
		P99:    us("99.000000"),
		P99_5:  us("99.500000"),
		P99_9:  us("99.900000"),
		P99_95: us("99.950000"),
		P99_99: us("99.990000"),
	}
}

// saveResultsToJSON writes the results of a run that planned total tests to
// filename.
func saveResultsToJSON(results []TestResult, total int, filename string) error {
	// Calculate summary statistics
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

	// Find performance highlights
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

	// Without a passed test there is no lowest latency; do not let the
	// search sentinel leak into the file.
	if minLatency.AvgLatencyUs == 999999999 {
		minLatency.AvgLatencyUs = 0
	}

	// Build JSON structure
	jsonResults := JSONResults{
		Summary: JSONSummary{
			TotalTests:    len(results),
			Passed:        passed,
			Failed:        failed,
			TotalDuration: totalDuration.String(),
			Interrupted:   wasInterrupted(results, total),
			TestsNotRun:   max(total-len(results), 0),
		},
		TestResults: make([]JSONTestResult, 0, len(results)),
		PerformanceHighlights: JSONPerformanceHighlights{
			HighestIOPS: JSONHighlight{
				TestName: maxIOPS.TestName,
				Value:    maxIOPS.TotalIOPS,
				Unit:     "iops",
			},
			HighestBandwidth: JSONHighlight{
				TestName: maxBW.TestName,
				Value:    maxBW.TotalBWMBps,
				Unit:     "MB/s",
			},
			LowestLatency: JSONHighlight{
				TestName: minLatency.TestName,
				Value:    minLatency.AvgLatencyUs,
				Unit:     "μs",
			},
		},
	}

	// Add test results
	for _, r := range results {
		testResult := JSONTestResult{
			TestName:      r.TestName,
			Description:   r.Description,
			Status:        r.Status,
			Duration:      r.Duration.Round(time.Second).String(),
			IOPS:          r.TotalIOPS,
			BandwidthMBps: r.TotalBWMBps,
			LatencyUs:     r.AvgLatencyUs,
			JobCount:      r.JobCount,
			Interrupted:   r.Interrupted,
		}

		// Populate IOPS stats
		if r.FioJob != nil {
			testResult.IOPSStats = JSONIOPSStats{
				Read: JSONIOPSDetail{
					IOPS:   r.ReadIOPS,
					Min:    r.FioJob.Read.IOPSMin,
					Max:    r.FioJob.Read.IOPSMax,
					Avg:    r.FioJob.Read.IOPSMean,
					StdDev: r.FioJob.Read.IOPSStddev,
				},
				Write: JSONIOPSDetail{
					IOPS:   r.WriteIOPS,
					Min:    r.FioJob.Write.IOPSMin,
					Max:    r.FioJob.Write.IOPSMax,
					Avg:    r.FioJob.Write.IOPSMean,
					StdDev: r.FioJob.Write.IOPSStddev,
				},
				Total: r.TotalIOPS,
			}

			// Populate Bandwidth stats
			testResult.BandwidthStats = JSONBandwidthStats{
				Read: JSONBandwidthDetail{
					BandwidthMBps: r.ReadBWMBps,
					Min:           r.FioJob.Read.BWMin / 1024,
					Max:           r.FioJob.Read.BWMax / 1024,
					Avg:           r.FioJob.Read.BWMean / 1024,
				},
				Write: JSONBandwidthDetail{
					BandwidthMBps: r.WriteBWMBps,
					Min:           r.FioJob.Write.BWMin / 1024,
					Max:           r.FioJob.Write.BWMax / 1024,
					Avg:           r.FioJob.Write.BWMean / 1024,
				},
				Total: r.TotalBWMBps,
			}

			// Populate Latency stats (convert from ns to us)
			testResult.LatencyStats = JSONLatencyStats{
				Read: JSONLatencyDetail{
					SubmissionLat: JSONLatencyMetric{
						Min:    r.FioJob.Read.Slat.Min / 1000,
						Max:    r.FioJob.Read.Slat.Max / 1000,
						Avg:    r.FioJob.Read.Slat.Mean / 1000,
						StdDev: r.FioJob.Read.Slat.Stddev / 1000,
					},
					CompletionLat: JSONLatencyMetric{
						Min:    r.FioJob.Read.Clat.Min / 1000,
						Max:    r.FioJob.Read.Clat.Max / 1000,
						Avg:    r.FioJob.Read.Clat.Mean / 1000,
						StdDev: r.FioJob.Read.Clat.Stddev / 1000,
					},
					TotalLat: JSONLatencyMetric{
						Min:    r.FioJob.Read.LatNs.Min / 1000,
						Max:    r.FioJob.Read.LatNs.Max / 1000,
						Avg:    r.FioJob.Read.LatNs.Mean / 1000,
						StdDev: r.FioJob.Read.LatNs.Stddev / 1000,
					},
				},
				Write: JSONLatencyDetail{
					SubmissionLat: JSONLatencyMetric{
						Min:    r.FioJob.Write.Slat.Min / 1000,
						Max:    r.FioJob.Write.Slat.Max / 1000,
						Avg:    r.FioJob.Write.Slat.Mean / 1000,
						StdDev: r.FioJob.Write.Slat.Stddev / 1000,
					},
					CompletionLat: JSONLatencyMetric{
						Min:    r.FioJob.Write.Clat.Min / 1000,
						Max:    r.FioJob.Write.Clat.Max / 1000,
						Avg:    r.FioJob.Write.Clat.Mean / 1000,
						StdDev: r.FioJob.Write.Clat.Stddev / 1000,
					},
					TotalLat: JSONLatencyMetric{
						Min:    r.FioJob.Write.LatNs.Min / 1000,
						Max:    r.FioJob.Write.LatNs.Max / 1000,
						Avg:    r.FioJob.Write.LatNs.Mean / 1000,
						StdDev: r.FioJob.Write.LatNs.Stddev / 1000,
					},
				},
			}

			// Populate percentiles: the read side for every test that ran
			// (all zero when it read nothing), the write side when it wrote
			read := percentilesUs(r.FioJob.Read.Clat.Percentile)
			testResult.Percentiles = &read
			if len(r.FioJob.Write.Clat.Percentile) > 0 {
				write := percentilesUs(r.FioJob.Write.Clat.Percentile)
				testResult.WritePercentiles = &write
			}

			// Populate CPU usage
			testResult.CPUUsage = &JSONCPUUsage{
				UserCPU:         r.FioJob.UsrCPU,
				SystemCPU:       r.FioJob.SysCPU,
				ContextSwitches: r.FioJob.Ctx,
				MajorFaults:     r.FioJob.MajF,
				MinorFaults:     r.FioJob.MinF,
			}
		}

		// Populate disk utilization
		if len(r.DiskUtil) > 0 {
			testResult.DiskUtil = make([]JSONDiskUtil, 0, len(r.DiskUtil))
			for _, disk := range r.DiskUtil {
				testResult.DiskUtil = append(testResult.DiskUtil, JSONDiskUtil{
					Device:       disk.Name,
					ReadIOs:      disk.ReadIOs,
					WriteIOs:     disk.WriteIOs,
					ReadSectors:  disk.ReadSectors,
					WriteSectors: disk.WriteSectors,
					Utilization:  disk.Util,
				})
			}
		}

		if r.Error != nil {
			testResult.Error = r.Error.Error()
		}

		jsonResults.TestResults = append(jsonResults.TestResults, testResult)
	}

	// Marshal to JSON with pretty printing
	jsonData, err := json.MarshalIndent(jsonResults, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %v", err)
	}

	// Write to file
	err = os.WriteFile(filename, jsonData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write JSON file: %v", err)
	}

	return nil
}
