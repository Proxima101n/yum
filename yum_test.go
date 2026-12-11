package yum

import (
	"strings"
	"testing"
)

func TestPrograms(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		want    string
		wantErr bool
	}{
		{
			name: "say and fill-in",
			src:  "$name = \"Bob\".\nsay(\"Hi $name.\").",
			want: "Hi Bob.",
		},
		{
			name: "otherwise",
			src:  "$x = 5.\nif $x is same as 5:\n• say(\"five\").\notherwise:\n• say(\"other\").",
			want: "five",
		},
		{
			name: "or if",
			src:  "$x = 7.\nif $x is same as 5:\n• say(\"five\").\nor if $x is more than 5:\n• say(\"big\").\notherwise:\n• say(\"small\").",
			want: "big",
		},
		{
			name: "or if falls through to otherwise",
			src:  "$x = 1.\nif $x is same as 5:\n• say(\"five\").\nor if $x is more than 5:\n• say(\"big\").\notherwise:\n• say(\"small\").",
			want: "small",
		},
		{
			name:    "old else rejected",
			src:     "if true:\n• say(\"x\").\nelse:\n• say(\"y\").",
			wantErr: true,
		},
		{
			name:    "or else rejected",
			src:     "if true:\n• say(\"x\").\nor else:\n• say(\"y\").",
			wantErr: true,
		},
		{
			name: "while",
			src:  "$i = 0.\nwhile $i is less than 3:\n• say($i),\n• $i = $i + 1.",
			want: "0\n1\n2",
		},
		{
			name: "filler words",
			src:  "$n = 2.\nwhile the $n is more than 0:\n• say($n),\n• $n = $n - 1.",
			want: "2\n1",
		},
		{
			name: "typed number declaration",
			src:  "make a number called $price set to 1.99.\nsay($price).",
			want: "1.99",
		},
		{
			name: "typed text declaration",
			src:  "make a text called $name set to \"Ada\".\nsay(\"Hi $name.\").",
			want: "Hi Ada.",
		},
		{
			name: "typed boolean and list declarations",
			src:  "make a boolean called $ready set to true.\nmake a list called $items set to [1, 2].\nsay($ready).\nsay(length of $items).",
			want: "true\n2",
		},
		{
			name: "typed declaration keeps its type",
			src:  "make a number called $n set to 1.\n$n = 2.5.\nsay($n).",
			want: "2.5",
		},
		{
			name: "declaration synonyms",
			src:  "make a text variable named $who which has \"Ada\".\nsay($who).",
			want: "Ada",
		},
		{
			name: "make can still be a function name",
			src:  "make function make($x):\n• give $x back.\nsay(make(4)).",
			want: "4",
		},
		{
			name: "typed variable can be shadowed",
			src:  "make a number called $n set to 1.\nmake function f($n):\n• $n = \"text\".\n• give $n back.\nsay(f(\"ok\")).",
			want: "text",
		},
		{
			name:    "typed declaration rejects wrong value",
			src:     "make a number called $n set to \"nope\".",
			wantErr: true,
		},
		{
			name:    "typed variable rejects wrong assignment",
			src:     "make a number called $n set to 1.\n$n = \"nope\".\nsay($n).",
			wantErr: true,
		},
		{
			name:    "decimal rejected",
			src:     "make a decimal called $n set to 1.5.",
			wantErr: true,
		},
		{
			name: "for each",
			src:  "$l = [\"a\", \"b\"].\nfor each $x in $l:\n• say($x).",
			want: "a\nb",
		},
		{
			name: "range",
			src:  "for $i from 1 to 3:\n• say($i).",
			want: "1\n2\n3",
		},
		{
			name: "repeat",
			src:  "repeat 3 times:\n• say(\"x\").",
			want: "x\nx\nx",
		},
		{
			name: "function",
			src:  "make function add($a, $b):\n• give $a + $b back.\nsay(add(2, 3)).",
			want: "5",
		},
		{
			name: "nested bullet",
			src:  "$x = 1.\nif $x is same as 1:\n• if $x is more than 0:\n•• say(\"yes\").",
			want: "yes",
		},
		{
			name: "stop",
			src:  "for $i from 1 to 10:\n• if $i is same as 3:\n•• stop.\n• say($i).",
			want: "1\n2",
		},
		{
			name: "skip",
			src:  "for $i from 1 to 4:\n• if $i is same as 2:\n•• skip.\n• say($i).",
			want: "1\n3\n4",
		},
		{
			name: "list output",
			src:  "say([1, 2, 3]).",
			want: "[1, 2, 3]",
		},
		{
			name: "booleans and logic",
			src:  "say(true and not false).",
			want: "true",
		},
		{
			name: "comments",
			src:  "# a comment\nsay(\"hi\"). # trailing\n",
			want: "hi",
		},
		{
			name: "make a function (filler in header)",
			src:  "make a function greet($name):\n• give \"Hi $name\" back.\nsay(greet(\"Bob\")).",
			want: "Hi Bob",
		},
		{
			name: "length of",
			src:  "$l = [1, 2, 3].\nsay(length of $l).",
			want: "3",
		},
		{
			name: "item of",
			src:  "$l = [\"a\", \"b\", \"c\"].\nsay(item 2 of $l).",
			want: "b",
		},
		{
			name: "add to list",
			src:  "$l = [1].\nadd 2 to $l.\nadd 3 to $l.\nsay($l).",
			want: "[1, 2, 3]",
		},
		{
			name: "remove from list",
			src:  "$l = [1, 2, 3].\nremove 2 from $l.\nsay($l).",
			want: "[1, 3]",
		},
		{
			name: "join",
			src:  "$l = [\"a\", \"b\", \"c\"].\nsay(join $l with \"-\").",
			want: "a-b-c",
		},
		{
			name: "literal dollar",
			src:  `say("costs \$5").`,
			want: "costs $5",
		},
		{
			name: "literally aliasing",
			src:  "$a = [1].\n$b = $a.\n$c = [1].\nsay($a is literally $b).\nsay($a is literally $c).\nadd 2 to $a.\nsay($b).",
			want: "true\nfalse\n[1, 2]",
		},
		{
			name: "string concatenation",
			src:  `$n = 3.` + "\n" + `say("count: " + $n + "!").`,
			want: "count: 3!",
		},
		{
			name: "modulo",
			src:  "say(10 % 3).\nsay(-7 % 3).\nsay(5.5 % 2).",
			want: "1\n-1\n1.5",
		},
		{
			name: "first and last item",
			src:  "$l = [\"a\", \"b\", \"c\"].\nsay(first item of $l).\nsay(last item of $l).",
			want: "a\nc",
		},
		{
			name:    "first item of empty list",
			src:     "$l = [].\nsay(first item of $l).",
			wantErr: true,
		},
		{
			name:    "fractional item index",
			src:     "$l = [\"a\"].\nsay(item 1.5 of $l).",
			wantErr: true,
		},
		{
			name:    "unknown escape",
			src:     `say("bad \q").`,
			wantErr: true,
		},
		{
			name:    "number too large",
			src:     "say(99999999999999999999999999).",
			wantErr: true,
		},
		{
			name:    "negative repeat",
			src:     "repeat -1 times:\n• say(\"x\").",
			wantErr: true,
		},
		{
			name:    "runaway recursion",
			src:     "make function f():\n• give f() back.\nsay(f()).",
			wantErr: true,
		},
		{
			name:    "unknown variable",
			src:     "say($missing).",
			wantErr: true,
		},
		{
			name:    "unknown word",
			src:     "say(hello).",
			wantErr: true,
		},
		{
			name:    "bad depth",
			src:     "•• say(\"x\").",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Run(tc.src)
			if tc.wantErr {
				if len(res.Errors) == 0 {
					t.Fatalf("expected an error, got output %q", res.Output)
				}
				return
			}
			if len(res.Errors) > 0 {
				t.Fatalf("unexpected error: %+v", res.Errors)
			}
			if res.Output != tc.want {
				t.Fatalf("output = %q, want %q", res.Output, tc.want)
			}
		})
	}
}

func TestDeclarationErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "wrong initial value",
			src:  "make a number called $n set to \"nope\".",
			want: "$n is a number variable, so it cannot hold text",
		},
		{
			name: "wrong assignment",
			src:  "make a number called $n set to 1.\n$n = \"nope\".",
			want: "$n is a number variable, so it cannot hold text",
		},
		{
			name: "decimal points at number",
			src:  "make a decimal called $n set to 1.5.",
			want: "use `number` instead of `decimal`",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Run(tc.src)
			if len(res.Errors) == 0 {
				t.Fatalf("expected an error, got output %q", res.Output)
			}
			if !strings.Contains(res.Errors[0].Msg, tc.want) {
				t.Fatalf("error = %q, want it to contain %q", res.Errors[0].Msg, tc.want)
			}
		})
	}
}

func TestAsk(t *testing.T) {
	var prompts []string
	res := RunWithIO(
		"$name = ask(\"Name? \").\r\nsay(\"Hi $name!\").",
		func(prompt string) string {
			prompts = append(prompts, prompt)
			return "Ada"
		},
	)
	if len(res.Errors) > 0 {
		t.Fatalf("unexpected error: %+v", res.Errors)
	}
	if res.Output != "Hi Ada!" {
		t.Fatalf("output = %q", res.Output)
	}
	if len(prompts) != 1 || prompts[0] != "Name? " {
		t.Fatalf("prompts = %#v", prompts)
	}
}

func TestAskWithoutInput(t *testing.T) {
	res := Run("say(\"[\" + ask(\"x\") + \"]\").")
	if len(res.Errors) > 0 {
		t.Fatalf("unexpected error: %+v", res.Errors)
	}
	if res.Output != "[]" {
		t.Fatalf("output = %q", res.Output)
	}
}

func TestSessionPersists(t *testing.T) {
	s := NewSession(nil)
	if res := s.Run("$x = 2."); len(res.Errors) > 0 {
		t.Fatal(res.Errors)
	}
	res := s.Run("say($x + 3).")
	if len(res.Errors) > 0 {
		t.Fatal(res.Errors)
	}
	if res.Output != "5" {
		t.Fatalf("output = %q", res.Output)
	}
}
