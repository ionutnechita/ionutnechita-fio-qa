package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runWithFakeFio runs the whole tool in an empty directory with two test
// cases, "good" and "bad", and a fio stand-in that fails the test cases
// named in failing. It returns the exit status and what was printed.
func runWithFakeFio(t *testing.T, failing string) (status int, output string) {
	t.Helper()
	dir := t.TempDir()
	fixture, err := filepath.Abs(filepath.Join("testdata", "fio-randrw.json"))
	if err != nil {
		t.Fatal(err)
	}

	script := filepath.Join(dir, "fio")
	body := fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do
	case "$arg" in
	--output=*) out="${arg#--output=}" ;;
	--name=*) name="${arg#--name=}" ;;
	esac
done
if [ -n "$name" ]; then
	case " %[2]s " in
	*" $name "*) echo "fake fio: $name failed"; exit 1 ;;
	esac
fi
if [ -n "$out" ]; then
	cat %[1]q > "$out"
fi
exit 0
`, fixture, failing)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := fioBinary
	fioBinary = script
	t.Cleanup(func() { fioBinary = old })

	work := filepath.Join(dir, "work")
	tmp := filepath.Join(dir, "tmp")
	for _, d := range []string{work, tmp} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", tmp)
	cases := `{"tests": [{"name": "good", "description": "Good"}, {"name": "bad", "description": "Bad"}]}`
	if err := os.WriteFile(filepath.Join(work, "fio-testcases.json"), []byte(cases), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)

	// run prints its report on standard output; collect it in a file.
	outFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = outFile
	status = run()
	os.Stdout = stdout
	outFile.Close()

	printed, err := os.ReadFile(outFile.Name())
	if err != nil {
		t.Fatal(err)
	}
	return status, string(printed)
}

func savedResults(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("test_results-*.json")
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRunExitsZeroWhenAllTestsPass(t *testing.T) {
	status, output := runWithFakeFio(t, "")
	if status != 0 {
		t.Errorf("exit status = %d, want 0\n%s", status, output)
	}
	if len(savedResults(t)) != 1 {
		t.Errorf("results files = %v, want one", savedResults(t))
	}
}

func TestRunExitsOneWhenATestFails(t *testing.T) {
	status, output := runWithFakeFio(t, "bad")
	if status != 1 {
		t.Errorf("exit status = %d, want 1", status)
	}
	// The failure does not cut the run short: the other test ran, the
	// summary was printed and the results were saved.
	for _, want := range []string{"[2/2] Running test: Bad", "fake fio: bad failed", "Results saved to: test_results-"} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
	if len(savedResults(t)) != 1 {
		t.Errorf("results files = %v, want one", savedResults(t))
	}
}

func TestRunExitsOneWithoutTestCases(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	stdout := os.Stdout
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	old := fioBinary
	fioBinary = "true"
	os.Stdout = devNull
	status := run()
	os.Stdout = stdout
	fioBinary = old
	if status != 1 {
		t.Errorf("exit status = %d, want 1", status)
	}
}

// An interrupt stops the run but not the reporting: fio is told to stop, its
// output file is removed, the tests that did run are reported and saved, and
// the exit status says the run was cut short. A hangup (the terminal was
// closed) does the same as SIGINT and SIGTERM.
func TestRunInterrupted(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) { testRunInterrupted(t, sig) })
	}
}

func testRunInterrupted(t *testing.T, sig syscall.Signal) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	script := filepath.Join(dir, "fio")
	body := fmt.Sprintf(`#!/bin/sh
