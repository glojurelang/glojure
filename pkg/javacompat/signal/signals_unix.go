//go:build unix

package signal

import (
	"os"
	"syscall"
)

type signalEntry struct {
	number int
	sig    os.Signal
}

func posix(sig syscall.Signal) signalEntry { return signalEntry{int(sig), sig} }

// signals are the names new Signal accepts. The numbers are the platform's.
var signals = map[string]signalEntry{
	"HUP":  posix(syscall.SIGHUP),
	"INT":  posix(syscall.SIGINT),
	"QUIT": posix(syscall.SIGQUIT),
	"ALRM": posix(syscall.SIGALRM),
	"TERM": posix(syscall.SIGTERM),
	"USR1": posix(syscall.SIGUSR1),
	"USR2": posix(syscall.SIGUSR2),
}

func raise(sig *Signal) error {
	return syscall.Kill(syscall.Getpid(), sig.sig.(syscall.Signal))
}
