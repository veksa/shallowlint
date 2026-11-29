package greet

type Greeter interface {
	Greet(name string) string
}

type polite struct{}

func (polite) Greet(name string) string { return "Good day, " + name }

func Polite() Greeter { return polite{} }
