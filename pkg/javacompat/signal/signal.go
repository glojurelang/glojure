// Package signal exposes sun.misc.Signal and sun.misc.SignalHandler for code
// running on glojure:
//
//	(sun.misc.Signal. "INT")            ; .getName, .getNumber
//	(sun.misc.Signal/handle sig f)      ; f, SignalHandler/SIG_DFL or SIG_IGN
//	(sun.misc.Signal/raise sig)
//
// A handler is a Clojure IFn (or any Go function) called with the Signal on
// its own goroutine, carrying the dynamic bindings of the goroutine that
// installed it. A panic in a handler is reported on stderr and the program
// goes on, as the JVM does for an exception in a handler thread. SIG_IGN
// discards the signal. SIG_DFL restores the default action: for INT, TERM
// and HUP the shutdown hooks run and the process exits with 128 plus the
// signal number (see package shutdown); any other signal terminates the
// process without hooks, as the POSIX default does.
//
// Windows delivers only INT (Ctrl-C) and TERM (console close); the other
// names register without error and never fire, and raise is unsupported.
package signal

import (
	"fmt"
	"os"
	ossignal "os/signal"
	"reflect"
	"strings"
	"sync"

	"github.com/glojurelang/glojure/pkg/javacompat/shutdown"
	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/pkgmap"
)

const pkg = "github.com/glojurelang/glojure/pkg/javacompat/signal"

// Signal is the hosted sun.misc.Signal.
type Signal struct {
	name   string
	number int
	sig    os.Signal
}

// Handler is the hosted sun.misc.SignalHandler. Only the two JVM constants
// have this type; a user handler is a function.
type Handler struct{ name string }

var (
	// SigDfl is SignalHandler/SIG_DFL.
	SigDfl = &Handler{"SIG_DFL"}
	// SigIgn is SignalHandler/SIG_IGN.
	SigIgn = &Handler{"SIG_IGN"}
)

func (h *Handler) String() string { return "SignalHandler." + h.name }

// NewSignal mirrors new sun.misc.Signal(name). The name is the POSIX name
// without the SIG prefix ("INT"); an unknown name panics as the JVM throws
// IllegalArgumentException.
func NewSignal(name any) *Signal {
	var s string
	if named, ok := name.(interface{ Name() string }); ok {
		s = named.Name()
	} else {
		s = lang.ToString(name)
	}
	n := strings.TrimPrefix(strings.ToUpper(s), "SIG")
	entry, ok := signals[n]
	if !ok {
		panic(lang.NewIllegalArgumentError("Unknown signal: " + s))
	}
	return &Signal{name: n, number: entry.number, sig: entry.sig}
}

// GetName mirrors Signal.getName.
func (s *Signal) GetName() string { return s.name }

// GetNumber mirrors Signal.getNumber.
func (s *Signal) GetNumber() int64 { return int64(s.number) }

func (s *Signal) String() string { return "SIG" + s.name }

// Equals mirrors Signal.equals: two Signal values for the same number.
func (s *Signal) Equals(other any) bool {
	o, ok := other.(*Signal)
	return ok && o.number == s.number
}

// entry is the live state of one signal number: its delivery channel and
// the current handler.
type entry struct {
	ch       chan os.Signal
	handler  any
	bindings lang.IPersistentMap
}

var (
	mu      sync.Mutex
	entries = map[int]*entry{}
)

