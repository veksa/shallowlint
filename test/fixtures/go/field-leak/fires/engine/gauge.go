package engine

// Gauge's methods live in another file of the package than Engine: they still make it a type with behavior.
type Gauge struct {
	Level int
}
