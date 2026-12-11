package yum

import (
	"strconv"
	"strings"
)

// Line is one logical source line with its bullet depth.
type Line struct {
	Depth  int
	Num    int
	Tokens []Token
	Raw    string
}

// splitBullets counts leading bullet marks and returns the rest of the line.
// Spaces and tabs are ignored, so any indentation style works.
func splitBullets(line string) (depth int, rest string) {
	rs := []rune(line)
	i := 0
	for i < len(rs) && (rs[i] == ' ' || rs[i] == '\t') {
		i++
	}
	for i < len(rs) {
		if rs[i] == '•' {
			depth++
			i++
			continue
		}
		if rs[i] == ' ' || rs[i] == '\t' {
			i++
			continue
		}
		break
	}
	return depth, string(rs[i:])
}

func parseProgram(src string) ([]Node, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	rawLines := strings.Split(src, "\n")

	var lines []Line
	for idx, raw := range rawLines {
		depth, rest := splitBullets(raw)
		toks, err := lexLine(rest, idx+1)
		if err != nil {
			return nil, err
		}
		if len(toks) == 1 && toks[0].Kind == EOF {
			continue // blank line or comment
		}
		toks = toks[:len(toks)-1] // drop EOF
		lines = append(lines, Line{Depth: depth, Num: idx + 1, Tokens: toks, Raw: raw})
	}

	p := &lineParser{lines: lines}
	return p.build()
}

type lineParser struct {
	lines []Line
}

func (p *lineParser) build() ([]Node, error) {
	root := []Node{}
	// stack[d] is where lines of depth d are appended.
	stack := []*[]Node{&root}

	for _, ln := range p.lines {
		d := ln.Depth
		if d > len(stack)-1 {
			return nil, newErr(ln.Num, "unexpected bullet depth %d (no block was opened for it)", d)
		}
		stack = stack[:d+1]
		container := stack[d]

		if isOpener(ln.Tokens) {
			node, body, appendNode, err := p.parseOpener(ln, *container)
			if err != nil {
				return nil, err
			}
			if appendNode {
				*container = append(*container, node)
			}
			stack = append(stack, body)
		} else {
			nodes, err := parseSimpleLine(ln)
			if err != nil {
				return nil, err
			}
			*container = append(*container, nodes...)
		}
	}
	return root, nil
}

func isOpener(toks []Token) bool {
	return len(toks) > 0 && toks[len(toks)-1].Kind == COLON
}

// headerFiller are words that may appear inside a block header and are ignored.
// "of" is excluded because it is also a real keyword in `for each ... of ...`.
var headerFiller = map[string]bool{
	"the": true,
	"a":   true,
	"an":  true,
}

