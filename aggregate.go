package main

import "math"

// aggregateJobs combines the per-job results that fio reports when a test
// uses numjobs > 1 without group_reporting into one result for the whole
// test, so that such a test is reported like its group_reporting twin
// instead of by its first job alone.
//
// Exact from the per-job numbers: IOPS, bandwidth and IO counts (sums), the
// latency minimum, maximum, mean (weighted by sample count) and standard
// deviation (pooled), the CPU percentages (mean, as fio's group reporting
// does) and the context switch and page fault counts (sums).
//
// Not recoverable from the per-job numbers, and filled with the closest
// bound instead: the minimum and maximum of the sampled IOPS and bandwidth
// are the sums of the per-job values (the group cannot have gone lower or
// higher), their standard deviation assumes the jobs vary independently,
// and each latency percentile is the highest of the jobs' percentiles.
func aggregateJobs(jobs []FioJobResult) FioJobResult {
	if len(jobs) == 0 {
		return FioJobResult{}
	}
	total := jobs[0]
	if len(jobs) == 1 {
		return total
	}

	reads := make([]FioIO, len(jobs))
	writes := make([]FioIO, len(jobs))
	total.UsrCPU, total.SysCPU = 0, 0
	total.Ctx, total.MajF, total.MinF = 0, 0, 0
	for i, job := range jobs {
		reads[i] = job.Read
		writes[i] = job.Write
		total.UsrCPU += job.UsrCPU / float64(len(jobs))
		total.SysCPU += job.SysCPU / float64(len(jobs))
		total.Ctx += job.Ctx
		total.MajF += job.MajF
		total.MinF += job.MinF
	}
	total.Read = aggregateIO(reads)
	total.Write = aggregateIO(writes)
	return total
}

// aggregateIO combines one direction of several jobs; see aggregateJobs.
func aggregateIO(ios []FioIO) FioIO {
	var total FioIO
	var bwVar, iopsVar float64
	slat := make([]FioLatNs, len(ios))
	clat := make([]FioLatNs, len(ios))
	lat := make([]FioLatNs, len(ios))
	counts := make([]float64, len(ios))
	for i, io := range ios {
		total.IOPS += io.IOPS
		total.BWBytes += io.BWBytes
		total.BWMean += io.BWMean
		total.BWMin += io.BWMin
		total.BWMax += io.BWMax
		bwVar += io.BWDev * io.BWDev
		total.IOKBytes += io.IOKBytes
		total.TotalIOs += io.TotalIOs
		total.Runtime = math.Max(total.Runtime, io.Runtime)
		total.IOPSMin += io.IOPSMin
		total.IOPSMax += io.IOPSMax
		total.IOPSMean += io.IOPSMean
		iopsVar += io.IOPSStddev * io.IOPSStddev
		slat[i], clat[i], lat[i] = io.Slat, io.Clat, io.LatNs
		counts[i] = io.TotalIOs
	}
	total.BWDev = math.Sqrt(bwVar)
	total.IOPSStddev = math.Sqrt(iopsVar)
	total.Slat = aggregateLatency(slat, counts)
	total.Clat = aggregateLatency(clat, counts)
	total.LatNs = aggregateLatency(lat, counts)
	return total
}

// aggregateLatency combines the latency statistics of several jobs. Each
// job counts by its number of samples (fio's "N"); output without it is
// weighted by the job's IO count, given in counts, as long as the job
// recorded a latency at all.
func aggregateLatency(lats []FioLatNs, counts []float64) FioLatNs {
	var total FioLatNs
	var n, sum, sumSquares float64
	for i, l := range lats {
		weight := l.N
		if weight == 0 && (l.Mean != 0 || l.Max != 0) {
			weight = counts[i]
		}
		if weight == 0 {
			continue
		}
		if n == 0 || l.Min < total.Min {
			total.Min = l.Min
		}
		total.Max = math.Max(total.Max, l.Max)
		n += weight
		sum += weight * l.Mean
		sumSquares += weight * (l.Stddev*l.Stddev + l.Mean*l.Mean)
		for key, value := range l.Percentile {
			if total.Percentile == nil {
				total.Percentile = make(map[string]float64, len(l.Percentile))
			}
			if value > total.Percentile[key] {
				total.Percentile[key] = value
			}
		}
	}
	if n == 0 {
		return total
	}
	total.N = n
	total.Mean = sum / n
	if variance := sumSquares/n - total.Mean*total.Mean; variance > 0 {
		total.Stddev = math.Sqrt(variance)
	}
	return total
}
