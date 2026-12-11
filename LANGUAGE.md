# The Yum Language

Yum reads like English and is punctuated like a sentence. Structure comes from
**punctuation and bullets**, not indentation.

## The three marks

| Mark | Name | Meaning |
|------|------|---------|
| `.` | full stop | this statement is finished |
| `,` | comma | another statement follows |
| `•` | bullet | this line belongs to the block above; count bullets for depth |

A line that **opens a block** ends with a colon `:` instead of a period.

Yum v1 is deliberately lenient: trailing `.` and `,` are treated as
separators, and a missing final period will not stop your program. Code still
reads best when punctuated. **Decision for v2:** the parser will keep accepting
the program but emit a non-fatal warning when a terminator is clearly wrong
(for example, a comma on the last line of a body, or a period before another
statement at the same depth).

## Bullets and nesting

A block is a line ending in `:` followed by bulleted lines. The **number of
bullets is the nesting depth**. No braces, no indentation.

```
if $score is same as 10:
• say("perfect"),
• say("you win.").
```

Two levels:

```
if $ready is same as true:
• say("starting"),
• if $error is same as false:
•• say("no errors."),
• say("done.").
```

Any spaces or tabs are ignored, so alignment is free.

## Variables

Every variable starts with `$`, everywhere: assignment, references, function
parameters, calls, and loop variables.

```
$count = 0.
$name = "Bob".

say($name).
```

Assigning creates the variable; there is no separate declaration required.

An assignment updates the nearest existing variable with that name, walking out
through enclosing scopes. If none exists, it creates the variable in the current
scope. That means a function can update a global that already exists:

```
$count = 0.

make function bump():
• $count = $count + 1.

bump().
say($count).        # 1
```

To keep a function's work local, use a name that does not already exist
outside it.

If you want to say what a variable holds, use the optional explicit form:

```
make a number called $price set to 1.99.
make a text called $name set to "Ada".
make a boolean called $ready set to true.
make a list called $items set to [1, 2, 3].
```

The declaration checks the first value, and keeps checking on every later
assignment:

```
make a number called $count set to 0.
$count = $count + 1.        # fine
$count = "many".            # error: $count is a number variable
```

`make a number variable named $count which has 0.` says the same thing, and
`with` works in place of `set to`. The types are `number`, `text`, `boolean`,
and `list`; `string` is accepted as a synonym for `text`.

Yum has one number type. `int`, `float`, and `decimal` are rejected with a hint
to use `number`, because a number can hold a whole value or a fractional one.

## Values

| Kind | Example |
|------|---------|
| integer | `42` |
| decimal | `3.14` |
| string | `"hello"` or `'hi'` |
| boolean | `true`, `false` |
| nothing | `nothing` |
| list | `[1, 2, 3]` |

Falsy values: `0`, `0.0`, `""`, `[]`, and `nothing`. Everything else is true.

Because of that, a bare value works as a condition:

```
if $ready:
• say("go.").
```

## Strings and filling them in

Inside a string, `$name` inserts the value of `$name`:

```
$name = "Bob".
$age = 7.

say("Hi $name, you are $age.").
```

```
Hi Bob, you are 7.
```

A name stops at the first character that is not a letter, digit, or
underscore, so punctuation right after it stays as text:

```
say("Hi $name.").        # Hi Bob.
```

Supported escapes inside strings: `\"`, `\'`, `\\`, `\n`, `\t`, and `\$` for a
literal dollar sign. Any other backslash escape is an error.

```
say("costs \$5").        # costs $5
```

> **Watch the two kinds of period.** In `say("Hi $name.").` the first `.` is
> inside the string and is ordinary text; the final `.` after `)` is the
> statement terminator. They look identical but do different jobs.

`$name` fills plain variables only. Compute first, then fill:

```
$total = $price * $count.
say("Total: $total dollars.").
```

## Filler words

You may sprinkle in `the`, `a`, `an`, and `of`. They are ignored.

```
while the $count is more than 0:
• $count = $count - 1.
```

These two lines mean the same thing:

```
while $count is more than 0:
while the $count is more than 0:
```

Filler is optional decoration; nothing requires it.

## Numbers and arithmetic

`+`, `-`, `*`, `/`, `%`, with parentheses. `*`, `/`, and `%` bind tighter than
`+` and `-`.

```
$total = ($price + $tax) * $quantity.
$remainder = $total % 7.
```

`/` produces a decimal result. `%` is remainder: it stays whole when both sides
are whole numbers, and uses decimal remainder otherwise.

If either side of `+` is a string, both sides are joined as text:

```
say("count: " + 3).        # count: 3
```

`-` and `*` remain numbers only.

## Comparisons

