package yum

import (
	"math"
	"strconv"
	"strings"
)

// Value is any Yum runtime value: nil, bool, int64, float64, string, *List,
// or *Function.
type Value = any

// List is a mutable, reference-typed ordered collection. Variables hold the
// same *List, so aliases see mutations and `is literally` compares pointers.
type List struct {
	Items []Value
}

type Function struct {
	Name   string
	Params []string
	Body   []Node
	Env    *Env
}

type Env struct {
	vars   map[string]Value
	types  map[string]string
	parent *Env
}

func NewEnv(parent *Env) *Env {
	return &Env{vars: map[string]Value{}, types: map[string]string{}, parent: parent}
}

func (e *Env) Get(name string) (Value, bool) {
	for c := e; c != nil; c = c.parent {
		if v, ok := c.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

// TypeOf reports the declared type of a variable, if it has one. It stops at
// the scope that owns the variable, so an inner untyped variable can shadow an
// outer typed one.
func (e *Env) TypeOf(name string) (string, bool) {
	for c := e; c != nil; c = c.parent {
		if _, ok := c.vars[name]; ok {
			t, ok := c.types[name]
			return t, ok
		}
	}
	return "", false
}

func (e *Env) Set(name string, v Value) {
	for c := e; c != nil; c = c.parent {
		if _, ok := c.vars[name]; ok {
			c.vars[name] = v
			return
		}
	}
	e.vars[name] = v
}

func (e *Env) Define(name string, v Value) {
	e.vars[name] = v
	delete(e.types, name)
}

func (e *Env) DefineTyped(name, typ string, v Value) {
	e.vars[name] = v
	e.types[name] = typ
}

type Interp struct {
	out      []string
	steps    int
	limit    int
	depth    int
	maxDepth int
	ask      func(string) string
}

type returnSignal struct{ val Value }

func (s *returnSignal) Error() string { return "return" }

type stopSignal struct{}

func (s *stopSignal) Error() string { return "stop" }

type skipSignal struct{}

func (s *skipSignal) Error() string { return "skip" }

func (in *Interp) tick(line int) error {
	in.steps++
	if in.steps > in.limit {
		return newErr(line, "possible infinite loop (step limit reached)")
	}
	return nil
}

func (in *Interp) execBlock(nodes []Node, env *Env) error {
	for _, n := range nodes {
		if err := in.exec(n, env); err != nil {
			return err
		}
	}
	return nil
}

func isStop(err error) bool { _, ok := err.(*stopSignal); return ok }
func isSkip(err error) bool { _, ok := err.(*skipSignal); return ok }

func (in *Interp) exec(n Node, env *Env) error {
	switch node := n.(type) {
	case *AssignNode:
		if err := in.tick(node.Line); err != nil {
			return err
		}
		v, err := in.evalExpr(node.Value, env, node.Line)
		if err != nil {
			return err
		}
		if typ, ok := env.TypeOf(node.Name); ok {
			if err := checkDeclaredType(typ, v, node.Name, node.Line); err != nil {
				return err
			}
		}
		env.Set(node.Name, v)
		return nil

	case *DeclareNode:
		if err := in.tick(node.Line); err != nil {
			return err
		}
		v, err := in.evalExpr(node.Value, env, node.Line)
		if err != nil {
			return err
		}
		if err := checkDeclaredType(node.Type, v, node.Name, node.Line); err != nil {
			return err
		}
		env.DefineTyped(node.Name, node.Type, v)
		return nil

	case *ExprStmt:
		if err := in.tick(node.Line); err != nil {
			return err
		}
		_, err := in.evalExpr(node.X, env, node.Line)
		return err

	case *ReturnNode:
		v, err := in.evalExpr(node.Value, env, node.Line)
		if err != nil {
			return err
		}
		return &returnSignal{val: v}

	case *StopNode:
		return &stopSignal{}

	case *SkipNode:
		return &skipSignal{}

	case *AddToList:
		if err := in.tick(node.Line); err != nil {
			return err
		}
		v, err := in.evalExpr(node.Value, env, node.Line)
		if err != nil {
			return err
		}
		list, err := in.listVar(env, node.List, node.Line)
		if err != nil {
			return err
		}
		list.Items = append(list.Items, v)
		return nil

	case *RemoveFromList:
		if err := in.tick(node.Line); err != nil {
			return err
		}
		v, err := in.evalExpr(node.Value, env, node.Line)
		if err != nil {
			return err
		}
		list, err := in.listVar(env, node.List, node.Line)
		if err != nil {
			return err
		}
		for i, item := range list.Items {
			if equalValues(item, v) {
				list.Items = append(list.Items[:i], list.Items[i+1:]...)
				return nil
			}
		}
		return newErr(node.Line, "cannot remove a value that is not in $%s", node.List)

	case *IfNode:
		for _, br := range node.Branches {
			if err := in.tick(node.Line); err != nil {
				return err
			}
			cv, err := in.evalExpr(br.Cond, env, node.Line)
			if err != nil {
				return err
			}
			if truthy(cv) {
				return in.execBlock(br.Body, env)
			}
		}
		if node.HasElse {
			return in.execBlock(node.ElseBody, env)
		}
		return nil

	case *WhileNode:
		for {
			if err := in.tick(node.Line); err != nil {
				return err
			}
			cv, err := in.evalExpr(node.Cond, env, node.Line)
			if err != nil {
				return err
			}
			if !truthy(cv) {
				break
			}
			if err := in.execBlock(node.Body, env); err != nil {
				if isStop(err) {
					break
				}
				if isSkip(err) {
					continue
				}
				return err
			}
		}
		return nil

	case *ForEachNode:
		lv, err := in.evalExpr(node.List, env, node.Line)
		if err != nil {
			return err
		}
		list, ok := lv.(*List)
		if !ok {
			return newErr(node.Line, "for each needs a list, got %s", typeName(lv))
		}
		iter := NewEnv(env)
		iter.Define(node.Var, nil)
		for _, item := range list.Items {
			if err := in.tick(node.Line); err != nil {
				return err
			}
			iter.vars[node.Var] = item
			if err := in.execBlock(node.Body, iter); err != nil {
				if isStop(err) {
					break
				}
				if isSkip(err) {
					continue
				}
				return err
			}
		}
		return nil

	case *RepeatNode:
		cv, err := in.evalExpr(node.Count, env, node.Line)
		if err != nil {
			return err
		}
		n, err := toInt(cv, node.Line)
		if err != nil {
			return err
		}
		if n < 0 {
			return newErr(node.Line, "cannot repeat %d times", n)
		}
		for i := int64(0); i < n; i++ {
			if err := in.tick(node.Line); err != nil {
				return err
			}
			if err := in.execBlock(node.Body, env); err != nil {
				if isStop(err) {
					break
				}
				if isSkip(err) {
					continue
				}
				return err
			}
		}
		return nil

	case *ForRangeNode:
		fv, err := in.evalExpr(node.From, env, node.Line)
		if err != nil {
			return err
		}
		tv, err := in.evalExpr(node.To, env, node.Line)
		if err != nil {
			return err
		}
		from, err := toInt(fv, node.Line)
		if err != nil {
			return err
		}
		to, err := toInt(tv, node.Line)
		if err != nil {
			return err
		}
		iter := NewEnv(env)
		iter.Define(node.Var, nil)
		for i := from; i <= to; i++ {
			if err := in.tick(node.Line); err != nil {
				return err
			}
			iter.vars[node.Var] = i
			if err := in.execBlock(node.Body, iter); err != nil {
				if isStop(err) {
					break
				}
				if isSkip(err) {
					continue
				}
				return err
			}
		}
		return nil

	case *FuncNode:
		env.Define(node.Name, &Function{
			Name:   node.Name,
			Params: node.Params,
			Body:   node.Body,
			Env:    env,
		})
		return nil
	}

	return newErr(0, "unknown statement")
}

func (in *Interp) evalExpr(e Expr, env *Env, line int) (Value, error) {
	switch ex := e.(type) {
	case *NumberExpr:
		if ex.IsInt {
			return ex.I, nil
		}
		return ex.F, nil

	case *StringExpr:
		return interpolate(ex.Raw, env, line)

	case *VarExpr:
		v, ok := env.Get(ex.Name)
		if !ok {
			return nil, newErr(line, "unknown variable $%s", ex.Name)
		}
		return v, nil

	case *BoolExpr:
		return ex.Val, nil

	case *NilExpr:
		return nil, nil

	case *ListExpr:
		items := make([]Value, 0, len(ex.Items))
		for _, it := range ex.Items {
			v, err := in.evalExpr(it, env, line)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return &List{Items: items}, nil

	case *LengthExpr:
		v, err := in.evalExpr(ex.X, env, line)
		if err != nil {
			return nil, err
		}
		switch x := v.(type) {
		case *List:
			return int64(len(x.Items)), nil
		case string:
			return int64(len([]rune(x))), nil
		}
		return nil, newErr(line, "length needs a list or a string, got %s", typeName(v))

	case *ItemExpr:
		lv, err := in.evalExpr(ex.List, env, line)
		if err != nil {
			return nil, err
		}
		list, ok := lv.(*List)
		if !ok {
			return nil, newErr(line, "item needs a list, got %s", typeName(lv))
		}
		if ex.Last {
			if len(list.Items) == 0 {
				return nil, newErr(line, "cannot take the last item of an empty list")
			}
			return list.Items[len(list.Items)-1], nil
		}
		iv, err := in.evalExpr(ex.Index, env, line)
		if err != nil {
			return nil, err
		}
		n, err := toIndex(iv, line)
		if err != nil {
			return nil, err
		}
		if n < 1 || n > int64(len(list.Items)) {
			return nil, newErr(line, "item %d is out of range (list has %d item(s))", n, len(list.Items))
		}
		return list.Items[n-1], nil

	case *JoinExpr:
		lv, err := in.evalExpr(ex.List, env, line)
		if err != nil {
			return nil, err
		}
		sv, err := in.evalExpr(ex.Sep, env, line)
		if err != nil {
			return nil, err
		}
		list, ok := lv.(*List)
		if !ok {
			return nil, newErr(line, "join needs a list, got %s", typeName(lv))
		}
		sep, ok := sv.(string)
		if !ok {
			return nil, newErr(line, "join separator must be a string, got %s", typeName(sv))
		}
		parts := make([]string, len(list.Items))
		for i, item := range list.Items {
			parts[i] = formatValue(item, false)
		}
		return strings.Join(parts, sep), nil

	case *UnaryExpr:
		v, err := in.evalExpr(ex.X, env, line)
		if err != nil {
			return nil, err
		}
		switch ex.Op {
		case "not":
			return !truthy(v), nil
		case "neg":
			if i, ok := v.(int64); ok {
				return -i, nil
			}
			f, ok := asNumber(v)
			if !ok {
				return nil, newErr(line, "cannot negate %s", typeName(v))
			}
			return -f, nil
		}
		return nil, newErr(line, "unknown unary operator %q", ex.Op)

	case *BinaryExpr:
		if ex.Op == "and" {
			lv, err := in.evalExpr(ex.L, env, line)
			if err != nil {
				return nil, err
			}
			if !truthy(lv) {
				return false, nil
			}
			rv, err := in.evalExpr(ex.R, env, line)
			if err != nil {
				return nil, err
			}
			return truthy(rv), nil
		}
		if ex.Op == "or" {
			lv, err := in.evalExpr(ex.L, env, line)
			if err != nil {
				return nil, err
			}
			if truthy(lv) {
				return true, nil
			}
			rv, err := in.evalExpr(ex.R, env, line)
			if err != nil {
				return nil, err
			}
			return truthy(rv), nil
		}
		lv, err := in.evalExpr(ex.L, env, line)
		if err != nil {
			return nil, err
		}
		rv, err := in.evalExpr(ex.R, env, line)
		if err != nil {
			return nil, err
		}
		return in.binary(ex.Op, lv, rv, line)

	case *CallExpr:
		return in.call(ex, env, line)
	}

	return nil, newErr(line, "unknown expression")
}

func (in *Interp) binary(op string, a, b Value, line int) (Value, error) {
	switch op {
	case "==":
		return equalValues(a, b), nil
	case "!=":
		return !equalValues(a, b), nil
	case "is":
		return literally(a, b), nil
	case ">", "<", ">=", "<=":
		c, ok := compare(a, b)
		if !ok {
			return nil, newErr(line, "cannot compare %s with %s", typeName(a), typeName(b))
		}
		switch op {
		case ">":
			return c > 0, nil
		case "<":
			return c < 0, nil
		case ">=":
			return c >= 0, nil
		default:
			return c <= 0, nil
		}
	case "+", "-", "*":
		if op == "+" {
			if _, ok := a.(string); ok {
				return formatValue(a, false) + formatValue(b, false), nil
			}
			if _, ok := b.(string); ok {
				return formatValue(a, false) + formatValue(b, false), nil
			}
		}
		if ai, bi, ok := bothInt(a, b); ok {
			switch op {
			case "+":
				return ai + bi, nil
			case "-":
				return ai - bi, nil
			default:
				return ai * bi, nil
			}
		}
		fa, oka := asNumber(a)
		fb, okb := asNumber(b)
		if !oka || !okb {
			return nil, newErr(line, "cannot use %q with %s and %s", op, typeName(a), typeName(b))
		}
		switch op {
		case "+":
			return fa + fb, nil
		case "-":
			return fa - fb, nil
		default:
			return fa * fb, nil
		}
	case "/":
		fa, oka := asNumber(a)
		fb, okb := asNumber(b)
		if !oka || !okb {
			return nil, newErr(line, "cannot divide %s by %s", typeName(a), typeName(b))
		}
		if fb == 0 {
			return nil, newErr(line, "division by zero")
		}
		return fa / fb, nil
	case "%":
		if ai, bi, ok := bothInt(a, b); ok {
			if bi == 0 {
				return nil, newErr(line, "division by zero")
			}
			return ai % bi, nil
		}
		fa, oka := asNumber(a)
		fb, okb := asNumber(b)
		if !oka || !okb {
			return nil, newErr(line, "cannot take the remainder of %s and %s", typeName(a), typeName(b))
		}
		if fb == 0 {
			return nil, newErr(line, "division by zero")
		}
		return math.Mod(fa, fb), nil
	}
	return nil, newErr(line, "unknown operator %q", op)
}

func (in *Interp) call(ex *CallExpr, env *Env, line int) (Value, error) {
	args := make([]Value, len(ex.Args))
	for i, a := range ex.Args {
		v, err := in.evalExpr(a, env, line)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}

	if ex.Name == "say" {
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = formatValue(a, false)
		}
		in.out = append(in.out, strings.Join(parts, " "))
		return nil, nil
	}

	if ex.Name == "ask" {
		if len(args) > 1 {
			return nil, newErr(line, "ask takes at most one prompt, got %d", len(args))
		}
		prompt := ""
		if len(args) == 1 {
			prompt = formatValue(args[0], false)
		}
		if in.ask == nil {
			return "", nil
		}
		return in.ask(prompt), nil
	}

	fv, ok := env.Get(ex.Name)
	if !ok {
		return nil, newErr(line, "unknown function %s", ex.Name)
	}
	fn, ok := fv.(*Function)
	if !ok {
		return nil, newErr(line, "%s is not a function", ex.Name)
	}
	if len(args) != len(fn.Params) {
		return nil, newErr(line, "%s expects %d argument(s), got %d", ex.Name, len(fn.Params), len(args))
	}

	callEnv := NewEnv(fn.Env)
	for i, p := range fn.Params {
		callEnv.Define(p, args[i])
	}

	in.depth++
	if in.depth > in.maxDepth {
		in.depth--
		return nil, newErr(line, "too many nested function calls (limit %d)", in.maxDepth)
	}
	defer func() { in.depth-- }()

	err := in.execBlock(fn.Body, callEnv)
	if err != nil {
		if r, ok := err.(*returnSignal); ok {
			return r.val, nil
		}
		if isStop(err) {
			return nil, newErr(line, "`stop` can only be used inside a loop")
		}
		if isSkip(err) {
			return nil, newErr(line, "`skip` can only be used inside a loop")
		}
		return nil, err
	}
	return nil, nil
}

func interpolate(raw string, env *Env, line int) (string, error) {
	rs := []rune(raw)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		if rs[i] == 0 { // next rune is literal
			if i+1 < len(rs) {
				i++
				b.WriteRune(rs[i])
			}
			continue
		}
		if rs[i] != '$' {
			b.WriteRune(rs[i])
			continue
		}
		j := i + 1
		for j < len(rs) && isNameRune(rs[j]) {
			j++
		}
		if j == i+1 {
			return "", newErr(line, "expected a variable name after $ in a string")
		}
		name := string(rs[i+1 : j])
		v, ok := env.Get(name)
		if !ok {
			return "", newErr(line, "unknown variable $%s in string", name)
		}
		b.WriteString(formatValue(v, false))
		i = j - 1
	}
	return b.String(), nil
}

func truthy(v Value) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case *List:
		return len(x.Items) > 0
	}
	return true
}

