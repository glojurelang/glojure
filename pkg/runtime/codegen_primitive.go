//go:build !glj_aot_runtime

package runtime

import (
	"strings"

	"github.com/glojurelang/glojure/pkg/ast"
	"github.com/glojurelang/glojure/pkg/lang"
)

type aotPrimitiveType uint8

const (
	invalidAOTPrimitive aotPrimitiveType = iota
	int64AOTPrimitive
	float64AOTPrimitive
	boolAOTPrimitive
)

// primitiveAOTAnalyzer owns the structural type propagation shared by typed
// AOT variants. Each variant supplies its parameter/result type and target
// availability, while lets, loops, branches, numeric promotion, and direct
// calls follow one set of rules.
type primitiveAOTAnalyzer struct {
	target     *aotSpecializationTarget
	arity      int
	paramType  aotPrimitiveType
	resultType aotPrimitiveType
	// paramTypes, when set, gives each parameter its own type in place
	// of paramType, and signature the types of a typed call target in
	// place of hasTypedTarget.
	paramTypes []aotPrimitiveType
	signature  func(*aotSpecializationTarget) (
		[]aotPrimitiveType, aotPrimitiveType, bool)
	allowFloat     bool
	targets        map[*lang.Var]*aotSpecializationTarget
	markUsesSelf   func()
	markCallee     func(*aotSpecializationTarget)
	hasTypedTarget func(*aotSpecializationTarget) bool
}

func (a *primitiveAOTAnalyzer) exprType(
	node *ast.Node,
	locals map[*lang.Symbol]aotPrimitiveType,
) aotPrimitiveType {
	node = unwrapAOTDo(node)
	switch node.Op {
	case ast.OpConst:
		var typ aotPrimitiveType
		switch node.Sub.(*ast.ConstNode).Value.(type) {
		case int64:
			typ = int64AOTPrimitive
		case float64:
			typ = float64AOTPrimitive
		case bool:
			typ = boolAOTPrimitive
		}
		if a.accepts(typ) {
			return typ
		}

	case ast.OpLocal:
		return locals[node.Sub.(*ast.LocalNode).Name]

	case ast.OpLet:
		letNode := node.Sub.(*ast.LetNode)
		nested := cloneAOTTypes(locals)
		for _, binding := range letNode.Bindings {
			bindingNode := binding.Sub.(*ast.BindingNode)
			typ := a.exprType(bindingNode.Init, nested)
			if typ == invalidAOTPrimitive {
				return invalidAOTPrimitive
			}
			nested[bindingNode.Name] = typ
		}
		return a.exprType(letNode.Body, nested)

	case ast.OpLoop:
		loop := node.Sub.(*ast.LetNode)
		nested := cloneAOTTypes(locals)
		bindingTypes := make([]aotPrimitiveType, len(loop.Bindings))
		for i, binding := range loop.Bindings {
			bindingNode := binding.Sub.(*ast.BindingNode)
			typ := a.exprType(bindingNode.Init, nested)
			if !a.acceptsNumeric(typ) {
				return invalidAOTPrimitive
			}
			bindingTypes[i] = typ
			nested[bindingNode.Name] = typ
		}
		if a.loopTail(
			loop.Body,
			nested,
			loop.LoopID,
			bindingTypes,
			a.resultType,
		) {
			return a.resultType
		}

	case ast.OpIf:
		ifNode := node.Sub.(*ast.IfNode)
		if a.exprType(ifNode.Test, locals) != boolAOTPrimitive {
			return invalidAOTPrimitive
		}
		thenType := a.exprType(ifNode.Then, locals)
		if thenType != invalidAOTPrimitive &&
			a.exprType(ifNode.Else, locals) == thenType {
			return thenType
		}

	case ast.OpHostCall:
		return a.hostCallType(node.Sub.(*ast.HostCallNode), locals)

	case ast.OpInvoke:
		return a.invokeType(node.Sub.(*ast.InvokeNode), locals)
	}
	return invalidAOTPrimitive
}

