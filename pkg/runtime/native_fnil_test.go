package runtime

import (
	"testing"

	"github.com/glojurelang/glojure/pkg/lang"
)

func TestNativeFnilReplacesNilFirstArgument(t *testing.T) {
	fallbackCalls := 0
	fnil := nativeCoreFnil{fallback: lang.FnFunc(func(args ...any) any {
		fallbackCalls++
		return lang.FnFunc(func(inner ...any) any {
			return int64(len(inner))
		})
	})}
	add := lang.FnFunc(func(args ...any) any {
		sum := int64(0)
		for _, arg := range args {
			sum += arg.(int64)
		}
		return sum
	})

	f := fnil.Invoke2(add, int64(10))
	if got := lang.Apply1(f, nil); got != int64(10) {
		t.Fatalf("(f nil) = %v, want 10", got)
	}
	if got := lang.Apply1(f, int64(1)); got != int64(1) {
		t.Fatalf("(f 1) = %v, want 1", got)
	}
	if got := lang.Apply2(f, nil, int64(5)); got != int64(15) {
		t.Fatalf("(f nil 5) = %v, want 15", got)
	}
	if got := lang.Apply3(f, nil, int64(5), int64(7)); got != int64(22) {
		t.Fatalf("(f nil 5 7) = %v, want 22", got)
	}
	if fallbackCalls != 0 {
		t.Fatalf("fallback called %d times for fixed arities", fallbackCalls)
	}
	four := []any{nil, int64(1), int64(2), int64(3)}
	if got := lang.Apply(f, four); got != int64(4) {
		t.Fatalf("four arguments = %v, want the compiled function's 4", got)
	}
	if fallbackCalls != 1 {
		t.Fatalf("fallback called %d times, want 1", fallbackCalls)
	}
	fnil.Invoke(add, int64(1), int64(2))
	if fallbackCalls != 2 {
		t.Fatalf("three-argument fnil must use the compiled function")
	}
}
