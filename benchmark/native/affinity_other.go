//go:build !linux

package main

import "errors"

// setAffinity is only available on Linux.
func setAffinity(cpus []int) error {
	return errors.New("pinning to CPUs needs Linux (use cpus: all)")
}
