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

// Options has behaviour, but a caller that builds one sets its fields: building the value, not reaching into it.
type Options struct {
	Retries int
	Name    string
}

func (o *Options) Valid() bool { return o.Retries >= 0 }

// Limits has behaviour and keeps a field to itself, and is handed around by value.
type Limits struct {
	Max    int
	strict bool
}

func (l Limits) Allows(n int) bool { return n <= l.Max || !l.strict }

func Defaults() Limits { return Limits{Max: 8, strict: true} }

func Run(l Limits) bool { return l.Allows(l.Max) }

// StallError implements error: its fields are what it is returned to tell, read wherever it is handled.
type StallError struct {
	RPM  int
	code int
}

func (e *StallError) Error() string { return "stall" }

// Key exports every field: a record handed out on purpose, read anywhere, even with a method to format it.
type Key struct {
	Unit string
	Slot int
}

func (k Key) String() string { return k.Unit }

// Port is built once and never changed after: Go has no readonly field, so the code says it, and its Handle is read
// like a getter.
type Port struct {
	Handle int
	opened bool
}

func Open(handle int) *Port { return &Port{Handle: handle, opened: true} }

func (p *Port) Open() bool { return p.opened }
