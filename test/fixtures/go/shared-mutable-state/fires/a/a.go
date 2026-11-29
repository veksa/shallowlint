package a

import "demo/state"

func A() int {
	state.Hooks["x"] = func() {}
	state.Default.Name = "a"
	return state.Counter
}
