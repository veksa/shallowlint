package golang

import (
	"bytes"
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A template (text/template, html/template and what is built on them) calls methods by name, on data whose type
// nothing tells: `{{ .Title }}` is a field or a method Title of whatever the template runs on. The names a package's
// templates use are names the reader cannot resolve, and it lists them as such.
//
// A package's templates are its string constants, the files it embeds, and the files of the repository its strings
// name (`template.ParseFiles("web/list.html")`, `ParseGlob("web/*.tmpl")`), from whatever folder the program runs.

var (
	templateAction = regexp.MustCompile(`(?s)\{\{(.*?)\}\}`)
	// templateQuoted is what an action holds that is no code: a comment, a string, a character.
	templateQuoted = regexp.MustCompile("(?s)/\\*.*?\\*/|\"(?:[^\"\\\\\n]|\\\\.)*\"|`[^`]*`|'(?:[^'\\\\\n]|\\\\.)*'")
	// templateChain is a chain of names off the dot, a variable or a parenthesis: `.Unit.What`, `$row.Total`,
	// `(index .Rows 0).Name`. One off a word (`user.Name`) belongs to another kind of template.
	templateChain = regexp.MustCompile(`(?:^|[^\pL\d_.$])(?:\$[\pL\d_]*)?((?:\.[\pL\d_]+)+)`)
	embedLine     = regexp.MustCompile(`(?m)^[ \t]*//go:embed[ \t]+(.+?)\r?$`)
	embedPattern  = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`|\\S+")
)

// templateNames are the exported names a template's text reads off its data.
func templateNames(text []byte) []string {
	if !bytes.Contains(text, []byte("{{")) {
		return nil
	}
	var names []string
	for _, action := range templateAction.FindAllSubmatch(text, -1) {
		code := templateQuoted.ReplaceAll(action[1], []byte(`""`))
		for _, chain := range templateChain.FindAllSubmatch(code, -1) {
			for _, name := range strings.Split(string(chain[1][1:]), ".") {
				if token.IsExported(name) {
					names = append(names, name)
				}
			}
		}
	}
	return names
}

// namesByText notes the names a file's strings, and the files it embeds or names, use: a method of any type may be
// the one called.
func (e *emitter) namesByText(s *source) {
	l := e.l
	var names []string
	for _, file := range embedded(e.p.dir, s.text) {
		names = append(names, l.namesOfFile(file)...)
	}
	ast.Inspect(s.file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.CallExpr:
			// reflect.Value.MethodByName("Title") calls it as a template does.
			if called := embeddedName(node.Fun); called != nil && called.Name == "MethodByName" && len(node.Args) == 1 {
				if name, ok := stringOf(node.Args[0]); ok {
					names = append(names, name)
				}
			}
		case *ast.BasicLit:
			text, ok := stringOf(node)
			if !ok {
				break
			}
			names = append(names, templateNames([]byte(text))...)
			for _, file := range l.filesNamed(text) {
				names = append(names, l.namesOfFile(file)...)
			}
		}
		return true
	})
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		e.out.names = append(e.out.names, s.rel+": "+name)
	}
}

func stringOf(expr ast.Expr) (string, bool) {
	literal, ok := unparen(expr).(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(literal.Value)
	return text, err == nil
}

// embedded are the files the `//go:embed` lines of a file name: patterns from its folder, a folder standing for all
// it holds but the names that start with a dot or an underscore (`all:` holds those too).
func embedded(dir string, text []byte) []string {
	if !bytes.Contains(text, []byte("//go:embed")) {
		return nil
	}
	root := os.DirFS(dir)
	var files []string
	for _, line := range embedLine.FindAllSubmatch(text, -1) {
		for _, pattern := range embedPattern.FindAllString(string(line[1]), -1) {
			if unquoted, err := strconv.Unquote(pattern); err == nil {
				pattern = unquoted
			}
			pattern, all := strings.CutPrefix(pattern, "all:")
			matches, _ := fs.Glob(root, pattern)
			for _, match := range matches {
				_ = fs.WalkDir(root, match, func(name string, entry fs.DirEntry, err error) error {
					if err != nil {
						return nil
					}
					if hidden := strings.HasPrefix(entry.Name(), ".") || strings.HasPrefix(entry.Name(), "_"); hidden && !all && name != match {
						if entry.IsDir() {
							return fs.SkipDir
						}
						return nil
					}
					if entry.Type().IsRegular() {
						files = append(files, filepath.Join(dir, filepath.FromSlash(name)))
					}
					return nil
				})
			}
		}
	}
	return files
}

// notTemplates are the extensions of files that are embedded or named, but never run as a template.
var notTemplates = map[string]bool{
	".go": true, ".js": true, ".mjs": true, ".ts": true, ".tsx": true, ".map": true, ".css": true, ".wasm": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true, ".ico": true, ".woff": true,
	".woff2": true, ".ttf": true, ".otf": true, ".eot": true, ".mp3": true, ".mp4": true, ".ogg": true, ".wav": true,
	".webm": true, ".pdf": true, ".zip": true, ".gz": true, ".br": true, ".bin": true, ".db": true,
}

// templateSize is the size above which a file is data, not a template.
const templateSize = 1 << 20

// namesOfFile are the names the template in a file uses, read once.
func (l *loader) namesOfFile(abs string) []string {
	if names, ok := l.templates.Load(abs); ok {
		return names.([]string)
	}
	var names []string
	if info, err := os.Stat(abs); err == nil && info.Mode().IsRegular() && info.Size() <= templateSize && !notTemplates[path.Ext(filepath.ToSlash(abs))] {
		if text, err := os.ReadFile(abs); err == nil {
			names = templateNames(text)
		}
	}
	l.templates.Store(abs, names)
	return names
}

// filesNamed are the files of the repository a string names: by a path, or by a pattern of path.Match, that its own
// path ends with. A name with no extension (`list`) and a bare `*` name no file.
func (l *loader) filesNamed(text string) []string {
	if len(text) > 200 || strings.ContainsAny(text, " \n\t:{}<>") || !strings.Contains(path.Base(text), ".") && !strings.HasSuffix(text, "/*") {
		return nil
	}
	name := strings.TrimPrefix(path.Clean("/"+text), "/")
	for strings.HasPrefix(name, "../") {
		name = name[len("../"):]
	}
	l.byBase.once.Do(func() {
		l.byBase.files = map[string][]string{}
		for _, file := range l.files {
			if !notTemplates[path.Ext(file)] {
				l.byBase.files[path.Base(file)] = append(l.byBase.files[path.Base(file)], file)
			}
		}
	})
	var files []string
	if !strings.Contains(name, "*") {
		for _, file := range l.byBase.files[path.Base(name)] {
			if file == name || strings.HasSuffix(file, "/"+name) {
				files = append(files, filepath.Join(l.root, filepath.FromSlash(file)))
			}
		}
		return files
	}
	for base, all := range l.byBase.files {
		if ok, err := path.Match(path.Base(name), base); err != nil || !ok {
			continue
		}
		for _, file := range all {
			parts := strings.Split(file, "/")
			if n := strings.Count(name, "/") + 1; n <= len(parts) {
				if ok, _ := path.Match(name, strings.Join(parts[len(parts)-n:], "/")); ok {
					files = append(files, filepath.Join(l.root, filepath.FromSlash(file)))
				}
			}
		}
	}
	return files
}
