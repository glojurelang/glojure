package runtime

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/glojurelang/glojure/pkg/lang"
)

func TestResolveHostIncludesCoreNamespaceIntrinsics(t *testing.T) {
	intrinsics := map[string]interface{}{
		identicalHostExport:          lang.Identical,
		findNamespaceHostExport:      lang.FindNamespace,
		pushThreadBindingsHostExport: lang.PushThreadBindings,
		popThreadBindingsHostExport:  lang.PopThreadBindings,
		lockingTransactionHostExport: lang.LockingTransaction,
	}
	for export, want := range intrinsics {
		host, ok := resolveHost(lang.NewSymbol(export))
		if !ok {
			t.Fatalf("%s host export was not resolved", export)
		}
		if got := reflect.ValueOf(host).Pointer(); got != reflect.ValueOf(want).Pointer() {
			t.Fatalf("%s host export = %x, want %x",
				export, got, reflect.ValueOf(want).Pointer())
		}
	}
}

func TestEvalDirectInvokePreservesVarAndQuoteSemantics(t *testing.T) {
	ns := lang.FindOrCreateNamespace(lang.NewSymbol("runtime.direct-eval-test"))
	calls := 0
	vr := lang.InternVar(
		ns,
		lang.NewSymbol("target"),
		lang.FnFunc1(func(value interface{}) interface{} {
			calls++
			return value
		}),
		true,
	)
	form := lang.NewList(
		lang.NewSymbol("target"),
		lang.NewList(lang.NewSymbol("quote"), lang.NewSymbol("value")),
	)
	env := newEnvironment(t.Context(), nil, nil)

	got, ok, err := env.evalDirectInvoke(form, ns)
	if err != nil || !ok {
		t.Fatalf("direct invoke = %v, %v, %v; want success", got, ok, err)
	}
	if want := lang.NewSymbol("value"); !lang.Equals(got, want) {
		t.Fatalf("direct invoke = %v, want %v", got, want)
	}
	if calls != 1 {
		t.Fatalf("direct invoke calls = %d, want 1", calls)
	}

	vr.SetMacro()
	if _, ok, err := env.evalDirectInvoke(form, ns); ok || err != nil {
		t.Fatalf("macro direct invoke = ok %v, err %v; want fallback", ok, err)
	}
}

func TestEvalReturnsSelfEvaluatingValueDirectly(t *testing.T) {
	env := newEnvironment(t.Context(), nil, nil)
	for _, value := range []interface{}{
		nil,
		true,
		int64(42),
		"literal",
		lang.NewKeyword("literal"),
	} {
		got, err := env.Eval(value)
		if err != nil || !lang.Equals(got, value) {
			t.Fatalf("Eval(%v) = %v, %v", value, got, err)
		}
	}
}

func TestEvalDirectInvokeBuildsRuntimeErrorFrame(t *testing.T) {
	ns := lang.FindOrCreateNamespace(lang.NewSymbol("runtime.direct-eval-error-test"))
	lang.InternVar(
		ns,
		lang.NewSymbol("fail"),
		lang.FnFunc0(func() interface{} {
			panic(errors.New("boom"))
		}),
		true,
	)
	form := lang.NewList(lang.NewSymbol("fail"))
	env := newEnvironment(t.Context(), nil, nil)

	_, ok, err := env.evalDirectInvoke(form, ns)
	if !ok {
		t.Fatal("direct invoke unexpectedly fell back")
	}
	var evalErr *RTEvalError
	if !errors.As(err, &evalErr) {
		t.Fatalf("direct invoke error = %T %v, want RTEvalError", err, err)
	}
	if len(evalErr.GLJStack) != 1 {
		t.Fatalf("GLJ stack has %d frames, want 1", len(evalErr.GLJStack))
	}
}

func TestEvalDirectInvokeCopiesSharedErrorStack(t *testing.T) {
	ns := lang.FindOrCreateNamespace(lang.NewSymbol("runtime.shared-eval-error-test"))
	stack := []string{"worker frame", ""}
	shared := &RTEvalError{Err: errors.New("boom"), GLJStack: stack[:1]}
	for _, name := range []string{"first", "second"} {
		sym := lang.NewSymbol(name)
		lang.InternVar(ns, sym, lang.FnFunc0(func() any { panic(shared) }), true)
		env := newEnvironment(t.Context(), nil, nil)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, ok, err := env.evalDirectInvoke(lang.NewList(sym), ns)
			var evalErr *RTEvalError
			if !ok || !errors.As(err, &evalErr) {
				t.Fatalf("direct invoke = ok %v, error %v, want RTEvalError", ok, err)
			}
			if !errors.Is(evalErr, shared.Err) || evalErr.GoStack == "" {
				t.Fatalf("want original cause and a Go stack, got %#v", evalErr)
			}
			frames := evalErr.GLJStack
			if len(frames) != 2 || frames[0] != "worker frame" || !strings.HasSuffix(frames[1], "\t("+name+")") {
				t.Errorf("GLJ stack = %q, want worker frame followed by (%s)", frames, name)
			}
		})
	}
	t.Cleanup(func() {
		if len(shared.GLJStack) != 1 || stack[1] != "" || shared.GoStack != "" {
			t.Errorf("shared error changed: GLJ stack %q, backing array %q, Go stack set %t", shared.GLJStack, stack, shared.GoStack != "")
		}
	})
}
