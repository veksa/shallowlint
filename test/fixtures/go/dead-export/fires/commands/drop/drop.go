// Package drop registers a command too, but nothing imports it: its init never runs.
package drop

import "demo/registry"

func init() { registry.Register("drop", Down) }

func Down() error { return nil }
