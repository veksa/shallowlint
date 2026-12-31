package a

import "demo/state"

func A() int {
	state.Bump()
	return state.Count() + state.Limit + len(state.Names) + len(state.Plans) + len(state.ByPrice)
}
