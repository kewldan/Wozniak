//go:build !linux

package main

import (
	"os"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
)

// A nil channel disables the sampling case in select.
type sampler struct{ ticks <-chan time.Time }

func newSampler(int, time.Time) sampler                       { return sampler{} }
func (sampler) sample()                                       {}
func (sampler) close()                                        {}
func (sampler) finish(*os.ProcessState) *apigen.ResourceUsage { return nil }
