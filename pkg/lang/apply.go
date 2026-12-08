package lang

import (
	"fmt"
	"io"
	"reflect"
	"regexp"
)

func CanApply(fn interface{}) bool {
	if _, ok := fn.(IFn); ok {
		return true
	}
	if _, ok := fn.(reflect.Type); ok {
		return true
	}
	if fn == nil {
		return false
	}
	if _, ok := fn.(*UnboundVar); ok {
		return false
	}

	switch reflect.ValueOf(fn).Kind() {
	case reflect.Func, reflect.Slice:
		return true
	default:
		return false
	}
}

func Apply(fn interface{}, args []interface{}) interface{} {
	if applyer, ok := fn.(IFn); ok {
		return applyer.Invoke(args...)
	}

	if rt, ok := fn.(reflect.Type); ok {
		return applyType(rt, args)
	}

	if fn == nil {
		panic(fmt.Errorf("cannot call nil - this may be an unbound var or a function that returned nil"))
	}

	if uv, ok := fn.(*UnboundVar); ok {
		panic(fmt.Errorf("cannot call unbound var: %s", uv.String()))
	}

	if res, ok := applyKnownFunc(fn, args); ok {
		return res
	}

	goVal := reflect.ValueOf(fn)

	gvKind := goVal.Kind()
	gvType := goVal.Type()

	if gvKind == reflect.Slice {
		return applySlice(goVal, args)
	}

	if gvKind != reflect.Func {
		panic(fmt.Errorf("cannot apply non-function %T", fn))
	}
	if gvType.NumIn() != len(args) && !gvType.IsVariadic() {
		panic(fmt.Errorf("wrong number of arguments: expected %d, got %d", gvType.NumIn(), len(args)))
	}

	var goArgs []reflect.Value
	for i := 0; i < len(args); i++ {
		if i >= gvType.NumIn() && !gvType.IsVariadic() {
			panic(fmt.Sprintf("too many arguments: expected %d, got %d", gvType.NumIn(), len(args)))
		}

		var targetType reflect.Type
		if i < gvType.NumIn()-1 || !gvType.IsVariadic() {
			targetType = gvType.In(i)
		} else {
			targetType = gvType.In(gvType.NumIn() - 1).Elem()
		}

		argGoVal, err := coerceGoValue(targetType, args[i])
		if err != nil {
			panic(fmt.Errorf("argument %d: %s", i, err))
		}
		goArgs = append(goArgs, argGoVal)
	}

	reflectRes := goVal.Call(goArgs)
	res := make([]interface{}, len(reflectRes))
	for i, val := range reflectRes {
		res[i] = val.Interface()
	}
	if len(res) == 0 {
		return nil
	}
	if len(res) == 1 {
		return res[0]
	}
	return NewVector(res...)
}

// ApplySeq applies an argument sequence without first realizing it into a Go
// slice when the target implements IFn. This is the natural dispatch path for
// Clojure's apply and lets function implementations consume reducible or lazy
// argument sequences directly.
func ApplySeq(fn interface{}, args ISeq) interface{} {
	if applyer, ok := fn.(IFn); ok {
		return applyer.ApplyTo(args)
	}
	return Apply(fn, seqToSlice(args))
}

// Apply0 dispatches a zero-argument call, using FnFunc0 fast path when available.
func Apply0(fn interface{}) any {
	switch f := fn.(type) {
	case FnFunc0:
		return f()
	case FnFunc:
		return f()
	case func():
		f()
		return nil
	case FixedArityFn0:
		return f.Invoke0()
	case IFn:
		return f.Invoke()
	default:
		return Apply(fn, nil)
	}
}

