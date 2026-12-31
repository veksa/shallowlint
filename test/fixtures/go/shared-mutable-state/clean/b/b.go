package b

import "demo/state"

func B() int64 {
	return int64(state.Count()) + state.Started.Unix() + int64(state.Find(1).Price+state.Current.Server.Port)
}
