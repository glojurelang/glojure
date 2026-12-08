package thread

import (
	"testing"

	"github.com/glojurelang/glojure/pkg/lang"
	"github.com/glojurelang/glojure/pkg/pkgmap"
)

func TestCurrentThreadCompatibility(t *testing.T) {
	method, ok := pkgmap.Get("Thread.currentThread")
	if !ok {
		t.Fatal("Thread.currentThread is not registered")
	}
	current := lang.Apply0(method.(lang.IFn)).(*Thread)
	if got := len(current.GetStackTrace()); got != 0 {
		t.Fatalf("stack trace length = %d, want 0", got)
	}
}

func TestThreadConstructorAndRun(t *testing.T) {
	class, ok := pkgmap.Get("java.lang.Thread")
	if !ok {
		t.Fatal("java.lang.Thread is not a host class")
	}
	ran := false
	thread := lang.NewHostInstance(class, lang.FnFunc(func(args ...any) any {
		ran = true
		return nil
	}), "worker").(*Thread)
	if thread.GetName() != "worker" {
		t.Fatalf("GetName = %q, want worker", thread.GetName())
	}
	thread.Run()
	if !ran {
		t.Fatal("Run did not call the runnable")
	}
}
