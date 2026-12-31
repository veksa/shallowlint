// Package migrate is imported for its init alone: it registers the command.
package migrate

import "demo/registry"

func init() { registry.Register("migrate", Up) }

func Up() error { return Apply(1) }

func Apply(step int) error { return nil }
