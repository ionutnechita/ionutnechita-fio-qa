package main

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/olekukonko/tablewriter/pkg/twwidth"
)

var update = flag.Bool("update", false, "rewrite the golden files under testdata/")

// TestMain pins the width of ambiguous-width characters (such as μ). The
// table library otherwise picks it from the locale and terminal, and under a
// CJK locale the golden files would no longer match.
//
// With FIO_QA_TEST_FIO set the test binary is the tool itself instead, with
// that file as fio: this is how a test runs the tool as a process of its
// own, which it can then kill.
func TestMain(m *testing.M) {
	if fio := os.Getenv("FIO_QA_TEST_FIO"); fio != "" {
		fioBinary = fio
		os.Exit(run())
	}
	twwidth.SetEastAsian(false)
	os.Exit(m.Run())
}

// checkGolden compares got with testdata/<name>, or rewrites the file when
// the tests run with -update.
func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s (run 'go test -update' after an intended change)\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

// fixtureResult builds a passed TestResult from a fio JSON fixture, the same
// way runTest does after fio exits.
func fixtureResult(t *testing.T, name, description, fixture string, duration time.Duration) TestResult {
	t.Helper()
	out, err := parseFioOutput(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	result := TestResult{
		TestName:    name,
		Description: description,
		Status:      "FAILED",
		Duration:    duration,
	}
	applyFioOutput(&result, out)
	return result
}

// sampleResults returns a mixed read/write result, a read-only result and a
// failed one.
func sampleResults(t *testing.T) []TestResult {
	t.Helper()
	return []TestResult{
		fixtureResult(t, "iops_and_bw_for_rand_reads_and_writes",
			"IOPS and Bandwidth for Random Reads and Writes", "fio-randrw.json", 11300*time.Millisecond),
		fixtureResult(t, "latency_for_random_reads",
			"Latency for Random Reads", "fio-randread.json", 10200*time.Millisecond),
		{
			TestName:    "throughput_for_seq_reads",
			Description: "Throughput for Sequential Reads",
			Status:      "FAILED",
			Duration:    400 * time.Millisecond,
			Error:       errors.New("fio command failed: exit status 1\nOutput: fio: failed to open file"),
		},
	}
}
