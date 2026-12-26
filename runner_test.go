package main

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

func TestParseFioOutput(t *testing.T) {
	out, err := parseFioOutput(filepath.Join("testdata", "fio-randrw.json"))
	if err != nil {
		t.Fatal(err)
	}
	if out.FioVersion != "fio-3.38" {
		t.Errorf("FioVersion = %q", out.FioVersion)
	}
	if len(out.Jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(out.Jobs))
	}
	job := out.Jobs[0]
	if job.JobName != "iops_and_bw_for_rand_reads_and_writes" {
		t.Errorf("JobName = %q", job.JobName)
	}

	floats := []struct {
		name      string
		got, want float64
	}{
		{"read iops", job.Read.IOPS, 122880},
		{"read bw_bytes", job.Read.BWBytes, 503316480},
		{"read bw_min", job.Read.BWMin, 471040},
		{"read bw_max", job.Read.BWMax, 512000},
		{"read bw_mean", job.Read.BWMean, 491776},
		{"read iops_min", job.Read.IOPSMin, 117760},
		{"read iops_max", job.Read.IOPSMax, 128000},
		{"read iops_mean", job.Read.IOPSMean, 122944},
		{"read iops_stddev", job.Read.IOPSStddev, 640.125},
		{"read slat mean", job.Read.Slat.Mean, 4884.688411},
		{"read clat min", job.Read.Clat.Min, 83107},
		{"read clat max", job.Read.Clat.Max, 13532157},
		{"read clat p50", job.Read.Clat.Percentile["50.000000"], 4423680},
		{"read clat p99.99", job.Read.Clat.Percentile["99.990000"], 10420224},
		{"read lat mean", job.Read.LatNs.Mean, 4166135.188411},
		{"write iops", job.Write.IOPS, 122777.5},
		{"write bw_bytes", job.Write.BWBytes, 502896640},
		{"write clat p99", job.Write.Clat.Percentile["99.000000"], 7962624},
		{"write lat stddev", job.Write.LatNs.Stddev, 761301.25},
		{"usr_cpu", job.UsrCPU, 3.9325},
		{"sys_cpu", job.SysCPU, 19.3625},
	}
	for _, f := range floats {
		if !almostEqual(f.got, f.want) {
			t.Errorf("%s = %v, want %v", f.name, f.got, f.want)
		}
	}
	if len(job.Read.Clat.Percentile) != 17 {
		t.Errorf("got %d read percentiles, want 17", len(job.Read.Clat.Percentile))
	}
	if job.Ctx != 413843 || job.MajF != 0 || job.MinF != 4141 {
		t.Errorf("ctx/majf/minf = %d/%d/%d", job.Ctx, job.MajF, job.MinF)
	}

	wantDisk := []FioDiskUtil{{
		Name:         "nvme0n1",
		ReadIOs:      1220864,
		WriteIOs:     1219912,
		ReadSectors:  9766912,
		WriteSectors: 9759296,
		WriteMerges:  14,
		ReadTicks:    5048123,
		WriteTicks:   5067330,
		InQueue:      10115453,
		Util:         99.1053,
	}}
	if !reflect.DeepEqual(out.DiskUtil, wantDisk) {
		t.Errorf("DiskUtil = %+v, want %+v", out.DiskUtil, wantDisk)
	}
}

func TestParseFioOutputErrors(t *testing.T) {
	dir := t.TempDir()

	if _, err := parseFioOutput(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("missing file: expected an error")
	}

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"jobs": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseFioOutput(bad); err == nil {
		t.Error("truncated JSON: expected an error")
	}
}

