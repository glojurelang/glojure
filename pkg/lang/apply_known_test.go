package lang

import (
	"errors"
	"testing"
)

func TestApplyKnownFuncMatchesReflection(t *testing.T) {
	data := NewMap(NewKeyword("i"), int64(3))
	ex := Apply(NewExceptionInfo, []any{"boom", data})
	info, ok := ex.(*ExceptionInfo)
	if !ok {
		t.Fatalf("ex-info returned %T", ex)
	}
	if info.Error() != "boom" {
		t.Fatalf("message = %q", info.Error())
	}
	if got := Apply(GetExData, []any{ex}); got != any(data) {
		t.Fatalf("ex-data = %v, want %v", got, data)
	}
	if got := Apply(GetExData, []any{errors.New("plain")}); got != nil {
		t.Fatalf("ex-data of a plain error = %#v, want nil", got)
	}
	if _, ok := applyKnownFunc(GetExData, []any{"not an error"}); ok {
		t.Fatal("a non-error argument must take the reflective path")
	}
	if _, ok := applyKnownFunc(NewExceptionInfo, []any{"boom", nil}); ok {
		t.Fatal("a nil map must take the reflective path")
	}
}
