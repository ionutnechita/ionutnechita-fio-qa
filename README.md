# FIO-QA - Disk Performance Testing Tool

A Golang tool for automated disk performance testing using FIO.

## Requirements

- Go 1.26+ (to build)
- FIO 3.x in `PATH` (developed against 3.38; the JSON output with `clat_ns` /
  `lat_ns` fields is required)
- Linux (the shipped test cases use the `libaio` engine with direct I/O)

## Installation

```bash
# Install FIO
sudo apt-get install fio  # Ubuntu/Debian
sudo dnf install fio      # Fedora/RHEL/AlmaLinux/Rocky

# Build the tool
go build -o fio-qa .
```

## Usage

```bash
./fio-qa
```

There are no command line flags. Run the tool from the directory that holds
`fio-testcases.json`, on the filesystem you want to measure: the fio data
files are created relative to the current directory (see [Cleanup](#cleanup)).

The tool will:
1. Load test cases from `fio-testcases.json`
2. Run each test sequentially
3. Display detailed results in formatted tables
4. Show overall summary at the end
5. Save complete results to `test_results-<timestamp>.json`

A test whose fio run fails is reported as failed, with fio's output, and the
remaining tests still run.

### Exit status

| Status | Meaning |
|---|---|
| 0 | Every test passed. |
| 1 | At least one test failed (the full report is still printed and the results file written), or the tool could not start: fio is missing or the test cases cannot be loaded. |
| 130 | The run was interrupted by SIGINT (Ctrl-C), SIGTERM or SIGHUP (the terminal was closed; under `nohup` the hangup is ignored and the run goes on). fio and its worker processes are stopped (a second signal kills them without waiting, as does a fio that has not stopped after 10 seconds), the interrupted test is reported as failed, the remaining tests are skipped, and the summary and results file cover the tests that were started. A signal that arrives when the last test has already finished changes nothing: the status is 0 or 1 as above. |

If the tool itself is killed (SIGKILL) it can report nothing, but fio does
not run on: the kernel then sends it SIGTERM, on which it stops its workers.

This makes `fio-qa` usable as a CI gate: `./fio-qa || exit 1`.

## Test Cases

All tests run for 10 seconds each using libaio engine with direct I/O:

1. **Random Read IOPS** - 4k blocks, iodepth=256, numjobs=4
2. **Sequential Read IOPS** - 4k blocks, iodepth=256, numjobs=4
3. **Random Read/Write IOPS** - 4k blocks, iodepth=256, numjobs=4, mixed workload
4. **Random Read Latency** - 4k blocks, iodepth=1, numjobs=1, single thread
5. **Random Read/Write Latency** - 4k blocks, iodepth=1, numjobs=1, single thread, mixed workload
6. **Random Read Throughput** - 64k blocks, iodepth=64, numjobs=4
7. **Random Read/Write Throughput** - 64k blocks, iodepth=64, numjobs=4, mixed workload
8. **Sequential Read Throughput** - 64k blocks, iodepth=64, numjobs=4

## Output

### Terminal Output

Each test displays detailed tables with:
- **Test Information**: Status, name, description, duration
- **IOPS Statistics**: Read/Write IOPS with min, max, avg, stddev
- **Bandwidth Statistics**: Read/Write bandwidth (MB/s) with min, max, avg
- **Latency Statistics**:
  - Submission latency (slat)
  - Completion latency (clat)
  - Total latency
  - All in microseconds with min, max, avg, stddev
- **Latency Percentiles**: p1, p5, p10, p20, p30, p40, p50, p60, p70, p80, p90, p95, p99, p99.5, p99.9, p99.95, p99.99
- **CPU Usage**: User/System CPU %, context switches, faults
- **Disk Utilization**: Device stats, read/write IOs, sectors, utilization %

Final summary includes:
- Total tests passed/failed
- Performance comparison table
- Performance highlights (highest IOPS, highest bandwidth, lowest latency)

All tables share the same width and grow to fit longer values:

```
IOPS Statistics
┌──────────────────────────────────────────┬──────────────────────┬──────────────────────┬──────────────────────┐
│                                          │         READ         │        WRITE         │        TOTAL         │
├──────────────────────────────────────────┼──────────────────────┼──────────────────────┼──────────────────────┤
│ IOPS                                     │               122880 │               122778 │               245658 │
├──────────────────────────────────────────┼──────────────────────┼──────────────────────┼──────────────────────┤
│ IOPS Min                                 │               117760 │               117504 │                    - │
├──────────────────────────────────────────┼──────────────────────┼──────────────────────┼──────────────────────┤
│ IOPS Max                                 │               128000 │               128256 │                    - │
├──────────────────────────────────────────┼──────────────────────┼──────────────────────┼──────────────────────┤
│ IOPS Avg                                 │               122944 │               122816 │                    - │
├──────────────────────────────────────────┼──────────────────────┼──────────────────────┼──────────────────────┤
│ IOPS StdDev                              │                  640 │                  653 │                    - │
└──────────────────────────────────────────┴──────────────────────┴──────────────────────┴──────────────────────┘
```

Notes on the numbers:
- Bandwidth labelled `MB/s` is fio's `bw_bytes` divided by 1024², i.e. MiB/s.
- The summary latency of a mixed read/write test is the mean total latency
  over all IOs: the read and write means weighted by the number of IOs each
  direction completed (fio's `total_ios`).
- The percentile table shows completion latency for the directions that did
  IO: a read and a write column for a mixed test, a single column otherwise.
  In the results file `latency_percentiles` holds the read percentiles (all
  zero for a write-only test) and `latency_percentiles_write` the write
  percentiles; the latter is left out when the test wrote nothing.
- With `numjobs` greater than 1 and `"group_reporting": false` fio reports
  every job separately; `fio-qa` then combines the jobs into one result and
  adds a `Jobs` row to the test information. IOPS, bandwidth, context
  switches and page faults are summed, CPU usage is averaged, and latency
  min/max/avg/stddev are computed over the IOs of all jobs, which is what fio
  itself reports with `group_reporting`. Three kinds of values cannot be
  derived from per-job numbers: IOPS/BW Min and Max are the sums of the
  per-job values and each latency percentile is the highest of the jobs'
  percentiles, which are bounds on the real values, and IOPS StdDev is an
  estimate that assumes the jobs vary independently of each other. Use
  `"group_reporting": true` when those values matter.

### JSON Output

Results are automatically saved to `test_results-YYYY-MM-DD-HHMMSS.json` with complete data:

```json
{
  "summary": {
    "total_tests": 8,
    "passed": 8,
    "failed": 0,
    "total_duration": "1m23s",
    "interrupted": false,
    "tests_not_run": 0
  },
  "test_results": [
    {
      "test_name": "iops_and_bw_for_rand_reads",
      "description": "IOPS and Bandwidth for Random Reads",
      "status": "PASSED",
      "duration": "10s",
      "iops": 738406,
      "bandwidth_mbps": 2884.40,
      "latency_us": 1385.97,
      "iops_stats": {
        "read": {
          "iops": 738406,
          "min": 734254,
          "max": 740376,
          "avg": 738182,
          "stddev": 59
        },
        "write": { ... },
        "total": 738406
      },
      "bandwidth_stats": { ... },
      "latency_stats": {
        "read": {
          "submission_latency_us": { "min": 5.91, "max": 4997.38, "avg": 11.89, "stddev": 22.44 },
          "completion_latency_us": { "min": 575.26, "max": 13717.06, "avg": 4627.78, "stddev": 744.46 },
          "total_latency_us": { ... }
        },
        "write": { ... }
      },
      "latency_percentiles": {
        "p1": 3883.01,
        "p50": 4423.68,
        "p95": 6586.37,
        "p99": 7897.09,
        "p99_9": 8716.29,
        "p99_99": 10420.22
      },
      "latency_percentiles_write": { ... },
      "cpu_usage": {
        "user_cpu_percent": 3.93,
        "system_cpu_percent": 19.36,
        "context_switches": 413843,
        "major_faults": 0,
        "minor_faults": 4141
      },
      "disk_utilization": [
        {
          "device": "nvme0n1",
          "read_ios": 545964,
          "write_ios": 73,
          "read_sectors": 69858816,
          "write_sectors": 2008,
          "utilization_percent": 70.39
        }
      ],
      "job_count": 4
    }
  ],
  "performance_highlights": {
    "highest_iops": {
      "test_name": "iops_and_bw_for_seq_reads",
      "value": 757426,
      "unit": "iops"
    },
    "highest_bandwidth": {
      "test_name": "throughput_for_seq_reads",
      "value": 3446.81,
      "unit": "MB/s"
    },
    "lowest_latency": {
      "test_name": "latency_for_random_reads_and_writes",
      "value": 53.29,
      "unit": "μs"
    }
  }
}
```

A failed test has `"status": "FAILED"` and an `error` text. Its numbers are
zero, and it has no `latency_percentiles`, `latency_percentiles_write`,
`cpu_usage`, `disk_utilization` or `job_count` at all, since fio measured
nothing.

Three fields describe how complete and how exact the file is:

- `summary.interrupted` is `true` when the run was cut short by SIGINT,
  SIGTERM or SIGHUP, and `summary.tests_not_run` is the number of test cases that were
  never started. `total_tests`, `passed` and `failed` count only the tests
  that were started.
- `"interrupted": true` on a test marks the one that was stopped by the
  signal (it is `FAILED`); the field is absent on every other test.
- `job_count` is the number of fio jobs behind a test's figures. Above 1,
  `fio-qa` combined the jobs itself: the `min`/`max` of `iops_stats` and
  `bandwidth_stats` and all latency percentiles are then bounds, and the
  IOPS `stddev` is an estimate, as described under
  [Terminal Output](#terminal-output). With
  `"group_reporting": true` fio combines the jobs and `job_count` is 1.

Each test run creates a new timestamped JSON file, allowing you to track performance over time.

## Configuration

Edit `fio-testcases.json` to customize tests. Each entry maps to fio options:

| Field | fio option | Notes |
|-------|------------|-------|
| `name` | `--name` | required; also identifies the test in the results |
| `description` | — | shown in the report |
| `filename` | `--filename` | data file or device, relative to the current directory |
| `size` | `--size` | e.g. `1G` |
| `direct` | `--direct` | `1` for direct I/O, default `0` |
| `rw` | `--rw` | `read`, `write`, `randread`, `randwrite`, `randrw`, ... |
| `bs` | `--bs` | block size, e.g. `4k` |
| `ioengine` | `--ioengine` | e.g. `libaio` |
| `iodepth` | `--iodepth` | |
| `numjobs` | `--numjobs` | |
| `runtime` | `--runtime` | seconds |
| `time_based` | `--time_based` | boolean |
| `group_reporting` | `--group_reporting` | boolean |
| `eta_newline` | `--eta-newline` | |

Fields that are left out (or zero) are not passed to fio, which then uses its
own default. A minimal test case:

```json
{
  "tests": [
    {
      "name": "test_name",
      "description": "Test Description",
      "size": "1G",
      "rw": "randread",
      "bs": "4k",
      "runtime": 120
    }
  ]
}
```

## Cleanup

fio leaves its data files behind: each test's `filename` (up to 50G with the
shipped test cases) stays in the current directory so that the next run can
reuse it.

```bash
# Remove the fio data files of the shipped test cases
rm -f *.log fio.*.log

# Remove JSON results (optional - you may want to keep these for analysis)
rm -f test_results-*.json
```

## Development

```bash
gofmt -l .        # must print nothing
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go test ./...     # does not need fio; uses fixtures and a stub fio script
```

The tests compare the rendered tables and the saved JSON with golden files
under `testdata/`. After an intended output change, regenerate them with
`go test -update` and review the diff.

## Features

- Comprehensive performance testing with 8 predefined test cases
- Detailed metrics: IOPS, bandwidth, latency (submission, completion, total)
- Latency percentile analysis (p1 to p99.99)
- CPU usage and disk utilization tracking
- Aligned table output for easy reading
- Automated JSON export with timestamps for historical tracking
- Customizable test configurations via JSON

## License

MIT
