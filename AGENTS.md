# AGENTS.md

Instructions for AI coding agents that want to install, run, or modify Yum.

Yum is a small programming language that reads like English. The interpreter is
written in Go, runs natively, and compiles to WebAssembly for the browser. The
canonical language reference is [LANGUAGE.md](LANGUAGE.md); this file is the
short operational guide an agent needs to be productive quickly.

## Install

Prebuilt binaries exist for Linux and macOS (amd64 and arm64):

```bash
curl -fsSL https://raw.githubusercontent.com/Proxima101n/yum/main/install.sh | bash
```

The installer writes `yum` to `$PREFIX/bin`, `/usr/local/bin`, or
`~/.local/bin`, in that order. Control it with:

```bash
YUM_INSTALL_DIR="$HOME/bin" \
  curl -fsSL https://raw.githubusercontent.com/Proxima101n/yum/main/install.sh | bash

# Pin a release instead of using the latest one:
YUM_VERSION=v1.1.0 \
  curl -fsSL https://raw.githubusercontent.com/Proxima101n/yum/main/install.sh | bash
```

If no prebuilt binary is available, the installer falls back to building from
source, which requires Go 1.21 or newer.

With Go, you can install directly:

```bash
go install github.com/Proxima101n/yum/cmd/yum@latest
# Make sure $(go env GOPATH)/bin is on PATH.
```

From a clone:

```bash
git clone https://github.com/Proxima101n/yum
cd yum
./build.sh
./yum program.yum
```

Windows: download `yum-windows-amd64.exe` from
<https://github.com/Proxima101n/yum/releases> and run it directly.

## Run

```bash
yum program.yum                  # run a file
yum one.yum two.yum              # run several files in order
yum - < program.yum              # read source from stdin
yum --version                    # print the version
```

Normal output goes to stdout. Diagnostics go to stderr as
`file:line[:col]: message`, and the process exits `1` on any error. A clean run
exits `0`.

For an interactive session:

```bash
yum                              # REPL (variables persist)
yum --repl < script.yum          # REPL with piped input
```

In the REPL, a line ending in `:` reads bulleted lines until a blank line.
Commands are `:help`, `:reset`, and `:quit`.

### Non-interactive use

`ask(...)` reads one line from stdin in the CLI. Avoid it unless you can feed
input:

```bash
printf 'Ada\n' | yum greet.yum
```

Do not start the REPL unless you are prepared to send input; a bare `yum` with
a terminal waits for a person.

Guards: 5,000,000 evaluation steps and a call depth of 10,000. Runaway programs
fail with a diagnostic instead of hanging.

## Source format

- Files use the `.yum` extension and UTF-8 text.
- Comments start with `#` and run to the end of the line.
- A statement ends with `.` (period).
- A `,` (comma) separates statements on the same line.
- A `:` (colon) opens a block and is used instead of the period on that line.
- A `•` (bullet, U+2022) at the start of a line sets block depth. One bullet is
  one level deep; two bullets are two levels, and so on.
- Spaces and tabs are ignored. Bullets, not indentation, define nesting.
- Files may end with or without a final period; the parser is lenient about the
  last terminator.

```yum
if $ready:
• say("starting"),
• say("ready").
```

## Variables

Every variable starts with `$`, everywhere: assignment, reads, function
parameters, and loop variables.

```yum
$count = 0.
$name = "Ada".
$items = [1, 2, 3].
```

Assignment creates the variable. It updates the nearest existing variable in
the current or an enclosing scope; if none exists, it creates one locally.

### Optional typed declarations

```yum
make a number called $count set to 0.
make a text called $name set to "Ada".
make a boolean called $ready set to true.
make a list called $items set to [1, 2, 3].
```

- Types are `number`, `text`, `boolean`, and `list`. `string` is accepted as a
  synonym for `text`.
- The type is checked on the initial value and on every later assignment.
- `int`, `float`, `decimal`, and `whole number` are deliberately rejected with
  a hint to use `number`. Yum has one numeric type that holds whole and
  fractional values.
- `make a number variable named $count which has 0.` is an accepted synonym.
  `with` also works in place of `set to`.

Names may contain letters, digits, and underscores. Hyphens are subtraction, so
`$name-of-variable` is not a name. Names are case-sensitive.

## Values and truthiness

| Kind | Examples |
|------|----------|
| integer | `42`, `-3` |
| decimal | `3.14`, `-0.5` |
| string | `"hello"`, `'hi'` |
| boolean | `true`, `false` |
| nothing | `nothing` |
| list | `[1, 2, 3]`, `[]` |

Falsy: `0`, `0.0`, `""`, `[]`, and `nothing`. Everything else is truthy.

## Output and input

```yum
say("Hello").                 # print a line
say("x is " + $x).            # + joins when either side is text
$name = ask("Your name? ").   # one line of input
```

There is no `print`. Use `say`.

## Strings

Double and single quotes are both accepted. `$name` interpolates a plain
variable inside a string:

```yum
$name = "Ada".
say("Hi $name.").             # Hi Ada.
```

Supported escapes: `\"`, `\'`, `\\`, `\n`, `\t`, and `\$` for a literal dollar
sign. Any other backslash escape is an error.

A variable name in a string stops at the first character that is not a letter,
digit, or underscore, so `"Hi $name."` interpolates `name` and keeps the period.
Interpolation does not evaluate expressions; compute first.

