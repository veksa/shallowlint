//go:build js && wasm

package main

import (
	"syscall/js"

	"demo/page"
)

func main() { js.Global().Set("title", page.Title("main")) }
