package runtime

import "github.com/glojurelang/glojure/pkg/lang"

// nativeCoreFnil gives the two-argument form of clojure.core/fnil a result
// that is one small allocation. The compiled closure allocates a multi-arity
// function on every call, which shows up when fnil is used inline in
// update and update-in calls. Other arities use the compiled function.
type nativeCoreFnil struct {
	fallback lang.IFn
}

func (nativeCoreFnil) IsFnValue() {}

func (fn nativeCoreFnil) Invoke(args ...interface{}) interface{} {
	if len(args) == 2 {
		return fn.Invoke2(args[0], args[1])
	}
	return fn.fallback.Invoke(args...)
}

func (fn nativeCoreFnil) Invoke2(f, x interface{}) interface{} {
	return &nativeFnil{f: f, x: x, fallback: fn.fallback}
}

func (fn nativeCoreFnil) ApplyTo(args lang.ISeq) interface{} {
	if lang.BoundedLength(args, 3) == 2 {
		return fn.Invoke2(args.First(), args.Next().First())
	}
	return fn.fallback.ApplyTo(args)
}

// nativeFnil is the function (fnil f x) returns: it calls f with x in place
// of a nil first argument.
type nativeFnil struct {
	f, x     interface{}
	fallback lang.IFn
}

func (*nativeFnil) IsFnValue() {}

func (fn *nativeFnil) first(a interface{}) interface{} {
	if a == nil {
		return fn.x
	}
	return a
}

func (fn *nativeFnil) Invoke1(a interface{}) interface{} {
	return lang.Apply1(fn.f, fn.first(a))
}

func (fn *nativeFnil) Invoke2(a, b interface{}) interface{} {
	return lang.Apply2(fn.f, fn.first(a), b)
}

func (fn *nativeFnil) Invoke3(a, b, c interface{}) interface{} {
	return lang.Apply3(fn.f, fn.first(a), b, c)
}

func (fn *nativeFnil) Invoke(args ...interface{}) interface{} {
	switch len(args) {
	case 1:
		return fn.Invoke1(args[0])
	case 2:
		return fn.Invoke2(args[0], args[1])
	case 3:
		return fn.Invoke3(args[0], args[1], args[2])
	}
	// No arguments (an arity error) and more than three arguments keep
	// the behaviour of the compiled function.
	return lang.Apply(lang.Apply2(fn.fallback, fn.f, fn.x), args)
}

func (fn *nativeFnil) ApplyTo(args lang.ISeq) interface{} {
	values := make([]interface{}, 0, lang.BoundedLength(args, 4))
	for ; args != nil; args = args.Next() {
		values = append(values, args.First())
	}
	return fn.Invoke(values...)
}
