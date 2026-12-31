// Package state holds globals the rest of the code changes and reads behind each other's backs.
package state

var Counter int
var Hooks = map[string]func(){}
var Default = Config{Name: "x"}

const Limit = 3

type Config struct{ Name string }

func Bump() { Counter++ }

// OnReload is set while the package loads, and again by the function init leaves running.
var OnReload = map[string]int{}

func init() {
	OnReload["loaded"] = 1
	watch(func() { OnReload["reloaded"]++ })
}

func watch(changed func()) { changed() }

// Current is changed two fields deep, and in a table one of its fields holds.
var Current Settings

type Settings struct {
	Server Address
	Routes map[string]int
}

type Address struct{ Port int }

// Hit is a page's visits.
type Hit struct{ Visits int }

var Hits = []Hit{{}, {}}

// Visit changes the list through a pointer to its element.
func Visit(page int) {
	hit := &Hits[page]
	hit.Visits++
}
