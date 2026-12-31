// Command gen writes the names of a store: a tool of the library, which leaves most of it alone.
package main

import (
	"fmt"

	"demo/kit/cmd/gen/names"
)

func main() { fmt.Println(names.All()) }
