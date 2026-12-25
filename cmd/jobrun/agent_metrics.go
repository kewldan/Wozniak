package main

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kewldan/Wozniak/internal/hostmetrics"
)

func agentDisks(raw string) ([]string, error) {
	disks := []string{"/"}
	seen := map[string]bool{"/": true}
	for disk := range strings.SplitSeq(raw, ",") {
		disk = strings.TrimSpace(disk)
		if disk == "" {
			continue
		}
		if !filepath.IsAbs(disk) || len(disk) > 1024 || strings.ContainsAny(disk, "\r\n\x00") {
			return nil, fmt.Errorf("WOZNIAK_AGENT_DISKS must list absolute paths")
		}
		disk = filepath.Clean(disk)
		if !seen[disk] {
			disks = append(disks, disk)
			seen[disk] = true
		}
		if len(disks) > hostmetrics.MaxDisks {
			return nil, fmt.Errorf("WOZNIAK_AGENT_DISKS supports at most %d paths including /", hostmetrics.MaxDisks)
		}
	}
	return disks, nil
}

// diskLog reports a filesystem that cannot be read once, not on every poll.
type diskLog struct {
	out    io.Writer
	mu     sync.Mutex
	failed map[string]string
}

func (l *diskLog) report(disk string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	reason := ""
	if err != nil {
		reason = err.Error()
	}
	if l.out == nil || l.failed[disk] == reason {
		return
	}
	if l.failed == nil {
		l.failed = map[string]string{}
	}
	l.failed[disk] = reason
	if err != nil {
		_, _ = fmt.Fprintf(l.out, "jobrun agent: no metrics for disk %q: %v\n", disk, err)
	} else {
		_, _ = fmt.Fprintf(l.out, "jobrun agent: disk %q is readable again\n", disk)
	}
}

func (a *agent) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	uptime := max(0, a.now().Sub(a.startedAt).Seconds())
	hostmetrics.Write(w, collectHostMetrics(a.disks, uptime, a.disk.report))
}