func asNumber(v Value) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func bothInt(a, b Value) (int64, int64, bool) {
	ai, aok := a.(int64)
	bi, bok := b.(int64)
	return ai, bi, aok && bok
}

func toInt(v Value, line int) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case float64:
		return int64(x), nil
	}
	return 0, newErr(line, "expected a number, got %s", typeName(v))
}

func toIndex(v Value, line int) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case float64:
		if x != math.Trunc(x) {
			return 0, newErr(line, "item numbers must be whole numbers, got %s", formatValue(x, false))
		}
		return int64(x), nil
	}
	return 0, newErr(line, "expected a number, got %s", typeName(v))
}

func (in *Interp) listVar(env *Env, name string, line int) (*List, error) {
	v, ok := env.Get(name)
	if !ok {
		return nil, newErr(line, "unknown variable $%s", name)
	}
	l, ok := v.(*List)
	if !ok {
		return nil, newErr(line, "$%s is not a list (it is %s)", name, typeName(v))
	}
	return l, nil
}

func compare(a, b Value) (int, bool) {
	sa, aok := a.(string)
	sb, bok := b.(string)
	if aok && bok {
		switch {
		case sa < sb:
			return -1, true
		case sa > sb:
			return 1, true
		default:
			return 0, true
		}
	}
	fa, aok2 := asNumber(a)
	fb, bok2 := asNumber(b)
	if aok2 && bok2 {
		switch {
		case fa < fb:
			return -1, true
		case fa > fb:
			return 1, true
		default:
			return 0, true
		}
	}
	return 0, false
}

