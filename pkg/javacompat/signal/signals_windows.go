//go:build windows

package signal

import (
	"errors"
	"os"
	"syscall"
)

type signalEntry struct {
	number int
	sig    os.Signal
}

func posix(sig syscall.Signal) signalEntry { return signalEntry{int(sig), sig} }

// signals are the names new Signal accepts, with their POSIX numbers. Only
// INT and TERM are ever delivered on Windows; USR1 and USR2 have no
// syscall constant there, so they get private numbers that never fire.
var signals = map[string]signalEntry{
	"HUP":  posix(syscall.SIGHUP),
	"INT":  {int(syscall.SIGINT), os.Interrupt},
	"QUIT": posix(syscall.SIGQUIT),
	"ALRM": posix(syscall.SIGALRM),
	"TERM": posix(syscall.SIGTERM),
	"USR1": {10, syscall.Signal(10)},
	"USR2": {12, syscall.Signal(12)},
}

func raise(sig *Signal) error {
	return errors.New("not supported on Windows")
}
