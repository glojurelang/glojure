// Package thread exposes JVM-faithful java.lang.Thread equivalents for code
// running on glojure. The static methods whose semantics map cleanly onto
// Go's runtime are registered here, plus the (Thread. runnable) constructor
// and .run, which the java.lang.Runtime shutdown hooks need. Instance methods
// that need a goroutine identity (start, join, interrupt, ...) are out of
// scope for now.
package thread

import (
	"fmt"
	"reflect"

	jthread "github.com/gloathub/gojava/thread"
	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/pkgmap"
)

const pkg = "github.com/glojurelang/glojure/pkg/javacompat/thread"

// Thread is a lightweight hosted representation of a thread: the current
// goroutine for Thread/currentThread, or a runnable for (Thread. f). Go does
// not expose a stable goroutine identity or JVM-shaped frames, but a concrete
// value with an empty stack preserves portable feature-detection and non-REPL
// control flow.
type Thread struct {
	runnable any
	name     string
}

func CurrentThread() any { return &Thread{name: "main"} }

// NewThread mirrors the (Runnable) and (Runnable, String) constructors. The
// runnable is a Clojure IFn or a Go function of no arguments.
func NewThread(args ...any) *Thread {
	switch len(args) {
	case 1:
		return &Thread{runnable: args[0]}
	case 2:
		return &Thread{runnable: args[0], name: fmt.Sprint(args[1])}
	}
	panic(fmt.Sprintf("Thread.: wrong number of args (%d)", len(args)))
}

// Run mirrors Thread.run: call the runnable on the current goroutine.
func (thread *Thread) Run() {
	if thread.runnable != nil {
		lang.Apply(thread.runnable, nil)
	}
}

// GetName mirrors Thread.getName.
func (thread *Thread) GetName() string { return thread.name }

func (thread *Thread) GetStackTrace() []any { return []any{} }

// Sleep mirrors java.lang.Thread.sleep. Accepts (millis) or (millis, nanos);
// both arguments are coerced from any int-like value glojure may pass.
func Sleep(args ...any) any {
	switch len(args) {
	case 1:
		jthread.Sleep(toInt64(args[0]))
	case 2:
		jthread.Sleep(toInt64(args[0]), toInt64(args[1]))
	default:
		panic("Thread/sleep takes 1 or 2 arguments")
	}
	return nil
}

func register(jvmName, goName string, v any) {
	pkgmap.Set(pkg+"."+goName, v)
	pkgmap.Set("Thread."+jvmName, v)
	pkgmap.SetHostClassPackage("Thread", "java.lang")
	pkgmap.SetHostClass("Thread", lang.NewClass(reflect.TypeOf(Thread{}), "java.lang.Thread"))
}

func init() {
	lang.RegisterHostConstructor("java.lang.Thread",
		lang.FnFunc(func(args ...any) any { return NewThread(args...) }))
	register("sleep", "Sleep", lang.FnFunc(func(args ...any) any { return Sleep(args...) }))
	register("currentThread", "CurrentThread", lang.FnFunc0(CurrentThread))
}

func toInt64(x any) int64 {
	switch v := x.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int16:
		return int64(v)
	case int8:
		return int64(v)
	case uint:
		return int64(v)
	case uint32:
		return int64(v)
	case uint16:
		return int64(v)
	case uint8:
		return int64(v)
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	}
	panic(fmt.Sprintf("cannot coerce %T to int64", x))
}
