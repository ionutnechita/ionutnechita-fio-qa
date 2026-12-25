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

	width := 0
	for _, line := range strings.Split(buf.String(), "\n") {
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
