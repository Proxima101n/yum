//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/Proxima101n/yum"
)

func main() {
	js.Global().Set("yumVersion", yum.Version)

	js.Global().Set("yumRun", js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) < 1 {
			res := yum.Result{Errors: []yum.Diag{{Msg: "no source provided"}}}
			b, _ := json.Marshal(res)
			return string(b)
		}

		res := yum.RunWithIO(args[0].String(), ask)
		b, err := json.Marshal(res)
		if err != nil {
			return `{"output":"","errors":[{"line":0,"col":0,"msg":"internal error"}]}`
		}
		return string(b)
	}))

	if ready := js.Global().Get("yumReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}

	select {}
}

func ask(prompt string) string {
	fn := js.Global().Get("prompt")
	if fn.Type() != js.TypeFunction {
		return ""
	}
	v := fn.Invoke(prompt)
	if v.IsNull() || v.IsUndefined() {
		return ""
	}
	return v.String()
}