// Apply1 dispatches a one-argument call, using FnFunc1 fast path when available.
func Apply1(fn interface{}, a0 any) any {
	switch f := fn.(type) {
	case FnFunc1:
		return f(a0)
	case FnFunc:
		return f(a0)
	case *MetaFn:
		return f.Invoke1(a0)
	case ArityFn:
		return f.Invoke1(a0)
	case Keyword:
		return f.Invoke1(a0)
	case func(any) any:
		return f(a0)
	case func(any) bool:
		return f(a0)
	case func(any) int:
		return f(a0)
	case func(any) int64:
		return f(a0)
	case func(any) float64:
		return f(a0)
	case func(func() any) ISeq:
		// Generated lazy-seq bodies use FnFunc0, which is assignable to
		// the constructor's unnamed function parameter without reflection.
		switch thunk := a0.(type) {
		case FnFunc0:
			return f(thunk)
		case func() any:
			return f(thunk)
		case nil:
			return f(nil)
		default:
			return Apply(fn, []any{a0})
		}
	case func(float64) float64:
		// Host math functions (Math/sqrt and friends) called with the
		// float they expect need no reflective coercion.
		if x, ok := a0.(float64); ok {
			return f(x)
		}
		return Apply(fn, []any{a0})
	case func(string) string:
		return f(a0.(string))
	case func(string) *regexp.Regexp:
		return f(a0.(string))
	case func(string, ...any) string:
		return f(a0.(string))
	case func(IPersistentMap):
		if a0 == nil {
			f(nil)
		} else {
			f(a0.(IPersistentMap))
		}
		return nil
	case FixedArityFn1:
		return f.Invoke1(a0)
	case IFn:
		return f.Invoke(a0)
	default:
		return Apply(fn, []any{a0})
	}
}

// Apply2 dispatches a two-argument call, using FnFunc2 fast path when available.
func Apply2(fn interface{}, a0, a1 any) any {
	switch f := fn.(type) {
	case FnFunc2:
		return f(a0, a1)
	case FnFunc:
		return f(a0, a1)
	case *MetaFn:
		return f.Invoke2(a0, a1)
	case ArityFn:
		return f.Invoke2(a0, a1)
	case Keyword:
		return f.Invoke2(a0, a1)
	case func(any, any) any:
		return f(a0, a1)
	case func(any, any) bool:
		return f(a0, a1)
	case func(any, any) int:
		return f(a0, a1)
	case func(any, any) int64:
		return f(a0, a1)
	case func(string, string) bool:
		return f(a0.(string), a1.(string))
	case func(Conser, any) Conser:
		return f(asConser(a0), a1)
	case func(*regexp.Regexp, string) *RegexpMatcher:
		return f(a0.(*regexp.Regexp), a1.(string))
	case func([]string, string) string:
		return f(asStringSlice(a0), a1.(string))
	case func(io.Writer, any) io.Writer:
		return f(a0.(io.Writer), a1)
	case func(string, int) Char:
		return f(a0.(string), MustAsInt(a1))
	case func(string, ...any) string:
		return f(a0.(string), a1)
	case func(reflect.Type, any) bool:
		return f(a0.(reflect.Type), a1)
	case FixedArityFn2:
		return f.Invoke2(a0, a1)
	case IFn:
		return f.Invoke(a0, a1)
	default:
		return Apply(fn, []any{a0, a1})
	}
}

// Apply3 dispatches a three-argument call, using FnFunc3 fast path when available.
func Apply3(fn interface{}, a0, a1, a2 any) any {
	switch f := fn.(type) {
	case FnFunc3:
		return f(a0, a1, a2)
	case FnFunc:
		return f(a0, a1, a2)
	case *MetaFn:
		return f.Invoke3(a0, a1, a2)
	case ArityFn:
		return f.Invoke3(a0, a1, a2)
	case func(string, ...any) string:
		return f(a0.(string), a1, a2)
	case FixedArityFn3:
		return f.Invoke3(a0, a1, a2)
	case IFn:
		return f.Invoke(a0, a1, a2)
	default:
		return Apply(fn, []any{a0, a1, a2})
	}
}

// Apply4 dispatches a four-argument call, using FnFunc4 fast path when available.
func Apply4(fn interface{}, a0, a1, a2, a3 any) any {
	switch f := fn.(type) {
	case FnFunc4:
		return f(a0, a1, a2, a3)
	case FnFunc:
		return f(a0, a1, a2, a3)
	case *MetaFn:
		return f.Invoke4(a0, a1, a2, a3)
	case ArityFn:
		return f.Invoke4(a0, a1, a2, a3)
	case func(string, ...any) string:
		return f(a0.(string), a1, a2, a3)
	case FixedArityFn4:
		return f.Invoke4(a0, a1, a2, a3)
	case IFn:
		return f.Invoke(a0, a1, a2, a3)
	default:
		return Apply(fn, []any{a0, a1, a2, a3})
	}
}

