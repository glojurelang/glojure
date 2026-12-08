//go:build unix

package signal

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/glojurelang/glojure/pkg/javacompat/shutdown"
	"github.com/glojurelang/glojure/pkg/lang"
)

func waitFor(t *testing.T, ch <-chan any, what string) any {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return nil
	}
}

func TestHandleAndRaise(t *testing.T) {
	got := make(chan any, 1)
	usr1 := NewSignal("USR1")
	prev := Handle(usr1, lang.FnFunc(func(args ...any) any {
		got <- args[0].(*Signal).GetName()
		return nil
	}))
	if prev != SigDfl {
		t.Fatalf("first handle returned %v, want SIG_DFL", prev)
	}
	Raise(usr1)
	if name := waitFor(t, got, "USR1 handler"); name != "USR1" {
		t.Fatalf("handler got %v, want USR1", name)
	}

	// Ignore, then raise: the handler must not run.
	if _, isFn := Handle(usr1, SigIgn).(lang.IFn); !isFn {
		t.Fatal("handle did not return the previous function handler")
	}
	Raise(usr1)
	select {
	case v := <-got:
		t.Fatalf("ignored signal reached the handler: %v", v)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestHandlerCarriesThreadBindings(t *testing.T) {
	ns := lang.FindOrCreateNamespace(lang.NewSymbol("glojure.signal-test"))
	vr := lang.InternVarReplaceRoot(ns, lang.NewSymbol("*which*"), "root").SetDynamic()
	got := make(chan any, 1)
	usr2 := NewSignal("USR2")

	lang.PushThreadBindings(lang.NewMap(vr, "bound"))
	Handle(usr2, lang.FnFunc(func(args ...any) any {
		got <- vr.Deref()
		return nil
	}))
	lang.PopThreadBindings()

	Raise(usr2)
	if v := waitFor(t, got, "USR2 handler"); v != "bound" {
		t.Fatalf("handler saw %v, want the installer's binding", v)
	}
	Handle(usr2, SigIgn)
}

func TestPanicInHandlerIsContained(t *testing.T) {
	got := make(chan any, 1)
	alrm := NewSignal("ALRM")
	Handle(alrm, lang.FnFunc(func(args ...any) any {
		got <- "ran"
		panic("boom")
	}))
	Raise(alrm)
	waitFor(t, got, "ALRM handler")
	Raise(alrm)
	waitFor(t, got, "ALRM handler after a panic")
	Handle(alrm, SigIgn)
}

func TestInterruptFlow(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
	cmd.Env = append(os.Environ(), "SIGNAL_HELPER=1")
	out, err := cmd.Output()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	want := "handled INT\nhook\n"
	if string(out) != want || code != 130 {
		t.Fatalf("output %q status %d, want %q status 130", out, code, want)
	}
}

// TestHelperProcess: a custom INT handler keeps the process alive, then
// SIG_DFL hands INT back to the shutdown terminator, which runs the hooks
// and exits 130.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("SIGNAL_HELPER") == "" {
		return
	}
	shutdown.GetRuntime().AddShutdownHook(lang.FnFunc(func(args ...any) any {
		os.Stdout.WriteString("hook\n")
		return nil
	}))
	handled := make(chan struct{}, 1)
	in := NewSignal("INT")
	Handle(in, lang.FnFunc(func(args ...any) any {
		os.Stdout.WriteString("handled " + args[0].(*Signal).GetName() + "\n")
		handled <- struct{}{}
		return nil
	}))
	syscall.Kill(syscall.Getpid(), syscall.SIGINT)
	<-handled
	Handle(in, SigDfl)
	syscall.Kill(syscall.Getpid(), syscall.SIGINT)
	time.Sleep(5 * time.Second)
	os.Stdout.WriteString("still alive\n")
	os.Exit(99)
}
