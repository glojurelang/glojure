package lang

import (
	"fmt"
	"reflect"
	"testing"
)

type hasTypeNamedInt int64

func TestHasTypeAcrossKinds(t *testing.T) {
	stringer := reflect.TypeOf((*fmt.Stringer)(nil)).Elem()
	tests := []struct {
		name   string
		target reflect.Type
		value  any
		want   bool
	}{
		{"same type", reflect.TypeOf(int64(0)), int64(1), true},
		{"long is not a double", reflect.TypeOf(float64(0)), int64(1), false},
		{"double is not a long", reflect.TypeOf(int64(0)), 1.5, false},
		{"same kind, other name", reflect.TypeOf(int64(0)),
			hasTypeNamedInt(1), false},
		{"interface it implements", stringer, NewSymbol("a"), true},
		{"interface it lacks", stringer, int64(1), false},
		{"empty interface", reflect.TypeOf((*any)(nil)).Elem(), "s", true},
		{"nil value", reflect.TypeOf(int64(0)), nil, false},
	}
	for _, tt := range tests {
		if got := HasType(tt.target, tt.value); got != tt.want {
			t.Errorf("%s: HasType = %v, want %v", tt.name, got, tt.want)
		}
	}
}
