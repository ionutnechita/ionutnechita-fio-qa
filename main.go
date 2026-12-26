package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// exitInterrupted is the exit status after SIGINT, SIGTERM or SIGHUP,
// following the shell convention of 128 plus the signal number of SIGINT.
const exitInterrupted = 130

func main() {
	os.Exit(run())
}

// run does the work of main and returns the exit status.
func run() int {
	fmt.Println("=== FIO Disk Performance Testing Tool ===")
	fmt.Println()

	// Check if fio is installed
	if !checkFioInstalled() {
		fmt.Println("Error: fio is not installed or not in PATH")
		fmt.Println("Please install fio before running this tool")
		return 1
	}

	// Load test cases
	testCases, err := loadTestCases("fio-testcases.json")
	if err != nil {
		fmt.Printf("Error loading test cases: %v\n", err)
		return 1
	}

	fmt.Printf("Loaded %d test cases\n", len(testCases.Tests))
	fmt.Println()

	// On SIGINT, SIGTERM or SIGHUP (the terminal was closed) stop fio and
	// skip the remaining tests, but still report and save what has run so
	// far. A second signal does not wait for fio to stop: it is killed.
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	force, kill := context.WithCancel(context.Background())
	defer kill()
	signals := make(chan os.Signal, 2)
	stopSignals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	// Under nohup the hangup stays ignored, so the run goes on.
	if !signal.Ignored(syscall.SIGHUP) {
		stopSignals = append(stopSignals, syscall.SIGHUP)
	}
	signal.Notify(signals, stopSignals...)
	defer signal.Stop(signals)
	go func() {
		for _, cancel := range []context.CancelFunc{stop, kill} {
			select {
			case <-signals:
				cancel()
			case <-force.Done():
				return
			}
		}
	}()

	// Run all tests and collect results
	var results []TestResult
	for i, test := range testCases.Tests {
		if ctx.Err() != nil {
			break
		}
		fmt.Printf("[%d/%d] Running test: %s\n", i+1, len(testCases.Tests), test.Description)
		fmt.Println(strings.Repeat("=", 80))

		result := runTest(ctx, force, test)
		results = append(results, result)

		// Display individual test result
		displayTestResult(os.Stdout, result)
		fmt.Println()
	}

	// A signal that arrived after the last test finished cut nothing short.
	notRun := len(testCases.Tests) - len(results)
	if wasInterrupted(results, len(testCases.Tests)) {
		fmt.Printf("Interrupted: %d of %d tests not run\n", notRun, len(testCases.Tests))
	}

	// Display summary of all tests
	displaySummary(os.Stdout, results)

	// Save results to JSON file with timestamp
	timestamp := time.Now().Format("2006-01-02-150405")
	filename := fmt.Sprintf("test_results-%s.json", timestamp)
	err = saveResultsToJSON(results, len(testCases.Tests), filename)
	if err != nil {
		fmt.Printf("Warning: Failed to save results to JSON: %v\n", err)
	} else {
		fmt.Printf("\nResults saved to: %s\n", filename)
	}

	return exitStatus(results, len(testCases.Tests))
}

// wasInterrupted reports whether a signal cut the run short: a test was
// stopped by it or, of total tests, some were not run at all.
func wasInterrupted(results []TestResult, total int) bool {
	if len(results) < total {
		return true
	}
	for _, r := range results {
		if r.Interrupted {
			return true
		}
	}
	return false
}

// exitStatus returns the exit status for a run of total tests that got as
// far as results. A failed test fails the run, so the tool can gate a CI
// job.
func exitStatus(results []TestResult, total int) int {
	if wasInterrupted(results, total) {
		return exitInterrupted
	}
	for _, r := range results {
		if r.Status != "PASSED" {
			return 1
		}
	}
	return 0
}
