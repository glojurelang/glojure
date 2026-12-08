//go:build unix

package shutdown

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/glojurelang/glojure/pkg/lang"
)

func TestInterruptRunsHooksAndExits130(t *testing.T) {
	out, code := helper(t, "sigint")
	if out != "hook\n" || code != 130 {
		t.Fatalf("SIGINT: output %q status %d, want %q status 130", out, code, "hook\n")
	}
}

func TestTermRunsHooksAndExits143(t *testing.T) {
	out, code := helper(t, "sigterm")
	if out != "hook\n" || code != 143 {
		t.Fatalf("SIGTERM: output %q status %d, want %q status 143", out, code, "hook\n")
	}
}

func TestExitStatus(t *testing.T) {
	if got := ExitStatus(syscall.SIGHUP); got != 129 {
		t.Fatalf("ExitStatus(SIGHUP) = %d, want 129", got)
	}
	if !IsTerminationSignal(syscall.SIGTERM) || IsTerminationSignal(syscall.SIGUSR1) {
		t.Fatal("IsTerminationSignal is wrong")
	}
}

func helperScenario(scenario string, rt *Runtime) {
	var sig syscall.Signal
	switch scenario {
	case "sigint":
		sig = syscall.SIGINT
	case "sigterm":
		sig = syscall.SIGTERM
	default:
		return
	}
	rt.AddShutdownHook(lang.FnFunc(func(args ...any) any {
		os.Stdout.WriteString("hook\n")
		return nil
	}))
	syscall.Kill(syscall.Getpid(), sig)
	time.Sleep(5 * time.Second)
}
