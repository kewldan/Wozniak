//go:build !linux

package main

import "github.com/kewldan/Wozniak/internal/hostmetrics"

func collectHostMetrics(_ []string, uptime float64, _ func(string, error)) []hostmetrics.Sample {
	return []hostmetrics.Sample{{Metric: hostmetrics.Uptime, Value: uptime}}
}
