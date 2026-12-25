package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
)

func TestParseProc(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	stat, status := read("stat"), read("status")
	cpu, rss, ok := parseProc(stat, status, 250)
	if !ok || cpu != 600 || rss != 1200*1024 {
		t.Fatalf("cpu=%d rss=%d ok=%v", cpu, rss, ok)
	}
	for _, tc := range []struct {
		stat, status string
		hz           int64
	}{
		{"1 (broken) S", status, 100},
		{strings.Replace(stat, "125", "oops", 1), status, 100},
		{stat, "VmSize: 1024 kB", 100},
		{stat, "VmRSS: 123 MB", 100},
		{stat, "VmRSS: -1 kB", 100},
		{stat, status, 0},
	} {
		if _, _, ok := parseProc(tc.stat, tc.status, tc.hz); ok {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestPeakRSS(t *testing.T) {
	data, err := os.ReadFile("testdata/status")
	if err != nil {
		t.Fatal(err)
	}
	if peak, ok := statusBytes(string(data), "VmHWM:"); !ok || peak != 2456*1024 {
		t.Fatalf("VmHWM = %d, %v", peak, ok)
	}
	for _, tc := range []struct {
		name                           string
		sampled, maxrss, ownPeak, want int64
	}{
		{"maxrss only shows jobrun", 3, 12, 12, 3},
		{"command used more than jobrun", 3, 40, 12, 40},
		{"no samples", 0, 12, 12, 12},
		{"own peak unknown", 3, 12, 0, 12},
	} {
		if got := peakRSS(tc.sampled, tc.maxrss, tc.ownPeak); got != tc.want {
			t.Errorf("%s: peak = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestSampling(t *testing.T) {
	s := newSampler(os.Getpid(), time.Now().Add(-time.Second))
	defer s.close()
	if s.ticks == nil {
		t.Fatal("no proc sampler")
	}
	s.sample()
	if len(s.usage.Samples) != 1 || s.usage.PeakRssBytes <= 0 {
		t.Fatalf("%+v", s.usage)
	}
	var series sampler
	series.record(1, 2, 100)
	series.record(1, 2, 100)
	series.record(2, 1, 100)
	if len(series.usage.Samples) != 1 {
		t.Fatal("invalid samples appended")
	}
	for i := int64(2); i <= 201; i++ {
		series.record(i, i, 100+i)
	}
	if len(series.usage.Samples) != 200 || series.usage.CpuTimeMs != 201 || series.usage.PeakRssBytes != 301 {
		t.Fatalf("lost totals or exceeded sample limit")
	}
}

func TestShortCommandReportsResources(t *testing.T) {
	events := make(chan apigen.FinishEvent, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e apigen.FinishEvent
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Error(err)
		}
		events <- e
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	cfg := runConfig{invocation: invocation{jobID: "backup", command: []string{"sh", "-c", "exit 7"}}, serverURL: srv.URL, token: "test"}
	code := runMonitored(nil, cfg, nil, io.Discard, io.Discard, defaultEventDelivery())
	if code != 7 || len(events) != 2 {
		t.Fatalf("code=%d events=%d", code, len(events))
	}
	start, finish := <-events, <-events
	u := finish.Resources
	if start.Resources != nil || finish.ExitCode != 7 || u == nil || u.SampleIntervalMs != 5000 || u.Samples == nil || len(u.Samples) != 0 {
		t.Fatalf("unexpected resources: %+v", u)
	}
}
