package main

import (
	"fmt"

	_ "demo/bridge"
	_ "demo/commands/migrate"
	"demo/door"
	"demo/greet"
	"demo/level"
	"demo/registry"
	"demo/shell"
	"demo/tables"
)

// The entry: `main` starts the program.
func main() {
	var greeter greet.Greeter = greet.Polite()
	fmt.Println(shell.Command("run"), tables.Rows())
	fmt.Println(door.Open, door.Closed, door.Near, door.Far, door.Ring)
	fmt.Println(greeter.Greet("world"), registry.Run("migrate"), setup().Run(), level.Low, level.High, level.Quiet, level.Noisy)
}
