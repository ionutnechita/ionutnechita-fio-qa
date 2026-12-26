package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func saveAndLoad(t *testing.T, results []TestResult) (JSONResults, []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "results.json")
	if err := saveResultsToJSON(results, len(results), path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded JSONResults
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("saved file is not valid JSON: %v", err)
	}
	return decoded, data
}

// The saved file format is consumed by other tools; the golden file pins the
// field names, units and layout.
func TestSaveResultsToJSONGolden(t *testing.T) {
	_, data := saveAndLoad(t, sampleResults(t))
	checkGolden(t, "results.golden.json", data)
}

func TestSaveResultsToJSON(t *testing.T) {
	got, _ := saveAndLoad(t, sampleResults(t))

	wantSummary := JSONSummary{TotalTests: 3, Passed: 2, Failed: 1, TotalDuration: "21.9s"}
	if got.Summary != wantSummary {
		t.Errorf("summary = %+v, want %+v", got.Summary, wantSummary)
	}
	if len(got.TestResults) != 3 {
		t.Fatalf("got %d test results, want 3", len(got.TestResults))
	}

	rw := got.TestResults[0]
	if rw.Status != "PASSED" || rw.Duration != "11s" {
		t.Errorf("status/duration = %q/%q", rw.Status, rw.Duration)
	}
	checks := []struct {
		name      string
		got, want float64
	}{
		{"iops", rw.IOPS, 245657.5},
		{"iops_stats.total", rw.IOPSStats.Total, 245657.5},
		{"iops_stats.read.max", rw.IOPSStats.Read.Max, 128000},
		{"iops_stats.write.stddev", rw.IOPSStats.Write.StdDev, 652.9375},
		// fio reports bw_min/max/mean in KiB/s; the file stores MiB/s.
		{"bandwidth_stats.read.bandwidth_mbps", rw.BandwidthStats.Read.BandwidthMBps, 480},
		{"bandwidth_stats.read.min_mbps", rw.BandwidthStats.Read.Min, 460},
		{"bandwidth_stats.read.max_mbps", rw.BandwidthStats.Read.Max, 500},
		{"bandwidth_stats.read.avg_mbps", rw.BandwidthStats.Read.Avg, 480.25},
		// fio reports latencies in ns; the file stores microseconds.
		{"read slat min", rw.LatencyStats.Read.SubmissionLat.Min, 2.585},
		{"read clat max", rw.LatencyStats.Read.CompletionLat.Max, 13532.157},
		{"write total lat avg", rw.LatencyStats.Write.TotalLat.Avg, 4176.4125},
		{"p1", rw.Percentiles.P1, 3883.008},
		{"p50", rw.Percentiles.P50, 4423.68},
		{"p99.5", rw.Percentiles.P99_5, 8224.768},
		{"p99.99", rw.Percentiles.P99_99, 10420.224},
		{"user cpu", rw.CPUUsage.UserCPU, 3.9325},
	}
	for _, c := range checks {
		if !almostEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if rw.CPUUsage.ContextSwitches != 413843 || rw.CPUUsage.MinorFaults != 4141 {
		t.Errorf("cpu usage = %+v", rw.CPUUsage)
	}
	if len(rw.DiskUtil) != 1 || rw.DiskUtil[0].Device != "nvme0n1" || rw.DiskUtil[0].ReadIOs != 1220864 {
		t.Errorf("disk utilization = %+v", rw.DiskUtil)
	}

	failed := got.TestResults[2]
	if failed.Status != "FAILED" || failed.Error == "" || failed.IOPS != 0 || failed.DiskUtil != nil {
		t.Errorf("failed result = %+v", failed)
	}

	h := got.PerformanceHighlights
	if h.HighestIOPS.TestName != "iops_and_bw_for_rand_reads_and_writes" || !almostEqual(h.HighestIOPS.Value, 245657.5) || h.HighestIOPS.Unit != "iops" {
		t.Errorf("highest_iops = %+v", h.HighestIOPS)
	}
	if h.HighestBandwidth.TestName != "iops_and_bw_for_rand_reads_and_writes" || h.HighestBandwidth.Unit != "MB/s" {
		t.Errorf("highest_bandwidth = %+v", h.HighestBandwidth)
	}
	if h.LowestLatency.TestName != "latency_for_random_reads" || !almostEqual(h.LowestLatency.Value, 61.37125) || h.LowestLatency.Unit != "μs" {
		t.Errorf("lowest_latency = %+v", h.LowestLatency)
	}
}

// Failed tests never win a highlight, whatever numbers they carry.
func TestSaveResultsToJSONHighlightsIgnoreFailedTests(t *testing.T) {
	results := []TestResult{
		{TestName: "ok", Status: "PASSED", TotalIOPS: 100, TotalBWMBps: 10, AvgLatencyUs: 500, Duration: time.Second},
		{TestName: "broken", Status: "FAILED", TotalIOPS: 9999, TotalBWMBps: 999, AvgLatencyUs: 1, Duration: time.Second},
	}
	got, _ := saveAndLoad(t, results)
	h := got.PerformanceHighlights
	if h.HighestIOPS.TestName != "ok" || h.HighestBandwidth.TestName != "ok" || h.LowestLatency.TestName != "ok" {
		t.Errorf("highlights = %+v", h)
	}
}

func TestSaveResultsToJSONUnwritablePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-such-dir", "results.json")
	if err := saveResultsToJSON(sampleResults(t), 3, path); err == nil {
		t.Error("expected an error for a path in a missing directory")
	}
}

