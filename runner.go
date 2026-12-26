package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// TestResult stores the parsed results from a test
type TestResult struct {
	TestName       string
	Description    string
	ReadIOPS       float64
	WriteIOPS      float64
	TotalIOPS      float64
	ReadBWMBps     float64
	WriteBWMBps    float64
	TotalBWMBps    float64
	ReadLatencyUs  float64
	WriteLatencyUs float64
	AvgLatencyUs   float64
	Duration       time.Duration
	Status         string
	Error          error
	Interrupted    bool          // fio was stopped by a signal to this tool
	FioJob         *FioJobResult // all jobs combined, see aggregateJobs
	JobCount       int           // jobs in fio's output
	DiskUtil       []FioDiskUtil
}

// fioBinary is the fio executable to run; tests replace it with a stub.
var fioBinary = "fio"

func checkFioInstalled() bool {
	cmd := exec.Command(fioBinary, "--version")
	err := cmd.Run()
	return err == nil
}

// fioStopTimeout is how long fio gets to stop after it was interrupted before
// it is killed.
const fioStopTimeout = 10 * time.Second

// runTest runs one test case with fio. Cancelling ctx interrupts fio and
// fails the test.
func runTest(ctx context.Context, test FioTest) TestResult {
	result := TestResult{
		TestName:    test.Name,
		Description: test.Description,
		Status:      "FAILED",
	}

	start := time.Now()

	// Build fio command
	args := buildFioCommand(test)

	// Create temporary file for JSON output. It is removed on every return
	// path, including a failed or unparsable run.
	tmp, err := os.CreateTemp("", "fio_output_*.json")
	if err != nil {
		result.Error = fmt.Errorf("failed to create fio output file: %v", err)
		return result
	}
	tmpFile := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpFile)
	args = append(args, "--output-format=json", fmt.Sprintf("--output=%s", tmpFile))

	// Run fio command. On cancellation fio gets SIGINT, on which it stops
	// its worker processes itself; killing it outright would orphan them.
	cmd := exec.CommandContext(ctx, fioBinary, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = fioStopTimeout
	output, err := cmd.CombinedOutput()

	result.Duration = time.Since(start)

	// An interrupted fio may still exit 0 with the statistics of a partial
	// run; those are not the result of the test that was asked for.
	if ctx.Err() != nil {
		result.Interrupted = true
		result.Error = fmt.Errorf("interrupted before fio finished")
		return result
	}

	if err != nil {
		result.Error = fmt.Errorf("fio command failed: %v\nOutput: %s", err, string(output))
		return result
	}

	// Parse JSON output
	fioOutput, err := parseFioOutput(tmpFile)
	if err != nil {
		result.Error = fmt.Errorf("failed to parse fio output: %v", err)
		return result
	}

	// Extract metrics
	if len(fioOutput.Jobs) == 0 {
		result.Error = fmt.Errorf("fio output contains no jobs")
		return result
	}
	applyFioOutput(&result, fioOutput)

	return result
}

// applyFioOutput fills result with the metrics of fioOutput, combined over
// all of its jobs, and marks it as passed. A result without jobs is left
// untouched.
func applyFioOutput(result *TestResult, fioOutput *FioOutput) {
	if len(fioOutput.Jobs) == 0 {
		return
	}
	job := aggregateJobs(fioOutput.Jobs)
	result.JobCount = len(fioOutput.Jobs)

	result.ReadIOPS = job.Read.IOPS
	result.WriteIOPS = job.Write.IOPS
	result.TotalIOPS = result.ReadIOPS + result.WriteIOPS

	result.ReadBWMBps = float64(job.Read.BWBytes) / 1024 / 1024
	result.WriteBWMBps = float64(job.Write.BWBytes) / 1024 / 1024
	result.TotalBWMBps = result.ReadBWMBps + result.WriteBWMBps

	// Convert latency from ns to us
	result.ReadLatencyUs = job.Read.LatNs.Mean / 1000
	result.WriteLatencyUs = job.Write.LatNs.Mean / 1000

	result.AvgLatencyUs = weightedMean(
		result.ReadLatencyUs, result.WriteLatencyUs, job.Read, job.Write)

	// Store full job result and disk util
	result.FioJob = &job
	result.DiskUtil = fioOutput.DiskUtil

	result.Status = "PASSED"
}

// weightedMean returns the mean of a read and a write value over all IOs:
// each direction counts by the number of IOs it completed, so a direction
// that did no IO does not count at all. fio output without total_ios is
// weighted by IOPS, which is proportional to the IO count when both
// directions ran for the same time.
func weightedMean(readValue, writeValue float64, read, write FioIO) float64 {
	readWeight, writeWeight := read.TotalIOs, write.TotalIOs
	if readWeight+writeWeight == 0 {
		readWeight, writeWeight = read.IOPS, write.IOPS
	}
	if readWeight+writeWeight == 0 {
		return 0
	}
	return (readValue*readWeight + writeValue*writeWeight) / (readWeight + writeWeight)
}
