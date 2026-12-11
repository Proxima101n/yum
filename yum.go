package yum

import (
	"fmt"
	"strings"
)

// Version is the language/interpreter version.
const Version = "1.1.0"

// Diag is a single diagnostic for the editor.
type Diag struct {
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Msg  string `json:"msg"`
}

// Result is what Run hands back to the browser or CLI.
type Result struct {
	Output string `json:"output"`
	Errors []Diag `json:"errors"`
}

// YumError carries a source line with a message.
type YumError struct {
	Line int
	Col  int
	Msg  string
}

func (e *YumError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

func newErr(line int, format string, args ...any) error {
	return &YumError{Line: line, Msg: fmt.Sprintf(format, args...)}
}

func newErrAt(line, col int, format string, args ...any) error {
	return &YumError{Line: line, Col: col, Msg: fmt.Sprintf(format, args...)}
}

// Run parses and executes a Yum program with no interactive input.
func Run(src string) Result {
	return RunWithIO(src, nil)
}

// RunWithIO parses and executes a Yum program. ask is called for each
// `ask(...)` expression; if nil, ask returns an empty string.
func RunWithIO(src string, ask func(string) string) Result {
	return runProgram(src, NewEnv(nil), ask)
}

// Session keeps variables and functions between runs, for a REPL.
type Session struct {
	env *Env
	ask func(string) string
}

// NewSession makes a session with its own global scope.
func NewSession(ask func(string) string) *Session {
	return &Session{env: NewEnv(nil), ask: ask}
}

// Run executes one chunk in the session's scope.
func (s *Session) Run(src string) Result {
	return runProgram(src, s.env, s.ask)
}

func runProgram(src string, env *Env, ask func(string) string) (res Result) {
	in := &Interp{
		limit:    5_000_000,
		maxDepth: 10_000,
		ask:      ask,
	}

	defer func() {
		if r := recover(); r != nil {
			res = Result{
				Output: strings.Join(in.out, "\n"),
				Errors: []Diag{{Msg: fmt.Sprintf("internal error: %v", r)}},
			}
		}
	}()

	nodes, err := parseProgram(src)
	if err != nil {
		return Result{Errors: []Diag{toDiag(err)}}
	}

	err = in.execBlock(nodes, env)

	res = Result{Output: strings.Join(in.out, "\n")}
	if err != nil {
		res.Errors = []Diag{toDiag(err)}
	}
	if res.Errors == nil {
		res.Errors = []Diag{}
	}
	return res
}

func toDiag(err error) Diag {
	switch e := err.(type) {
	case *YumError:
		line := e.Line
		if line < 0 {
			line = 0
		}
		col := e.Col
		if col < 1 {
			col = 1
		}
		return Diag{Line: line, Col: col, Msg: e.Msg}
	case *returnSignal:
		return Diag{Msg: "return outside a function — use `give ... back` inside `make function`"}
	case *stopSignal:
		return Diag{Msg: "`stop` can only be used inside a loop"}
	case *skipSignal:
		return Diag{Msg: "`skip` can only be used inside a loop"}
	}
	return Diag{Msg: err.Error()}
}
