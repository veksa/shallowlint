// Package state keeps its state: others reach it only through functions.
package state

import "time"

var counter int
var seen []string

func Bump() {
	counter++
	seen = append(seen, "x")
}

func Count() int { return counter }

// Values nothing changes once they are built.
const Limit = 3

var Names = []string{"a", "b"}
var Started = time.Now()

// ByPrice is filled in by init, while the package loads, and nothing changes it later.
var ByPrice = map[int]*Plan{}

func init() {
	for i := range Plans {
		ByPrice[Plans[i].Price] = &Plans[i]
	}
}

// Current is read two fields deep, and a copy of a part of it is changed.
var Current = Settings{Server: Address{Port: 1}}

type Settings struct{ Server Address }

type Address struct{ Port int }

// Plan is one of the plans on sale.
type Plan struct{ Price int }

var Plans = []Plan{{Price: 1}, {Price: 2}}

// Find hands out a pointer to a plan, nil when there is none: nothing changes the list.
func Find(price int) *Plan {
	for i := range Plans {
		if Plans[i].Price == price {
			return &Plans[i]
		}
	}
	return nil
}
