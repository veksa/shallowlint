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
