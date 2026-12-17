package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var hostNamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

type HostSpec struct {
	Name    string
	Address string
}

type hostEntry struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
}

func LoadHostsFile(path string) ([]HostSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read jobs file: %w", err)
	}

	specs, err := ParseHosts(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return specs, nil
}

func ParseHosts(data []byte) ([]HostSpec, error) {
	file, err := decodeFile(data)
	if err != nil {
		return nil, err
	}

	specs := make([]HostSpec, 0, len(file.Hosts))
	seen := make(map[string]struct{}, len(file.Hosts))

	for index, entry := range file.Hosts {
		spec, err := entry.spec()
		if err != nil {
			return nil, fmt.Errorf("hosts[%d]: %w", index, err)
		}
		if _, duplicate := seen[spec.Name]; duplicate {
			return nil, fmt.Errorf("hosts[%d]: duplicate name %q", index, spec.Name)
		}
		seen[spec.Name] = struct{}{}
		specs = append(specs, spec)
	}

	return specs, nil
}

func (e hostEntry) spec() (HostSpec, error) {
	name := strings.TrimSpace(e.Name)
	if name == "" {
		return HostSpec{}, errors.New("name is required")
	}
	if !hostNamePattern.MatchString(name) {
		return HostSpec{}, fmt.Errorf("name %q must be a hostname", name)
	}

	address := strings.TrimSpace(e.Address)
	if address == "" {
		return HostSpec{}, errors.New("address is required")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return HostSpec{}, fmt.Errorf("address %q must be host:port, for example %q", address, "vm-01.internal:9105")
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return HostSpec{}, fmt.Errorf("address %q must use a port between 1 and 65535", address)
	}

	return HostSpec{Name: name, Address: address}, nil
}
