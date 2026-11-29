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