// When no test passed there are no highlights. All three must then be empty
// and zero, like highest_iops and highest_bandwidth already were, instead of
// lowest_latency carrying the internal "not found" value 999999999.
func TestSaveResultsToJSONNoPassedTests(t *testing.T) {
	results := []TestResult{
		{TestName: "broken", Status: "FAILED", Duration: time.Second, Error: errors.New("fio command failed")},
	}
	got, _ := saveAndLoad(t, results)

	if got.Summary.Passed != 0 || got.Summary.Failed != 1 {
		t.Errorf("summary = %+v", got.Summary)
	}
	h := got.PerformanceHighlights
	for name, hl := range map[string]JSONHighlight{
		"highest_iops": h.HighestIOPS, "highest_bandwidth": h.HighestBandwidth, "lowest_latency": h.LowestLatency,
	} {
		if hl.TestName != "" || hl.Value != 0 {
			t.Errorf("%s = %+v, want no test and value 0", name, hl)
		}
	}
	if got.TestResults[0].Error != "fio command failed" {
		t.Errorf("error = %q", got.TestResults[0].Error)
	}

	empty, _ := saveAndLoad(t, nil)
	if empty.Summary.TotalTests != 0 || empty.PerformanceHighlights.LowestLatency.Value != 0 || len(empty.TestResults) != 0 {
		t.Errorf("empty run = %+v", empty)
	}
}

// "latency_percentiles" stays the read side; writes get their own object,
// present only when the test wrote something.
func TestSaveResultsToJSONWritePercentiles(t *testing.T) {
	results := []TestResult{
		fixtureResult(t, "wr", "write only", "fio-3.43-write.json", 0),
		fixtureResult(t, "mix", "80/20", "fio-3.43-randrw-mix80.json", 0),
		fixtureResult(t, "rd", "read only", "fio-3.43-randread-notes.json", 0),
	}
	got, raw := saveAndLoad(t, results)

	wr := got.TestResults[0]
	if wr.WritePercentiles == nil || !almostEqual(wr.WritePercentiles.P99, 1.928) {
		t.Errorf("write-only latency_percentiles_write = %+v, want p99 1.928", wr.WritePercentiles)
	}
	if wr.Percentiles == nil || wr.Percentiles.P99 != 0 {
		t.Errorf("write-only read p99 = %v, want 0", wr.Percentiles.P99)
	}
	mix := got.TestResults[1]
	if mix.Percentiles == nil || !almostEqual(mix.Percentiles.P99, 464.896) || mix.WritePercentiles == nil || !almostEqual(mix.WritePercentiles.P99, 6.944) {
		t.Errorf("mixed p99 read/write = %v/%+v, want 464.896/6.944", mix.Percentiles.P99, mix.WritePercentiles)
	}
	if rd := got.TestResults[2]; rd.WritePercentiles != nil || rd.Percentiles == nil || !almostEqual(rd.Percentiles.P99, 156.672) {
		t.Errorf("read-only percentiles = %+v, write = %+v", rd.Percentiles, rd.WritePercentiles)
	}
	if n := bytes.Count(raw, []byte(`"latency_percentiles_write"`)); n != 2 {
		t.Errorf("latency_percentiles_write appears %d times, want 2", n)
	}
}

