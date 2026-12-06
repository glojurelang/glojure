package lang

import (
	"fmt"
	"reflect"
	"unicode/utf8"
)

// Nther is an interface for compound values whose elements can be
// accessed by index.
type Nther interface {
	Nth(int) (v interface{}, ok bool)
}

// MustNth returns the nth element of the vector. It panics if the
// index is out of range.
func MustNth(x interface{}, i int) interface{} {
	v, ok := Nth(x, i)
	if !ok {
		panic("index out of range")
	}
	return v
}

func Nth(x interface{}, n int) (interface{}, bool) {
	switch x := x.(type) {
	// Deprecate this
	case Nther:
		return x.Nth(n)
	case Indexed:
		val := x.NthDefault(n, notFound)
		// notFound is a pointer, so == cannot panic and needs no reflection.
		if val == notFound {
			return nil, false
		}
		return val, true
	case ISeq:
		x = Seq(x)
		for i := 0; i <= n; i++ {
			if x == nil {
				return nil, false
			}
			if i == n {
				return x.First(), true
			}
			x = x.Next()
		}
	case string:
		if n < 0 {
			return nil, false
		}
		if n < len(x) && asciiPrefix(x, n+1) {
			return NewChar(rune(x[n])), true
		}
		bytePos := 0
		for i := 0; i < n; i++ {
			if bytePos >= len(x) {
				return nil, false
			}
			_, size := utf8.DecodeRuneInString(x[bytePos:])
			bytePos += size
		}
		if bytePos >= len(x) {
			return nil, false
		}
		r, _ := utf8.DecodeRuneInString(x[bytePos:])
		return NewChar(r), true
	}

	// A slice is indexed, not walked as a seq.
	if val, found, isSlice := sliceNth(x, n); isSlice {
		return val, found
	}
	if kind := reflect.TypeOf(x); kind != nil && (kind.Kind() == reflect.Slice ||
		kind.Kind() == reflect.Array) {
		v := reflect.ValueOf(x)
		if n < 0 || n >= v.Len() {
			return nil, false
		}
		return v.Index(n).Interface(), true
	}

	if seq := Seq(x); seq != nil {
		if seq == x {
			panic(fmt.Errorf("unexpected Seq result equal to input"))
		}
		return Nth(seq, n)
	}

	reflectVal := reflect.ValueOf(x)
	switch reflectVal.Kind() {
	case reflect.Array, reflect.Slice:
		if n < 0 || n >= reflectVal.Len() {
			return nil, false
		}
		return reflectVal.Index(n).Interface(), true
	}

	return nil, false
}

// asciiPrefix reports whether the first n bytes of s are ASCII, so
// that the byte at an index below n is the character at that index.
func asciiPrefix(s string, n int) bool {
	for i := 0; i < n; i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
