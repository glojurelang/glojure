// Package shutdown exposes the java.lang.Runtime shutdown sequence for
// code running on glojure: (Runtime/getRuntime), .addShutdownHook,
// .removeShutdownHook, .exit, .halt and .availableProcessors.
//
// A hook is a Clojure IFn or a value with a Run method (the java.lang.Thread
// shim). RunHooks runs the registered hooks once, most recently added first,
// each guarded by a recover that reports a panic on stderr the way the JVM
// reports an uncaught exception in a hook thread. System/exit and Runtime.exit
// call RunHooks before terminating; a host that ends by returning from main
// defers it.
//
// The JVM also runs the hooks when the process receives SIGINT, SIGTERM or
// SIGHUP and then exits with 128 plus the signal number. The equivalent
// handler is installed when the first hook is added, so a program without
// hooks keeps the Go runtime's default signal behavior (the glojure REPL
// relies on that for its own Ctrl-C handling). The sun.misc.Signal bridge
// takes over a termination signal while a custom handler is installed and
// hands it back on SIG_DFL (see SetSignalOverride and RestoreTermination).
package shutdown

import (
	"fmt"
	"os"
	"os/signal"
	"reflect"
	"runtime"
	"sync"

	"github.com/glojurelang/glojure/internal/goid"
	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/pkgmap"
)

const pkg = "github.com/glojurelang/glojure/pkg/javacompat/shutdown"

// Runtime is the hosted java.lang.Runtime. The JVM has one instance, so
// does this bridge.
type Runtime struct{}

var runtimeInstance = &Runtime{}

// GetRuntime mirrors java.lang.Runtime.getRuntime.
func GetRuntime() *Runtime { return runtimeInstance }

// runnable is what the java.lang.Thread shim offers to a hook runner.
type runnable interface{ Run() }

const (
	idle = iota
	running
	finished
)

var (
	mu        sync.Mutex
	hooks     []any
	state     = idle
	runnerGID int64
	done      = make(chan struct{})
)

// AddShutdownHook mirrors Runtime.addShutdownHook. It panics once the hooks
// have started running, as the JVM throws IllegalStateException.
func (r *Runtime) AddShutdownHook(hook any) {
	if hook == nil {
		panic(lang.NewIllegalArgumentError("shutdown hook must not be nil"))
	}
	mu.Lock()
	defer mu.Unlock()
	if state != idle {
		panic(lang.NewIllegalStateError("Shutdown in progress"))
	}
	for _, h := range hooks {
		if sameHook(h, hook) {
			panic(lang.NewIllegalArgumentError("Hook previously registered"))
		}
	}
	hooks = append(hooks, hook)
	ensureTerminator()
}

// RemoveShutdownHook mirrors Runtime.removeShutdownHook and reports whether
// the hook was registered.
func (r *Runtime) RemoveShutdownHook(hook any) bool {
	mu.Lock()
	defer mu.Unlock()
	if state != idle {
		panic(lang.NewIllegalStateError("Shutdown in progress"))
	}
	for i, h := range hooks {
		if sameHook(h, hook) {
			hooks = append(hooks[:i], hooks[i+1:]...)
			return true
		}
	}
	return false
}

// Exit mirrors Runtime.exit: run the hooks, then terminate.
func (r *Runtime) Exit(code any) { Exit(toInt(code)) }

// Halt mirrors Runtime.halt: terminate without running the hooks.
func (r *Runtime) Halt(code any) { os.Exit(toInt(code)) }

// AvailableProcessors mirrors Runtime.availableProcessors.
func (r *Runtime) AvailableProcessors() int64 { return int64(runtime.NumCPU()) }

// Exit runs the shutdown hooks and terminates the process with code.
func Exit(code int) {
	RunHooks()
	os.Exit(code)
}

// RunHooks runs the shutdown hooks once. A second caller blocks until the
// hooks have finished, as Runtime.exit does on the JVM, except when the
// caller is a hook itself: the JVM blocks that thread forever, which would
// hang a Go program, so the call returns and the caller's exit proceeds
// without the remaining hooks.
func RunHooks() {
	mu.Lock()
	switch state {
	case finished:
		mu.Unlock()
		return
	case running:
		reentered := runnerGID == goid.Get()
		mu.Unlock()
		if !reentered {
			<-done
		}
		return
	}
	state = running
	runnerGID = goid.Get()
	list := hooks
	hooks = nil
	mu.Unlock()

	for i := len(list) - 1; i >= 0; i-- {
		runHook(list[i])
	}

	mu.Lock()
	state = finished
	mu.Unlock()
	close(done)
}

