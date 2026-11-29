package control

import (
	"demo/engine"
	"demo/plan"
)

func Steer(e *engine.Engine, g *engine.Gauge, p *plan.Plan, m *engine.Meter) int {
	e.Speed = 3
	e.Load++
	g.Level = 1
	p.Steps = 4
	return m.Value
}

// Reset writes through a local that holds someone else's gauge, not one it built.
func Reset() {
	current := engine.Current()
	current.Level = 0
}
