package engine

// Gauge's methods live in another file of the package than Engine: they still make it a type with behavior.
type Gauge struct {
	Level int
}

var shared = &Gauge{}

// Current hands out the package's own gauge: a caller holding it holds the package's state.
func Current() *Gauge { return shared }
