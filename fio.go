package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// FioTest represents a single fio test configuration
type FioTest struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	Filename       string `json:"filename"`
	Size           string `json:"size"`
	Direct         int    `json:"direct"`
	RW             string `json:"rw"`
	BS             string `json:"bs"`
	IOEngine       string `json:"ioengine"`
	IODepth        int    `json:"iodepth"`
	NumJobs        int    `json:"numjobs"`
	TimeBased      bool   `json:"time_based"`
	GroupReporting bool   `json:"group_reporting"`
	Runtime        int    `json:"runtime"`
	EtaNewline     int    `json:"eta_newline"`
}

// TestCases represents the structure of the JSON file
type TestCases struct {
	Tests []FioTest `json:"tests"`
}

// FioJobResult represents the result of a single fio job
type FioJobResult struct {
	JobName  string             `json:"jobname"`
	Read     FioIO              `json:"read"`
	Write    FioIO              `json:"write"`
	Sync     FioSync            `json:"sync"`
	UsrCPU   float64            `json:"usr_cpu"`
	SysCPU   float64            `json:"sys_cpu"`
	Ctx      int64              `json:"ctx"`
	MajF     int64              `json:"majf"`
	MinF     int64              `json:"minf"`
	IODepths map[string]float64 `json:"iodepth_level"`
	LatBins  map[string]float64 `json:"latency_ns"`
}

// FioIO represents read or write statistics
type FioIO struct {
	IOPS       float64  `json:"iops"`
	BWBytes    float64  `json:"bw_bytes"` // Bandwidth in bytes/sec
	BWMean     float64  `json:"bw_mean"`  // Bandwidth mean in KiB/s
	BWMin      float64  `json:"bw_min"`   // Bandwidth min in KiB/s
	BWMax      float64  `json:"bw_max"`   // Bandwidth max in KiB/s
	BWDev      float64  `json:"bw_dev"`   // Bandwidth deviation in KiB/s
	IOKBytes   float64  `json:"io_kbytes"`
	TotalIOs   float64  `json:"total_ios"` // Completed IOs
	Runtime    float64  `json:"runtime"`
	Slat       FioLatNs `json:"slat_ns"`
	Clat       FioClat  `json:"clat_ns"`
	LatNs      FioLatNs `json:"lat_ns"`
	IOPSMin    float64  `json:"iops_min"`
	IOPSMax    float64  `json:"iops_max"`
	IOPSMean   float64  `json:"iops_mean"`
	IOPSStddev float64  `json:"iops_stddev"`
}

// FioLatNs represents latency in nanoseconds
type FioLatNs struct {
	Min        float64            `json:"min"`
	Max        float64            `json:"max"`
	Mean       float64            `json:"mean"`
	Stddev     float64            `json:"stddev"`
	Percentile map[string]float64 `json:"percentile"`
}

// FioClat represents completion latency
type FioClat struct {
	Min        float64            `json:"min"`
	Max        float64            `json:"max"`
	Mean       float64            `json:"mean"`
	Stddev     float64            `json:"stddev"`
	Percentile map[string]float64 `json:"percentile"`
}

// FioSync represents sync statistics
type FioSync struct {
	LatNs FioLatNs `json:"lat_ns"`
}

// FioDiskUtil represents disk utilization statistics
type FioDiskUtil struct {
	Name         string  `json:"name"`
	ReadIOs      int64   `json:"read_ios"`
	WriteIOs     int64   `json:"write_ios"`
	ReadSectors  int64   `json:"read_sectors"`
	WriteSectors int64   `json:"write_sectors"`
	ReadMerges   int64   `json:"read_merges"`
	WriteMerges  int64   `json:"write_merges"`
	ReadTicks    int64   `json:"read_ticks"`
	WriteTicks   int64   `json:"write_ticks"`
	InQueue      int64   `json:"in_queue"`
	Util         float64 `json:"util"`
}

// FioOutput represents the complete fio JSON output
type FioOutput struct {
	FioVersion string         `json:"fio version"`
	Jobs       []FioJobResult `json:"jobs"`
	DiskUtil   []FioDiskUtil  `json:"disk_util"`
}

func loadTestCases(filename string) (*TestCases, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var testCases TestCases
	err = json.Unmarshal(data, &testCases)
	if err != nil {
		return nil, err
	}

	// fio needs a job name to run anything; catch a missing one before
	// spending time on the earlier tests.
	for i, test := range testCases.Tests {
		if test.Name == "" {
			return nil, fmt.Errorf("test case %d has no name", i+1)
		}
	}

	return &testCases, nil
}

// buildFioCommand turns a test case into fio command line options. Options
// the test case does not set are left out so that fio applies its own
// defaults, instead of receiving empty or zero values it rejects (such as
// --ioengine= or --iodepth=0).
func buildFioCommand(test FioTest) []string {
	var args []string
	addString := func(option, value string) {
		if value != "" {
			args = append(args, fmt.Sprintf("--%s=%s", option, value))
		}
	}
	addInt := func(option string, value int) {
		if value != 0 {
			args = append(args, fmt.Sprintf("--%s=%d", option, value))
		}
	}

	addString("filename", test.Filename)
	addString("size", test.Size)
	args = append(args, fmt.Sprintf("--direct=%d", test.Direct))
	addString("rw", test.RW)
	addString("bs", test.BS)
	addString("ioengine", test.IOEngine)
	addInt("iodepth", test.IODepth)
	addInt("numjobs", test.NumJobs)
	addString("name", test.Name)
	addInt("runtime", test.Runtime)
	addInt("eta-newline", test.EtaNewline)

	if test.TimeBased {
		args = append(args, "--time_based")
	}

	if test.GroupReporting {
		args = append(args, "--group_reporting")
	}

	return args
}

func parseFioOutput(filename string) (*FioOutput, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	// Decode only the first JSON value, so text after the document is
	// ignored as well.
	var fioOutput FioOutput
	err = json.NewDecoder(bytes.NewReader(skipToJSON(data))).Decode(&fioOutput)
	if err != nil {
		return nil, err
	}

	return &fioOutput, nil
}

// skipToJSON drops any lines that precede the JSON document. With --output
// fio writes its informational messages (for example "note: both iodepth >= 1
// and synchronous I/O engine are selected, queue depth will be capped at 1")
// to the same file, ahead of the JSON.
func skipToJSON(data []byte) []byte {
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return data
	}
	if i := bytes.Index(data, []byte("\n{")); i >= 0 {
		return data[i+1:]
	}
	return data
}
