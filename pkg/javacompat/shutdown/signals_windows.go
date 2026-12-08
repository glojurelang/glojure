//go:build windows

package shutdown

import (
	"os"
	"syscall"
)

// Windows delivers os.Interrupt for Ctrl-C and Ctrl-Break and SIGTERM when
// the console closes; there is no SIGHUP.
var terminationSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

func signalNumber(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return int(s)
	}
	return 2
}