func TestApplyFioOutputMixed(t *testing.T) {
	r := fixtureResult(t, "rw", "mixed", "fio-randrw.json", 0)

	if r.Status != "PASSED" {
		t.Fatalf("Status = %q", r.Status)
	}
	checks := []struct {
		name      string
		got, want float64
	}{
		{"ReadIOPS", r.ReadIOPS, 122880},
		{"WriteIOPS", r.WriteIOPS, 122777.5},
		{"TotalIOPS", r.TotalIOPS, 245657.5},
		// bw_bytes is bytes/s; the report uses MiB/s.
		{"ReadBWMBps", r.ReadBWMBps, 480},
		{"WriteBWMBps", r.WriteBWMBps, 502896640.0 / 1024 / 1024},
		{"TotalBWMBps", r.TotalBWMBps, 480 + 502896640.0/1024/1024},
		// lat_ns is nanoseconds; the report uses microseconds.
		{"ReadLatencyUs", r.ReadLatencyUs, 4166.135188411},
		{"WriteLatencyUs", r.WriteLatencyUs, 4176.4125},
		// 1228800 reads and 1227775 writes.
		{"AvgLatencyUs", r.AvgLatencyUs, (4166.135188411*1228800 + 4176.4125*1227775) / (1228800 + 1227775)},
	}
	for _, c := range checks {
		if !almostEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if r.FioJob == nil || r.FioJob.JobName != "iops_and_bw_for_rand_reads_and_writes" {
		t.Errorf("FioJob = %+v", r.FioJob)
	}
	if len(r.DiskUtil) != 1 || r.DiskUtil[0].Name != "nvme0n1" {
		t.Errorf("DiskUtil = %+v", r.DiskUtil)
	}
}

// With only one direction active the average latency is that direction's
// latency, not the mean with the idle direction's zero.
func TestApplyFioOutputSingleDirection(t *testing.T) {
	r := fixtureResult(t, "read", "read only", "fio-randread.json", 0)
	if r.WriteIOPS != 0 || r.TotalIOPS != r.ReadIOPS {
		t.Errorf("IOPS read/write/total = %v/%v/%v", r.ReadIOPS, r.WriteIOPS, r.TotalIOPS)
	}
	if !almostEqual(r.AvgLatencyUs, 61.37125) {
		t.Errorf("read-only AvgLatencyUs = %v, want 61.37125", r.AvgLatencyUs)
	}

	writeOnly := &FioOutput{Jobs: []FioJobResult{{
		Write: FioIO{IOPS: 2000, BWBytes: 8 * 1024 * 1024, LatNs: FioLatNs{Mean: 250000}},
	}}}
	var w TestResult
	applyFioOutput(&w, writeOnly)
	if !almostEqual(w.AvgLatencyUs, 250) || !almostEqual(w.TotalBWMBps, 8) || w.TotalIOPS != 2000 {
		t.Errorf("write-only latency/bw/iops = %v/%v/%v", w.AvgLatencyUs, w.TotalBWMBps, w.TotalIOPS)
	}
}

func TestBuildFioCommand(t *testing.T) {
	test := FioTest{
		Name:           "iops_and_bw_for_rand_reads",
		Description:    "IOPS and Bandwidth for Random Reads",
		Filename:       "iops_and_bw_for_rand_reads.log",
		Size:           "1G",
		Direct:         1,
		RW:             "randread",
		BS:             "4k",
		IOEngine:       "libaio",
		IODepth:        256,
		NumJobs:        4,
		TimeBased:      true,
		GroupReporting: true,
		Runtime:        10,
		EtaNewline:     1,
	}
	want := []string{
		"--filename=iops_and_bw_for_rand_reads.log",
		"--size=1G",
		"--direct=1",
		"--rw=randread",
		"--bs=4k",
		"--ioengine=libaio",
		"--iodepth=256",
		"--numjobs=4",
		"--name=iops_and_bw_for_rand_reads",
		"--runtime=10",
		"--eta-newline=1",
		"--time_based",
		"--group_reporting",
	}
	if got := buildFioCommand(test); !reflect.DeepEqual(got, want) {
		t.Errorf("buildFioCommand:\n got %q\nwant %q", got, want)
	}

	test.TimeBased = false
	test.GroupReporting = false
	if got := buildFioCommand(test); !reflect.DeepEqual(got, want[:11]) {
		t.Errorf("without boolean options:\n got %q\nwant %q", got, want[:11])
	}
}

// The test cases shipped in the repository must stay loadable.
func TestLoadTestCasesShipped(t *testing.T) {
	cases, err := loadTestCases("fio-testcases.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases.Tests) != 8 {
		t.Fatalf("got %d tests, want 8", len(cases.Tests))
	}
	want := FioTest{
		Name:           "iops_and_bw_for_rand_reads",
		Description:    "IOPS and Bandwidth for Random Reads",
		Filename:       "iops_and_bw_for_rand_reads.log",
		Size:           "1G",
		Direct:         1,
		RW:             "randread",
		BS:             "4k",
		IOEngine:       "libaio",
		IODepth:        256,
		NumJobs:        4,
		TimeBased:      true,
		GroupReporting: true,
		Runtime:        10,
		EtaNewline:     1,
	}
	if cases.Tests[0] != want {
		t.Errorf("first test = %+v, want %+v", cases.Tests[0], want)
	}

	seen := map[string]bool{}
	for _, test := range cases.Tests {
		if test.Name == "" || test.RW == "" || test.Filename == "" {
			t.Errorf("incomplete test case: %+v", test)
		}
		if seen[test.Name] {
			t.Errorf("duplicate test name %q", test.Name)
		}
		seen[test.Name] = true
	}
}

func TestLoadTestCasesErrors(t *testing.T) {
	dir := t.TempDir()

	if _, err := loadTestCases(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("missing file: expected an error")
	}

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"tests": [{"name": 5}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTestCases(bad); err == nil {
		t.Error("wrong field type: expected an error")
	}
}

// fakeFio replaces the fio binary with a shell script that copies the given
// fixture to the --output file and exits with exitCode. It also points
// TMPDIR at an empty directory, which is returned so tests can check what
// runTest leaves behind.
func fakeFio(t *testing.T, fixture string, exitCode int) (tmpDir string) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fio")
	body := fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do
	case "$arg" in
	--output=*) out="${arg#--output=}" ;;
	esac
done
echo "fake fio: $*"
if [ -n %[1]q ] && [ -n "$out" ]; then
	cat %[1]q > "$out"
fi
exit %[2]d
`, fixture, exitCode)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	old := fioBinary
	fioBinary = script
	t.Cleanup(func() { fioBinary = old })

	tmpDir = filepath.Join(dir, "tmp")
	if err := os.Mkdir(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmpDir)
	return tmpDir
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("runTest left %s behind in the temp directory", e.Name())
	}
}

func TestRunTestPassed(t *testing.T) {
	tmpDir := fakeFio(t, filepath.Join("testdata", "fio-randrw.json"), 0)

	r := runTest(context.Background(), context.Background(), FioTest{Name: "rw", Description: "mixed"})
	if r.Status != "PASSED" || r.Error != nil {
		t.Fatalf("status = %q, error = %v", r.Status, r.Error)
	}
	if r.TestName != "rw" || r.Description != "mixed" || r.TotalIOPS != 245657.5 {
		t.Errorf("result = %+v", r)
	}
	assertEmptyDir(t, tmpDir)
}

func TestRunTestFioFails(t *testing.T) {
	tmpDir := fakeFio(t, filepath.Join("testdata", "fio-randrw.json"), 1)

	r := runTest(context.Background(), context.Background(), FioTest{Name: "rw"})
	if r.Status != "FAILED" || r.Error == nil {
		t.Fatalf("status = %q, error = %v", r.Status, r.Error)
	}
	if !strings.Contains(r.Error.Error(), "fake fio:") {
		t.Errorf("error does not include fio's output: %v", r.Error)
	}
	assertEmptyDir(t, tmpDir)
}

func TestRunTestUnparsableOutput(t *testing.T) {
	garbage := filepath.Join(t.TempDir(), "garbage.json")
	if err := os.WriteFile(garbage, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmpDir := fakeFio(t, garbage, 0)

	r := runTest(context.Background(), context.Background(), FioTest{Name: "rw"})
	if r.Status != "FAILED" || r.Error == nil {
		t.Fatalf("status = %q, error = %v", r.Status, r.Error)
	}
	assertEmptyDir(t, tmpDir)
}

// A test name is free text and may not be usable as a file name.
func TestRunTestNameWithSlash(t *testing.T) {
	tmpDir := fakeFio(t, filepath.Join("testdata", "fio-randrw.json"), 0)

	r := runTest(context.Background(), context.Background(), FioTest{Name: "nvme/randrw"})
	if r.Status != "PASSED" {
		t.Fatalf("status = %q, error = %v", r.Status, r.Error)
	}
	assertEmptyDir(t, tmpDir)
}

// A run that produced no job section must say why it failed instead of
// being reported as FAILED without any error.
func TestRunTestNoJobs(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, []byte(`{"fio version": "fio-3.38", "jobs": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeFio(t, empty, 0)

	r := runTest(context.Background(), context.Background(), FioTest{Name: "rw"})
	if r.Status != "FAILED" {
		t.Fatalf("status = %q", r.Status)
	}
	if r.Error == nil || !strings.Contains(r.Error.Error(), "no jobs") {
		t.Errorf("error = %v, want a 'no jobs' error", r.Error)
	}
}

// fio prints notes and warnings into the --output file before the JSON
// document; they must not make the run unparsable.
func TestParseFioOutputSkipsLeadingMessages(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "fio-randrw.json"))
	if err != nil {
		t.Fatal(err)
	}
	preamble := "note: both iodepth >= 1 and synchronous I/O engine are selected, queue depth will be capped at 1\n" +
		"fio: this platform does not support process shared mutexes {falling back}\n"
	path := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(path, append([]byte(preamble), fixture...), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := parseFioOutput(path)
	if err != nil {
		t.Fatalf("parseFioOutput: %v", err)
	}
	if len(out.Jobs) != 1 || out.Jobs[0].Read.IOPS != 122880 {
		t.Errorf("jobs = %+v", out.Jobs)
	}
}

