package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseHosts(t *testing.T) {
	data := []byte(`
jobs:
  - {id: backup, start_interval: 1h, max_duration: 5m}
hosts:
  - name: m3105
    address: host.docker.internal:9105
  - name: vm-02.internal
    address: " 10.0.0.12:9200 "
`)

	got, err := ParseHosts(data)
	if err != nil {
		t.Fatalf("ParseHosts() error = %v", err)
	}
	want := []HostSpec{
		{Name: "m3105", Address: "host.docker.internal:9105"},
		{Name: "vm-02.internal", Address: "10.0.0.12:9200"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseHosts() = %+v, want %+v", got, want)
	}

	if _, err := ParseJobs(data); err != nil {
		t.Fatalf("ParseJobs() error = %v with a hosts section", err)
	}
}

func TestParseHostsOptional(t *testing.T) {
	got, err := ParseHosts([]byte("jobs:\n  - {id: backup, start_interval: 1h, max_duration: 5m}\n"))
	if err != nil || len(got) != 0 {
		t.Fatalf("ParseHosts() = %+v, %v; want no hosts", got, err)
	}
}

func TestParseHostsErrors(t *testing.T) {
	for _, tt := range []struct {
		name, hosts, want string
	}{
		{"missing name", "- {address: 'a:1'}", "name is required"},
		{"bad name", "- {name: 'vm 01', address: 'a:1'}", "must be a hostname"},
		{"name with trailing dot", "- {name: 'vm-01.', address: 'a:1'}", "must be a hostname"},
		{"missing address", "- {name: vm-01}", "address is required"},
		{"address without port", "- {name: vm-01, address: vm-01}", "host:port"},
		{"address without host", "- {name: vm-01, address: ':9105'}", "host:port"},
		{"port out of range", "- {name: vm-01, address: 'vm-01:0'}", "port between"},
		{"duplicate", "- {name: vm-01, address: 'a:1'}\n  - {name: vm-01, address: 'b:1'}", "duplicate name"},
		{"unknown field", "- {name: vm-01, address: 'a:1', port: 1}", "port"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseHosts([]byte("hosts:\n  " + tt.hosts + "\n"))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ParseHosts() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestLoadHostsFileExample(t *testing.T) {
	path := filepath.Join("..", "..", "config", "jobs.example.yaml")

	if _, err := LoadHostsFile(path); err != nil {
		t.Fatalf("LoadHostsFile(%q) error = %v", path, err)
	}
}
