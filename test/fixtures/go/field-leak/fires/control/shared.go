package control

import "demo/engine"

// Dial holds a gauge by its pointer.
type Dial struct{ gauge *engine.Gauge }

// Board has the gauge's fields as its own, through the pointer it embeds.
type Board struct{ *engine.Gauge }

// Raise writes the shared gauge's level: the board is a copy, the gauge it embeds is not.
func Raise(b Board) { b.Level = 9 }

// Reach changes no copy: the dial is one, but the gauge it points to is not, and neither are a list's elements.
func Reach(d Dial, gauges []engine.Gauge) {
	d.gauge.Level = 2
	gauges[0].Level = 3
	for i := range gauges {
		g := &gauges[i]
		g.Level = i
	}
}
