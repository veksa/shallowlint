package golang

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// goMod is what the reader needs of a go.mod: the module path, the versions it requires and its replacements. A
// go.work has the same shape: its `use` folders in Use, its replacements in Replace.
type goMod struct {
	// Dir is the absolute folder of the file.
	Dir     string
	Path    string
	Go      string
	Require map[string]string
	Replace []replacement
	Use     []string
}

// replacement is a `replace` line: Old, with Version or for every version, stands for a folder (Dir, absolute) or
// for another module version (New@NewVersion).
type replacement struct {
	Old, Version    string
	Dir             string
	New, NewVersion string
}

// readGoMod reads a go.mod or go.work, tolerating what it does not know. Nil when the file cannot be read.
func readGoMod(file string) *goMod {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	mod := &goMod{Dir: filepath.Dir(file), Require: map[string]string{}}
	block := ""
	for _, raw := range strings.Split(string(data), "\n") {
		line := raw
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		fields := tokens(line)
		if len(fields) == 0 {
			continue
		}
		if block != "" {
			if fields[0] == ")" {
				block = ""
				continue
			}
			mod.directive(block, fields)
			continue
		}
		if len(fields) == 2 && fields[1] == "(" {
			block = fields[0]
			continue
		}
		mod.directive(fields[0], fields[1:])
	}
	return mod
}

func (mod *goMod) directive(verb string, args []string) {
	switch verb {
	case "module":
		if len(args) > 0 {
			mod.Path = args[0]
		}
	case "go":
		if len(args) > 0 {
			mod.Go = args[0]
		}
	case "require":
		if len(args) >= 2 {
			mod.Require[args[0]] = args[1]
		}
	case "use":
		if len(args) > 0 {
			mod.Use = append(mod.Use, mod.local(args[0]))
		}
	case "replace":
		arrow := -1
		for i, arg := range args {
			if arg == "=>" {
				arrow = i
			}
		}
		if arrow < 1 || arrow+1 >= len(args) {
			return
		}
		r := replacement{Old: args[0]}
		if arrow == 2 {
			r.Version = args[1]
		}
		target := args[arrow+1:]
		if isLocalPath(target[0]) {
			r.Dir = mod.local(target[0])
		} else if len(target) >= 2 {
			r.New, r.NewVersion = target[0], target[1]
		} else {
			return
		}
		mod.Replace = append(mod.Replace, r)
	}
}

// local is a path written in the file, made absolute.
func (mod *goMod) local(written string) string {
	if filepath.IsAbs(written) {
		return filepath.Clean(written)
	}
	return filepath.Join(mod.Dir, filepath.FromSlash(written))
}

// isLocalPath: the right side of a replacement is a folder, as the go command tells it.
func isLocalPath(path string) bool {
	return strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") || path == "." || path == ".." ||
		filepath.IsAbs(path) || strings.HasPrefix(path, `.\`) || strings.HasPrefix(path, `..\`)
}

// tokens splits a go.mod line into words, keeping a quoted string whole.
func tokens(line string) []string {
	var words []string
	for {
		line = strings.TrimLeftFunc(line, unicode.IsSpace)
		if line == "" {
			return words
		}
		switch line[0] {
		case '"', '`':
			end := strings.IndexByte(line[1:], line[0])
			if end < 0 {
				return append(words, line[1:])
			}
			words = append(words, line[1:end+1])
			line = line[end+2:]
		case '(', ')':
			words = append(words, line[:1])
			line = line[1:]
		default:
			end := strings.IndexFunc(line, func(r rune) bool { return unicode.IsSpace(r) || r == '(' || r == ')' })
			if end < 0 {
				return append(words, line)
			}
			words = append(words, line[:end])
			line = line[end:]
		}
	}
}

// escapePath is a module path or version as the module cache spells it: an upper-case letter becomes `!` and the
// letter in lower case.
func escapePath(path string) string {
	var b strings.Builder
	for _, r := range path {
		if 'A' <= r && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// within: the import path is the module path or below it.
func within(importPath, modulePath string) bool {
	return importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")
}