// Apply5 dispatches a five-argument call without constructing an argument slice
// when the target exposes a fixed five-argument method.
func Apply5(fn interface{}, a0, a1, a2, a3, a4 any) any {
	switch f := fn.(type) {
	case FnFunc5:
		return f(a0, a1, a2, a3, a4)
	case FnFunc:
		return f(a0, a1, a2, a3, a4)
	case func(any, any, any, any, any) any:
		return f(a0, a1, a2, a3, a4)
	case FixedArityFn5:
		return f.Invoke5(a0, a1, a2, a3, a4)
	case IFn:
		return f.Invoke(a0, a1, a2, a3, a4)
	default:
		return Apply(fn, []any{a0, a1, a2, a3, a4})
	}
}

func asStringSlice(value any) []string {
	if values, ok := value.([]string); ok {
		return values
	}
	if values, ok := value.(*mappedSeq); ok {
		return values.asStringSlice()
	}
	if values, ok := value.(Indexed); ok {
		result := make([]string, values.Count())
		for i := range result {
			result[i] = values.Nth(i).(string)
		}
		return result
	}
	var result []string
	for seq := Seq(value); seq != nil; seq = seq.Next() {
		result = append(result, seq.First().(string))
	}
	return result
}

func asConser(value any) Conser {
	if value == nil {
		return nil
	}
	return value.(Conser)
}

func applyType(typ reflect.Type, args []interface{}) interface{} {
	if len(args) == 0 {
		return reflect.Zero(typ).Interface()
	}

	if len(args) > 1 {
		panic(NewIllegalArgumentError("too many arguments to type conversion"))
	}

	arg := args[0]
	argVal := reflect.ValueOf(arg)
	if !argVal.CanConvert(typ) {
		// try coercing the argument to the target type
		coerced, err := coerceGoValue(typ, arg)
		if err != nil {
			panic(NewIllegalArgumentError(fmt.Sprintf("cannot convert %T to %s", arg, typ)))
		}
		return coerced.Interface()
	}
	return argVal.Convert(typ).Interface()
}

func applySlice(goVal reflect.Value, args []interface{}) interface{} {
	if len(args) != 1 {
		panic(fmt.Errorf("wrong number of arguments for slice: expected 1, got %d", len(args)))
	}
	idx, ok := AsInt(args[0])
	if !ok {
		panic(fmt.Errorf("slice index must be an integer"))
	}
	if idx < 0 || idx >= goVal.Len() {
		panic(fmt.Errorf("slice index out of bounds"))
	}
	return goVal.Index(idx).Interface()
}

// coerceGoValue attempts to coerce a Go value to be assignable to a
// target type. If the value is already assignable, it is returned.
// TODO: reconsider semantics of this function
func coerceGoValue(targetType reflect.Type, val interface{}) (reflect.Value, error) {
	if val == nil {
		if !isNilableKind(targetType.Kind()) {
			return reflect.Value{}, fmt.Errorf("cannot assign nil to non-nilable type %s", targetType)
		}
		return reflect.Zero(targetType), nil
	}

	if reflect.TypeOf(val).AssignableTo(targetType) {
		return reflect.ValueOf(val), nil
	}
	switch targetType.Kind() {
	case reflect.Slice:
		if reflect.TypeOf(val).Kind() == reflect.String {
			// convert string to []byte
			val = []byte(val.(string))
		}

		if iseq, ok := val.(ISeq); ok {
			var slc []interface{}
			for iseq = Seq(iseq); iseq != nil; iseq = iseq.Next() {
				slc = append(slc, iseq.First())
			}
			val = slc
		}

		if reflect.TypeOf(val).Kind() != reflect.Slice {
			return reflect.Value{}, fmt.Errorf("cannot coerce %s to %s", reflect.TypeOf(val), targetType)
		}
		// use reflect.MakeSlice to create a new slice of the target type
		// and copy the values into it
		targetSlice := reflect.MakeSlice(targetType, reflect.ValueOf(val).Len(), reflect.ValueOf(val).Len())
		sourceSlice := reflect.ValueOf(val)
		for i := 0; i < sourceSlice.Len(); i++ {
			// try to coerce each element of the slice
			coerced, err := coerceGoValue(targetType.Elem(), sourceSlice.Index(i).Interface())
			if err != nil {
				return reflect.Value{}, err
			}
			targetSlice.Index(i).Set(coerced)
		}
		return targetSlice, nil
	case reflect.Func:
		if applyer, ok := val.(IFn); ok {
			val := reflect.MakeFunc(targetType, reflectFuncFromIFn(targetType, applyer))
			if val.Type().AssignableTo(targetType) {
				return val, nil
			}
		}
	default:
		iseqType := reflect.TypeOf((*ISeq)(nil)).Elem()
		if targetType == iseqType {
			if reflect.TypeOf(val).Kind() == reflect.Slice {
				val = NewSliceSeq(val)
			} else if seqable, ok := val.(Seqable); ok {
				val = seqable.Seq()
			}
		}

		// Coerce bool to integer types (Clojure treats booleans as valid repeat counts, etc.)
		if b, ok := val.(bool); ok {
			switch targetType.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				var iv int64
				if b {
					iv = 1
				}
				return reflect.ValueOf(iv).Convert(targetType), nil
			}
		}

		val := reflect.ValueOf(val)
		if val.Type().ConvertibleTo(targetType) {
			return val.Convert(targetType), nil
		}
	}
	return reflect.Value{}, fmt.Errorf("cannot coerce %s to %s", reflect.TypeOf(val), targetType)
}

