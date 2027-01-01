package discover

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

var (
	// toolPlugin is a package a tool finds by a shorter name: `extends: ["@acme"]` is `@acme/eslint-config`.
	toolPlugin = regexp.MustCompile(`(?:^|/)(?:eslint|babel|stylelint|prettier|commitlint|postcss|remark|rehype)-(?:config|plugin|preset|parser|formatter)(?:-|$)`)
	// linkedFile is a file by which a native build finds a package among the installed ones.
	linkedFile = regexp.MustCompile(`^(?:expo-module\.config\.json|react-native\.config\.[cm]?[jt]s|app\.plugin\.[cm]?js|[^/]+\.podspec|(?:android|ios)/.+)$`)
	// madeUp are the folders whose packages are examples for a test or a generator.
	madeUp = regexp.MustCompile(`(?:^|/)(?:__tests__|__fixtures__|fixtures?|testdata|templates?)(?:/|$)`)
	// wordless are files that name no package but in passing: lock files, pictures, sounds, fonts, archives.
	wordless = regexp.MustCompile(`(?i)\.(?:lock|snap|map|svg|png|jpe?g|gif|webp|avif|ico|icns|pdf|ttf|otf|woff2?|mp[34]|m4a|mov|webm|ogg|wav|riv|glb|fbx|psd|zip|gz|jar|aar|so|a|dylib|dll|exe|bin|wasm)$|(?:^|/)(?:package-lock\.json|pnpm-lock\.yaml)$`)
	// builtName is the start of a name whose end the code works out: "`@acme/${name}`", `'@acme/' + name`.
	builtName = regexp.MustCompile("([@\\w./-]+)(?:\\$\\{|[\"'`]\\s*\\+)")
)

// longest is the size in bytes of the largest file searched for names.
const longest = 1 << 20

// idle lists, by folder, the repository's own packages that the package.json there installs and nothing in the folder
// uses: no import leads to one, and no file names it, a command of it or its folder.
func (w *Workspace) idle(own map[string]map[string]string, imports []model.ImportEdge) map[string][]model.IdleDependency {
	used := map[[2]string]bool{}
	for i := range imports {
		from, to := nearestPackage(w.packages, parentDir(imports[i].File)), nearestPackage(w.packages, imports[i].To)
		if from != nil && to != nil && !strings.HasPrefix(imports[i].To, "package:") {
			used[[2]string{from.Dir, to.Dir}] = true
		}
	}
	held := map[string][]string{}
	for _, file := range w.Files.Files {
		if info := nearestPackage(w.packages, parentDir(file)); info != nil {
			held[info.Dir] = append(held[info.Dir], file)
		}
	}
	found := map[string][]model.IdleDependency{}
	for dir, dependencies := range own {
		info := w.packages[dir]
		if madeUp.MatchString(dir) || w.excluded(path.Join(dir, "package.json")) {
			continue
		}
		unused := map[string][]string{}
		for name, target := range dependencies {
			if !used[[2]string{dir, target}] && info.installs(name) && isPlainCode(target, held[target]) &&
				!toolPlugin.MatchString(name) && !strings.HasPrefix(name, "@types/") && !w.askedFor(own, dir, name) {
				unused[name] = w.calledBy(dir, name, target)
			}
		}
		w.strikeNamed(unused, info, held[dir])
		if len(unused) > 0 {
			found[dir] = w.linesOf(dir, slices.SortedFunc(maps.Keys(unused), textorder.CodeUnits))
		}
	}
	return found
}

// installs: the package is one the code of p needs to run or to be built, and no promise to those who use p.
func (p *PackageInfo) installs(name string) bool {
	return (p.lists("dependencies", name) || p.lists("devDependencies", name)) && !p.lists("peerDependencies", name) &&
		!p.lists("optionalDependencies", name)
}

// lists: a field of the package.json names the package.
func (p *PackageInfo) lists(field, name string) bool {
	entries, ok := get(p.fields, field).(*jsjson.Object)
	if !ok {
		return false
	}
	_, listed := entries.Get(name)
	return listed
}

// isPlainCode: the package has code, and nothing a native build would link it by with no code naming it.
func isPlainCode(dir string, files []string) bool {
	return slices.ContainsFunc(files, sourcePattern.MatchString) &&
		!slices.ContainsFunc(files, func(file string) bool { return linkedFile.MatchString(strings.TrimPrefix(file, dir+"/")) })
}