## Operators

Arithmetic: `+`, `-`, `*`, `/`, `%`, and parentheses. `*`, `/`, and `%` bind
tighter than `+` and `-`. `/` produces a decimal result.

Comparisons are words:

| Yum | Meaning |
|-----|---------|
| `$a is same as $b` | equal |
| `$a is not same as $b` | not equal |
| `$a is literally $b` | the exact same list object |
| `$a is more than $b` | greater than |
| `$a is less than $b` | less than |
| `$a is at least $b` | greater than or equal |
| `$a is at most $b` | less than or equal |

`is bigger than` and `is smaller than` work as synonyms for more/less.

Logic: `and`, `or`, `not`. `and` and `or` short-circuit.

Filler words `the`, `a`, `an`, and `of` are ignored, so
`while the $count is more than 0:` is valid.

## Conditionals

```yum
if $score is at least 90:
• say("A").
or if $score is at least 80:
• say("B").
otherwise:
• say("keep going").
```

`or if` and `otherwise` sit at the same bullet depth as their `if`. They attach
to the nearest preceding `if` at that depth.

`else`, `else if`, and `or else` are not valid Yum. Always use `otherwise` and
`or if`.

## Loops

```yum
while $count is less than 5:
• say($count),
• $count = $count + 1.

for each $item in $items:
• say($item).

for $i from 1 to 5:
• say($i).                    # inclusive

repeat 3 times:
• say("hip hip").
```

`stop` leaves a loop early. `skip` jumps to the next pass. Both are only valid
inside a loop.

## Functions

```yum
make function greet($name):
• $message = "Hello, $name!",
• give $message back.

say(greet("Ada")).
```

- Define with `make function name($a, $b):` followed by a bulleted body.
- Return with `give value back.` (`give the value back.` also works).
- A function with no `give` returns `nothing`.
- `give` is only valid inside a function.
- Parameters are ordinary `$` variables and are local to the call.

## Lists

Lists are the only collection type. They are mutable and reference-typed.

```yum
$numbers = [1, 2, 3].

say(length of $numbers).      # 3
say(item 1 of $numbers).      # 1 (1-based)
say(first item of $numbers).  # 1
say(last item of $numbers).   # 3

add 4 to $numbers.
remove 2 from $numbers.
say(join $numbers with "-").  # 1-3-4
```

`item N of $list` is 1-based. `item 0` and fractional indexes are errors.
`length of` also works on strings.

```yum
$a = [1].
$b = $a.
add 2 to $a.
say($b).                      # [1, 2]
say($a is literally $b).      # true
```

## Built-ins

| Form | Meaning |
|------|---------|
| `say(value)` | print a value |
| `ask(prompt)` | read one line from input |
| `length of $x` | list length or string length |
| `item N of $list` | N-th item, from 1 |
| `first item of $list` | first item |
| `last item of $list` | last item |
| `add $x to $list` | append |
| `remove $x from $list` | remove first equal item |
| `join $list with $sep` | join items into a string |

## Common mistakes

| Wrong | Right |
|-------|-------|
| `else:` | `otherwise:` |
| `else if` | `or if` |
| `print("hi")` | `say("hi")` |
| `$a == $b` | `$a is same as $b` |
| `$a != $b` | `$a is not same as $b` |
| `$a > $b` | `$a is more than $b` |
| `$a && $b` | `$a and $b` |
| `if ($a):` with braces | `if $a:` with bullets |
| `item 0 of $list` | `item 1 of $list` |
| `$name-of-variable` | `$name_of_variable` |
| missing `$` | every variable starts with `$` |
| `make a decimal ...` | `make a number ...` |
| `;` at line end | `.` or `,` |

Dictionaries, tuples, sets, `switch`, `for` C-style loops, classes, and bracket
indexing do not exist in v1.

## Minimal working program

```yum
make function greet($name):
• give "Hello, $name!" back.

$people = ["Ada", "Bob"].
for each $person in $people:
• say(greet($person)).
```

```bash
yum hello.yum
# Hello, Ada!
# Hello, Bob!
```

## Agent workflow

1. Write the program to a file with a `.yum` extension.
2. Run `yum file.yum` and capture stdout and stderr separately.
3. Read the first diagnostic; it names the line (and often the column).
4. Fix that line and rerun. Repeat until stderr is empty.
5. Keep programs non-interactive unless you can pipe input.

Useful checks:

```bash
yum --version
yum examples/hello.yum
```

## Working on the interpreter

```bash
gofmt -l .            # must print nothing
go vet ./...
go test ./...
go test -bench . -benchmem ./...
./build.sh            # native binaries, wasm, and web examples
```

Layout:

- `*.go` — lexer, parser, AST, evaluator.
- `cmd/yum/` — native CLI and REPL.
- `cmd/wasm/` — browser entry point.
- `cmd/serve/` — static server with COOP/COEP headers.
- `web/` — landing page, playground, highlighter, fonts.
- `examples/` — sample programs.

The public API is `Run(source) Result` and `RunWithIO(source, ask)`. Neither
touches the DOM or stdout; each returns buffered output and diagnostics.

## Links

- Language reference: [LANGUAGE.md](LANGUAGE.md)
- Examples: [examples/hello.yum](examples/hello.yum)
- Playground: <https://github.com/Proxima101n/yum>
