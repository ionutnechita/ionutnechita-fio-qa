package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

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

	// Run all tests and collect results
	var results []TestResult
	for i, test := range testCases.Tests {
		fmt.Printf("[%d/%d] Running test: %s\n", i+1, len(testCases.Tests), test.Description)
		fmt.Println(strings.Repeat("=", 80))

		result := runTest(test)
		results = append(results, result)

		// Display individual test result
		displayTestResult(os.Stdout, result)
		fmt.Println()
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

	// A failed test fails the run, so the tool can gate a CI job. The
	// status is set only here, after the report and the results file.
	for _, r := range results {
		if r.Status != "PASSED" {
			return 1
		}
	}
	return 0
}
