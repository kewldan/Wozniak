package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/kewldan/Wozniak/internal/hostmetrics"
)

func TestParseLinuxHostMetrics(t *testing.T) {
	for _, tc := range []struct {
		file  string
		parse func(string) []hostmetrics.Sample
		want  []hostmetrics.Sample
	}{
		{"loadavg", parseLoadAverage, []hostmetrics.Sample{
			{Metric: hostmetrics.Load1, Value: 0.42}, {Metric: hostmetrics.Load5, Value: 0.30}, {Metric: hostmetrics.Load15, Value: 0.18},
		}},
		{"meminfo", parseMemoryInfo, []hostmetrics.Sample{
			{Metric: hostmetrics.MemoryTotal, Value: 16384256 * 1024}, {Metric: hostmetrics.MemoryAvailable, Value: 9216000 * 1024},
		}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if got := tc.parse(string(data)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("metrics = %+v; want %+v", got, tc.want)
			}
		})
	}
}
