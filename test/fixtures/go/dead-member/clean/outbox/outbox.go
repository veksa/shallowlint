// Package outbox sends notes in the background.
package outbox

import "sync"

type Outbox struct{ going sync.WaitGroup }

func (o *Outbox) Send(note string, to func(string)) { o.going.Go(func() { to(note) }) }

// Wait is for the tests of the program: no test file of this package can give it to them.
func (o *Outbox) Wait() { o.going.Wait() }
