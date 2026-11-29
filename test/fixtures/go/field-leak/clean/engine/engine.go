package engine

// Engine changes its own state; callers ask it to.
type Engine struct {
	speed int
}

func (e *Engine) Speed() int { return e.speed }

func (e *Engine) Throttle(by int) { e.speed += by }

// Settings is plain data: no methods, read anywhere.
type Settings struct {
	Speed int
	Gear  int
}

// Report is stored as JSON: a data shape.
type Report struct {
	Lines []string `json:"lines"`
	Total int      `json:"total"`
}

// Reader is a contract: its implementations are free to be read.
type Reader interface {
	Read() int
}
