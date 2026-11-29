package main

import (
	"fmt"

	"demo/greet"
)

// The entry: `main` starts the program.
func main() {
	var greeter greet.Greeter = greet.Polite()
	fmt.Println(greeter.Greet("world"))
}
