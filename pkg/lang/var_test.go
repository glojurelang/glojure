package lang

import (
	"sync/atomic"
	"testing"
)

func TestIsMacroFalseForNonMacroVar(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.var"))
	v := InternVarReplaceRoot(ns, NewSymbol("not-a-macro"), "value")
	if v.IsMacro() {
		t.Error("IsMacro() = true for non-macro var")
	}
	// Second call should use cache.
	if v.IsMacro() {
		t.Error("IsMacro() = true on cached call")
	}
}

func TestIsMacroTrueForMacroVar(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.var"))
	v := InternVarReplaceRoot(ns, NewSymbol("is-a-macro"), "value")
	v.SetMacro()
	if !v.IsMacro() {
		t.Error("IsMacro() = false after SetMacro()")
	}
	// Second call should use cache.
	if !v.IsMacro() {
		t.Error("IsMacro() = false on cached call after SetMacro()")
	}
}

func TestIsMacroCacheInvalidatedBySetMeta(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.var"))
	v := InternVarReplaceRoot(ns, NewSymbol("meta-test"), "value")

	// Prime the cache as non-macro.
	if v.IsMacro() {
		t.Fatal("unexpected macro")
	}

	// Set macro via SetMeta — should invalidate cache.
	v.SetMeta(v.Meta().Assoc(KWMacro, true).(IPersistentMap))
	if !v.IsMacro() {
		t.Error("IsMacro() = false after SetMeta with :macro true")
	}
}

func TestIsMacroCacheInvalidatedByAlterMeta(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.var"))
	v := InternVarReplaceRoot(ns, NewSymbol("alter-meta-test"), "value")

	// Prime cache as non-macro.
	if v.IsMacro() {
		t.Fatal("unexpected macro")
	}

	// AlterMeta calls SetMeta, which should invalidate cache.
	assocFn := FnFunc(func(args ...any) any {
		m := args[0].(IPersistentMap)
		return m.Assoc(args[1], args[2])
	})
	v.AlterMeta(assocFn, NewCons(KWMacro, NewCons(true, nil)))
	if !v.IsMacro() {
		t.Error("IsMacro() = false after AlterMeta with :macro true")
	}
}

func TestThreadBindingFrameIsSnapshot(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.binding-frame"))
	v := InternVarReplaceRoot(ns, NewSymbol("*value*"), "root").SetDynamic()
	PushThreadBindings(NewMap(v, "captured"))
	defer PopThreadBindings()

	frame := CloneThreadBindingFrame()
	v.Set("parent")

	result := make(chan any, 1)
	done := make(chan struct{})
	go func() {
		ResetThreadBindingFrame(frame)
		defer PopThreadBindings()
		result <- v.Get()
		v.Set("child")
		close(done)
	}()

	if got := <-result; got != "captured" {
		t.Fatalf("cloned binding = %v, want captured", got)
	}
	if got := v.Get(); got != "parent" {
		t.Fatalf("parent binding changed to %v", got)
	}
	<-done
}

func TestDynamicBindingCountTracksActiveFrames(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.dynamic-binding-count"))
	v := InternVarReplaceRoot(ns, NewSymbol("*value*"), "root").SetDynamic()

	if got := v.dynamicBindings.Load(); got != 0 {
		t.Fatalf("initial active binding count = %d, want 0", got)
	}

	PushThreadBindings(NewMap(v, "outer"))
	if got := v.dynamicBindings.Load(); got != 1 {
		t.Fatalf("outer active binding count = %d, want 1", got)
	}
	PushThreadBindings(NewMap(v, "inner"))
	if got := v.dynamicBindings.Load(); got != 2 {
		t.Fatalf("inner active binding count = %d, want 2", got)
	}

	PopThreadBindings()
	if got := v.dynamicBindings.Load(); got != 1 {
		t.Fatalf("count after inner pop = %d, want 1", got)
	}
	if got := v.Get(); got != "outer" {
		t.Fatalf("value after inner pop = %v, want outer", got)
	}

	PopThreadBindings()
	if got := v.dynamicBindings.Load(); got != 0 {
		t.Fatalf("count after outer pop = %d, want 0", got)
	}
	if got := v.Get(); got != "root" {
		t.Fatalf("value after all pops = %v, want root", got)
	}
}

func TestVarBasisMeta(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.basis-meta"))
	sym := NewSymbol("value")
	v := NewVar(ns, sym)
	check := func(meta IPersistentMap) {
		t.Helper()
		if meta.ValAt(KWNS) != ns {
			t.Fatalf("metadata namespace = %v, want %v", meta.ValAt(KWNS), ns)
		}
		if !Equals(meta.ValAt(KWName), sym) {
			t.Fatalf("metadata name = %v, want %v", meta.ValAt(KWName), sym)
		}
	}
	check(v.Meta())
	if v.Meta().Count() != 2 {
		t.Fatalf("fresh var metadata = %v, want :ns and :name only", v.Meta())
	}

	v.SetMeta(NewMap(KWDoc, "doc"))
	check(v.Meta())
	if v.Meta().ValAt(KWDoc) != "doc" {
		t.Fatalf("metadata doc = %v", v.Meta().ValAt(KWDoc))
	}

	v.AlterMeta(NewFnFunc1(func(meta any) any {
		return Assoc(meta, KWDynamic, true)
	}), nil)
	check(v.Meta())
	if v.Meta().ValAt(KWDynamic) != true {
		t.Fatalf("metadata dynamic = %v", v.Meta().ValAt(KWDynamic))
	}
}

func TestVarLazyMeta(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("test.lazy-meta"))
	v := InternVarReplaceRoot(ns, NewSymbol("value"), nil)
	var calls atomic.Int32
	v.SetMetaLazy(func() IPersistentMap {
		calls.Add(1)
		return NewMap(KWDoc, "lazy")
	})

	if calls.Load() != 0 {
		t.Fatal("metadata factory ran eagerly")
	}
	for range 2 {
		meta := v.Meta()
		if meta.ValAt(KWDoc) != "lazy" {
			t.Fatalf("metadata doc = %v", meta.ValAt(KWDoc))
		}
		if meta.ValAt(KWNS) != ns {
			t.Fatalf("metadata namespace = %v, want %v", meta.ValAt(KWNS), ns)
		}
		if !Equals(meta.ValAt(KWName), NewSymbol("value")) {
			t.Fatalf("metadata name = %v, want value", meta.ValAt(KWName))
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("metadata factory ran %d times, want 1", calls.Load())
	}
}

func TestVarRootVersionChangesWithRoot(t *testing.T) {
	ns := FindOrCreateNamespace(NewSymbol("lang.var-root-version-test"))
	vr := NewVar(ns, NewSymbol("value"))
	unboundVersion := vr.RootVersion()

	vr.BindRoot(int64(1))
	firstVersion := vr.RootVersion()
	if firstVersion == unboundVersion {
		t.Fatal("binding the first root did not change its version")
	}

	vr.BindRoot(int64(1))
	secondVersion := vr.RootVersion()
	if secondVersion == firstVersion {
		t.Fatal("rebinding an equal root did not change its version")
	}

	vr.AlterRoot(FnFunc1(func(value any) any {
		return value.(int64) + 1
	}), nil)
	if vr.RootVersion() == secondVersion {
		t.Fatal("altering the root did not change its version")
	}
	if got := vr.Get(); got != int64(2) {
		t.Fatalf("altered root = %v, want 2", got)
	}
}
