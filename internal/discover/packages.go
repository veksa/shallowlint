package discover

import (
	"path"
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
		roots = append(roots, model.PackageRoot{Dir: dir, Uses: slices.Compact(uses)})
	}
	return roots
}

func parentDir(dir string) string {
	parent := path.Dir(dir)
	if parent == "." || parent == "/" {
		return ""
	}
	return parent
}
