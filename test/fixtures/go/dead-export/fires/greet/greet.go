package greet

import "strings"

type Greeter interface {
	Greet(name string) string
}

type polite struct{}

func (polite) Greet(name string) string { return "Good day, " + name }

func Polite() Greeter { return polite{} }

// Whisper is called only by the test: a test does not keep code alive.
func Whisper(name string) string { return strings.ToLower(name) }
