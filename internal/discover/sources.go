package discover

import (
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/textorder"
)

// sourceFiles tells which files of the repository are source code to read, and which config each is read with.
type sourceFiles struct {
	repository RepositoryFiles
	// known are all the repository's files.
	known map[string]bool
	// excluded and marked are the files the config leaves out, and those it calls generated.
	excluded, marked func(file string) bool
	// generated are the source files left out as generated, with the reason.
	generated map[string]string
	drafts    []*draft
	// owners are the configs the files are read with.
	owners map[string]*draft
}

// draft is a config, before each file has one owner.
type draft struct {
	config        *parsedConfig
	relative, dir string
}

func newSourceFiles(repository RepositoryFiles, options Options) *sourceFiles {
	s := &sourceFiles{repository: repository, known: make(map[string]bool, len(repository.Files)), excluded: options.Exclude,
		marked: options.Generated, generated: map[string]string{}, owners: map[string]*draft{}}
	none := func(string) bool { return false }
	if s.excluded == nil {
		s.excluded = none
	}
	if s.marked == nil {
		s.marked = none
	}
	for _, file := range repository.Files {
		s.known[file] = true
	}
	return s
}

// include adds the source files a config includes. Of several configs that include a file the best one owns it.
func (s *sourceFiles) include(config *parsedConfig, relative string) {
	dir := path.Dir(relative)
	if dir == "." {
		dir = ""
	}
	d := &draft{config: config, relative: relative, dir: dir}
	s.drafts = append(s.drafts, d)
	for _, fileName := range config.parsed.FileNames() {
		file := RelativeTo(s.repository.Root, resolve(fileName))
		if !isInside(file) || !sourcePattern.MatchString(file) || inNodeModules(file) || s.excluded(file) {
			continue
		}
		reason := GeneratedByPath(file)
		if reason == "" && s.marked(file) {
			reason = "config"
		}
		switch {
		case reason != "" && declaration.MatchString(file):
			continue
		case reason != "":
			s.generated[file] = reason
		case !s.known[file] && s.repository.Git:
			continue // Ignored by git: build output, vendored code.
		}
		if current := s.owners[file]; current == nil || better(file, owner{d.dir, d.relative}, owner{current.dir, current.relative}) {
			s.owners[file] = d
		}
	}
}

func inNodeModules(file string) bool {
	return slices.Contains(strings.Split(file, "/"), "node_modules")
}

// dropMarked notes which of the files .gitattributes marks as generated.
func (s *sourceFiles) dropMarked(files []string) map[string]bool {
	marked := MarkedGenerated(s.repository, files)
	for file := range marked {
		s.generated[file] = "linguist-generated"
	}
	return marked
}

// projects are the configs that own files, each with those, sorted by the config's path.
func (s *sourceFiles) projects(packages map[string]*PackageInfo) []*Project {
	files := make([]string, 0, len(s.owners))
	for file := range s.owners {
		files = append(files, file)
	}
	slices.SortFunc(files, textorder.CodeUnits)
	s.dropMarked(slices.DeleteFunc(slices.Clone(files), func(file string) bool { return s.generated[file] != "" }))
	owned, generated := map[*draft][]string{}, map[*draft][]string{}
	for _, file := range files {
		of := owned
		if s.generated[file] != "" {
			of = generated
		}
		of[s.owners[file]] = append(of[s.owners[file]], file)
	}
	var projects []*Project
	for d, files := range owned {
		info := nearestPackage(packages, d.dir)
		presets := PresetsOf(info)
		var programFiles []string
		for _, fileName := range d.config.parsed.FileNames() {
			programFiles = append(programFiles, resolve(fileName))
		}
		projects = append(projects, &Project{
			Config:       d.relative,
			ConfigPath:   d.config.configPath,
			Dir:          d.dir,
			Parsed:       d.config.parsed,
			programFiles: programFiles,
			Files:        files,
			Generated:    generated[d],
			Package:      info,
			Presets:      presets,
			Platforms:    platformsOf(presets, info),
			Diagnostics:  d.config.diagnostics,
		})
	}
	slices.SortFunc(projects, func(a, b *Project) int { return textorder.Compare(a.Config, b.Config) })
	return projects
}

