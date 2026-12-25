package main

import (
	"math"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/kewldan/Wozniak/internal/hostmetrics"
)

func collectHostMetrics(disks []string, uptime float64, diskResult func(string, error)) []hostmetrics.Sample {
	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) > 0 {
			if value, ok := metricNumber(fields[0]); ok {
				uptime = value
			}
		}
	}
	samples := []hostmetrics.Sample{{Metric: hostmetrics.Uptime, Value: uptime}}
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		samples = append(samples, parseLoadAverage(string(data))...)
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		samples = append(samples, parseMemoryInfo(string(data))...)
	}
	for _, disk := range disks {
		var stat unix.Statfs_t
		err := unix.Statfs(disk, &stat)
		diskResult(disk, err)
		if err != nil {
			continue
		}
		size := float64(stat.Frsize)
		if size <= 0 {
			size = float64(stat.Bsize)
		}
		samples = append(samples,
			hostmetrics.Sample{Metric: hostmetrics.DiskTotal, Mount: disk, Value: float64(stat.Blocks) * size},
			hostmetrics.Sample{Metric: hostmetrics.DiskAvailable, Mount: disk, Value: float64(stat.Bavail) * size})
	}
	return samples
}

func metricNumber(raw string) (float64, bool) {
	value, err := strconv.ParseFloat(raw, 64)
	return value, err == nil && value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func parseLoadAverage(raw string) []hostmetrics.Sample {
	fields := strings.Fields(raw)
	if len(fields) < 3 {
		return nil
	}
	var samples []hostmetrics.Sample
	for i, name := range []string{hostmetrics.Load1, hostmetrics.Load5, hostmetrics.Load15} {
		value, ok := metricNumber(fields[i])
		if !ok {
			return nil
		}
		samples = append(samples, hostmetrics.Sample{Metric: name, Value: value})
	}
	return samples
}

func parseMemoryInfo(raw string) []hostmetrics.Sample {
	var samples []hostmetrics.Sample
	names := map[string]string{"MemTotal": hostmetrics.MemoryTotal, "MemAvailable": hostmetrics.MemoryAvailable}
	for line := range strings.SplitSeq(raw, "\n") {
		key, value, _ := strings.Cut(line, ":")
		name, required := names[key]
		if !required {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 2 && fields[1] == "kB" {
			if kib, ok := metricNumber(fields[0]); ok && kib <= float64(math.MaxInt64)/1024 {
				samples = append(samples, hostmetrics.Sample{Metric: name, Value: kib * 1024})
				delete(names, key)
			}
		}
	}
	return samples
}
