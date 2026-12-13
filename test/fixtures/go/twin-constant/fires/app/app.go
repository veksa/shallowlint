package app

import "fmt"

// Written again instead of imported.
func Announce(send func(string)) {
	send("worker:ready")
	fmt.Println("announced on", "jobs-default")
}
