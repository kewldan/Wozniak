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
}

func newSampler(pid int, started time.Time) sampler {
	s := sampler{started: started}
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
			s.usage.PeakRssBytes = max(s.usage.PeakRssBytes, r.Maxrss*1024)
			return &s.usage
		}
	}
	if len(s.usage.Samples) == 0 {
		return nil
	}
	return &s.usage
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
	for line := range strings.SplitSeq(status, "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) != 3 || parts[2] != "kB" {
			return 0, 0, false
		}
		kb, err := strconv.ParseUint(parts[1], 10, 53)
		if err != nil {
			return 0, 0, false
		}
		return int64(user+system) * 1000 / hz, int64(kb) * 1024, true
	}
	return 0, 0, false
}