func TestParseFioOutputIgnoresTrailingText(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "fio-randrw.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(path, append(fixture, []byte("\nfio: terminating on signal 2\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseFioOutput(path); err != nil {
		t.Fatalf("parseFioOutput: %v", err)
	}
}

func TestParseFioOutputOnlyMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(path, []byte("fio: failed to open file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := parseFioOutput(path); err == nil {
		t.Error("expected an error for output without a JSON document")
	}
}

// The README documents a minimal test case with only a few fields. The
// unset ones must be left to fio's defaults, not passed as empty or zero
// values.
func TestBuildFioCommandOmitsUnsetOptions(t *testing.T) {
	test := FioTest{
		Name:        "test_name",
		Description: "Test Description",
		Size:        "1G",
		RW:          "randread",
		BS:          "4k",
		Runtime:     120,
	}
	want := []string{
		"--size=1G",
		"--direct=0",
		"--rw=randread",
		"--bs=4k",
		"--name=test_name",
		"--runtime=120",
	}
	if got := buildFioCommand(test); !reflect.DeepEqual(got, want) {
		t.Errorf("buildFioCommand:\n got %q\nwant %q", got, want)
	}
}

func TestLoadTestCasesRequiresName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cases.json")
	content := `{"tests": [{"name": "first", "rw": "read"}, {"description": "unnamed", "rw": "read"}]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := loadTestCases(path)
	if err == nil || !strings.Contains(err.Error(), "test case 2") {
		t.Errorf("error = %v, want one that names test case 2", err)
	}
}

// The fio-3.43-* fixtures are unmodified --output files written by fio 3.43
// (psync engine, 16M file, 2 s). The randread one was run with --iodepth=16
// --numjobs=2, which makes fio put two "note:" lines ahead of the JSON.
func TestParseRealFioOutput(t *testing.T) {
	notes, err := parseFioOutput(filepath.Join("testdata", "fio-3.43-randread-notes.json"))
	if err != nil {
		t.Fatalf("randread with notes: %v", err)
	}
	if notes.FioVersion != "fio-3.43" || len(notes.Jobs) != 1 {
		t.Fatalf("version = %q, jobs = %d", notes.FioVersion, len(notes.Jobs))
	}
	read := notes.Jobs[0].Read
	if read.IOPS != 65993.003498 || read.BWBytes != 270307342 || read.LatNs.Mean != 29777.594970 {
		t.Errorf("read = iops %v, bw_bytes %v, lat mean %v", read.IOPS, read.BWBytes, read.LatNs.Mean)
	}
	if got := read.Clat.Percentile["99.000000"]; got != 156672 {
		t.Errorf("read clat p99 = %v, want 156672", got)
	}
	if notes.Jobs[0].Ctx != 68657 {
		t.Errorf("ctx = %d, want 68657", notes.Jobs[0].Ctx)
	}
	if len(notes.DiskUtil) != 1 || notes.DiskUtil[0].Name != "sda" || notes.DiskUtil[0].Util != 78.957916 {
		t.Errorf("disk_util = %+v", notes.DiskUtil)
	}

	out, err := parseFioOutput(filepath.Join("testdata", "fio-3.43-write.json"))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	result := TestResult{Status: "FAILED"}
	applyFioOutput(&result, out)
	if result.Status != "PASSED" || result.ReadIOPS != 0 || result.WriteIOPS != 716744 {
		t.Errorf("status %s, read iops %v, write iops %v", result.Status, result.ReadIOPS, result.WriteIOPS)
	}
	if want := 2935783424.0 / 1024 / 1024; result.TotalBWMBps != want {
		t.Errorf("total bandwidth = %v MiB/s, want %v", result.TotalBWMBps, want)
	}
	if want := out.Jobs[0].Write.LatNs.Mean / 1000; out.Jobs[0].Write.LatNs.Mean != 864.907348 || result.AvgLatencyUs != want {
		t.Errorf("average latency = %v us, want %v (write latency only)", result.AvgLatencyUs, want)
	}
	if len(out.Jobs[0].Read.Clat.Percentile) != 0 {
		t.Errorf("write-only job has read percentiles: %v", out.Jobs[0].Read.Clat.Percentile)
	}
}

// The average latency of a mixed job is the mean over all IOs, so each
// direction counts by the number of IOs it completed. The fixture is an
// unmodified fio 3.43 --output file (psync, 16M file, 2 s, --rw=randrw
// --rwmixread=80): 31903 reads at a mean of 60309.628687 ns and 8083 writes
// at 1826.500186 ns.
func TestApplyFioOutputWeightsLatencyByIOCount(t *testing.T) {
	r := fixtureResult(t, "mix", "80/20", "fio-3.43-randrw-mix80.json", 0)
	job := r.FioJob
	if job.Read.TotalIOs != 31903 || job.Write.TotalIOs != 8083 {
		t.Fatalf("total_ios read/write = %v/%v", job.Read.TotalIOs, job.Write.TotalIOs)
	}
	want := (31903*60309.628687 + 8083*1826.500186) / (31903 + 8083) / 1000
	if !almostEqual(r.AvgLatencyUs, want) {
		t.Errorf("AvgLatencyUs = %v, want %v (unweighted would be %v)",
			r.AvgLatencyUs, want, (60309.628687+1826.500186)/2/1000)
	}
}

// Output without total_ios falls back to the IOPS as weights.
func TestApplyFioOutputWeightsLatencyByIOPSWithoutIOCount(t *testing.T) {
	out := &FioOutput{Jobs: []FioJobResult{{
		Read:  FioIO{IOPS: 3000, LatNs: FioLatNs{Mean: 100000}},
		Write: FioIO{IOPS: 1000, LatNs: FioLatNs{Mean: 500000}},
	}}}
	var r TestResult
	applyFioOutput(&r, out)
	if !almostEqual(r.AvgLatencyUs, 200) {
		t.Errorf("AvgLatencyUs = %v, want 200", r.AvgLatencyUs)
	}
}

// With numjobs > 1 and no group_reporting fio reports every job on its own;
// the result must cover all of them, not the first. The fixture is an
// unmodified fio 3.43 --output file (psync, 16M file, 2 s, --rw=randrw
// --numjobs=2); the expected values are computed from its two job sections.
func TestApplyFioOutputAggregatesJobs(t *testing.T) {
	r := fixtureResult(t, "two", "two jobs", "fio-3.43-randrw-numjobs2.json", 0)
	if r.Status != "PASSED" || r.JobCount != 2 {
		t.Fatalf("status = %q, jobs = %d", r.Status, r.JobCount)
	}
	const (
		readIOs1, readIOs2   = 37091.0, 36986.0
		writeIOs1, writeIOs2 = 37106.0, 37203.0
		readLat1, readLat2   = 30406.046453, 29854.041529
		writeLat1, writeLat2 = 20155.240069, 20705.439131
	)
	readLat := (readIOs1*readLat1 + readIOs2*readLat2) / (readIOs1 + readIOs2)
	writeLat := (writeIOs1*writeLat1 + writeIOs2*writeLat2) / (writeIOs1 + writeIOs2)
	allIOs := readIOs1 + readIOs2 + writeIOs1 + writeIOs2
	// Sample standard deviation of the read latency over both jobs, from
	// each job's sample count, mean and standard deviation.
	readStddev := math.Sqrt(((readIOs1-1)*49584.448811*49584.448811 + readIOs1*(readLat1-readLat)*(readLat1-readLat) +
		(readIOs2-1)*45826.070248*45826.070248 + readIOs2*(readLat2-readLat)*(readLat2-readLat)) /
		(readIOs1 + readIOs2 - 1))

	job := r.FioJob
	checks := []struct {
		name      string
		got, want float64
	}{
		{"ReadIOPS", r.ReadIOPS, 18536.231884 + 18483.758121},
		{"WriteIOPS", r.WriteIOPS, 18543.728136 + 18592.203898},
		{"TotalIOPS", r.TotalIOPS, 18536.231884 + 18483.758121 + 18543.728136 + 18592.203898},
		{"ReadBWMBps", r.ReadBWMBps, (75924405.0 + 75709473) / 1024 / 1024},
		{"WriteBWMBps", r.WriteBWMBps, (75955110.0 + 76153667) / 1024 / 1024},
		{"ReadLatencyUs", r.ReadLatencyUs, readLat / 1000},
		{"WriteLatencyUs", r.WriteLatencyUs, writeLat / 1000},
		{"AvgLatencyUs", r.AvgLatencyUs, (readLat*(readIOs1+readIOs2) + writeLat*(writeIOs1+writeIOs2)) / allIOs / 1000},
		{"read total_ios", job.Read.TotalIOs, readIOs1 + readIOs2},
		{"read lat min", job.Read.LatNs.Min, 266},
		{"read lat max", job.Read.LatNs.Max, 4324133},
		{"read lat stddev", job.Read.LatNs.Stddev, readStddev},
		{"read iops mean", job.Read.IOPSMean, 18545.5 + 18493.0},
		{"read iops min", job.Read.IOPSMin, 17676 + 17682},
		{"read iops max", job.Read.IOPSMax, 19460 + 19534},
		{"read bw mean", job.Read.BWMean, 74182.0 + 73972.0},
		// The highest of the two jobs: 27264 and 13632, 140288 and 136192.
		{"read clat p50", job.Read.Clat.Percentile["50.000000"], 27264},
		{"read clat p99", job.Read.Clat.Percentile["99.000000"], 140288},
		// psync has no submission latency: no samples in either job.
		{"read slat mean", job.Read.Slat.Mean, 0},
		{"usr_cpu", job.UsrCPU, (1.2 + 1.7) / 2},
		{"sys_cpu", job.SysCPU, (10.75 + 10.5) / 2},
		{"ctx", float64(job.Ctx), 40733 + 40635},
		{"minf", float64(job.MinF), 12 + 10},
	}
	for _, c := range checks {
		if !almostEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}

	var buf bytes.Buffer
	displayTestResult(&buf, r)
	if !strings.Contains(buf.String(), "2, reported as one") {
		t.Errorf("report does not say that two jobs were combined:\n%s", buf.String())
	}
}

// One job is reported as it is.
func TestAggregateJobsSingleJob(t *testing.T) {
	out, err := parseFioOutput(filepath.Join("testdata", "fio-randrw.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := aggregateJobs(out.Jobs); !reflect.DeepEqual(got, out.Jobs[0]) {
		t.Errorf("a single job was changed by aggregation")
	}
}

// fio's standard deviation is the sample one (divided by N-1), so combining
// jobs must give the sample standard deviation of all their IOs together:
// the spread within each job plus the spread between the jobs' means.
func TestAggregateLatencySampleStddev(t *testing.T) {
	// Job one measured 1 and 3, job two 5 and 7.
	lats := []FioLatNs{
		{Min: 1, Max: 3, Mean: 2, Stddev: math.Sqrt2, N: 2},
		{Min: 5, Max: 7, Mean: 6, Stddev: math.Sqrt2, N: 2},
	}
	got := aggregateLatency(lats, []float64{2, 2})
	// 1, 3, 5, 7: mean 4, squared deviations 9+1+1+9 over N-1 = 3.
	if want := math.Sqrt(20.0 / 3); !almostEqual(got.Stddev, want) || got.Mean != 4 || got.N != 4 {
		t.Errorf("mean = %v, stddev = %v, N = %v; want 4, %v, 4", got.Mean, got.Stddev, got.N, want)
	}

	// One sample per job: the spread comes from the means alone.
	single := aggregateLatency([]FioLatNs{
		{Min: 10, Max: 10, Mean: 10, N: 1},
		{Min: 20, Max: 20, Mean: 20, N: 1},
	}, []float64{1, 1})
	if want := math.Sqrt(50); !almostEqual(single.Stddev, want) {
		t.Errorf("stddev of 10 and 20 = %v, want %v", single.Stddev, want)
	}

	// A single sample in all has no deviation, and must not divide by zero.
	one := aggregateLatency([]FioLatNs{{Min: 10, Max: 10, Mean: 10, N: 1}, {}}, []float64{1, 0})
	if one.Stddev != 0 || one.Mean != 10 || one.Min != 10 {
		t.Errorf("single sample: %+v", one)
	}
}

// stubbornFio replaces fio with a script that starts a worker process,
// records both process IDs in the returned files and then waits. With
// ignoreInterrupt the script itself ignores SIGINT as well; its worker
// always does. With detached the worker is the leader of a session of its
// own, as the workers of the real fio are, and so outside fio's process
// group.
func stubbornFio(t *testing.T, ignoreInterrupt, detached bool) (started, pids string) {
	t.Helper()
	dir := t.TempDir()
	started = filepath.Join(dir, "started")
	pids = filepath.Join(dir, "pids")
	trap := ""
	if ignoreInterrupt {
		trap = "trap '' INT"
	}
	worker := "exec sleep 300"
	if detached {
		if _, err := exec.LookPath("setsid"); err != nil {
			t.Skip("setsid is not installed")
		}
		worker = "exec setsid sleep 300"
	}
	script := filepath.Join(dir, "fio")
	body := fmt.Sprintf(`#!/bin/sh
