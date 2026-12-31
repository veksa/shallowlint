package docs

import (
	"encoding/json"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/model"
)

// around is what the documents of a repository can point to.
type around struct {
	root  string
	files map[string]bool
	// folders are the folders that hold files, at any depth.
	folders map[string]bool
	// ends are the ends of the files' paths, of two names or more: a document may leave out where a path begins.
	ends map[string]bool
	// named are the files of each name.
	named map[string][]string
	// scripts are the names of every package.json's scripts, tools those of the programs its packages bring.
	scripts, tools map[string]bool
	// once are the files the repository had and has no more, by the ends of their paths, and onceScripts the scripts its
	// package.json files had; nil until they are asked for.
	once        map[string]lost
	onceScripts map[string]bool
}

// lost is a file that is gone, and its place among them, the last deleted first.
type lost struct {
	file  string
	place int
}

func lookAround(root string, files []string) *around {
	a := &around{root: root, files: map[string]bool{}, folders: map[string]bool{"": true}, ends: map[string]bool{},
		named: map[string][]string{}, scripts: map[string]bool{}, tools: map[string]bool{}}
	for _, file := range files {
		a.files[file] = true
		a.named[path.Base(file)] = append(a.named[path.Base(file)], file)
		for _, end := range ends(file) {
			a.ends[end] = true
		}
		for folder := path.Dir(file); folder != "." && !a.folders[folder]; folder = path.Dir(folder) {
			a.folders[folder] = true
		}
		if path.Base(file) == "package.json" {
			a.packageScripts(file)
		}
	}
	return a
}

// ends are a path and what is left of it without its first folders, of two names or more.
func ends(file string) []string {
	parts := strings.Split(file, "/")
	var list []string
	for i := 0; i < len(parts)-1; i++ {
		list = append(list, strings.Join(parts[i:], "/"))
	}
	return list
}

func (a *around) packageScripts(file string) {
	data, err := os.ReadFile(filepath.Join(a.root, filepath.FromSlash(file)))
	if err != nil {
		return
	}
	var manifest struct {
		Scripts, Dependencies, DevDependencies map[string]any
	}
	if json.Unmarshal(data, &manifest) != nil {
		return
	}
	for name := range manifest.Scripts {
		a.scripts[name] = true
	}
	for _, packages := range []map[string]any{manifest.Dependencies, manifest.DevDependencies} {
		for name := range packages {
			a.tools[path.Base(name)] = true
		}
	}
	programs, _ := os.ReadDir(filepath.Join(a.root, filepath.FromSlash(path.Dir(file)), "node_modules", ".bin"))
	for _, program := range programs {
		a.tools[program.Name()] = true
	}
}

// deleted finds the path of a file the repository once had by the end of it. Git is asked once, when a document first
// names a file that is not there.
func (a *around) deleted(end string) (lost, bool) {
	if a.once == nil {
		a.once = map[string]lost{}
		call := git.Call{Folder: a.root}
		history, _ := call.Run("log", "--diff-filter=D", "--no-renames", "--name-only", "--format=", "--relative", "-z", "HEAD", "--", ".")
		// What is deleted from the working tree and not committed yet.
		committed, _ := call.Run("ls-tree", "-r", "--name-only", "-z", "HEAD", ".")
		place := 0
		for _, list := range [][]byte{committed, history} {
			for _, file := range strings.Split(string(list), "\x00") {
				if file = strings.TrimPrefix(file, "\n"); file == "" || a.files[file] {
					continue
				}
				place++
				for _, end := range ends(file) {
					if _, ok := a.once[end]; !ok {
						a.once[end] = lost{file, place}
					}
				}
			}
		}
	}
	found, ok := a.once[end]
	return found, ok
}

// removedKey is a line a change took out of a package.json: a script, or a package.
var removedKey = regexp.MustCompile(`(?m)^-\s+"([\w:.-]+)": "`)

// hadScript tells whether a package.json of the repository once had a script of a name.
func (a *around) hadScript(name string) bool {
	if a.onceScripts == nil {
		a.onceScripts = map[string]bool{}
		changes, _ := git.Call{Folder: a.root}.Run("log", "--format=", "--patch", "--unified=0", "--no-renames", "HEAD", "--", ":(glob)**/package.json")
		for _, key := range removedKey.FindAllSubmatch(changes, -1) {
			a.onceScripts[string(key[1])] = true
		}
	}
	return a.onceScripts[name]
}

