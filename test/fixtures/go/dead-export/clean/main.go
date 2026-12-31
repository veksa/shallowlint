package main

import (
	"fmt"

	"demo/api"
	_ "demo/commands/migrate"
	"demo/greet"
	"demo/level"
	"demo/registry"
)

// The entry: `main` starts the program.
func main() {
	var greeter greet.Greeter = greet.Polite()
	fmt.Println(greeter.Greet("world"), registry.Run("migrate"), setup().Run(), level.Low, level.High, new(api.User))
}
