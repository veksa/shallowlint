package bridge

import "demo/clock"

// onTick could be exported to C code: a comment that says "//export" by the way hands nothing out.
func onTick(n int) { clock.Handle(n) }
