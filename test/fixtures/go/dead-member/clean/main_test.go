package main

import (
	"testing"

	"demo/outbox"
)

func TestGreet(t *testing.T) {
	var box outbox.Outbox
	sent := ""
	greet(&box, func(note string) { sent = note })
	box.Wait()
	if sent != "hello" {
		t.Error(sent)
	}
}
