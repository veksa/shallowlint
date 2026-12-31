package shell

import "demo/winapi"

func command(name string) string { return winapi.Prefix() + Quote(name) }