func (a *primitiveAOTAnalyzer) loopTail(
	node *ast.Node,
	locals map[*lang.Symbol]aotPrimitiveType,
	loopID *lang.Symbol,
	bindingTypes []aotPrimitiveType,
	resultType aotPrimitiveType,
) bool {
	node = unwrapAOTDo(node)
	switch node.Op {
	case ast.OpRecur:
		recur := node.Sub.(*ast.RecurNode)
		if !lang.Equals(recur.LoopID, loopID) ||
			len(recur.Exprs) != len(bindingTypes) {
			return false
		}
		for i, expr := range recur.Exprs {
			if a.exprType(expr, locals) != bindingTypes[i] {
				return false
			}
		}
		return true

	case ast.OpIf:
		ifNode := node.Sub.(*ast.IfNode)
		return a.exprType(ifNode.Test, locals) == boolAOTPrimitive &&
			a.loopTail(ifNode.Then, locals, loopID, bindingTypes, resultType) &&
			a.loopTail(ifNode.Else, locals, loopID, bindingTypes, resultType)

	case ast.OpLet:
		letNode := node.Sub.(*ast.LetNode)
		nested := cloneAOTTypes(locals)
		for _, binding := range letNode.Bindings {
			bindingNode := binding.Sub.(*ast.BindingNode)
			typ := a.exprType(bindingNode.Init, nested)
			if typ == invalidAOTPrimitive {
				return false
			}
			nested[bindingNode.Name] = typ
		}
		return a.loopTail(
			letNode.Body,
			nested,
			loopID,
			bindingTypes,
			resultType,
		)
	}
	return a.exprType(node, locals) == resultType
}

func (a *primitiveAOTAnalyzer) hostCallType(
	call *ast.HostCallNode,
	locals map[*lang.Symbol]aotPrimitiveType,
) aotPrimitiveType {
	if !isNumbersCall(call) {
		return invalidAOTPrimitive
	}
	name := strings.ToLower(call.Method.Name())
	if len(call.Args) == 1 {
		typ := a.exprType(call.Args[0], locals)
		switch name {
		case "inc", "unchecked_inc", "dec", "uncheckeddec", "unchecked_dec",
			"minus", "unchecked_minus":
			if a.acceptsNumeric(typ) {
				return typ
			}
		case "iszero", "ispos", "isneg":
			if a.acceptsNumeric(typ) {
				return boolAOTPrimitive
			}
		}
		return invalidAOTPrimitive
	}
	if len(call.Args) != 2 {
		return invalidAOTPrimitive
	}
	left := a.exprType(call.Args[0], locals)
	right := a.exprType(call.Args[1], locals)
	if !a.acceptsNumeric(left) || !a.acceptsNumeric(right) {
		return invalidAOTPrimitive
	}
	switch name {
	case "add", "uncheckedadd", "minus", "unchecked_minus",
		"multiply", "unchecked_multiply":
		return promotedAOTNumericType(left, right)
	case "divide":
		if left == float64AOTPrimitive || right == float64AOTPrimitive {
			return float64AOTPrimitive
		}
	case "quotient", "remainder", "and", "or", "xor", "andnot":
		if left == int64AOTPrimitive && right == int64AOTPrimitive {
			return int64AOTPrimitive
		}
	case "lt", "lte", "gt", "gte", "equiv":
		// Clojure preserves more precision than an int64-to-float64
		// conversion for mixed numeric comparisons.
		if left == right {
			return boolAOTPrimitive
		}
	}
	return invalidAOTPrimitive
}

func (a *primitiveAOTAnalyzer) invokeType(
	invoke *ast.InvokeNode,
	locals map[*lang.Symbol]aotPrimitiveType,
) aotPrimitiveType {
	if invoke.Fn.Op != ast.OpVar {
		return invalidAOTPrimitive
	}
	vr := invoke.Fn.Sub.(*ast.VarNode).Var
	if vr == a.target.vr && a.argTypes(invoke.Args, locals, a.ownParams()) {
		a.markUsesSelf()
		return a.resultType
	}
	if target := a.targets[vr]; target != nil {
		params, result, ok := a.targetSignature(target)
		if ok && a.argTypes(invoke.Args, locals, params) {
			if a.markCallee != nil {
				a.markCallee(target)
			}
			return result
		}
	}
	if isAOTCoreMod(vr) && len(invoke.Args) == 2 {
		if a.exprType(invoke.Args[0], locals) == int64AOTPrimitive &&
			a.exprType(invoke.Args[1], locals) == int64AOTPrimitive {
			return int64AOTPrimitive
		}
		return invalidAOTPrimitive
	}
	if vr.String() == "#'clojure.core/=" && len(invoke.Args) == 2 {
		left := a.exprType(invoke.Args[0], locals)
		right := a.exprType(invoke.Args[1], locals)
		if a.acceptsNumeric(left) && left == right {
			return boolAOTPrimitive
		}
	}
	return invalidAOTPrimitive
}

