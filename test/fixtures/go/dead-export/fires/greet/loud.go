package greet

// Loud is named by nothing, but it implements a live interface: something finds it by that interface.
type Loud struct{}

func (Loud) Greet(name string) string { return "HELLO, " + name }
