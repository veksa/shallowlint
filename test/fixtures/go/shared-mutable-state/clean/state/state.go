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
