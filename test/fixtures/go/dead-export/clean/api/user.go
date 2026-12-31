package api

import "strings"

// Valid is a method of a generated type: who calls it is not known.
func (u *User) Valid() bool { return Known(u.Name) }

// Known is used by it.
func Known(name string) bool { return strings.TrimSpace(name) != "" }
