package lang

import (
	"bytes"
	"reflect"
	"regexp"
)

var (
	Throwable = reflect.TypeOf((interface{})(nil))

	// Exception types
	IllegalStateException = reflect.TypeOf(&IllegalStateError{})

	// TODO: convert use of 'matcher' in core.glj to fit go's
	// regexps. This supresses errors but doesn't actually work.
	Matcher = reflect.TypeOf(&regexp.Regexp{})

	// TODO: rework use of PrintWriter in core.glj
	PrintWriter = reflect.TypeOf(&bytes.Buffer{})
)

func HasType(target any, v interface{}) bool {
	if v == nil {
		return false
	}
	if recordType, ok := target.(*RecordType); ok {
		record, isRecord := v.(RecordValue)
		return isRecord && record.RecordType() == recordType
	}
	if class, ok := target.(*Class); ok {
		return class.accepts(v)
	}
	t, ok := ReflectType(target)
	if !ok {
		return false
	}
	vType := reflect.TypeOf(v)
	if vType == t {
		return true
	}
	// A value is assignable to a type of another kind only when that
	// type is an interface, so the common miss (a long tested against
	// a float type) needs no assignability walk.
	if kind := t.Kind(); kind != reflect.Interface && kind != vType.Kind() {
		return false
	}
	return vType.AssignableTo(t)
}

// ReflectType unwraps both native Go reflect.Type values and JVM-style Class
// wrappers to the host type used by the runtime.
func ReflectType(value any) (reflect.Type, bool) {
	switch v := value.(type) {
	case *Class:
		if v == nil {
			return nil, false
		}
		return v.Type, true
	case reflect.Type:
		return v, true
	default:
		return nil, false
	}
}

// IsInstance performs the same assignability check as HasType when the target
// type is known at compile time. AOT code can use a Go type assertion instead
// of reflect.Type.AssignableTo.
func IsInstance[T any](v interface{}) bool {
	_, ok := v.(T)
	return ok
}

func TypeOf(v interface{}) any {
	if record, ok := v.(RecordValue); ok {
		return record.RecordType()
	}
	// Both Go regexp values and gojava's richer Pattern wrapper represent
	// java.util.regex.Pattern. Protocol dispatch must therefore see one hosted
	// class for regex literals and Pattern/compile results.
	if _, ok := v.(interface {
		Pattern() string
		Split(string) []string
	}); ok {
		return reflect.TypeOf((*regexp.Regexp)(nil))
	}
	return reflect.TypeOf(v)
}