func isNilableKind(k reflect.Kind) bool {
	switch k {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return true
	}
	return false
}

func reflectFuncFromIFn(targetType reflect.Type, applyer IFn) func(args []reflect.Value) []reflect.Value {
	return func(args []reflect.Value) []reflect.Value {
		var glojureArgs []interface{}
		for _, arg := range args {
			glojureArgs = append(glojureArgs, arg.Interface())
		}
		res := applyer.Invoke(glojureArgs...)
		if IsNil(res) {
			// if target type has no return values, return nil
			if targetType.NumOut() == 0 {
				return nil
			}
			// if target type has return values, return zero values
			zeroValues := make([]reflect.Value, targetType.NumOut())
			for i := 0; i < targetType.NumOut(); i++ {
				zeroValues[i] = reflect.Zero(targetType.Out(i))
			}
			return zeroValues
		}

		if targetType.NumOut() == 0 {
			return nil
		}

		ret := make([]reflect.Value, targetType.NumOut())
		if targetType.NumOut() == 1 {
			// convert return value to expected type of target type
			coerced, err := coerceGoValue(targetType.Out(0), res)
			if err != nil {
				panic(err)
			}
			ret[0] = coerced
		} else {
			i := 0
			for s := Seq(res); s != nil && i < len(ret); s = s.Next() {
				coerced, err := coerceGoValue(targetType.Out(i), s.First())
				if err != nil {
					panic(err)
				}
				ret[i] = coerced
				i++
			}
			for ; i < len(ret); i++ {
				ret[i] = reflect.Zero(targetType.Out(i))
			}
		}

		return ret
	}
}

// HostStringArg is the coercion of a host call argument to a string
// parameter, for compiled code that calls the method directly.
func HostStringArg(x any) string {
	if s, ok := x.(string); ok {
		return s
	}
	v, err := coerceGoValue(reflect.TypeFor[string](), x)
	if err != nil {
		panic(fmt.Errorf("argument: %s", err))
	}
	return v.String()
}

// applyKnownFunc calls the Go functions behind ex-info and ex-data without
// reflection when the arguments already have the parameter types. Anything
// else reports false and takes the reflective path, which also produces the
// argument errors.
func applyKnownFunc(fn any, args []any) (any, bool) {
	switch f := fn.(type) {
	case func(error) IPersistentMap:
		if len(args) != 1 {
			return nil, false
		}
		err, ok := args[0].(error)
		if !ok {
			return nil, false
		}
		if data := f(err); data != nil {
			return data, true
		}
		return nil, true
	case func(string, IPersistentMap) *ExceptionInfo:
		if len(args) != 2 {
			return nil, false
		}
		msg, ok := args[0].(string)
		if !ok {
			return nil, false
		}
		data, ok := args[1].(IPersistentMap)
		if !ok {
			return nil, false
		}
		return f(msg, data), true
	}
	return nil, false
}