// A failed test has no fio statistics. Its entry must not carry
// "latency_percentiles" and "cpu_usage" objects full of zeros, which read
// like measured values; a passed test always has both, also when the
// percentiles are all zero because it only wrote.
func TestSaveResultsToJSONFailedTestHasNoStatistics(t *testing.T) {
	results := []TestResult{
		{TestName: "broken", Status: "FAILED", Duration: time.Second, Error: errors.New("fio command failed")},
		fixtureResult(t, "wr", "write only", "fio-3.43-write.json", 0),
	}
	_, raw := saveAndLoad(t, results)

	var file struct {
		TestResults []map[string]json.RawMessage `json:"test_results"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"latency_percentiles", "latency_percentiles_write", "cpu_usage"} {
		if value, ok := file.TestResults[0][key]; ok {
			t.Errorf("failed test has %s: %s", key, value)
		}
	}
	for _, key := range []string{"latency_percentiles", "latency_percentiles_write", "cpu_usage"} {
		if _, ok := file.TestResults[1][key]; !ok {
			t.Errorf("passed test has no %s", key)
		}
	}
}

// The results file says when a run was cut short, how many tests were left
// unrun and which test was stopped, so that a partial file cannot be taken
// for a complete one.
func TestSaveResultsToJSONInterruptedRun(t *testing.T) {
	results := []TestResult{
		fixtureResult(t, "rd", "read only", "fio-3.43-randread-notes.json", time.Second),
		{TestName: "cut", Status: "FAILED", Interrupted: true, Error: errors.New("interrupted before fio finished")},
	}
	path := filepath.Join(t.TempDir(), "results.json")
	if err := saveResultsToJSON(results, 5, path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got JSONResults
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Summary.Interrupted || got.Summary.TestsNotRun != 3 || got.Summary.TotalTests != 2 {
		t.Errorf("summary = %+v, want interrupted with 3 tests not run and 2 run", got.Summary)
	}
	if got.TestResults[0].Interrupted || !got.TestResults[1].Interrupted {
		t.Errorf("interrupted = %v, %v, want false, true", got.TestResults[0].Interrupted, got.TestResults[1].Interrupted)
	}
	if n := bytes.Count(raw, []byte(`"interrupted": true`)); n != 2 {
		t.Errorf(`"interrupted": true appears %d times, want 2 (summary and the stopped test)`, n)
	}

	// A complete run says so explicitly.
	complete, raw := saveAndLoad(t, results[:1])
	if complete.Summary.Interrupted || complete.Summary.TestsNotRun != 0 {
		t.Errorf("summary of a complete run = %+v", complete.Summary)
	}
	for _, key := range []string{`"interrupted": false`, `"tests_not_run": 0`} {
		if !bytes.Contains(raw, []byte(key)) {
			t.Errorf("complete run has no %s", key)
		}
	}
}

// job_count tells how many fio jobs the figures of a test cover; above 1
// they were combined by fio-qa and some of them are bounds or estimates.
func TestSaveResultsToJSONJobCount(t *testing.T) {
	results := []TestResult{
		fixtureResult(t, "two", "two jobs", "fio-3.43-randrw-numjobs2.json", 0),
		fixtureResult(t, "one", "one job", "fio-3.43-write.json", 0),
		{TestName: "broken", Status: "FAILED", Error: errors.New("fio command failed")},
	}
	got, raw := saveAndLoad(t, results)
	if got.TestResults[0].JobCount != 2 || got.TestResults[1].JobCount != 1 || got.TestResults[2].JobCount != 0 {
		t.Errorf("job_count = %d, %d, %d, want 2, 1, 0",
			got.TestResults[0].JobCount, got.TestResults[1].JobCount, got.TestResults[2].JobCount)
	}
	if n := bytes.Count(raw, []byte(`"job_count"`)); n != 2 {
		t.Errorf("job_count appears %d times, want 2 (not for the failed test)", n)
	}
}
