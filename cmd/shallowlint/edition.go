package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"sync"
)

// channel is "release" in the binaries that npm and GitHub ship: scripts/build-binaries.sh sets it.
var channel = ""

// edition tells a build from source from the release of its version, and from other builds from source: the commit it
// was built from, or the program file itself when it was built from uncommitted code. What one of them has cached may be
// wrong for another, though all carry one version. "" for a release.
var edition = sync.OnceValue(func() string {
	if channel == "release" {
		return ""
	}
	settings := map[string]string{}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			settings[setting.Key] = setting.Value
		}
	}
	if revision := settings["vcs.revision"]; revision != "" && settings["vcs.modified"] == "false" {
		return "+" + revision
	}
	program, err := os.Executable()
	if err != nil {
		return "+source"
	}
	file, err := os.Stat(program)
	if err != nil {
		return "+source"
	}
	return fmt.Sprintf("+source.%d.%d", file.Size(), file.ModTime().UnixNano())
})
