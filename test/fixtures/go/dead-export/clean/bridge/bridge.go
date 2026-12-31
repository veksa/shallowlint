package bridge

import (
	"C"

	"demo/clock"
)

// onTick is called by C code.
//
//export onTick
func onTick(n C.int) { clock.Handle(int(n)) }

// onFrame is called by the page a WebAssembly program runs in.
//
//go:wasmexport frame
func onFrame(n int32) { clock.Draw(int(n)) }
