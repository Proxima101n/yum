package yum

import "testing"

const loopProgram = `$s = 0.
for $i from 1 to 1000000:
• $s = $s + $i.
say($s).
`

func BenchmarkLoop(b *testing.B) {
	for i := 0; i < b.N; i++ {
		res := Run(loopProgram)
		if len(res.Errors) > 0 {
			b.Fatal(res.Errors)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	src := `make function add($a, $b):
• give $a + $b back.

$total = 0.
for $i from 1 to 10:
• $total = add($total, $i).
say($total).
`
	for i := 0; i < b.N; i++ {
		if _, err := parseProgram(src); err != nil {
			b.Fatal(err)
		}
	}
}
