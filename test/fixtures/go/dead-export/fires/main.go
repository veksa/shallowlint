package main

import (
	"fmt"

	_ "demo/commands/migrate"
	"demo/greet"
	"demo/registry"
)

// The entry: `main` starts the program.
func main() {
	var greeter greet.Greeter = greet.Polite()
	fmt.Println(greeter.Greet("world"), registry.Run("migrate"))
}
