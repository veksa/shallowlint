package events

import "fmt"

const ReadyEvent = "worker:ready"

const ContentType = "application/json"

// The same package writes its own value again.
func Announce(send func(string, string)) {
	send("worker:ready", ContentType)
	fmt.Println("password")
}