func runHook(hook any) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "Exception in shutdown hook: %v\n", r)
		}
	}()
	if r, ok := hook.(runnable); ok {
		r.Run()
		return
	}
	lang.Apply(hook, nil)
}

// sameHook compares hooks by identity, tolerating function values, which
// Go cannot compare with ==.
func sameHook(a, b any) bool {
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb {
		return false
	}
	if ta.Comparable() {
		return a == b
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	return va.Kind() == reflect.Func && va.Pointer() == vb.Pointer()
}

// Termination signals.
//
// The JVM installs handlers for INT, TERM and HUP that run the shutdown
// hooks and exit. terminatorCh receives those signals once a hook exists,
// unless the sun.misc.Signal bridge has taken a signal over.

var (
	terminatorOnce sync.Once
	terminatorCh   = make(chan os.Signal, 1)
	overrideMu     sync.Mutex
	overridden     = map[os.Signal]bool{}
)

// InstallTerminator installs the JVM termination handling now, so INT,
// TERM and HUP run the hooks and exit with 128 plus the signal number even
// before any hook is added. A hosted program calls it at start; glj itself
// leaves the Go defaults in place until a hook exists.
func InstallTerminator() { ensureTerminator() }

func ensureTerminator() {
	terminatorOnce.Do(func() {
		signal.Notify(terminatorCh, terminationSignals...)
		go terminate()
	})
}

func terminate() {
	for sig := range terminatorCh {
		overrideMu.Lock()
		skip := overridden[sig]
		overrideMu.Unlock()
		if skip {
			continue
		}
		Exit(ExitStatus(sig))
	}
}

// SetSignalOverride tells the terminator to leave sig alone (on) or to
// handle it again (off). The sun.misc.Signal bridge sets it while a custom
// handler is installed for a termination signal.
func SetSignalOverride(sig os.Signal, on bool) {
	overrideMu.Lock()
	overridden[sig] = on
	overrideMu.Unlock()
}

// RestoreTermination gives sig the JVM default action again: run the hooks
// and exit. It re-registers the terminator's channel, which also undoes an
// earlier signal.Ignore of sig.
func RestoreTermination(sig os.Signal) {
	ensureTerminator()
	SetSignalOverride(sig, false)
	signal.Notify(terminatorCh, sig)
}

// IsTerminationSignal reports whether the JVM runs the shutdown hooks for
// sig before exiting.
func IsTerminationSignal(sig os.Signal) bool {
	for _, s := range terminationSignals {
		if s == sig {
			return true
		}
	}
	return false
}

// ExitStatus is the status a process killed by sig reports to the shell:
// 128 plus the signal number.
func ExitStatus(sig os.Signal) int {
	return 128 + signalNumber(sig)
}

func toInt(x any) int {
	switch v := x.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case int32:
		return int(v)
	case int16:
		return int(v)
	case int8:
		return int(v)
	case uint:
		return int(v)
	case uint32:
		return int(v)
	case uint16:
		return int(v)
	case uint8:
		return int(v)
	case float64:
		return int(v)
	case float32:
		return int(v)
	}
	panic(fmt.Sprintf("cannot coerce %T to int", x))
}

func register(jvmName, goName string, v any) {
	pkgmap.Set(pkg+"."+goName, v)
	pkgmap.Set("Runtime."+jvmName, v)
}

func init() {
	pkgmap.SetHostClassPackage("Runtime", "java.lang")
	pkgmap.SetHostClass("Runtime",
		lang.NewClass(reflect.TypeOf((*Runtime)(nil)), "java.lang.Runtime"))
	register("getRuntime", "GetRuntime", lang.FnFunc(func(args ...any) any {
		if len(args) != 0 {
			panic(fmt.Sprintf("Runtime/getRuntime: wrong number of args (%d)", len(args)))
		}
		return GetRuntime()
	}))
}
