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

// exitInterrupted is the exit status after SIGINT or SIGTERM, following the
// shell convention of 128 plus the signal number of SIGINT.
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

	// On SIGINT or SIGTERM stop fio and skip the remaining tests, but still
	// report and save what has run so far.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Run all tests and collect results
	var results []TestResult
	for i, test := range testCases.Tests {
		if ctx.Err() != nil {
			break
		}
		fmt.Printf("[%d/%d] Running test: %s\n", i+1, len(testCases.Tests), test.Description)
		fmt.Println(strings.Repeat("=", 80))

		result := runTest(ctx, test)
		results = append(results, result)

		// Display individual test result
		displayTestResult(os.Stdout, result)
		fmt.Println()
	}

	interrupted := ctx.Err() != nil
	if interrupted {
		fmt.Printf("Interrupted: %d of %d tests not run\n", len(testCases.Tests)-len(results), len(testCases.Tests))
	}

	// Display summary of all tests
	displaySummary(os.Stdout, results)

	// Save results to JSON file with timestamp
	timestamp := time.Now().Format("2006-01-02-150405")
	filename := fmt.Sprintf("test_results-%s.json", timestamp)
	err = saveResultsToJSON(results, filename)
	if err != nil {
		fmt.Printf("Warning: Failed to save results to JSON: %v\n", err)
	} else {
		fmt.Printf("\nResults saved to: %s\n", filename)
	}

	if interrupted {
		return exitInterrupted
	}

	// A failed test fails the run, so the tool can gate a CI job. The
	// status is set only here, after the report and the results file.
	for _, r := range results {
		if r.Status != "PASSED" {
			return 1
		}
	}
	return 0
}
