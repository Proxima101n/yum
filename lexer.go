package yum

import (
	"strings"
	"unicode"
)

type TokKind int

const (
	EOF TokKind = iota
	NUMBER
	STRING
	NAME
	VAR
	OP
	ASSIGN
	LPAREN
	RPAREN
	LBRACK
	RBRACK
	COMMA
	DOT
	COLON
)

type Token struct {
	Kind TokKind
	Text string
	Line int
	Col  int
}

func isNameStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isNameRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// lexLine turns one logical line into tokens. It handles strings, variables,
// numbers, comments, and punctuation. Bullets have already been stripped.
func lexLine(s string, line int) ([]Token, error) {
	rs := []rune(s)
	var toks []Token
	i := 0
	col := 1

	for i < len(rs) {
		c := rs[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '•':
			i++
			col++

		case c == '#':
			i = len(rs)

		case c >= '0' && c <= '9':
			start := i
			for i < len(rs) && rs[i] >= '0' && rs[i] <= '9' {
				i++
				col++
			}
			if i+1 < len(rs) && rs[i] == '.' && rs[i+1] >= '0' && rs[i+1] <= '9' {
				i++
				col++
				for i < len(rs) && rs[i] >= '0' && rs[i] <= '9' {
					i++
					col++
				}
			}
			toks = append(toks, Token{Kind: NUMBER, Text: string(rs[start:i]), Line: line, Col: col})

		case c == '"' || c == '\'':
			quote := c
			i++
			col++
			var b strings.Builder
			closed := false
			for i < len(rs) {
				if rs[i] == '\\' && i+1 < len(rs) {
					n := rs[i+1]
					switch n {
					case 'n':
						b.WriteRune('\n')
					case 't':
						b.WriteRune('\t')
					case '\\':
						b.WriteRune('\\')
					case '"':
						b.WriteRune('"')
					case '\'':
						b.WriteRune('\'')
					case '$':
						// NUL escapes the next rune during interpolation,
						// so `\$` becomes a literal dollar sign.
						b.WriteRune(0)
						b.WriteRune('$')
					default:
						return nil, newErrAt(line, col, "unknown escape `\\%c`", n)
					}
					i += 2
					col += 2
					continue
				}
				if rs[i] == quote {
					i++
					col++
					closed = true
					break
				}
				if rs[i] == 0 {
					// Escape a literal NUL so interpolation can tell it apart.
					b.WriteRune(0)
					b.WriteRune(0)
					i++
					col++
					continue
				}
				b.WriteRune(rs[i])
				i++
				col++
			}
			if !closed {
				return nil, newErrAt(line, col, "unterminated string")
			}
			toks = append(toks, Token{Kind: STRING, Text: b.String(), Line: line, Col: col})

		case c == '$':
			i++
			col++
			start := i
			for i < len(rs) && isNameRune(rs[i]) {
				i++
				col++
			}
			if i == start {
				return nil, newErrAt(line, col, "expected a variable name after $")
			}
			toks = append(toks, Token{Kind: VAR, Text: string(rs[start:i]), Line: line, Col: col})

		case isNameStart(c):
			start := i
			for i < len(rs) && isNameRune(rs[i]) {
				i++
				col++
			}
			toks = append(toks, Token{Kind: NAME, Text: string(rs[start:i]), Line: line, Col: col})

		case c == '+' || c == '-' || c == '*' || c == '/' || c == '%':
			toks = append(toks, Token{Kind: OP, Text: string(c), Line: line, Col: col})
			i++
			col++

		case c == '=':
			toks = append(toks, Token{Kind: ASSIGN, Text: "=", Line: line, Col: col})
			i++
			col++

		case c == '(':
			toks = append(toks, Token{Kind: LPAREN, Text: "(", Line: line, Col: col})
			i++
			col++

		case c == ')':
			toks = append(toks, Token{Kind: RPAREN, Text: ")", Line: line, Col: col})
			i++
			col++

		case c == '[':
			toks = append(toks, Token{Kind: LBRACK, Text: "[", Line: line, Col: col})
			i++
			col++

		case c == ']':
			toks = append(toks, Token{Kind: RBRACK, Text: "]", Line: line, Col: col})
			i++
			col++

		case c == ',':
			toks = append(toks, Token{Kind: COMMA, Text: ",", Line: line, Col: col})
			i++
			col++

		case c == '.':
			toks = append(toks, Token{Kind: DOT, Text: ".", Line: line, Col: col})
			i++
			col++

		case c == ':':
			toks = append(toks, Token{Kind: COLON, Text: ":", Line: line, Col: col})
			i++
			col++

		default:
			return nil, newErrAt(line, col, "unexpected character %q", string(c))
		}
	}

	toks = append(toks, Token{Kind: EOF, Line: line, Col: col})
	return toks, nil
}
