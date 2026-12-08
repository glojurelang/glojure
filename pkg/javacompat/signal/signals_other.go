//go:build !unix && !windows

package signal

import (
	"errors"
	"os"
)

type signalEntry struct {
	number int
	sig    os.Signal
}

// Platforms without POSIX signals (js, wasip1) accept the common names so
// portable code loads, but nothing is ever delivered.
var signals = map[string]signalEntry{
	"HUP":  {1, os.Interrupt},
	"INT":  {2, os.Interrupt},
	"QUIT": {3, os.Interrupt},
	"ALRM": {14, os.Interrupt},
	"TERM": {15, os.Interrupt},
	"USR1": {10, os.Interrupt},
	"USR2": {12, os.Interrupt},
}

func raise(sig *Signal) error {
	return errors.New("not supported on this platform")
}
