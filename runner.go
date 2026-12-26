package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"syscall"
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
// it is killed, and how long its output is waited for after it exited.
const fioStopTimeout = 10 * time.Second

// runTest runs one test case with fio. Cancelling ctx interrupts fio and
// fails the test; cancelling force as well kills fio without waiting for it
// to stop.
func runTest(ctx, force context.Context, test FioTest) TestResult {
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

	output, interrupted, err := runFio(ctx, force, args)

	result.Duration = time.Since(start)

	// An interrupted fio may still exit 0 with the statistics of a partial
	// run; those are not the result of the test that was asked for.
	if interrupted {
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

// runFio runs fio with args and returns what it printed. fio runs in a
// process group of its own, so that a Ctrl-C on the terminal reaches it
// through this tool only.
//
// When ctx is cancelled fio gets SIGINT, on which it stops its workers and
// exits. If force is cancelled too, or fio has not exited after
// fioStopTimeout, fio is killed, and so is every process it started: fio's
// workers are each the leader of a session of their own, so a signal to
// fio's process group does not reach them, and they would otherwise keep
// doing IO until their runtime is over. interrupted tells that fio was
// signalled; a fio that exited on its own before that is not interrupted,
// whatever ctx says afterwards.
func runFio(ctx, force context.Context, args []string) (output []byte, interrupted bool, err error) {
	// The output goes through a pipe of our own instead of the one
	// exec.Cmd would create: Wait then returns as soon as fio itself has
	// exited, also while a left-over worker still holds the pipe open.
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, false, err
	}
	defer pr.Close()

	cmd := exec.Command(fioBinary, args...)
	cmd.Stdout = pw
	cmd.Stderr = pw
	// Should this tool be killed, the kernel sends fio SIGTERM, on which
	// it stops its workers, instead of leaving it to run the test to its
	// end with nobody waiting for the result.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	// That signal is sent when the thread that started fio ends, not the
	// process, so fio is started and waited for on a thread that does
	// nothing else in between.
	started := make(chan error, 1)
	exited := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := cmd.Start()
		started <- err
		if err == nil {
			exited <- cmd.Wait()
		}
	}()
	err = <-started
	pw.Close()
	if err != nil {
		return nil, false, err
	}
	pid := cmd.Process.Pid
	// The group ID is fio's process ID. Errors are ignored: the group is
	// gone once all of its processes have exited.
	signalGroup := func(sig syscall.Signal) { _ = syscall.Kill(-pid, sig) }

	var buf bytes.Buffer
	copied := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, pr)
		close(copied)
	}()
	select {
	case err = <-exited:
	case <-ctx.Done():
		interrupted = true
		// Listed before fio is told to stop: once fio is gone its
		// workers cannot be found through it any more.
		workers := descendants(pid)
		killAll := func() {
			signalGroup(syscall.SIGKILL)
			killProcesses(workers)
		}
		signalGroup(syscall.SIGINT)
		stopTimer := time.NewTimer(fioStopTimeout)
		select {
		case err = <-exited:
			// fio is gone; a worker that did not stop with it must
			// not be left behind.
			killAll()
		case <-force.Done():
			workers = append(workers, descendants(pid)...)
			killAll()
			err = <-exited
		case <-stopTimer.C:
			workers = append(workers, descendants(pid)...)
			killAll()
			err = <-exited
		}
		stopTimer.Stop()
	}

	// Everything fio printed has normally been read by now. A process that
	// still holds the pipe open must not block the run for good.
	select {
	case <-copied:
	case <-time.After(fioStopTimeout):
		pr.Close()
		<-copied
	}
	return buf.Bytes(), interrupted, err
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
