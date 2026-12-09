package runtime

import (
	"fmt"

	"github.com/glojurelang/glojure/pkg/lang"
)

func installDefrecord(core *lang.Namespace) {
	defrecord := lang.InternVar(
		core,
		lang.NewSymbol("defrecord"),
		lang.NewFnFunc(defrecordMacro),
		true,
	)
	defrecord.SetMacro()
	lang.InternVar(
		core,
		lang.NewSymbol("record?"),
		lang.NewFnFunc1(func(value any) any {
			_, ok := value.(lang.IRecord)
			return ok
		}),
		true,
	)
}

// defrecordMacro establishes a first-class descriptor and constructor roots.
// The descriptor remains visible in the analyzed forms so AOT can lower the
// same definition to a concrete Go type rather than rediscovering map shapes.
// Protocol methods written in the form become an extend of the record type.
func defrecordMacro(args ...any) any {
	if len(args) < 4 {
		panic(lang.NewIllegalArgumentError(
			"defrecord expects a name and field vector",
		))
	}
	name, ok := args[2].(*lang.Symbol)
	if !ok || name.Namespace() != "" {
		panic(lang.NewIllegalArgumentError(
			"defrecord name must be an unqualified symbol",
		))
	}
	fields, ok := args[3].(lang.IPersistentVector)
	if !ok {
		panic(lang.NewIllegalArgumentError(
			"defrecord fields must be a vector",
		))
	}
	fieldNames := make([]string, fields.Count())
	reserved := map[string]bool{
		"__meta":   true,
		"__extmap": true,
		"__hash":   true,
		"__hasheq": true,
	}
	seen := make(map[string]bool, fields.Count())
	for i := range fieldNames {
		field, ok := lang.MustNth(fields, i).(*lang.Symbol)
		if !ok || field.Namespace() != "" {
			panic(lang.NewIllegalArgumentError(fmt.Sprintf(
				"defrecord field %d must be an unqualified symbol",
				i,
			)))
		}
		fieldName := field.Name()
		if reserved[fieldName] {
			panic(lang.NewIllegalArgumentError(
				"reserved defrecord field: " + fieldName,
			))
		}
		if seen[fieldName] {
			panic(lang.NewIllegalArgumentError(
				"duplicate defrecord field: " + fieldName,
			))
		}
		seen[fieldName] = true
		fieldNames[i] = fieldName
	}

	namespace := lang.VarCurrentNS.Deref().(*lang.Namespace)
	recordType := lang.InternRecordType(
		namespace.Name().String(),
		name.Name(),
		fieldNames...,
	)
	positional := lang.NewRecordConstructor(recordType, false)
	fromMap := lang.NewRecordConstructor(recordType, true)
	extends := defrecordExtends(recordType, fieldNames, args[4:])

	def := lang.NewSymbol("def")
	forms := []any{
		lang.NewSymbol("do"),
		lang.NewList(def, lang.NewSymbol(name.Name()), recordType),
		lang.NewList(
			def,
			lang.NewSymbol("->"+name.Name()),
			positional,
		),
		lang.NewList(
			def,
			lang.NewSymbol("map->"+name.Name()),
			fromMap,
		),
	}
	if extends != nil {
		forms = append(forms, extends)
	}
	return lang.NewList(append(forms, recordType)...)
}

// defrecordExtends turns the protocol implementations of a defrecord
// form into (extend type Protocol {:method (fn ...)} ...), or nil when
// there are none. Protocol methods are multimethods on the class of
// their first argument, and the class of a record is its type, so an
// extend is all an inline implementation needs.
//
// A method (area [this k] body) becomes one arity
//
//	([p0 p1] (let [w (:w p0) this p0 k p1] body))
//
// with the fields the method mentions bound first, so a parameter of
// the same name wins, as it does in Clojure.
func defrecordExtends(
	recordType *lang.RecordType, fieldNames []string, specs []any,
) any {
	if len(specs) == 0 {
		return nil
	}
	core := func(name string) *lang.Symbol {
		return lang.NewSymbol("clojure.core/" + name)
	}
	type method struct {
		name    string
		arities []any
	}
	type impl struct {
		protocol *lang.Symbol
		methods  []*method
		byName   map[string]*method
	}
	var impls []*impl
	for _, spec := range specs {
		if protocol, ok := spec.(*lang.Symbol); ok {
			impls = append(impls,
				&impl{protocol: protocol, byName: map[string]*method{}})
			continue
		}
		form, ok := spec.(lang.ISeq)
		if !ok || len(impls) == 0 {
			panic(lang.NewIllegalArgumentError(fmt.Sprintf(
				"defrecord %s: expected a protocol name, got %s",
				recordType.Name(), lang.PrintString(spec),
			)))
		}
		name, ok := lang.First(form).(*lang.Symbol)
		params, isVector := lang.First(lang.Next(form)).(lang.IPersistentVector)
		if !ok || !isVector || params.Count() == 0 {
			panic(lang.NewIllegalArgumentError(fmt.Sprintf(
				"defrecord %s: a method is (name [this & args] body), got %s",
				recordType.Name(), lang.PrintString(spec),
			)))
		}
		body := lang.Next(lang.Next(form))
		fnParams := make([]any, params.Count())
		bindings := []any{}
		for _, field := range fieldNames {
			if formMentions(params, field) || formMentions(body, field) {
				bindings = append(bindings, lang.NewSymbol(field),
					lang.NewList(lang.NewKeyword(field), lang.NewSymbol("__p0")))
			}
		}
		for i := range fnParams {
			param := lang.MustNth(params, i)
			if sym, ok := param.(*lang.Symbol); ok && sym.Name() == "&" {
				panic(lang.NewIllegalArgumentError(fmt.Sprintf(
					"defrecord %s: method %s cannot take & arguments",
					recordType.Name(), name.Name(),
				)))
			}
			fresh := lang.NewSymbol(fmt.Sprintf("__p%d", i))
			fnParams[i] = fresh
			bindings = append(bindings, param, fresh)
		}
		let := []any{core("let"), lang.NewVector(bindings...)}
		for ; body != nil; body = body.Next() {
			let = append(let, body.First())
		}
		arity := lang.NewList(lang.NewVector(fnParams...), lang.NewList(let...))
		last := impls[len(impls)-1]
		m := last.byName[name.Name()]
		if m == nil {
			m = &method{name: name.Name()}
			last.byName[m.name] = m
			last.methods = append(last.methods, m)
		}
		m.arities = append(m.arities, arity)
	}
	extend := []any{core("extend"), recordType}
	for _, im := range impls {
		var methods []any
		for _, m := range im.methods {
			fn := append([]any{core("fn")}, m.arities...)
			methods = append(methods,
				lang.NewKeyword(m.name), lang.NewList(fn...))
		}
		extend = append(extend, im.protocol, lang.NewMap(methods...))
	}
	return lang.NewList(extend...)
}

// formMentions reports whether the unqualified symbol name occurs
// anywhere in form. It may say yes for a symbol that is quoted or
// shadowed, which only costs an unused binding.
func formMentions(form any, name string) bool {
	switch v := form.(type) {
	case nil:
		return false
	case *lang.Symbol:
		return v.Namespace() == "" && v.Name() == name
	case string, lang.Keyword:
		return false
	}
	if _, ok := form.(lang.Seqable); !ok {
		if _, ok := form.(lang.ISeq); !ok {
			return false
		}
	}
	for seq := lang.Seq(form); seq != nil; seq = seq.Next() {
		if formMentions(seq.First(), name) {
			return true
		}
	}
	return false
}
