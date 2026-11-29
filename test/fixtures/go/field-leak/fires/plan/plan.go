package plan

import "demo/engine"

// Plan is stored as JSON: a data shape, shared by its folder, changed from outside it.
type Plan struct {
	Steps int `json:"steps"`
}

func Limit(m *engine.Meter) int { return m.Value * 2 }