// Handle mirrors Signal.handle and returns the previous handler.
func Handle(sig *Signal, handler any) any {
	if handler == nil {
		panic(lang.NewIllegalArgumentError("Signal/handle: handler must not be nil"))
	}
	mu.Lock()
	defer mu.Unlock()

	var prev any = SigDfl
	e := entries[sig.number]
	if e != nil {
		prev = e.handler
	}

	switch handler {
	case SigIgn:
		ossignal.Ignore(sig.sig)
		if e != nil {
			e.handler = SigIgn
		}
		shutdown.SetSignalOverride(sig.sig, true)
	case SigDfl:
		if shutdown.IsTerminationSignal(sig.sig) {
			if e != nil {
				ossignal.Stop(e.ch)
				delete(entries, sig.number)
			}
			shutdown.RestoreTermination(sig.sig)
		} else {
			e = ensureEntry(e, sig)
			e.handler = SigDfl
			e.bindings = nil
		}
	default:
		e = ensureEntry(e, sig)
		e.handler = handler
		e.bindings = lang.GetThreadBindings()
		shutdown.SetSignalOverride(sig.sig, true)
	}
	return prev
}

// ensureEntry returns the entry for sig, starting its delivery goroutine
// when needed. Notify also undoes an earlier Ignore. Called with mu held.
func ensureEntry(e *entry, sig *Signal) *entry {
	if e == nil {
		e = &entry{ch: make(chan os.Signal, 1)}
		entries[sig.number] = e
		go deliver(sig, e)
	}
	ossignal.Notify(e.ch, sig.sig)
	return e
}

func deliver(sig *Signal, e *entry) {
	for range e.ch {
		mu.Lock()
		handler, bindings := e.handler, e.bindings
		mu.Unlock()
		switch handler {
		case SigIgn:
		case SigDfl:
			os.Exit(shutdown.ExitStatus(sig.sig))
		default:
			go invoke(sig, handler, bindings)
		}
	}
}

func invoke(sig *Signal, handler any, bindings lang.IPersistentMap) {
	if bindings != nil {
		lang.PushThreadBindings(bindings)
		defer lang.PopThreadBindings()
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "Exception in signal handler for SIG%s: %v\n", sig.name, r)
		}
	}()
	lang.Apply(handler, []any{sig})
}

// Raise mirrors Signal.raise: send the signal to the current process.
func Raise(sig *Signal) {
	if err := raise(sig); err != nil {
		panic(lang.NewUnsupportedOperationError("Signal/raise: " + err.Error()))
	}
}

func asSignal(x any) *Signal {
	s, ok := x.(*Signal)
	if !ok {
		panic(lang.NewIllegalArgumentError(fmt.Sprintf("expected a sun.misc.Signal, got %T", x)))
	}
	return s
}

func registerStatic(class, jvmName, goName string, v any) {
	pkgmap.Set(pkg+"."+goName, v)
	pkgmap.Set(class+"."+jvmName, v)
}

func init() {
	pkgmap.SetHostClassPackage("Signal", "sun.misc")
	pkgmap.SetHostClass("Signal",
		lang.NewClass(reflect.TypeOf((*Signal)(nil)), "sun.misc.Signal"))
	lang.RegisterHostConstructor("sun.misc.Signal",
		lang.FnFunc(func(args ...any) any {
			if len(args) != 1 {
				panic(fmt.Sprintf("Signal.: wrong number of args (%d)", len(args)))
			}
			return NewSignal(args[0])
		}))
	registerStatic("Signal", "handle", "Handle", lang.FnFunc(func(args ...any) any {
		if len(args) != 2 {
			panic(fmt.Sprintf("Signal/handle: wrong number of args (%d)", len(args)))
		}
		return Handle(asSignal(args[0]), args[1])
	}))
	registerStatic("Signal", "raise", "Raise", lang.FnFunc(func(args ...any) any {
		if len(args) != 1 {
			panic(fmt.Sprintf("Signal/raise: wrong number of args (%d)", len(args)))
		}
		Raise(asSignal(args[0]))
		return nil
	}))

	pkgmap.SetHostClassPackage("SignalHandler", "sun.misc")
	pkgmap.SetHostClass("SignalHandler",
		lang.NewClass(reflect.TypeOf((*Handler)(nil)), "sun.misc.SignalHandler"))
	registerStatic("SignalHandler", "SIG_DFL", "SigDfl", SigDfl)
	registerStatic("SignalHandler", "SIG_IGN", "SigIgn", SigIgn)
}