// leftOut: a file some config's include names but no config has was left out on purpose — by an `exclude`, by default
// ones (outDir, node_modules) — and is not an orphan. A test is the exception: a build config leaves the tests out
// (`"exclude": ["**/*.test.ts"]`, typed against Node), and they are still the package's tests.
func (s *sourceFiles) leftOut(file string) bool {
	if IsTestFile(file) {
		return false
	}
	absolute := filepath.ToSlash(filepath.Join(s.repository.Root, file))
	return slices.ContainsFunc(s.drafts, func(d *draft) bool { return isUnder(file, d.dir) && includes(d.config.parsed, absolute) })
}

// orphan tells a file that is the code's own though no config has it.
func (s *sourceFiles) orphan(file string, loose *looseFiles) bool {
	if s.owners[file] != nil || s.leftOut(file) || s.excluded(file) || loose.hiddenAway(file) {
		return false
	}
	return s.generated[file] == "" && GeneratedByPath(file) == "" && !s.marked(file) && !inNodeModules(file)
}

type owner struct{ dir, config string }

func isUnder(file, dir string) bool { return dir == "" || strings.HasPrefix(file, dir+"/") }

// better is the ownership order: a config whose folder contains the file, then the deepest folder, then
// tsconfig.json over other names, then the path.
func better(file string, a, b owner) bool {
	rank := func(o owner) (int, int, int) {
		contains := 1
		if isUnder(file, o.dir) {
			contains = 0
		}
		depth := 0
		if o.dir != "" {
			depth = len(strings.Split(o.dir, "/"))
		}
		named := 1
		if configNames[path.Base(o.config)] {
			named = 0
		}
		return contains, -depth, named
	}
	x0, x1, x2 := rank(a)
	y0, y1, y2 := rank(b)
	if x0 != y0 {
		return x0 < y0
	}
	if x1 != y1 {
		return x1 < y1
	}
	if x2 != y2 {
		return x2 < y2
	}
	return textorder.Compare(a.config, b.config) < 0
}

// tsSource is a TypeScript source file: what a project adopts from outside its include.
var tsSource = regexp.MustCompile(`\.[cm]?tsx?$`)

// adoptOrphans gives each TypeScript file no config includes or excludes — a script run with tsx, a tool's entry — to
// the nearest project whose folder holds it, with that project's options: the file is the package's code, read the way
// its own sources are. A hidden folder's file that no project's folder holds goes to the project whose code it uses.
// It returns the files that need options of their own, for
// scriptProjects: those a package.json script runs, TypeScript or JavaScript, that no project's folder holds, and the
// JavaScript of a hidden folder that uses a project which allows none (`.storybook/preview.js`).
func adoptOrphans(sources *sourceFiles, loose *looseFiles) []string {
	adopted := map[*Project][]string{}
	var homeless []string
	for _, file := range sources.repository.Files {
		_, script := loose.run[file]
		folder := hiddenFolder(file)
		if !(tsSource.MatchString(file) || (script || folder != "") && sourcePattern.MatchString(file)) ||
			declaration.MatchString(file) || !sources.orphan(file, loose) {
			continue
		}
		best := nearestProject(loose.projects, file)
		var used *Project
		if folder != "" && !script && (best == nil || !tsSource.MatchString(file)) {
			used = loose.uses(file, folder)
		}
		if best == nil {
			best = used
		}
		switch {
		case best != nil && (tsSource.MatchString(file) || used != nil && best.Options().GetAllowJS()):
			adopted[best] = append(adopted[best], file)
		case best == nil && script, used != nil:
			homeless = append(homeless, file)
		}
	}
	if len(adopted) == 0 {
		return homeless
	}
	for file := range sources.dropMarked(slices.Concat(slices.Collect(maps.Values(adopted))...)) {
		for project, files := range adopted {
			adopted[project] = slices.DeleteFunc(files, func(f string) bool { return f == file })
		}
	}
	for project, files := range adopted {
		for _, file := range files {
			project.Files = append(project.Files, file)
			project.programFiles = append(project.programFiles, filepath.Join(sources.repository.Root, file))
		}
		slices.SortFunc(project.Files, textorder.CodeUnits)
	}
	return homeless
}