// onDisk is for what git does not know: a file that is ignored, or in a package.
func (a *around) onDisk(file string) bool {
	_, err := os.Stat(filepath.Join(a.root, filepath.FromSlash(file)))
	return err == nil
}

var (
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	// link is a link's target, in angle brackets or not, or that of a reference (`[name]: target`).
	link  = regexp.MustCompile(`\[[^\]\n]*\]\(\s*(?:<([^>\n]+)>|([^)\s<>]+))(?:\s+["'(][^)\n]*)?\)|^\s{0,3}\[[^\]\n]+\]:\s+<?([^\s>]+)>?`)
	fence = regexp.MustCompile("^\\s*(```+|~~~+)")
	// filePath is a path to a file of a kind people write by hand: folders, a name and an extension.
	filePath = regexp.MustCompile(`^(?:\.{1,2}/)*(?:[\w@.()\[\]+-]+/)+[\w@.()\[\]+-]+\.(?:tsx?|jsx?|[mc][tj]s|go|py|rs|kts?|swift|cs|java|md|mdx|ya?ml|json|sh|toml|sql|proto|css|scss|html|gradle|prisma)$`)
	position = regexp.MustCompile(`(?::\d+(?:[-:]\d+)*|#L\d+(?:-L?\d+)?|\(\))$`)
	scheme   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
	// scriptRun is a command that runs a script of a package.json: at the start of a command, by the name of the runner.
	scriptRun = regexp.MustCompile(`(?:^|&&|\|\||[;|(]|\$ )\s*(?:[A-Z_][A-Z0-9_]*=\S+\s+)*(?:(?:npm|pnpm|yarn|bun) run|yarn|pnpm)\s+([a-z][\w:.-]*)(\s|$|[&;|)])`)
)

// gone lists what a document points to that is not there, each thing once: globs, links and scripts in the order of the
// lines, then the files, the last deleted first — what a change has just broken stands at the top of a long list.
func (a *around) gone(doc, text string) []model.Gone {
	var list []model.Gone
	seen := map[string]bool{}
	places := map[string]int{}
	add := func(kind, name string, line int, now string) {
		if id := kind + "\x00" + name; !seen[id] {
			seen[id] = true
			list = append(list, model.Gone{Kind: kind, Name: name, Line: line, Now: now})
		}
	}
	for _, glob := range a.emptyGlobs(doc, text) {
		add("glob", glob.text, glob.number, "")
	}
	open := ""
	for i, line := range strings.Split(text, "\n") {
		if mark := fence.FindStringSubmatch(line); mark != nil {
			switch {
			case open == "":
				open = mark[1]
			case strings.HasPrefix(mark[1], open):
				open = ""
			}
			continue
		}
		if open != "" {
			for _, name := range a.unknownScripts(strings.TrimSpace(line)) {
				add("script", name, i+1, "")
			}
			continue
		}
		for _, code := range inlineCode.FindAllStringSubmatch(line, -1) {
			words := strings.TrimSpace(code[1])
			if file, was, dead := a.deadFile(doc, words); dead {
				now := ""
				if same := a.named[path.Base(was.file)]; len(same) == 1 {
					now = same[0]
				}
				places[file] = was.place
				add("file", file, i+1, now)
			}
			for _, name := range a.unknownScripts(words) {
				add("script", name, i+1, "")
			}
		}
		for _, found := range link.FindAllStringSubmatch(inlineCode.ReplaceAllString(line, "``"), -1) {
			if target := found[1] + found[2] + found[3]; a.deadLink(doc, target) {
				add("link", target, i+1, "")
			}
		}
	}
	slices.SortStableFunc(list, func(one, other model.Gone) int { return places[one.Name] - places[other.Name] })
	return list
}

// agentRule is a document an agent reads when it opens a file that one of the globs under `paths` matches: a rule, or a
// skill. The globs start from the folder that holds .claude.
var agentRule = regexp.MustCompile(`^(|.*/)\.claude/(?:rules/.+|skills/.+/SKILL)\.md$`)

// emptyGlobs are the globs of an agent's rule that match no file: the agent never reads the rule on their account.
func (a *around) emptyGlobs(doc, text string) []frontLine {
	place := agentRule.FindStringSubmatch(doc)
	if place == nil {
		return nil
	}
	var empty []frontLine
	for _, line := range frontLines(text, "paths") {
		for _, glob := range globsOf(line.text) {
			if !a.matches(place[1], glob) {
				empty = append(empty, frontLine{glob, line.number})
			}
		}
	}
	return empty
}

