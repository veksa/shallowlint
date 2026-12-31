package outbox

import "testing"

func TestSend(t *testing.T) {
	var o Outbox
	sent := ""
	o.Send("hello", func(note string) { sent = note })
	o.Wait()
	if sent != "hello" {
		t.Error(sent)
	}
}