// askedFor: another package the one in dir depends on, at any remove, leaves it to that one to install the named
// package: it has it for a peer, or depends on it and is linked by its folder, whose own dependencies are not installed.
func (w *Workspace) askedFor(own map[string]map[string]string, dir, name string) bool {
	seen := map[string]bool{dir: true}
	queue := []string{dir}
	for len(queue) > 0 {
		for _, target := range own[queue[0]] {
			if !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
		queue = queue[1:]
	}
	delete(seen, dir)
	_, linked := w.packages[dir].Specs[name]
	for other := range seen {
		info := w.packages[other]
		if peers, ok := get(info.fields, "peerDependencies").(*jsjson.Object); ok {
			if _, asked := peers.Get(name); asked {
				return true
			}
		}
		if linked && info.Dependencies[name] {
			return true
		}
	}
	return false
}

// calledBy are the words that show a use of a package in the files of the one in dir: its name, its commands and its
// folder.
func (w *Workspace) calledBy(dir, name, target string) []string {
	words := []string{name}
	switch commands := get(w.packages[target].fields, "bin").(type) {
	case string:
		words = append(words, path.Base(name))
	case *jsjson.Object:
		words = append(words, commands.Keys()...)
	}
	if relative, err := filepath.Rel("/"+dir, "/"+target); err == nil {
		relative = filepath.ToSlash(relative)
		words = append(words, "../"+strings.TrimLeft(relative, "./"))
		if !strings.HasPrefix(relative, "../") {
			words = append(words, relative)
		}
	}
	if strings.Contains(target, "/") {
		words = append(words, target)
	}
	return words
}

// strikeNamed takes out of unused the packages that one of a package's files names.
func (w *Workspace) strikeNamed(unused map[string][]string, info *PackageInfo, files []string) {
	strike := func(text string) {
		var built []string
		if strings.Contains(text, "${") || strings.Contains(text, "+") {
			for _, match := range builtName.FindAllStringSubmatch(text, -1) {
				built = append(built, match[1])
			}
		}
		for name, words := range unused {
			if slices.ContainsFunc(words, func(word string) bool { return hasWord(text, word) }) ||
				slices.ContainsFunc(built, func(start string) bool { return len(start) > 2 && strings.HasPrefix(name, start) }) {
				delete(unused, name)
			}
		}
	}
	if len(unused) > 0 {
		strike(info.besides())
	}
	if len(info.Workspaces) > 0 {
		// What a workspace's root installs, the scripts of all its packages can call.
		for _, other := range w.packages {
			strike(strings.Join(other.Scripts, "\n"))
		}
	}
	for _, file := range files {
		if len(unused) == 0 {
			return
		}
		absolute := filepath.Join(w.Root, filepath.FromSlash(file))
		stat, err := os.Stat(absolute)
		if err != nil || stat.Size() > longest || wordless.MatchString(file) || path.Base(file) == "package.json" {
			continue
		}
		data, err := os.ReadFile(absolute)
		if err != nil {
			continue
		}
		text := string(data)
		if strings.EqualFold(path.Ext(file), ".md") {
			text = importLines(text)
		}
		strike(text)
	}
}

// besides is what the package.json says outside its lists of dependencies.
func (p *PackageInfo) besides() string {
	rest := jsjson.NewObject()
	for _, key := range p.fields.Keys() {
		if !slices.Contains(dependencyFields, key) {
			rest.Set(key, get(p.fields, key))
		}
	}
	text, _ := jsjson.MarshalIndent(rest, "")
	return string(text)
}

// importLines are the lines of a Markdown page that a site generator runs as code: its text names packages in passing.
func importLines(text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "import ") || strings.HasPrefix(line, "export ") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

// hasWord: the text has the word, and not as a part of a longer name.
func hasWord(text, word string) bool {
	inName := func(c byte) bool {
		return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(word)
		if (start == 0 || !inName(text[start-1]) || !inName(word[0])) && (end == len(text) || !inName(text[end])) {
			return true
		}
		from = start + 1
	}
}

// linesOf finds the lines of a package.json that name packages.
func (w *Workspace) linesOf(dir string, names []string) []model.IdleDependency {
	data, _ := os.ReadFile(filepath.Join(w.Root, filepath.FromSlash(dir), "package.json"))
	lines := strings.Split(string(data), "\n")
	idle := make([]model.IdleDependency, 0, len(names))
	for _, name := range names {
		line := slices.IndexFunc(lines, func(line string) bool {
			key, _, ok := strings.Cut(strings.TrimSpace(line), ":")
			return ok && strings.TrimSpace(key) == `"`+name+`"`
		})
		idle = append(idle, model.IdleDependency{Name: name, Line: max(line, 0) + 1})
	}
	slices.SortStableFunc(idle, func(a, b model.IdleDependency) int { return a.Line - b.Line })
	return idle
}
