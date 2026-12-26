package main

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDisplayTestResultGolden(t *testing.T) {
	results := sampleResults(t)
	for i, golden := range []string{"result-randrw.golden", "result-randread.golden", "result-failed.golden"} {
		var buf bytes.Buffer
		displayTestResult(&buf, results[i])
		checkGolden(t, golden, buf.Bytes())
	}
}

func TestDisplaySummaryGolden(t *testing.T) {
	var buf bytes.Buffer
	displaySummary(&buf, sampleResults(t))
	checkGolden(t, "summary.golden", buf.Bytes())
}

func TestDisplaySummaryNoResults(t *testing.T) {
	var buf bytes.Buffer
	displaySummary(&buf, nil)
	checkGolden(t, "summary-empty.golden", buf.Bytes())
}

// Every table is laid out to the same total width, whatever its column count.
func TestReportTablesShareWidth(t *testing.T) {
	var buf bytes.Buffer
	displayTestResult(&buf, sampleResults(t)[0])

	assertSameWidth(t, buf.String())
}

// assertSameWidth checks that all tables in a report have the same width.
func assertSameWidth(t *testing.T, report string) {
	t.Helper()
	width := 0
	for _, line := range strings.Split(report, "\n") {
		if !strings.HasPrefix(line, "┌") {
			continue
		}
		n := len([]rune(line))
		if width == 0 {
			width = n
		}
		if n != width {
			t.Errorf("table top border is %d runes wide, others are %d", n, width)
		}
	}
	if width == 0 {
		t.Fatal("no tables rendered")
	}
}

func TestReportTableGrowsForLongCells(t *testing.T) {
	long := strings.Repeat("x", 100)
	table := newReportTable("Metric", "Value")
	table.Append([]string{"Error", long})

	var buf bytes.Buffer
	table.Render(&buf)
	if !strings.Contains(buf.String(), "│ "+long+" │") {
		t.Errorf("long cell was wrapped or truncated:\n%s", buf.String())
	}
}

func TestGetPercentile(t *testing.T) {
	p := map[string]float64{"99.000000": 7897088}
	if got := getPercentile(p, "99.000000"); got != 7897088 {
		t.Errorf("present key: got %v", got)
	}
	if got := getPercentile(p, "50.000000"); got != 0 {
		t.Errorf("missing key: got %v, want 0", got)
	}
	if got := getPercentile(nil, "50.000000"); got != 0 {
		t.Errorf("nil map: got %v, want 0", got)
	}
}

func TestTruncateName(t *testing.T) {
	cases := []struct {
		name string
		max  int
		want string
	}{
		{"short", 32, "short"},
		{strings.Repeat("a", 32), 32, strings.Repeat("a", 32)},
		{strings.Repeat("a", 40), 32, strings.Repeat("a", 32)},
		{strings.Repeat("é", 40), 32, strings.Repeat("é", 32)},
		{"", 32, ""},
	}
	for _, c := range cases {
		if got := truncateName(c.name, c.max); got != c.want {
			t.Errorf("truncateName(%q, %d) = %q, want %q", c.name, c.max, got, c.want)
		}
	}
}

// A long test name with multi-byte characters used to be cut in the middle
// of a character, printing invalid UTF-8 in the highlights table.
func TestDisplaySummaryLongNonASCIIName(t *testing.T) {
	results := []TestResult{{
		TestName:     strings.Repeat("a", 31) + "é_latență",
		Status:       "PASSED",
		TotalIOPS:    1000,
		TotalBWMBps:  4,
		AvgLatencyUs: 100,
	}}
	var buf bytes.Buffer
	displaySummary(&buf, results)
	if !utf8.Valid(buf.Bytes()) {
		t.Error("summary contains invalid UTF-8")
	}
}

// The percentile table covers the directions that did IO. Both fixtures are
// real fio 3.43 output: a write-only job, which has no read percentiles, and
// an 80/20 mixed job.
func TestDisplayPercentilesByDirection(t *testing.T) {
	var buf bytes.Buffer
	displayTestResult(&buf, fixtureResult(t, "wr", "write only", "fio-3.43-write.json", 0))
	out := buf.String()
	if !strings.Contains(out, "Completion Latency Percentiles (microseconds) - Write") {
		t.Errorf("write-only report has no write percentile table:\n%s", out)
	}
	// clat_ns p99 of the write side is 1928 ns.
	if !strings.Contains(out, "p99.00 ") || !strings.Contains(out, " 1.93 │") {
		t.Errorf("write-only report does not show the write p99 of 1.93 us:\n%s", out)
	}

	buf.Reset()
	displayTestResult(&buf, fixtureResult(t, "mix", "80/20", "fio-3.43-randrw-mix80.json", 0))
	out = buf.String()
	if !strings.Contains(out, "READ (ΜS)") || !strings.Contains(out, "WRITE (ΜS)") {
		t.Errorf("mixed report does not have a read and a write percentile column:\n%s", out)
	}
	// clat_ns p99 is 464896 ns for reads and 6944 ns for writes.
	var p99 string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "p99.00 ") {
			p99 = line
		}
	}
	if !strings.Contains(p99, " 464.90 │") || !strings.Contains(p99, " 6.94 │") {
		t.Errorf("mixed p99 row = %q, want 464.90 and 6.94", p99)
	}
	assertSameWidth(t, out)
}
