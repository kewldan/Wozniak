package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/kewldan/Wozniak/internal/apigen"
)

const sampleInterval = 5 * time.Second

type sampler struct {
	ticks   <-chan time.Time
	ticker  *time.Ticker
	proc    *os.Root
	started time.Time
	hz      int64
	usage   apigen.ResourceUsage
	// ownPeak is jobrun's peak RSS when the command started. The kernel
	// carries it over into the command's ru_maxrss on exec.
	ownPeak int64
}

func newSampler(pid int, started time.Time) sampler {
	s := sampler{started: started}
	if status, err := os.ReadFile("/proc/self/status"); err == nil {
		s.ownPeak, _ = statusBytes(string(status), "VmHWM:")
	}
	s.usage.SampleIntervalMs = int(sampleInterval.Milliseconds())
	s.usage.Samples = []apigen.ResourceSample{}
	// AT_CLKTCK is the kernel's user-space clock tick rate.
	const atClktck = 17
	aux, _ := unix.Auxv()
	for _, pair := range aux {
		if pair[0] == atClktck {
			s.hz = int64(pair[1])
			break
		}
	}
	if s.hz <= 0 {
		return s
	}
	// Keep the original process directory open in case its PID is reused.
	root, err := os.OpenRoot("/proc/" + strconv.Itoa(pid))
	if err == nil {
		s.proc = root
		s.ticker = time.NewTicker(sampleInterval)
		s.ticks = s.ticker.C
	}
	return s
}

func (s *sampler) close() {
	if s.ticker != nil {
		s.ticker.Stop()
		_ = s.proc.Close()
	}
}

func (s *sampler) sample() {
	stat, err := s.proc.ReadFile("stat")
	if err != nil {
		return
	}
	status, err := s.proc.ReadFile("status")
	if err != nil {
		return
	}
	cpu, rss, ok := parseProc(string(stat), string(status), s.hz)
	if !ok {
		return
	}
	if peak, ok := statusBytes(string(status), "VmHWM:"); ok {
		s.usage.PeakRssBytes = max(s.usage.PeakRssBytes, peak)
	}
	s.record(time.Since(s.started).Milliseconds(), cpu, rss)
}

func (s *sampler) record(offset, cpu, rss int64) {
	u := &s.usage
	u.PeakRssBytes = max(u.PeakRssBytes, rss)
	u.CpuTimeMs = max(u.CpuTimeMs, cpu)
	n := len(u.Samples)
	if n >= 200 || (n > 0 && (offset <= u.Samples[n-1].OffsetMs || cpu < u.Samples[n-1].CpuTimeMs)) {
		return
	}
	u.Samples = append(u.Samples, apigen.ResourceSample{OffsetMs: offset, CpuTimeMs: cpu, RssBytes: rss})
}

func (s *sampler) finish(state *os.ProcessState) *apigen.ResourceUsage {
	// wait4 also covers short commands and peaks between samples.
	if state != nil {
		if r, ok := state.SysUsage().(*syscall.Rusage); ok {
			s.usage.CpuTimeMs = max(s.usage.CpuTimeMs, (state.UserTime() + state.SystemTime()).Milliseconds())
			s.usage.PeakRssBytes = peakRSS(s.usage.PeakRssBytes, int64(r.Maxrss)*1024, s.ownPeak)
			return &s.usage
		}
	}
	if len(s.usage.Samples) == 0 {
		return nil
	}
	return &s.usage
}

// peakRSS prefers the sampled peak while ru_maxrss may only show jobrun's own
// memory. Without samples ru_maxrss is still an upper bound.
func peakRSS(sampled, maxrss, ownPeak int64) int64 {
	if sampled > 0 && maxrss <= ownPeak {
		return sampled
	}
	return max(sampled, maxrss)
}

func parseProc(stat, status string, hz int64) (cpu, rss int64, ok bool) {
	// comm can contain spaces and ')'. Fields following it start at 3 (state).
	end := strings.LastIndexByte(stat, ')')
	if end < 0 || hz <= 0 {
		return 0, 0, false
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 13 {
		return 0, 0, false
	}
	user, e1 := strconv.ParseUint(fields[11], 10, 52)
	system, e2 := strconv.ParseUint(fields[12], 10, 52)
	if e1 != nil || e2 != nil {
		return 0, 0, false
	}
	rss, ok = statusBytes(status, "VmRSS:")
	if !ok {
		return 0, 0, false
	}
	return int64(user+system) * 1000 / hz, rss, true
}

func statusBytes(status, field string) (int64, bool) {
	for line := range strings.SplitSeq(status, "\n") {
		if !strings.HasPrefix(line, field) {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) != 3 || parts[2] != "kB" {
			return 0, false
		}
		kb, err := strconv.ParseUint(parts[1], 10, 53)
		if err != nil {
			return 0, false
		}
		return int64(kb) * 1024, true
	}
	return 0, false
}
