package hostmetrics

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestPrometheusTextRoundTrip(t *testing.T) {
	want := []Sample{
		{Metric: Uptime, Value: 12},
		{Metric: Load1, Value: 0.3},
		{Metric: DiskAvailable, Mount: "/mnt/a \"b\\c", Value: 1024},
	}
	var text bytes.Buffer
	Write(&text, want)
	got, err := Parse(&text)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("parsed %+v, %v; want %+v", got, err, want)
	}
}

func TestRejectInvalidGaugeValues(t *testing.T) {
	for _, value := range []string{"NaN", "-1", "+Inf"} {
		if _, err := Parse(strings.NewReader("# TYPE wozniak_host_load1 gauge\nwozniak_host_load1 " + value + "\n")); err == nil {
			t.Errorf("accepted %s", value)
		}
	}
}
