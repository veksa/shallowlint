package golang

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Toolchain is where the standard library and the module cache are: GOROOT holds the library's sources, GOMODCACHE
// the modules the go command has downloaded. Either is "" when there is none; the reader then leaves those imports
// unresolved.
type Toolchain struct {
	GOROOT     string
	GOMODCACHE string
}

// FindToolchain finds the two folders as the go command would, without running it (even `go env` writes telemetry
// counters): the environment, then the go command's settings file (`go env -w`), then GOROOT from where the go
// binary on PATH really is and the module cache under GOPATH.
func FindToolchain() Toolchain {
	settings := goSettings()
	setting := func(name string) string {
		if value := os.Getenv(name); value != "" {
			return value
		}
		return settings[name]
	}
	t := Toolchain{GOROOT: setting("GOROOT"), GOMODCACHE: setting("GOMODCACHE")}
	if t.GOROOT == "" {
		if binary, err := exec.LookPath("go"); err == nil {
			// A Windows junction on the way (a Go installed on another drive and linked) cannot be resolved here, but
			// the path through it leads to the same folder.
			if real, err := filepath.EvalSymlinks(binary); err == nil {
				binary = real
			}
			t.GOROOT = filepath.Dir(filepath.Dir(binary))
		}
	}
	if t.GOMODCACHE == "" {
		gopath := setting("GOPATH")
		if gopath == "" {
			if home, err := os.UserHomeDir(); err == nil {
				gopath = filepath.Join(home, "go")
			}
		} else {
			gopath = filepath.SplitList(gopath)[0]
		}
		if gopath != "" {
			t.GOMODCACHE = filepath.Join(gopath, "pkg", "mod")
		}
	}
	if t.GOROOT != "" && !isFolder(filepath.Join(t.GOROOT, "src", "fmt")) {
		t.GOROOT = ""
	}
	if t.GOMODCACHE != "" && !isFolder(t.GOMODCACHE) {
		t.GOMODCACHE = ""
	}
	return t
}

// goSettings are the lines of the go command's settings file, NAME=value.
func goSettings() map[string]string {
	file := os.Getenv("GOENV")
	if file == "off" {
		return nil
	}
	if file == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil
		}
		file = filepath.Join(dir, "go", "env")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	settings := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && name != "" {
			settings[name] = value
		}
	}
	return settings
}

func isFolder(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}
