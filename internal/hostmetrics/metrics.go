package hostmetrics

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

const (
	Uptime          = "uptime_seconds"
	Load1           = "load1"
	Load5           = "load5"
	Load15          = "load15"
	MemoryTotal     = "memory_total_bytes"
	MemoryAvailable = "memory_available_bytes"
	DiskTotal       = "disk_total_bytes"
	DiskAvailable   = "disk_available_bytes"
	MaxDisks        = 16
)

const prefix = "wozniak_host_"

type Sample struct {
	Metric string
	Mount  string
	Value  float64
}

var names = []string{Uptime, Load1, Load5, Load15, MemoryTotal, MemoryAvailable, DiskTotal, DiskAvailable}

// Write emits the Prometheus 0.0.4 text format. Its caller owns HTTP headers.
func Write(w io.Writer, samples []Sample) {
	escape := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\"", "\\\"")
	for _, name := range names {
		wroteType := false
		for _, sample := range samples {
			if sample.Metric != name {
				continue
			}
			if !wroteType {
				_, _ = fmt.Fprintf(w, "# TYPE %s%s gauge\n", prefix, name)
				wroteType = true
			}
			label := ""
			if sample.Mount != "" {
				label = `{mount="` + escape.Replace(sample.Mount) + `"}`
			}
			_, _ = fmt.Fprintf(w, "%s%s%s %g\n", prefix, name, label, sample.Value)
		}
	}
}

// Parse accepts only the gauges defined by the Wozniak agent.
func Parse(r io.Reader) ([]Sample, error) {
	parser := expfmt.NewTextParser(model.LegacyValidation)
	families, err := parser.TextToMetricFamilies(r)
	if err != nil {
		return nil, err
	}
	var samples []Sample
	for _, name := range names {
		family := families[prefix+name]
		if family == nil {
			continue
		}
		disk := name == DiskAvailable || name == DiskTotal
		limit := 1
		if disk {
			limit = MaxDisks
		}
		if len(family.Metric) > limit {
			return nil, fmt.Errorf("too many samples for %s", name)
		}
		mounts := make([]string, 0, len(family.Metric))
		for _, metric := range family.Metric {
			if metric.Gauge == nil {
				return nil, fmt.Errorf("%s must be a gauge", name)
			}
			value := metric.Gauge.GetValue()
			if value < 0 || math.IsInf(value, 0) || math.IsNaN(value) {
				return nil, fmt.Errorf("invalid value for %s", name)
			}
			mount := ""
			if disk {
				if len(metric.Label) != 1 || metric.Label[0].GetName() != "mount" {
					return nil, fmt.Errorf("invalid mount label for %s", name)
				}
				mount = metric.Label[0].GetValue()
				if !strings.HasPrefix(mount, "/") || len(mount) > 1024 || slices.Contains(mounts, mount) {
					return nil, fmt.Errorf("invalid or duplicate mount for %s", name)
				}
				mounts = append(mounts, mount)
			} else if len(metric.Label) != 0 {
				return nil, fmt.Errorf("unexpected labels for %s", name)
			}
			samples = append(samples, Sample{Metric: name, Mount: mount, Value: value})
		}
	}
	return samples, nil
}
