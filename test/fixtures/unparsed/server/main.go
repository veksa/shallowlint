package main

import "example.com/server/internal/store"

func main() {
	serve(store.New())
}
