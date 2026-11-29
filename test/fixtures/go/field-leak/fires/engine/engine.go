package engine

// Engine keeps its ticks to itself, but hands out Speed and Load to whoever holds it.
type Engine struct {
	Speed int
	Load  int
	ticks int
}

func (e *Engine) Tick() {
	e.ticks++
	e.Speed++
}

// Meter is read from two packages: its Value is state it changes itself, not a designed contract.
type Meter struct {
	Value int
	limit int
}

func (m *Meter) Over() bool { return m.Value > m.limit }

func (m *Meter) Add(n int) { m.Value += n }
