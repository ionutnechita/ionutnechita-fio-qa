package main

import "math"

// aggregateJobs combines the per-job results that fio reports when a test
// uses numjobs > 1 without group_reporting into one result for the whole
// test, so that such a test is reported like its group_reporting twin
// instead of by its first job alone.
//
// Exact from the per-job numbers: IOPS, bandwidth and IO counts (sums), the
// latency minimum, maximum, mean (weighted by sample count) and standard
// deviation (see aggregateLatency) and the context switch and page fault
// counts (sums). The CPU percentages are the mean over the jobs, which is
// what fio's group reporting gives for jobs that ran equally long.
//
// Not recoverable from the per-job numbers: the minimum and maximum of the
// sampled IOPS and bandwidth are the sums of the per-job values, which are
// bounds (the group cannot have gone lower or higher); each latency
// percentile is the highest of the jobs' percentiles, an upper bound; and
// the standard deviation of the sampled IOPS and bandwidth is an estimate
// that assumes the jobs vary independently of each other, not a bound.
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
//
// The standard deviation is the sample one (divided by N-1), as fio's own
// is: the squared deviations within each job, (N_i-1)*stddev_i^2, plus those
// of each job's mean from the overall mean, N_i*(mean_i-mean)^2. This is
// what fio computes when it merges the jobs for group_reporting.
func aggregateLatency(lats []FioLatNs, counts []float64) FioLatNs {
	var total FioLatNs
	weights := make([]float64, len(lats))
	var n, sum float64
	for i, l := range lats {
		weight := l.N
		if weight == 0 && (l.Mean != 0 || l.Max != 0) {
			weight = counts[i]
		}
		if weight == 0 {
			continue
		}
		weights[i] = weight
		if n == 0 || l.Min < total.Min {
			total.Min = l.Min
		}
		total.Max = math.Max(total.Max, l.Max)
		n += weight
		sum += weight * l.Mean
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
	if n > 1 {
		var squares float64
		for i, l := range lats {
			if weights[i] == 0 {
				continue
			}
			delta := l.Mean - total.Mean
			squares += math.Max(weights[i]-1, 0)*l.Stddev*l.Stddev + weights[i]*delta*delta
		}
		total.Stddev = math.Sqrt(squares / (n - 1))
	}
	return total
}
