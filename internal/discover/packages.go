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

// folderSpec is a dependency spec that names a folder of the repository instead of a version.
var folderSpec = regexp.MustCompile(`^(?:file|link|portal):`)

// workspaceGlobs reads a `workspaces` field: a list of globs, or Yarn's `{"packages": [...]}`.
func workspaceGlobs(value any) []string {
	if object, ok := value.(*jsjson.Object); ok {
		value = get(object, "packages")
	}
	list, _ := value.([]any)
	var globs []string
	for _, entry := range list {
		if text, ok := entry.(string); ok && !strings.HasPrefix(text, "!") {
			globs = append(globs, strings.TrimSuffix(strings.TrimPrefix(path.Clean(text), "./"), "/"))
		}
	}
	return globs
}

// matchFolder tells whether a folder, relative to a workspace root, matches one of its globs: `*` within a segment,
// `**` across any number of them.
func matchFolder(glob, folder string) bool {
	return matchSegments(strings.Split(glob, "/"), strings.Split(folder, "/"))
}

func matchSegments(glob, folder []string) bool {
	if len(glob) == 0 {
		return len(folder) == 0
	}
	if glob[0] == "**" {
		for skip := 0; skip <= len(folder); skip++ {
			if matchSegments(glob[1:], folder[skip:]) {
				return true
			}
		}
		return false
	}
	if len(folder) == 0 {
		return false
	}
	matched, err := path.Match(glob[0], folder[0])
	return err == nil && matched && matchSegments(glob[1:], folder[1:])
}

// packageRoots are the repository's package.json folders, each with the folders of the repository's own packages it
// depends on. A dependency is resolved the way its package manager installs it: by a folder spec, or by name among
// the packages of the same workspace. Two independent projects that each have a package of one name do not share it.
func packageRoots(packages map[string]*PackageInfo) []model.PackageRoot {
	dirs := make([]string, 0, len(packages))
	for dir := range packages {
		dirs = append(dirs, dir)
	}
	slices.SortFunc(dirs, textorder.CodeUnits)
	// The workspace a package is installed in: the nearest folder at or above it whose workspaces list it, or its own.
	workspaceOf := map[string]string{}
	for _, dir := range dirs {
		workspaceOf[dir] = dir
		for at := dir; ; at = parentDir(at) {
			if info := packages[at]; info != nil && len(info.Workspaces) > 0 && at != dir {
				inner := strings.TrimPrefix(dir, at+"/")
				if at == "" {
					inner = dir
				}
				if slices.ContainsFunc(info.Workspaces, func(glob string) bool { return matchFolder(glob, inner) }) {
					workspaceOf[dir] = at
					break
				}
			}
			if at == "" {
				break
			}
		}
	}
	byName := map[[2]string][]string{}
	for _, dir := range dirs {
		if name := packages[dir].Name; name != nil {
			key := [2]string{workspaceOf[dir], *name}
			byName[key] = append(byName[key], dir)
		}
	}
	roots := make([]model.PackageRoot, 0, len(dirs))
	for _, dir := range dirs {
		info := packages[dir]
		var uses []string
		for dependency := range info.Dependencies {
			if spec, ok := info.Specs[dependency]; ok {
				target := path.Clean(path.Join(dir, folderSpec.ReplaceAllString(spec, "")))
				if target == "." {
					target = ""
				}
				if _, known := packages[target]; known && target != dir {
					uses = append(uses, target)
				}
				continue
			}
			// A name two packages of one workspace hold is not resolved: the package manager would refuse it.
			if found := byName[[2]string{workspaceOf[dir], dependency}]; len(found) == 1 && found[0] != dir {
				uses = append(uses, found[0])
			}
		}
		slices.SortFunc(uses, textorder.CodeUnits)
		roots = append(roots, model.PackageRoot{Dir: dir, Uses: slices.Compact(uses), Declares: slices.SortedFunc(maps.Keys(info.Dependencies), textorder.CodeUnits)})
	}
	return roots
}

// manifests reads what names packages besides the repository's own package.json files.
func manifests(repository RepositoryFiles) *model.Manifests {
	found := &model.Manifests{}
	for _, file := range repository.Files {
		if base := path.Base(file); base == "deno.json" || base == "deno.jsonc" {
			found.ImportMaps = append(found.ImportMaps, parentDir(file))
		}
	}
	above := map[string]bool{}
	for dir := repository.Root; !exists(filepath.Join(dir, ".git")); {
		parent := filepath.Dir(dir)
		if parent == dir {
			// No git repository holds the folder: what lies above it is not the code's.
			return found
		}
		dir = parent
		data, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			continue
		}
		if value, err := jsjson.Parse(data); err == nil {
			if object, ok := value.(*jsjson.Object); ok {
				for _, field := range dependencyFields {
					if entries, ok := get(object, field).(*jsjson.Object); ok {
						for _, name := range entries.Keys() {
							above[name] = true
						}
					}
				}
			}
		}
		found.Above = slices.SortedFunc(maps.Keys(above), textorder.CodeUnits)
	}
	return found
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

func parentDir(dir string) string {
	parent := path.Dir(dir)
	if parent == "." || parent == "/" {
		return ""
	}
	return parent
}

// scriptPath is a source file a command runs by its path: `tsx .scripts/gen.ts`, `node ./tools/x.mjs`.
var scriptPath = regexp.MustCompile(`(?:^|[\s=])(?:\./)?([\w@./-]+\.(?:ts|tsx|mts|cts|js|jsx|mjs|cjs))\b`)

// scriptRun maps the files the packages' scripts run by path, resolved from each package's folder, to that folder.
func scriptRun(packages map[string]*PackageInfo) map[string]string {
	run := map[string]string{}
	for dir, info := range packages {
		for _, command := range info.Scripts {
			for _, match := range scriptPath.FindAllStringSubmatch(command, -1) {
				file := path.Clean(path.Join(dir, match[1]))
				if known, ok := run[file]; !ok || len(dir) > len(known) {
					run[file] = dir
				}
			}
		}
	}
	return run
}

// toolDirs are hidden folders of tools, never the code's own: version control, package managers, build output.
var toolDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".yarn": true, ".pnpm-store": true, ".npm": true, ".next": true,
	".nuxt": true, ".expo": true, ".turbo": true, ".cache": true, ".gradle": true, ".build": true, ".venv": true,
	".idea": true, ".vscode": true, ".swiftpm": true, ".parcel-cache": true, ".svelte-kit": true, ".output": true,
}

// scriptDirs are the hidden folders that hold scripts run by hand: `.scripts`, `.bin`, `.tools`.
var scriptDirs = map[string]bool{".scripts": true, ".script": true, ".bin": true, ".tools": true}

// hiddenAway tells a file under a hidden folder that is not read as an orphan. A tsconfig's wildcards skip hidden
// folders, yet a script there is the package's code when a package.json script runs it, or when it sits in a
// script folder (`.scripts/`) — unless a tool's folder (`.git`, `.yarn`, `.next`) holds it.
func hiddenAway(file string, run map[string]string) bool {
	parts := strings.Split(path.Dir(file), "/")
	hidden, scripts := false, false
	for _, part := range parts {
		if toolDirs[part] {
			return true
		}
		if strings.HasPrefix(part, ".") && part != "." {
			hidden = true
			scripts = scripts || scriptDirs[part]
		}
	}
	_, started := run[file]
	return hidden && !scripts && !started
}