func stripHeaderFiller(toks []Token) []Token {
	out := make([]Token, 0, len(toks))
	for _, t := range toks {
		if t.Kind == NAME && headerFiller[t.Text] {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (p *lineParser) ifChain(ln Line, container []Node) (*IfNode, error) {
	if len(container) == 0 {
		return nil, newErr(ln.Num, "`or if` / `otherwise` without a matching `if`")
	}
	ifn, ok := container[len(container)-1].(*IfNode)
	if !ok {
		return nil, newErr(ln.Num, "`or if` / `otherwise` without a matching `if`")
	}
	return ifn, nil
}

func (p *lineParser) parseOpener(ln Line, container []Node) (Node, *[]Node, bool, error) {
	toks := ln.Tokens
	h := stripHeaderFiller(toks[:len(toks)-1]) // drop the colon, ignore the/a/an
	if len(h) == 0 {
		return nil, nil, false, newErr(ln.Num, "empty block opener")
	}
	if h[0].Kind != NAME {
		return nil, nil, false, newErr(ln.Num, "expected a block keyword")
	}

	switch h[0].Text {
	case "if":
		cond, err := parseExprTokens(h[1:], ln.Num)
		if err != nil {
			return nil, nil, false, err
		}
		n := &IfNode{Line: ln.Num}
		n.Branches = append(n.Branches, Branch{Cond: cond})
		return n, &n.Branches[len(n.Branches)-1].Body, true, nil

	case "or":
		ifn, err := p.ifChain(ln, container)
		if err != nil {
			return nil, nil, false, err
		}
		if len(h) < 2 || h[1].Kind != NAME {
			return nil, nil, false, newErr(ln.Num, "expected `or if` after `or`")
		}
		if ifn.HasElse {
			return nil, nil, false, newErr(ln.Num, "`or if` after `otherwise`")
		}
		switch h[1].Text {
		case "if":
			cond, err := parseExprTokens(h[2:], ln.Num)
			if err != nil {
				return nil, nil, false, err
			}
			ifn.Branches = append(ifn.Branches, Branch{Cond: cond})
			return ifn, &ifn.Branches[len(ifn.Branches)-1].Body, false, nil
		case "else":
			return nil, nil, false, newErr(ln.Num, "`or else` is not Yum — write `otherwise`")
		}
		return nil, nil, false, newErr(ln.Num, "expected `or if` after `or`")

	case "otherwise":
		ifn, err := p.ifChain(ln, container)
		if err != nil {
			return nil, nil, false, err
		}
		if len(h) != 1 {
			return nil, nil, false, newErr(ln.Num, "unexpected tokens after `otherwise`")
		}
		if ifn.HasElse {
			return nil, nil, false, newErr(ln.Num, "`otherwise` after `otherwise`")
		}
		ifn.HasElse = true
		return ifn, &ifn.ElseBody, false, nil

	case "else":
		return nil, nil, false, newErr(ln.Num, "`else` is not Yum — write `or if` or `otherwise`")

	case "while":
		cond, err := parseExprTokens(h[1:], ln.Num)
		if err != nil {
			return nil, nil, false, err
		}
		n := &WhileNode{Cond: cond, Line: ln.Num}
		return n, &n.Body, true, nil

	case "for":
		if len(h) >= 2 && h[1].Kind == NAME && h[1].Text == "each" {
			if len(h) < 5 || h[2].Kind != VAR || h[3].Kind != NAME {
				return nil, nil, false, newErr(ln.Num, "expected `for each $name in $list:`")
			}
			if h[3].Text != "in" && h[3].Text != "of" {
				return nil, nil, false, newErr(ln.Num, "expected `in` after the loop variable")
			}
			list, err := parseExprTokens(h[4:], ln.Num)
			if err != nil {
				return nil, nil, false, err
			}
			n := &ForEachNode{Var: h[2].Text, List: list, Line: ln.Num}
			return n, &n.Body, true, nil
		}
		if len(h) >= 4 && h[1].Kind == VAR && h[2].Kind == NAME && h[2].Text == "from" {
			ep := &exprParser{toks: h[3:]}
			from, err := ep.parseExpr()
			if err != nil {
				return nil, nil, false, err
			}
			ep.skipFiller()
			if !ep.matchWord("to") {
				return nil, nil, false, newErr(ln.Num, "expected `to` in range loop")
			}
			to, err := ep.parseExpr()
			if err != nil {
				return nil, nil, false, err
			}
			ep.skipFiller()
			if ep.i != len(ep.toks) {
				return nil, nil, false, newErr(ln.Num, "unexpected token %s", tokenText(ep.toks[ep.i]))
			}
			n := &ForRangeNode{Var: h[1].Text, From: from, To: to, Line: ln.Num}
			return n, &n.Body, true, nil
		}
		return nil, nil, false, newErr(ln.Num, "expected `for each $name in $list:` or `for $i from A to B:`")

	case "repeat":
		ep := &exprParser{toks: h[1:]}
		count, err := ep.parseExpr()
		if err != nil {
			return nil, nil, false, err
		}
		ep.skipFiller()
		if !ep.matchWord("times") {
			return nil, nil, false, newErr(ln.Num, "expected `times` in repeat loop")
		}
		ep.skipFiller()
		if ep.i != len(ep.toks) {
			return nil, nil, false, newErr(ln.Num, "unexpected token %s", tokenText(ep.toks[ep.i]))
		}
		n := &RepeatNode{Count: count, Line: ln.Num}
		return n, &n.Body, true, nil

	case "make":
		if len(h) < 3 || h[1].Kind != NAME || h[1].Text != "function" {
			return nil, nil, false, newErr(ln.Num, "expected `make function name(...):`")
		}
		if h[2].Kind != NAME {
			return nil, nil, false, newErr(ln.Num, "expected a function name")
		}
		name := h[2].Text
		i := 3
		if i >= len(h) || h[i].Kind != LPAREN {
			return nil, nil, false, newErr(ln.Num, "expected `(` after the function name")
		}
		i++
		var params []string
		if i < len(h) && h[i].Kind == RPAREN {
			i++
		} else {
			for {
				if i >= len(h) || h[i].Kind != VAR {
					return nil, nil, false, newErr(ln.Num, "function parameters must be variables like $name")
				}
				params = append(params, h[i].Text)
				i++
				if i < len(h) && h[i].Kind == COMMA {
					i++
					continue
				}
				break
			}
			if i >= len(h) || h[i].Kind != RPAREN {
				return nil, nil, false, newErr(ln.Num, "expected `)` after the function parameters")
			}
			i++
		}
		if i != len(h) {
			return nil, nil, false, newErr(ln.Num, "unexpected token after the function signature")
		}
		n := &FuncNode{Name: name, Params: params, Line: ln.Num}
		return n, &n.Body, true, nil
	}

	return nil, nil, false, newErr(ln.Num, "unknown block keyword %q", h[0].Text)
}

// parseSimpleLine splits a line into statements at top-level commas/periods and
// parses each one.
func parseSimpleLine(ln Line) ([]Node, error) {
	var stmts [][]Token
	var cur []Token
	depth := 0

	for _, t := range ln.Tokens {
		switch t.Kind {
		case LPAREN, LBRACK:
			depth++
			cur = append(cur, t)
		case RPAREN, RBRACK:
			depth--
			cur = append(cur, t)
		case COMMA:
			if depth == 0 {
				if len(cur) > 0 {
					stmts = append(stmts, cur)
					cur = nil
				}
			} else {
				cur = append(cur, t)
			}
		case DOT:
			if depth == 0 {
				if len(cur) > 0 {
					stmts = append(stmts, cur)
					cur = nil
				}
			} else {
				cur = append(cur, t)
			}
		default:
			cur = append(cur, t)
		}
	}
	if len(cur) > 0 {
		stmts = append(stmts, cur)
	}

	var out []Node
	for _, s := range stmts {
		n, err := parseSimpleStmt(s, ln.Num)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func parseSimpleStmt(toks []Token, line int) (Node, error) {
	if len(toks) == 0 {
		return nil, newErr(line, "empty statement")
	}

	// $name = expression
	if toks[0].Kind == VAR && len(toks) >= 2 && toks[1].Kind == ASSIGN {
		val, err := parseExprTokens(toks[2:], line)
		if err != nil {
			return nil, err
		}
		return &AssignNode{Name: toks[0].Text, Value: val, Line: line}, nil
	}

	if toks[0].Kind == NAME {
		switch toks[0].Text {
		case "make":
			// `make(...)` can still be an ordinary call.
			if !(len(toks) > 1 && toks[1].Kind == LPAREN) {
				return parseDeclaration(toks, line)
			}
		case "add":
			// `add(...)` is a normal call; `add $x to $list` mutates a list.
			if !(len(toks) > 1 && toks[1].Kind == LPAREN) {
				return parseListMutation(toks, line, "add", "to")
			}
		case "remove":
			if !(len(toks) > 1 && toks[1].Kind == LPAREN) {
				return parseListMutation(toks, line, "remove", "from")
			}
		case "give":
			ep := &exprParser{toks: toks[1:]}
			v, err := ep.parseExpr()
			if err != nil {
				return nil, err
			}
			ep.skipFiller()
			if !ep.matchWord("back") {
				return nil, newErr(line, "expected `back` after `give`")
			}
			ep.skipFiller()
			if ep.i != len(ep.toks) {
				return nil, newErr(line, "unexpected token %s after `back`", tokenText(ep.toks[ep.i]))
			}
			return &ReturnNode{Value: v, Line: line}, nil

		case "stop":
			if len(toks) != 1 {
				return nil, newErr(line, "unexpected token after `stop`")
			}
			return &StopNode{Line: line}, nil

		case "skip":
			if len(toks) != 1 {
				return nil, newErr(line, "unexpected token after `skip`")
			}
			return &SkipNode{Line: line}, nil
		}
	}

	e, err := parseExprTokens(toks, line)
	if err != nil {
		return nil, err
	}
	return &ExprStmt{X: e, Line: line}, nil
}

// declarationTypes maps the English type words to the runtime checks they
// enforce. `string` is accepted as a synonym for `text`.
var declarationTypes = map[string]string{
	"number":  "number",
	"text":    "text",
	"string":  "text",
	"boolean": "boolean",
	"list":    "list",
}

// parseDeclaration parses the optional explicit form:
//
//	make a number called $count set to 0.
//	make a text variable named $name which has "Ada".
func parseDeclaration(toks []Token, line int) (Node, error) {
	i := 1

	if i < len(toks) && toks[i].Kind == NAME && toks[i].Text == "function" {
		return nil, newErr(line, "expected `make function name(...):` (a function definition needs a colon and a block)")
	}

	for i < len(toks) && toks[i].Kind == NAME &&
		(toks[i].Text == "a" || toks[i].Text == "an" || toks[i].Text == "the") {
		i++
	}
	if i >= len(toks) || toks[i].Kind != NAME {
		return nil, newErr(line, "expected a type after `make` (number, text, boolean, or list)")
	}

	word := toks[i].Text
	if word == "whole" && i+1 < len(toks) && toks[i+1].Kind == NAME && toks[i+1].Text == "number" {
		return nil, newErr(line, "Yum has one number type, so use `number` instead of `whole number`")
	}
	typ, ok := declarationTypes[word]
	if !ok {
		switch word {
		case "int", "integer", "float", "double", "decimal":
			return nil, newErr(line, "Yum has one number type, so use `number` instead of `%s`", word)
		}
		return nil, newErr(line, "unknown type %q (use number, text, boolean, or list)", word)
	}
	i++

	if i < len(toks) && toks[i].Kind == NAME && toks[i].Text == "variable" {
		i++
	}
	if i >= len(toks) || toks[i].Kind != NAME || (toks[i].Text != "called" && toks[i].Text != "named") {
		return nil, newErr(line, "expected `called` or `named` after the type")
	}
	i++
	if i >= len(toks) || toks[i].Kind != VAR {
		return nil, newErr(line, "expected a variable name like $count")
	}
	name := toks[i].Text
	i++

	if i >= len(toks) || toks[i].Kind != NAME {
		return nil, newErr(line, "expected `set to` after $%s", name)
	}
	switch toks[i].Text {
	case "set":
		i++
		if i >= len(toks) || toks[i].Kind != NAME || toks[i].Text != "to" {
			return nil, newErr(line, "expected `to` after `set`")
		}
		i++
	case "with":
		i++
	case "which", "that":
		i++
		if i >= len(toks) || toks[i].Kind != NAME || toks[i].Text != "has" {
			return nil, newErr(line, "expected `has` after `%s`", toks[i-1].Text)
		}
		i++
	default:
		return nil, newErr(line, "expected `set to` after $%s", name)
	}

	val, err := parseExprTokens(toks[i:], line)
	if err != nil {
		return nil, err
	}
	return &DeclareNode{Name: name, Type: typ, Value: val, Line: line}, nil
}

func parseListMutation(toks []Token, line int, word, prep string) (Node, error) {
	ep := &exprParser{toks: toks[1:]}
	v, err := ep.parseExpr()
	if err != nil {
		return nil, err
	}
	ep.skipFiller()
	if !ep.matchWord(prep) {
		return nil, newErr(line, "expected `%s` in `%s ... %s ...`", prep, word, prep)
	}
	ep.skipFiller()
	if ep.i >= len(ep.toks) || ep.toks[ep.i].Kind != VAR {
		return nil, newErr(line, "expected a list variable after `%s`", prep)
	}
	name := ep.toks[ep.i].Text
	ep.i++
	ep.skipFiller()
	if ep.i != len(ep.toks) {
		return nil, newErr(line, "unexpected token %s", tokenText(ep.toks[ep.i]))
	}
	if word == "add" {
		return &AddToList{Value: v, List: name, Line: line}, nil
	}
	return &RemoveFromList{Value: v, List: name, Line: line}, nil
}

func parseExprTokens(toks []Token, line int) (Expr, error) {
	if len(toks) == 0 {
		return nil, newErr(line, "expected an expression")
	}
	ep := &exprParser{toks: toks}
	e, err := ep.parseExpr()
	if err != nil {
		return nil, err
	}
	ep.skipFiller()
	if ep.i != len(ep.toks) {
		t := ep.toks[ep.i]
		return nil, newErrAt(t.Line, t.Col, "unexpected token %s", tokenText(t))
	}
	return e, nil
}

func tokenText(t Token) string {
	if t.Kind == EOF {
		return "end of line"
	}
	if t.Text == "" {
		return "punctuation"
	}
	return "`" + t.Text + "`"
}

// ---- Expression parser ----

var fillerWords = map[string]bool{
	"the": true,
	"a":   true,
	"an":  true,
	"of":  true,
}

type exprParser struct {
	toks []Token
	i    int
}

func (p *exprParser) skipFiller() {
	for p.i < len(p.toks) && p.toks[p.i].Kind == NAME && fillerWords[p.toks[p.i].Text] {
		p.i++
	}
}

func (p *exprParser) matchWord(w string) bool {
	if p.i < len(p.toks) && p.toks[p.i].Kind == NAME && p.toks[p.i].Text == w {
		p.i++
		return true
	}
	return false
}

func (p *exprParser) parseExpr() (Expr, error) {
	return p.parseOr()
}

func (p *exprParser) parseOr() (Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.matchWord("or") {
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Op: "or", L: left, R: right}
	}
	return left, nil
}

func (p *exprParser) parseAnd() (Expr, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.matchWord("and") {
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Op: "and", L: left, R: right}
	}
	return left, nil
}

func (p *exprParser) parseNot() (Expr, error) {
	if p.matchWord("not") {
		x, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &UnaryExpr{Op: "not", X: x}, nil
	}
	return p.parseComparison()
}

func (p *exprParser) parseComparison() (Expr, error) {
	left, err := p.parseSum()
	if err != nil {
		return nil, err
	}
	if !p.matchWord("is") {
		return left, nil
	}

	var op string
	switch {
	case p.matchWord("not"):
		if !p.matchWord("same") || !p.matchWord("as") {
			return nil, newErr(p.line(), "expected `is not same as`")
		}
		op = "!="
	case p.matchWord("same"):
		if !p.matchWord("as") {
			return nil, newErr(p.line(), "expected `is same as`")
		}
		op = "=="
	case p.matchWord("literally"):
		op = "is"
	case p.matchWord("more"):
		if !p.matchWord("than") {
			return nil, newErr(p.line(), "expected `is more than`")
		}
		op = ">"
	case p.matchWord("less"):
		if !p.matchWord("than") {
			return nil, newErr(p.line(), "expected `is less than`")
		}
		op = "<"
	case p.matchWord("bigger"):
		if !p.matchWord("than") {
			return nil, newErr(p.line(), "expected `is bigger than`")
		}
		op = ">"
	case p.matchWord("smaller"):
		if !p.matchWord("than") {
			return nil, newErr(p.line(), "expected `is smaller than`")
		}
		op = "<"
	case p.matchWord("at"):
		if p.matchWord("least") {
			op = ">="
		} else if p.matchWord("most") {
			op = "<="
		} else {
			return nil, newErr(p.line(), "expected `is at least` or `is at most`")
		}
	default:
		return nil, newErr(p.line(), "unknown comparison after `is`")
	}

	right, err := p.parseSum()
	if err != nil {
		return nil, err
	}
	return &BinaryExpr{Op: op, L: left, R: right}, nil
}

func (p *exprParser) parseSum() (Expr, error) {
	left, err := p.parseProduct()
	if err != nil {
		return nil, err
	}
	for p.i < len(p.toks) && p.toks[p.i].Kind == OP && (p.toks[p.i].Text == "+" || p.toks[p.i].Text == "-") {
		op := p.toks[p.i].Text
		p.i++
		right, err := p.parseProduct()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Op: op, L: left, R: right}
	}
	return left, nil
}

func (p *exprParser) parseProduct() (Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.i < len(p.toks) && p.toks[p.i].Kind == OP && (p.toks[p.i].Text == "*" || p.toks[p.i].Text == "/" || p.toks[p.i].Text == "%") {
		op := p.toks[p.i].Text
		p.i++
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Op: op, L: left, R: right}
	}
	return left, nil
}

func (p *exprParser) parseUnary() (Expr, error) {
	if p.i < len(p.toks) && p.toks[p.i].Kind == OP && p.toks[p.i].Text == "-" {
		p.i++
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &UnaryExpr{Op: "neg", X: x}, nil
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (Expr, error) {
	p.skipFiller()
	if p.i >= len(p.toks) {
		return nil, newErr(p.line(), "expected a value")
	}
	t := p.toks[p.i]

	switch t.Kind {
	case NUMBER:
		p.i++
		return parseNumberToken(t)

	case STRING:
		p.i++
		return &StringExpr{Raw: t.Text}, nil

	case VAR:
		p.i++
		return &VarExpr{Name: t.Text}, nil

	case LPAREN:
		p.i++
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		p.skipFiller()
		if p.i >= len(p.toks) || p.toks[p.i].Kind != RPAREN {
			return nil, newErr(p.line(), "expected `)`")
		}
		p.i++
		return e, nil

	case LBRACK:
		p.i++
		var items []Expr
		if p.i < len(p.toks) && p.toks[p.i].Kind == RBRACK {
			p.i++
			return &ListExpr{}, nil
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			items = append(items, e)
			if p.i < len(p.toks) && p.toks[p.i].Kind == COMMA {
				p.i++
				continue
			}
			break
		}
		if p.i >= len(p.toks) || p.toks[p.i].Kind != RBRACK {
			return nil, newErr(p.line(), "expected `]`")
		}
		p.i++
		return &ListExpr{Items: items}, nil

	case NAME:
		switch t.Text {
		case "true":
			p.i++
			return &BoolExpr{Val: true}, nil
		case "false":
			p.i++
			return &BoolExpr{Val: false}, nil
		case "nothing":
			p.i++
			return &NilExpr{}, nil
		}
		// function call: name(...)
		if p.i+1 < len(p.toks) && p.toks[p.i+1].Kind == LPAREN {
			name := t.Text
			p.i += 2
			var args []Expr
			if p.i < len(p.toks) && p.toks[p.i].Kind == RPAREN {
				p.i++
				return &CallExpr{Name: name}, nil
			}
			for {
				e, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				args = append(args, e)
				if p.i < len(p.toks) && p.toks[p.i].Kind == COMMA {
					p.i++
					continue
				}
				break
			}
			if p.i >= len(p.toks) || p.toks[p.i].Kind != RPAREN {
				return nil, newErr(p.line(), "expected `)` after arguments")
			}
			p.i++
			return &CallExpr{Name: name, Args: args}, nil
		}

		switch t.Text {
		case "length":
			p.i++
			if !p.matchWord("of") {
				return nil, newErr(p.line(), "expected `of` after `length`")
			}
			x, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &LengthExpr{X: x}, nil

		case "first":
			p.i++
			if !p.matchWord("item") {
				return nil, newErr(p.line(), "expected `first item of $list`")
			}
			if !p.matchWord("of") {
				return nil, newErr(p.line(), "expected `of` in `first item of $list`")
			}
			list, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &ItemExpr{List: list, Index: &NumberExpr{IsInt: true, I: 1}}, nil

		case "last":
			p.i++
			if !p.matchWord("item") {
				return nil, newErr(p.line(), "expected `last item of $list`")
			}
			if !p.matchWord("of") {
				return nil, newErr(p.line(), "expected `of` in `last item of $list`")
			}
			list, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &ItemExpr{List: list, Last: true}, nil

		case "item":
			p.i++
			idx, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			if !p.matchWord("of") {
				return nil, newErr(p.line(), "expected `of` in `item N of $list`")
			}
			list, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &ItemExpr{List: list, Index: idx}, nil

		case "join":
			p.i++
			list, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			if !p.matchWord("with") {
				return nil, newErr(p.line(), "expected `with` in `join $list with $sep`")
			}
			sep, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &JoinExpr{List: list, Sep: sep}, nil
		}

		return nil, newErrAt(t.Line, t.Col, "unknown word %q (variables need a $ prefix)", t.Text)
	}

	return nil, newErr(p.line(), "unexpected token %s", tokenText(t))
}

func (p *exprParser) line() int {
	if p.i < len(p.toks) {
		return p.toks[p.i].Line
	}
	if len(p.toks) > 0 {
		return p.toks[len(p.toks)-1].Line
	}
	return 0
}

func parseNumberToken(t Token) (Expr, error) {
	if strings.ContainsRune(t.Text, '.') {
		f, err := strconv.ParseFloat(t.Text, 64)
		if err != nil {
			return nil, newErrAt(t.Line, t.Col, "number %q is out of range", t.Text)
		}
		return &NumberExpr{IsInt: false, F: f}, nil
	}
	i, err := strconv.ParseInt(t.Text, 10, 64)
	if err != nil {
		return nil, newErrAt(t.Line, t.Col, "number %q is too large", t.Text)
	}
	return &NumberExpr{IsInt: true, I: i}, nil
}