// isAOTCoreMod reports whether vr is clojure.core/mod, which typed code
// computes on int64 values without a call.
func isAOTCoreMod(vr *lang.Var) bool {
	return vr.String() == "#'clojure.core/mod"
}

// aotBitOperator returns the Go operator of a lower-cased Numbers bit
// method.
func aotBitOperator(name string) (string, bool) {
	switch name {
	case "and":
		return "&", true
	case "or":
		return "|", true
	case "xor":
		return "^", true
	case "andnot":
		return "&^", true
	}
	return "", false
}

// ownParams returns the parameter types of the function being analyzed.
func (a *primitiveAOTAnalyzer) ownParams() []aotPrimitiveType {
	if a.paramTypes != nil {
		return a.paramTypes
	}
	return uniformAOTTypes(a.arity, a.paramType)
}

// targetSignature returns the parameter and result types of the typed
// function of a call target, if it has one this variant can call.
func (a *primitiveAOTAnalyzer) targetSignature(
	target *aotSpecializationTarget,
) ([]aotPrimitiveType, aotPrimitiveType, bool) {
	if a.signature != nil {
		return a.signature(target)
	}
	if !a.hasTypedTarget(target) {
		return nil, invalidAOTPrimitive, false
	}
	return uniformAOTTypes(target.arity, a.paramType), a.resultType, true
}

func uniformAOTTypes(arity int, typ aotPrimitiveType) []aotPrimitiveType {
	types := make([]aotPrimitiveType, arity)
	for i := range types {
		types[i] = typ
	}
	return types
}

// argTypes reports whether the arguments of a call have exactly the
// given parameter types.
func (a *primitiveAOTAnalyzer) argTypes(
	args []*ast.Node,
	locals map[*lang.Symbol]aotPrimitiveType,
	params []aotPrimitiveType,
) bool {
	if len(args) != len(params) {
		return false
	}
	for i, arg := range args {
		if a.exprType(arg, locals) != params[i] {
			return false
		}
	}
	return true
}

func (a *primitiveAOTAnalyzer) accepts(typ aotPrimitiveType) bool {
	return typ == boolAOTPrimitive || a.acceptsNumeric(typ)
}

func (a *primitiveAOTAnalyzer) acceptsNumeric(typ aotPrimitiveType) bool {
	return typ == int64AOTPrimitive ||
		a.allowFloat && typ == float64AOTPrimitive
}

func promotedAOTNumericType(left, right aotPrimitiveType) aotPrimitiveType {
	if left == float64AOTPrimitive || right == float64AOTPrimitive {
		return float64AOTPrimitive
	}
	return int64AOTPrimitive
}

func cloneAOTTypes(
	locals map[*lang.Symbol]aotPrimitiveType,
) map[*lang.Symbol]aotPrimitiveType {
	copy := make(map[*lang.Symbol]aotPrimitiveType, len(locals))
	for symbol, typ := range locals {
		copy[symbol] = typ
	}
	return copy
}

func unwrapAOTDo(node *ast.Node) *ast.Node {
	if node.Op != ast.OpDo {
		return node
	}
	doNode := node.Sub.(*ast.DoNode)
	if len(doNode.Statements) != 0 {
		return node
	}
	return doNode.Ret
}

type aotTypedLocal struct {
	name string
	typ  aotPrimitiveType
}

func aotGoType(typ aotPrimitiveType) string {
	switch typ {
	case float64AOTPrimitive:
		return "float64"
	case boolAOTPrimitive:
		return "bool"
	default:
		return "int64"
	}
}
