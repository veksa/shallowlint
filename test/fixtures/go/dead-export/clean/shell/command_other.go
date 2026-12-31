//go:build !windows

package shell

func command(name string) string { return name }
