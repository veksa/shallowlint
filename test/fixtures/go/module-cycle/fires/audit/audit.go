// Package audit and package ledger use each other only inside functions: still a cycle the go command refuses, so
// an error, not a lazy warning.
package audit

import "demo/ledger"

func Record(amount int) int { return ledger.Post(amount) }
