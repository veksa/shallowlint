package main

import (
	"fmt"

	"demo/store"
	"example.com/missing"
)

func main() {
	s := store.New()
	s.Put("a", 1)
	fmt.Println(s.Get("a"), missing.Value, store.Default, store.Large)
	var c store.Cache[string, int]
	c.Set("b", 2)
	_ = store.Row{ID: "x"}
}
