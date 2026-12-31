package main

import (
	"fmt"

	"demo/api"
	_ "demo/bridge"
	_ "demo/commands/migrate"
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
	fmt.Println(greeter.Greet("world"), registry.Run("migrate"), setup().Run(), level.Low, level.High, new(api.User))
}
