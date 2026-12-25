package store

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestEventPayloadDropsSamplesOnly(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"samples", `{"run_id":"a","resources":{"cpu_time_ms":9007199254740993,"samples":[{"offset_ms":1}]}}`,
			`{"run_id":"a","resources":{"cpu_time_ms":9007199254740993}}`},
		{"any case", `{"Resources":{"SAMPLES":[1],"peak_rss_bytes":2}}`, `{"Resources":{"peak_rss_bytes":2}}`},
		{"no resources", `{"type":"start","samples":[1]}`, `{"type":"start","samples":[1]}`},
		{"unexpected type", `{"resources":[1]}`, `{"resources":[1]}`},
		{"not an object", `[]`, `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got, want any
			if err := json.Unmarshal(eventPayload([]byte(tc.in)), &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("eventPayload() = %v, want %v", got, want)
			}
		})
	}
}

func TestSampleTimesDoNotOverflow(t *testing.T) {
	received := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	huge := int64(math.MaxInt64)
	samples := []ResourceSample{{OffsetMs: 1000, CPUTimeMs: 1}, {OffsetMs: huge, CPUTimeMs: huge}}

	started := samplesFor(Run{StartReceivedAt: &received}, &ResourceUsage{Samples: samples})
	if !started[0].At.Equal(received.Add(time.Second)) || !started[1].At.Equal(received.Add(maxReportedSpan)) {
		t.Errorf("sample times = %s, %s", started[0].At, started[1].At)
	}
	if origin := sampleOrigin(Run{FinishReceivedAt: &received, ReportedDurationMs: &huge}); !origin.Equal(received.Add(-maxReportedSpan)) {
		t.Errorf("origin = %s, want it capped before the finish", origin)
	}
}

func TestPoolConfig(t *testing.T) {
	cfg, err := PoolConfig("postgres://u@localhost/db")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxConns != maxConns || cfg.ConnConfig.ConnectTimeout != connectTimeout ||
		cfg.ConnConfig.RuntimeParams["statement_timeout"] != statementTimeout {
		t.Errorf("defaults = %d, %s, %v", cfg.MaxConns, cfg.ConnConfig.ConnectTimeout, cfg.ConnConfig.RuntimeParams)
	}
	cfg, err = PoolConfig("postgres://u@localhost/db?pool_max_conns=3&connect_timeout=2&statement_timeout=1500")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxConns != 3 || cfg.ConnConfig.ConnectTimeout != 2*time.Second || cfg.ConnConfig.RuntimeParams["statement_timeout"] != "1500" {
		t.Errorf("from the URL = %d, %s, %v", cfg.MaxConns, cfg.ConnConfig.ConnectTimeout, cfg.ConnConfig.RuntimeParams)
	}
}