// globsOf are the globs in a line of YAML: an item of a list, or several with commas between them, with quotes or
// without. The commas inside braces are the glob's own.
func globsOf(line string) []string {
	line, _, _ = strings.Cut(line, " #")
	line = strings.TrimSpace(line)
	line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
	if line == "]" {
		return nil
	}
	if list, ok := strings.CutPrefix(line, "["); ok {
		line = strings.TrimSuffix(list, "]")
	}
	var globs []string
	depth, start := 0, 0
	for at := range len(line) + 1 {
		switch {
		case at < len(line) && line[at] == '{':
			depth++
		case at < len(line) && line[at] == '}':
			depth--
		case at == len(line) || line[at] == ',' && depth == 0:
			if glob := strings.Trim(strings.TrimSpace(line[start:at]), `"'`); glob != "" {
				globs = append(globs, glob)
			}
			start = at + 1
		}
	}
	return globs
}

// wildcards are the parts of a glob that stand for any name, or for one of several.
var wildcards = regexp.MustCompile(`\*+|\?|\{[^{}]*\}`)

// matches tells whether a glob that starts from a folder matches a file. One that leaves files out is taken to, and so
// is one of files git ignores: whether they are there is not known.
func (a *around) matches(folder, glob string) bool {
	if strings.HasPrefix(glob, "!") {
		return true
	}
	glob = strings.TrimPrefix(strings.ReplaceAll(glob, `\`, ""), "./")
	match := config.GlobMatcher([]string{glob})
	for file := range a.files {
		if below, ok := strings.CutPrefix(file, folder); ok && match(below) {
			return true
		}
	}
	example := path.Join(folder, wildcards.ReplaceAllString(glob, "x"))
	_, err := git.Call{Folder: a.root}.Run("check-ignore", "--no-index", "--quiet", "--", example)
	return err == nil
}

// deadFile reads words as the path of a file, relative to the document or to the root or without its first folders. It
// is dead when there is none and git knows there was: a path nobody ever had may be an example, or a file to make.
func (a *around) deadFile(doc, words string) (string, lost, bool) {
	file := position.ReplaceAllString(words, "")
	if !filePath.MatchString(file) || strings.Contains(file, "node_modules/") {
		return "", lost{}, false
	}
	beside, above := path.Join(path.Dir(doc), file), path.Clean(file)
	for _, at := range []string{beside, above} {
		if a.files[at] || a.ends[at] || !strings.HasPrefix(at, "../") && a.onDisk(at) {
			return "", lost{}, false
		}
	}
	was, ok := a.deleted(beside)
	if !ok {
		was, ok = a.deleted(above)
	}
	return file, was, ok
}

// deadLink tells whether a link leads to a file or a folder of the repository that is not there.
func (a *around) deadLink(doc, target string) bool {
	if scheme.MatchString(target) || strings.ContainsAny(target, "{}$*|") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "#") {
		return false
	}
	target, _, _ = strings.Cut(target, "#")
	target, _, _ = strings.Cut(target, "?")
	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}
	at := path.Join(path.Dir(doc), target)
	if target == "" || at == "." || strings.HasPrefix(at, "..") {
		return false
	}
	for _, end := range []string{"", ".md", ".mdx", "/README.md", "/index.md"} {
		if a.files[at+end] || a.folders[at+end] {
			return false
		}
	}
	return !a.onDisk(at)
}

// runnerCommands are what follows `yarn` or `pnpm` and is no script.
var runnerCommands = strings.Fields(`add audit bin build cache check ci config constraints create dedupe deploy dlx env exec
	explain fetch help import info init install link list login logout ls node npm outdated pack patch patch-commit plugin prune
	publish rebuild remove run search set stage start store test tag team unlink unplug up update upgrade upgrade-interactive
	version versions why workspace workspaces global`)

// unknownScripts are the scripts a command runs that a package.json once had and none has now.
func (a *around) unknownScripts(command string) []string {
	if len(a.scripts) == 0 {
		return nil
	}
	var unknown []string
	for _, run := range scriptRun.FindAllStringSubmatch(command, -1) {
		name := strings.TrimRight(run[1], ".:")
		if !a.scripts[name] && !a.tools[name] && !slices.Contains(runnerCommands, name) && a.hadScript(name) {
			unknown = append(unknown, name)
		}
	}
	return unknown
}
