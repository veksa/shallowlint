package discover

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/microsoft/typescript-go/shim/core"
)

// toolDirs are hidden folders of tools, never the code's own: version control, package managers, build output.
var toolDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".yarn": true, ".pnpm-store": true, ".npm": true, ".next": true,
	".nuxt": true, ".expo": true, ".turbo": true, ".cache": true, ".gradle": true, ".build": true, ".venv": true,
	".idea": true, ".vscode": true, ".swiftpm": true, ".parcel-cache": true, ".svelte-kit": true, ".output": true,
}

// scriptDirs are the hidden folders that hold scripts run by hand: `.scripts`, `.bin`, `.tools`.
var scriptDirs = map[string]bool{".scripts": true, ".script": true, ".bin": true, ".tools": true}

// looseFiles tells which files no tsconfig includes are the code's own, and whose.
type looseFiles struct {
	root string
	// run are the files the packages' scripts run, with the folder of each one's package; known are all the repository's.
	run      map[string]string
	known    map[string]bool
	packages map[string]*PackageInfo
	projects []*Project
	// owner is the project of each file one includes, made when first asked for.
	owner map[string]*Project
}

// packageOf is the folder of the package a file outside every project belongs to: the one whose script runs it, else
// the nearest above its hidden folder.
func (l *looseFiles) packageOf(file string) string {
	if dir, ok := l.run[file]; ok {
		return dir
	}
	above := parentDir(hiddenFolder(file))
	if info := nearestPackage(l.packages, above); info != nil {
		return info.Dir
	}
	return above
}

// hiddenFolder is the outermost hidden folder a file sits in, or "".
func hiddenFolder(file string) string {
	if !strings.HasPrefix(file, ".") && !strings.Contains(file, "/.") {
		return ""
	}
	parts := strings.Split(path.Dir(file), "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ".") && part != "." {
			return strings.Join(parts[:i+1], "/")
		}
	}
	return ""
}

// hiddenAway tells a file under a hidden folder that is not read. A tsconfig's wildcards skip hidden folders, yet a
// file there is the code's own when a package.json script runs it, when it sits in a project's script folder
// (`.scripts/`), or when it uses the repository's code from outside the folder, as `.storybook/preview.ts` does with a
// theme — unless a tool's folder (`.git`, `.yarn`, `.next`) holds it.
func (l *looseFiles) hiddenAway(file string) bool {
	folder := hiddenFolder(file)
	if folder == "" {
		return false
	}
	scripts := false
	for _, part := range strings.Split(path.Dir(file), "/") {
		if toolDirs[part] {
			return true
		}
		scripts = scripts || scriptDirs[part]
	}
	if _, started := l.run[file]; started || scripts && nearestProject(l.projects, file) != nil {
		return false
	}
	return l.uses(file, folder) == nil
}

// importSpecifier is what an import, a re-export or a require names, by the text alone.
var importSpecifier = regexp.MustCompile(`\b(?:from|import|require)\s*\(?\s*['"]([^'"\n]+)['"]`)

// uses is the project whose code a file imports from outside folder — by a relative path, by an alias in the `paths` of
// the project around the file, or by the name of one of the repository's packages — or nil.
func (l *looseFiles) uses(file, folder string) *Project {
	text, err := os.ReadFile(filepath.Join(l.root, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	around := nearestProject(l.projects, file)
	for _, match := range importSpecifier.FindAllSubmatch(text, -1) {
		specifier := string(match[1])
		if strings.HasPrefix(specifier, ".") {
			if target := resolveRelative(file, specifier, l.known); target != "" && !isUnder(target, folder) {
				if used := l.projectOf(target); used != nil {
					return used
				}
			}
			continue
		}
		for _, info := range l.packages {
			if info.Name != nil && *info.Name != "" && (specifier == *info.Name || strings.HasPrefix(specifier, *info.Name+"/")) {
				if used := nearestProject(l.projects, path.Join(info.Dir, "package.json")); used != nil {
					return used
				}
			}
		}
		for _, target := range l.aliased(around, specifier) {
			if sourceAt(target, l.known) != "" {
				return around
			}
		}
	}
	return nil
}

// projectOf is the project a file of the repository is read in: the one that includes it, else the nearest above it.
func (l *looseFiles) projectOf(file string) *Project {
	if l.owner == nil {
		l.owner = map[string]*Project{}
		for _, project := range l.projects {
			for _, included := range project.Files {
				l.owner[included] = project
			}
		}
	}
	if project := l.owner[file]; project != nil {
		return project
	}
	return nearestProject(l.projects, file)
}

// aliased are the paths, relative to the root, that a project's `paths` and `baseUrl` give a specifier.
func (l *looseFiles) aliased(project *Project, specifier string) []string {
	if project == nil {
		return nil
	}
	options := project.Options()
	base := options.BaseUrl
	var targets []string
	if base != "" {
		targets = append(targets, RelativeTo(l.root, path.Join(base, specifier)))
	} else {
		base = options.GetPathsBasePath(filepath.ToSlash(filepath.Join(l.root, project.Dir)))
	}
	if options.Paths == nil {
		return targets
	}
	for alias, places := range options.Paths.Entries() {
		pattern := core.TryParsePattern(alias)
		if !pattern.IsValid() || !pattern.Matches(specifier) {
			continue
		}
		for _, place := range places {
			place = strings.Replace(place, "*", pattern.MatchedText(specifier), 1)
			targets = append(targets, RelativeTo(l.root, path.Join(base, place)))
		}
	}
	return targets
}
