package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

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

func (a *agent) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	uptime := max(0, a.now().Sub(a.startedAt).Seconds())
	hostmetrics.Write(w, collectHostMetrics(a.disks, uptime))
}
