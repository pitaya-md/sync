//go:build js && wasm

package main

import (
	"syscall/js"

	"github.com/pitaya-md/sync/internal/platform/authkey"
)

func main() {
	js.Global().Set("deriveAuthKey", js.FuncOf(func(_ js.Value, args []js.Value) any {
		salt := make([]byte, args[1].Length())
		js.CopyBytesToGo(salt, args[1])
		key, err := authkey.Derive(args[0].String(), salt)
		if err != nil {
			return js.Null()
		}
		return key
	}))
	select {}
}
