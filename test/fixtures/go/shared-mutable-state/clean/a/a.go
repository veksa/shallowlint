package a

import "demo/state"

func A() int {
	state.Bump()
	server := state.Current.Server
	server.Port++
	ports := map[int]bool{server.Port: true}
	ports[state.Current.Server.Port] = false
	return state.Count() + state.Limit + len(state.Names) + len(state.Plans) + len(state.ByPrice)
}