case "$*" in
*--name=*) touch %q; exec sleep 30 ;;
esac
exit 0
`, started)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	old := fioBinary
	fioBinary = script
	t.Cleanup(func() { fioBinary = old })

	work := filepath.Join(dir, "work")
	tmp := filepath.Join(dir, "tmp")
	for _, d := range []string{work, tmp} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", tmp)
	cases := `{"tests": [{"name": "first"}, {"name": "second"}]}`
	if err := os.WriteFile(filepath.Join(work, "fio-testcases.json"), []byte(cases), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)

	// Interrupt this process once the first fio run has started.
	go func() {
		for i := 0; i < 500; i++ {
			if _, err := os.Stat(started); err == nil {
				syscall.Kill(os.Getpid(), sig)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	outFile, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = outFile
	begin := time.Now()
	status := run()
	elapsed := time.Since(begin)
	os.Stdout = stdout
	outFile.Close()
	printed, err := os.ReadFile(outFile.Name())
	if err != nil {
		t.Fatal(err)
	}
	output := string(printed)

	if status != 130 {
		t.Errorf("exit status = %d, want 130\n%s", status, output)
	}
	if elapsed > 10*time.Second {
		t.Errorf("run took %v after the interrupt; fio was not stopped", elapsed)
	}
	for _, want := range []string{"interrupted", "1 of 2 tests not run", "Results saved to: test_results-"} {
		if !strings.Contains(output, want) {
			t.Errorf("output does not contain %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "[2/2]") {
		t.Errorf("the second test started after the interrupt:\n%s", output)
	}
	if len(savedResults(t)) != 1 {
		t.Fatalf("results files = %v, want one", savedResults(t))
	}
	saved, err := os.ReadFile(savedResults(t)[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"interrupted": true`, `"tests_not_run": 1`, `"total_tests": 1`} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("results file does not contain %s:\n%s", want, saved)
		}
	}
	assertEmptyDir(t, tmp)
}

// A signal that arrives when the last test has already finished cut nothing
// short: the run ends by the outcome of its tests, not as interrupted.
func TestRunSignalAfterLastTest(t *testing.T) {
	passed := TestResult{Status: "PASSED"}
	failed := TestResult{Status: "FAILED"}
	cut := TestResult{Status: "FAILED", Interrupted: true}
	for _, tc := range []struct {
		name    string
		results []TestResult
		total   int
		want    int
	}{
		{"all passed", []TestResult{passed, passed}, 2, 0},
		{"one failed", []TestResult{passed, failed}, 2, 1},
		{"test cut short", []TestResult{passed, cut}, 2, exitInterrupted},
		{"last test cut short", []TestResult{cut}, 1, exitInterrupted},
		{"tests not run", []TestResult{passed}, 2, exitInterrupted},
		{"nothing run", nil, 2, exitInterrupted},
		{"no tests", nil, 0, 0},
	} {
		if got := exitStatus(tc.results, tc.total); got != tc.want {
			t.Errorf("%s: exit status = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// When the tool itself is killed it cannot stop fio any more; fio is then
// told to stop by the kernel instead of running the test to its end.
func TestFioStopsWhenToolIsKilled(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	terminated := filepath.Join(dir, "terminated")
	script := filepath.Join(dir, "fio")
	body := fmt.Sprintf(`#!/bin/sh
case "$*" in
*--name=*) ;;
*) exit 0 ;;
esac
trap 'touch %q; exit 0' TERM
echo $$ > %q
sleep 300 &
wait
`, terminated, started)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := `{"tests": [{"name": "first"}]}`
	if err := os.WriteFile(filepath.Join(dir, "fio-testcases.json"), []byte(cases), 0o644); err != nil {
		t.Fatal(err)
	}

	tool := exec.Command(os.Args[0])
	tool.Dir = dir
	tool.Env = append(os.Environ(), "FIO_QA_TEST_FIO="+script, "TMPDIR="+dir)
	if err := tool.Start(); err != nil {
		t.Fatal(err)
	}
	waitForFile(t, started)
	// Whatever happens, the stand-in must not outlive the test.
	t.Cleanup(func() {
		if pid, err := os.ReadFile(started); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(pid))); err == nil {
				syscall.Kill(-n, syscall.SIGKILL)
			}
		}
	})
	if err := tool.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	tool.Wait()

	for i := 0; i < 300; i++ {
		if _, err := os.Stat(terminated); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("fio was not told to stop when the tool was killed")
}
