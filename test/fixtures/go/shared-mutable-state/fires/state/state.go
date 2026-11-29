// Package state holds globals the rest of the code changes and reads behind each other's backs.
package state

var Counter int
var Hooks = map[string]func(){}
var Default = Config{Name: "x"}

const Limit = 3

type Config struct{ Name string }

func Bump() { Counter++ }