| Yum | Meaning |
|-----|---------|
| `$a is same as $b` | equal |
| `$a is not same as $b` | not equal |
| `$a is literally $b` | the exact same object |
| `$a is more than $b` | greater than |
| `$a is less than $b` | less than |
| `$a is at least $b` | greater than or equal |
| `$a is at most $b` | less than or equal |

`is bigger than` and `is smaller than` are accepted as synonyms for
`is more than` / `is less than`.

## Logic

```
$ready and not $done
$error or $retry
```

`and` and `or` short-circuit.

## Conditionals

```
if $amount is more than 100:
• say("big").
```

```
if $score is same as 10:
• say("perfect").
or if $score is more than 5:
• say("good").
otherwise:
• say("keep going").
```

`or if` and `otherwise` sit at the same depth as their `if`. They attach to the
nearest preceding `if` at the same bullet depth. `else`, `else if`, and
`or else` are not part of Yum.

## Loops

While a condition holds:

```
$count = 0.

while $count is less than 5:
• say("count: $count"),
• $count = $count + 1.
```

Walk a list:

```
$shopping = ["milk", "eggs", "bread"].

for each $item in $shopping:
• say("buy $item").
```

Repeat a fixed number of times:

```
repeat 3 times:
• say("hip hip").
```

The count cannot be negative.

Count through a range (inclusive):

```
for $i from 1 to 5:
• say($i).
```

Leave a loop early with `stop`, skip to the next pass with `skip`:

```
for $i from 1 to 10:
• if $i is same as 5:
•• stop,
• say($i).
```

## Functions

```
make function greet($name):
• $message = "Hello, $name!",
• give the $message back.

say(greet("Bob")).
```

- `make function name($a, $b):` defines a function.
- `give value back.` returns a value (`give the value back.` also works).
- A function with no `give` returns `nothing`.
- `give` is only valid inside a function.

## Lists

```
$numbers = [1, 2, 3].
$empty = [].
say($numbers).          # [1, 2, 3]
```

An empty list is falsy, so `if $numbers:` is true only when it has items.

Lists are the only collection type in v1. They are mutable and shared: two
variables can point at the same list.

Work with lists using English phrases:

```
$numbers = [1, 2, 3].

say(length of $numbers).      # 3
say(item 1 of $numbers).      # 1
say(first item of $numbers).  # 1
say(last item of $numbers).   # 3

add 4 to $numbers.
say($numbers).                # [1, 2, 3, 4]

remove 2 from $numbers.
say($numbers).                # [1, 3, 4]

say(join $numbers with "-").  # 1-3-4
```

`item N of $list` is 1-based, so `item 1` is the first item. `item 0` and
`item 1.5` are errors. `first item of` and `last item of` are shortcuts.
`length of` also works on strings.

### Aliasing and `is literally`

Lists are references, so `$b = $a` makes both names point at the same list:

```
$a = [1].
$b = $a.
$c = [1].

say($a is literally $b).   # true
say($a is literally $c).   # false

add 2 to $a.
say($b).                   # [1, 2]
```

This is the main use of `is literally`: it tells you whether two names refer to
the same list, not merely equal lists.

## Built-ins

These are always available; you do not define them.

| Form | Meaning |
|------|---------|
| `say(value)` | print a value (several values are joined by spaces) |
| `ask(prompt)` | show a prompt and return one line of input |
| `length of $x` | number of items in a list, or characters in a string |
| `item N of $list` | the N-th item, counting from 1 |
| `first item of $list` | the first item |
| `last item of $list` | the last item |
| `add $x to $list` | append `$x` to the list |
| `remove $x from $list` | remove the first item equal to `$x` |
| `join $list with $sep` | string of items separated by `$sep` |

`say` and `ask` return `nothing`/text as shown; `say` is used as its own
statement.

```
$name = ask("What is your name? ").
say("Hi $name!").
```

In the browser, `ask` opens a prompt dialog. If no input is available (for
example when the program itself came from stdin), `ask` returns an empty
string.

## Comments

```
# this line is ignored
$count = 5.   # this too
```

## Multiple statements on one line

Commas separate statements; the final one takes the period:

```
$x = 5, $y = 10, say($x + $y).
```

Commas inside `( )` and `[ ]` are argument and list separators, not statement
separators.

## Errors

Yum reports errors with a line number (and a column where it is known), for
example:

- unknown variable `$missing`
- unknown word (variables need a `$` prefix)
- unexpected bullet depth
- `stop` or `skip` outside a loop
- `give` outside a function
- division by zero
- unknown string escape
- a fractional `item` number
- a negative `repeat` count
- too many nested function calls (the recursion guard)
- possible infinite loop (the 5,000,000 step budget)

## Not in v1

- dicts, tuples, sets
- list indexing with brackets (`$list[0]`); use `item N of $list`
- string escapes beyond `\"`, `\'`, `\\`, `\n`, `\t`, `\$`
- non-fatal punctuation warnings (planned for v2)
