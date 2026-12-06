package main

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

// setAffinity restricts every thread of this process to the given CPUs.
// The processes it starts afterwards inherit that, so the measured runs
// are pinned without a wrapper in the timed path.
func setAffinity(cpus []int) error {
	var mask [maxCPUs / 64]uint64
	for _, n := range cpus {
		mask[n/64] |= 1 << (n % 64)
	}
	// A thread that starts while the others are being pinned is caught
	// by the second pass, or inherits from a thread that was pinned.
	for pass := 0; pass < 2; pass++ {
		tasks, err := os.ReadDir("/proc/self/task")
		if err != nil {
			return err
		}
		for _, task := range tasks {
			tid, err := strconv.Atoi(task.Name())
			if err != nil {
				continue
			}
			_, _, errno := syscall.RawSyscall(syscall.SYS_SCHED_SETAFFINITY,
				uintptr(tid), unsafe.Sizeof(mask),
				uintptr(unsafe.Pointer(&mask)))
			// A thread may have ended since the directory was read.
			if errno != 0 && errno != syscall.ESRCH {
				return fmt.Errorf("pinning to CPUs %s: %w",
					formatCPUs(cpus), errno)
			}
		}
	}
	return nil
}
