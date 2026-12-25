package config

import "regexp"

var (
	jobIDPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	hostNamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
)

func ValidJobID(id string) bool { return jobIDPattern.MatchString(id) }

func ValidHostName(name string) bool { return hostNamePattern.MatchString(name) }
