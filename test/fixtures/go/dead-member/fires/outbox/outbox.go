// Package outbox sends notes in the background.
package outbox

import "sync"

type Outbox struct{ going sync.WaitGroup }

func (o *Outbox) Send(note string, to func(string)) { o.going.Go(func() { to(note) }) }

// Wait is called by the tests of this package alone, which could wait for the group themselves.
func (o *Outbox) Wait() { o.going.Wait() }