func equalValues(a, b Value) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case int64:
		switch y := b.(type) {
		case int64:
			return x == y
		case float64:
			return float64(x) == y
		}
		return false
	case float64:
		switch y := b.(type) {
		case int64:
			return x == float64(y)
		case float64:
			return x == y
		}
		return false
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *List:
		y, ok := b.(*List)
		if !ok || len(x.Items) != len(y.Items) {
			return false
		}
		for i := range x.Items {
			if !equalValues(x.Items[i], y.Items[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func literally(a, b Value) bool {
	la, aok := a.(*List)
	lb, bok := b.(*List)
	if aok && bok {
		return la == lb
	}
	// For immutable values, identity is value equality.
	return equalValues(a, b)
}

func typeName(v Value) string {
	switch v.(type) {
	case nil:
		return "nothing"
	case bool:
		return "boolean"
	case int64, float64:
		return "number"
	case string:
		return "string"
	case *List:
		return "list"
	case *Function:
		return "function"
	}
	return "value"
}

// checkDeclaredType enforces the optional type on a `make ...` declaration.
// Untyped variables still change type freely.
func checkDeclaredType(typ string, v Value, name string, line int) error {
	ok := false
	switch typ {
	case "number":
		switch v.(type) {
		case int64, float64:
			ok = true
		}
	case "text":
		_, ok = v.(string)
	case "boolean":
		_, ok = v.(bool)
	case "list":
		_, ok = v.(*List)
	}
	if ok {
		return nil
	}
	return newErr(line, "$%s is a %s variable, so it cannot hold %s", name, typ, valueNoun(v))
}

func valueNoun(v Value) string {
	switch v.(type) {
	case nil:
		return "nothing"
	case bool:
		return "a boolean"
	case int64, float64:
		return "a number"
	case string:
		return "text"
	case *List:
		return "a list"
	case *Function:
		return "a function"
	}
	return "that value"
}

func formatValue(v Value, nested bool) string {
	switch x := v.(type) {
	case nil:
		return "nothing"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case string:
		if nested {
			return strconv.Quote(x)
		}
		return x
	case *List:
		parts := make([]string, len(x.Items))
		for i, e := range x.Items {
			parts[i] = formatValue(e, true)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Function:
		return "<function " + x.Name + ">"
	}
	return ""
}
