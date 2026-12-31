// Package state holds globals the rest of the code changes and reads behind each other's backs.
package state

var Counter int
var Hooks = map[string]func(){}
var Default = Config{Name: "x"}

const Limit = 3

type Config struct{ Name string }

func Bump() { Counter++ }

// Hit is a page's visits.
type Hit struct{ Visits int }

var Hits = []Hit{{}, {}}

// Visit changes the list through a pointer to its element.
func Visit(page int) {
	hit := &Hits[page]
	hit.Visits++
}
