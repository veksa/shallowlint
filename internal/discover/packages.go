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

// PackageName is the package an import names: `@acme/core` of `@acme/core/money`; "" for a path.
func PackageName(specifier string) string {
	if strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/") || strings.HasPrefix(specifier, "#") {
		return ""
	}
	parts := strings.SplitN(specifier, "/", 3)
	if parts[0] == "" {
		return ""
	}
	if strings.HasPrefix(parts[0], "@") && len(parts) > 1 && parts[1] != "" {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// PackageRoots are the repository's package.json folders, each with the folders of the repository's own packages it
// depends on, and those of them that nothing in it uses, by its files and by what the code imports.
func (w *Workspace) PackageRoots(imports []model.ImportEdge) []model.PackageRoot {
	own := ownDependencies(w.packages)
	idle := w.idle(own, imports)
	roots := make([]model.PackageRoot, 0, len(own))
	for _, dir := range slices.SortedFunc(maps.Keys(own), textorder.CodeUnits) {
		uses := slices.SortedFunc(maps.Values(own[dir]), textorder.CodeUnits)
		forTests := maps.Clone(own[dir])
		maps.DeleteFunc(forTests, func(name, _ string) bool { return w.packages[dir].comesWith(name) })
		roots = append(roots, model.PackageRoot{Dir: dir, Uses: slices.Compact(uses), ForTests: forTests,
			Declares: slices.SortedFunc(maps.Keys(w.packages[dir].Dependencies), textorder.CodeUnits), Idle: idle[dir]})
	}
	return roots
}

// ownDependencies are the folders of the repository's own packages that each of them depends on, by the name it has them
// under. A dependency is resolved the way its package manager installs it: by a folder spec, or by name among the
// packages of the same workspace. Two independent projects that each have a package of one name do not share it.
func ownDependencies(packages map[string]*PackageInfo) map[string]map[string]string {
	dirs := slices.SortedFunc(maps.Keys(packages), textorder.CodeUnits)
	workspaceOf := workspaces(packages)
	byName := map[[2]string][]string{}
	for _, dir := range dirs {
		if name := packages[dir].Name; name != nil {
			key := [2]string{workspaceOf[dir], *name}
			byName[key] = append(byName[key], dir)
		}
	}
	own := map[string]map[string]string{}
	for _, dir := range dirs {
		info := packages[dir]
		own[dir] = map[string]string{}
		for dependency := range info.Dependencies {
			if spec, ok := info.Specs[dependency]; ok {
				target := path.Clean(path.Join(dir, folderSpec.ReplaceAllString(spec, "")))
				if target == "." {
					target = ""
				}
				if _, known := packages[target]; known && target != dir {
					own[dir][dependency] = target
				}
				continue
			}
			// A name two packages of one workspace hold is not resolved: the package manager would refuse it.
			if found := byName[[2]string{workspaceOf[dir], dependency}]; len(found) == 1 && found[0] != dir {
				own[dir][dependency] = found[0]
			}
		}
	}
	return own
}

// comesWith: whoever installs p has the package too, as a dependency or a peer p cannot do without.
func (p *PackageInfo) comesWith(name string) bool {
	if p.lists("dependencies", name) || p.lists("optionalDependencies", name) {
		return true
	}
	meta, _ := get(p.fields, "peerDependenciesMeta").(*jsjson.Object)
	peer, _ := get(meta, name).(*jsjson.Object)
	return p.lists("peerDependencies", name) && get(peer, "optional") != true
}

// workspaces are the folders the packages are installed from, by the packages' folders: the nearest one above whose
// workspaces list the package, or the package itself.
func workspaces(packages map[string]*PackageInfo) map[string]string {
	workspaceOf := map[string]string{}
	for dir := range packages {
		workspaceOf[dir] = dir
		for at := dir; at != ""; {
			at = parentDir(at)
			info := packages[at]
			if info == nil {
				continue
			}
			inner := strings.TrimPrefix(strings.TrimPrefix(dir, at), "/")
			if slices.ContainsFunc(info.Workspaces, func(glob string) bool { return matchFolder(glob, inner) }) {
				workspaceOf[dir] = at
				break
			}
		}
	}
	return workspaceOf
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
