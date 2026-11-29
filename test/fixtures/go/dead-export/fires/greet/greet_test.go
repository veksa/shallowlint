package greet

import "testing"

func TestWhisper(t *testing.T) {
	if Whisper("HI") != "hi" {
		t.Fatal("not whispered")
	}
}
