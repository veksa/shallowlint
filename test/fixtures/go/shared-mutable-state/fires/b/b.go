package b

import "demo/state"

func B() int {
	return state.Counter + len(state.Hooks) + state.Limit + len(state.Default.Name) + len(state.Hits) + len(state.OnReload) + state.Current.Server.Port
}
