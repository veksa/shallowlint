package a

import "demo/state"

func A() int {
	state.Hooks["x"] = func() {}
	state.Default.Name = "a"
	state.Current.Server.Port = 1
	delete(state.Current.Routes, "a")
	return state.Counter
}