case "$*" in
*--name=*) ;;
*) exit 0 ;;
esac
%[1]s
(trap '' INT; %[4]s) &
echo "$$ $!" > %[2]q
touch %[3]q
wait
`, trap, pids, started, worker)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := fioBinary
	fioBinary = script
	t.Cleanup(func() { fioBinary = old })
	t.Setenv("TMPDIR", t.TempDir())
	return started, pids
}

// waitForFile waits until path exists.
func waitForFile(t *testing.T, path string) {
	t.Helper()
	for i := 0; i < 500; i++ {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s did not appear", path)
}

// assertProcessesGone fails if a process listed in the pids file is still
// running shortly after the test's fio was stopped. Processes that do
// survive are killed so that they do not outlive the test.
func assertProcessesGone(t *testing.T, pidsFile string) {
	t.Helper()
	data, err := os.ReadFile(pidsFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range strings.Fields(string(data)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatal(err)
		}
		gone := false
		for i := 0; i < 200 && !gone; i++ {
			// A zombie still answers signal 0; it is gone once reaped.
			gone = syscall.Kill(pid, 0) == syscall.ESRCH
			if !gone {
				time.Sleep(10 * time.Millisecond)
			}
		}
		if !gone {
			t.Errorf("process %d survived the interrupt", pid)
			syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// One interrupt stops fio and every process it started, also a worker that
// does not react to SIGINT, without waiting for the stop timeout.
func TestRunTestInterruptStopsWorkers(t *testing.T) {
	for _, detached := range []bool{false, true} {
		t.Run(fmt.Sprintf("detached=%v", detached), func(t *testing.T) {
			testInterruptStopsWorkers(t, detached)
		})
	}
}

func testInterruptStopsWorkers(t *testing.T, detached bool) {
	started, pids := stubbornFio(t, false, detached)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		waitForFile(t, started)
		cancel()
	}()

	begin := time.Now()
	r := runTest(ctx, context.Background(), FioTest{Name: "rw"})
	if elapsed := time.Since(begin); elapsed > fioStopTimeout/2 {
		t.Errorf("runTest took %v", elapsed)
	}
	if r.Status != "FAILED" || !r.Interrupted {
		t.Errorf("status = %q, interrupted = %v, error = %v", r.Status, r.Interrupted, r.Error)
	}
	assertProcessesGone(t, pids)
}

// A second interrupt does not wait for a fio that ignores the first one:
// fio and its workers are killed at once.
func TestRunTestSecondInterruptKills(t *testing.T) {
	for _, detached := range []bool{false, true} {
		t.Run(fmt.Sprintf("detached=%v", detached), func(t *testing.T) {
			testSecondInterruptKills(t, detached)
		})
	}
}

func testSecondInterruptKills(t *testing.T, detached bool) {
	started, pids := stubbornFio(t, true, detached)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	force, kill := context.WithCancel(context.Background())
	defer kill()
	go func() {
		waitForFile(t, started)
		cancel()
		time.Sleep(200 * time.Millisecond)
		kill()
	}()

	begin := time.Now()
	r := runTest(ctx, force, FioTest{Name: "rw"})
	if elapsed := time.Since(begin); elapsed > fioStopTimeout/2 {
		t.Errorf("runTest took %v after two interrupts", elapsed)
	}
	if r.Status != "FAILED" || !r.Interrupted {
		t.Errorf("status = %q, interrupted = %v, error = %v", r.Status, r.Interrupted, r.Error)
	}
	assertProcessesGone(t, pids)
}
