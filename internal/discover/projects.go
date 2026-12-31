package discover

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/collections"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/tsoptions"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/microsoft/typescript-go/shim/vfs/cachedvfs"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// Platform is a React Native platform: "ios", "android", "web", or "" for code that is not platform-specific.
type Platform string

// PackageInfo is a package.json of the repository.
type PackageInfo struct {
	// Dir is the folder of the package.json, relative to the root ("" for the root).
	Dir          string
	Name         *string
	Dependencies map[string]bool
	// Specs are the version specs of its dependencies that point at a folder (`file:../core`, `link:`, `portal:`).
	Specs map[string]string
	// Workspaces are the folder globs of its `workspaces` field.
	Workspaces []string
	// Scripts are the commands of its `scripts` field.
	Scripts []string
}

// Project is one TypeScript config and the source files it owns.
type Project struct {
	// Config is the path of the config, relative to the root.
	Config string
	// ConfigPath is the absolute path of the config.
	ConfigPath string
	// Dir is the folder of the config, relative to the root.
	Dir    string
	Parsed *tsoptions.ParsedCommandLine
	// programFiles is every file of the program, absolute.
	programFiles []string
	// Files are the source files this project owns, relative to the root, sorted.
	Files   []string
	Package *PackageInfo
	// Presets, sorted: "expo", "nest", "react", "react-native".
	Presets     []string
	Platforms   []Platform
	Diagnostics []string
}

// Options returns the project's compiler options.
func (p *Project) Options() *core.CompilerOptions { return p.Parsed.CompilerOptions() }

// PackageFolder is one of the repository's own packages.
type PackageFolder struct{ Name, Dir string }

// Workspace is what discovery found.
type Workspace struct {
	Root     string
	Projects []*Project
	// Generated maps source files skipped as generated to the reason.
	Generated map[string]string
	// Packages are the repository's own packages, sorted by name.
	Packages []PackageFolder
	// Listing is a hash of which files the repository has.
	Listing     string
	Diagnostics []string
	// Files are the repository's files, as listed.
	Files RepositoryFiles
	// PackageRoots are the folders with a package.json and the repository's packages each depends on.
	PackageRoots []model.PackageRoot
	// Manifests names more packages the code may import.
	Manifests *model.Manifests
}

var (
	configNames   = map[string]bool{"tsconfig.json": true, "jsconfig.json": true}
	otherConfig   = regexp.MustCompile(`^tsconfig\.[\w-]+\.json$`)
	sourcePattern = regexp.MustCompile(`\.(?:[cm]?tsx?|[cm]?jsx?)$`)
	declaration   = regexp.MustCompile(`\.d\.[cm]?ts$|\.d\.[^/]+\.ts$`)
	// generatedPath is the default list of generated files, for every language: generated folders, `*.generated.*`,
	// `*.gen.ts`, and protoc's output (`*.pb.swift`, `*.pb.go`, `*_pb2.py`).
	generatedPath   = regexp.MustCompile(`(?:^|/)(?:__generated__|__proto-generator|generated|\.generated)(?:/|$)|\.generated\.[^/]+$|\.gen\.[cm]?[jt]sx?$|\.pb\.(?:swift|go)$|_pb2(?:_grpc)?\.pyi?$`)
	platformPattern = regexp.MustCompile(`\.(ios|android|native|web)\.[cm]?[jt]sx?$`)
)

func isConfigName(name string) bool { return configNames[name] || otherConfig.MatchString(name) }

// RelativeTo is a path relative to root with forward slashes, as path.relative gives it.
// Unowned is the program's files, relative to root, that owned says no project owns: what the program pulls in from
// outside every project.
func (p *Project) Unowned(root string, owned func(file string) bool) []string {
	var files []string
	for _, fileName := range p.programFiles {
		if file := RelativeTo(root, fileName); !owned(file) {
			files = append(files, file)
		}
	}
	return files
}

// Roots is the program's files, absolute, whose path relative to root keep accepts: the roots a program opened on
// fewer files still needs, such as its declaration files.
func (p *Project) Roots(root string, keep func(file string) bool) []string {
	var files []string
	for _, fileName := range p.programFiles {
		if keep(RelativeTo(root, fileName)) {
			files = append(files, fileName)
		}
	}
	return files
}

func RelativeTo(root, file string) string {
	if len(file) > len(root)+1 && strings.HasPrefix(file, root) && file[len(root)] == '/' &&
		!strings.Contains(file, "/.") && !strings.HasSuffix(file, "/") && !strings.Contains(file, "//") {
		return file[len(root)+1:]
	}
	relative, err := filepath.Rel(root, filepath.Clean(file))
	if err != nil {
		return filepath.ToSlash(file)
	}
	if relative == "." {
		return ""
	}
	return filepath.ToSlash(relative)
}

func isInside(relative string) bool {
	return relative != "" && !strings.HasPrefix(relative, "../") && relative != ".." && !filepath.IsAbs(relative)
}

// DiagnosticText flattens a diagnostic's message chain as ts.flattenDiagnosticMessageText does.
func DiagnosticText(diagnostic *ast.Diagnostic) string {
	var b strings.Builder
	b.WriteString(diagnostic.String())
	var chain func(list []*ast.Diagnostic, level int)
	chain = func(list []*ast.Diagnostic, level int) {
		for _, d := range list {
			b.WriteString("\n")
			b.WriteString(strings.Repeat("  ", level))
			b.WriteString(d.String())
			chain(d.MessageChain(), level+1)
		}
	}
	chain(diagnostic.MessageChain(), 1)
	return b.String()
}

// dependencyFields are the fields of a package.json that name packages.
var dependencyFields = []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"}

func readPackages(repository RepositoryFiles) (map[string]*PackageInfo, []string) {
	packages := map[string]*PackageInfo{}
	var order []string
	for _, file := range repository.Files {
		if path.Base(file) != "package.json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(repository.Root, file))
		if err != nil {
			continue
		}
		value, err := jsjson.Parse(data)
		if err != nil {
			continue
		}
		object, ok := value.(*jsjson.Object)
		if !ok {
			// null throws in the reference; an array has no fields.
			if _, isArray := value.([]any); !isArray {
				continue
			}
			object = nil
		}
		dependencies := map[string]bool{}
		specs := map[string]string{}
		var workspaces, scripts []string
		var name *string
		if object != nil {
			for _, field := range dependencyFields {
				switch entries := get(object, field).(type) {
				case *jsjson.Object:
					for _, key := range entries.Keys() {
						dependencies[key] = true
						if spec, ok := get(entries, key).(string); ok && folderSpec.MatchString(spec) {
							specs[key] = spec
						}
					}
				case []any:
					for index := range entries {
						dependencies[itoa(index)] = true
					}
				}
			}
			if text, ok := get(object, "name").(string); ok {
				name = &text
			}
			workspaces = workspaceGlobs(get(object, "workspaces"))
			if commands, ok := get(object, "scripts").(*jsjson.Object); ok {
				for _, key := range commands.Keys() {
					if command, ok := get(commands, key).(string); ok {
						scripts = append(scripts, command)
					}
				}
			}
		}
		dir := path.Dir(file)
		if dir == "." {
			dir = ""
		}
		if _, known := packages[dir]; !known {
			order = append(order, dir)
		}
		packages[dir] = &PackageInfo{Dir: dir, Name: name, Dependencies: dependencies, Specs: specs, Workspaces: workspaces, Scripts: scripts}
	}
	return packages, order
}

func get(object *jsjson.Object, key string) any {
	value, _ := object.Get(key)
	return value
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for ; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}
	return string(digits)
}

func packageFolders(packages map[string]*PackageInfo, order []string) []PackageFolder {
	folders := map[string]string{}
	claimed := map[string]bool{}
	var names []string
	for _, dir := range order {
		info := packages[dir]
		if info.Name == nil || info.Dir == "" {
			continue
		}
		name := *info.Name
		if claimed[name] {
			delete(folders, name)
		} else {
			folders[name] = info.Dir
			names = append(names, name)
		}
		claimed[name] = true
	}
	var result []PackageFolder
	for _, name := range names {
		if dir, ok := folders[name]; ok {
			result = append(result, PackageFolder{Name: name, Dir: dir})
		}
	}
	slices.SortFunc(result, func(a, b PackageFolder) int { return textorder.CodeUnits(a.Name, b.Name) })
	return result
}

func nearestPackage(packages map[string]*PackageInfo, dir string) *PackageInfo {
	current := dir
	for {
		if found, ok := packages[current]; ok {
			return found
		}
		if current == "" {
			return nil
		}
		parent := path.Dir(current)
		if parent == "." {
			parent = ""
		}
		current = parent
	}
}

// PresetsOf returns the presets a package's dependencies imply, sorted.
func PresetsOf(info *PackageInfo) []string {
	var presets []string
	if info == nil {
		return presets
	}
	has := func(name string) bool { return info.Dependencies[name] }
	if has("expo") {
		presets = append(presets, "expo")
	}
	if has("@nestjs/core") || has("@nestjs/common") {
		presets = append(presets, "nest")
	}
	if has("react") {
		presets = append(presets, "react")
	}
	if has("react-native") {
		presets = append(presets, "react-native")
	}
	return presets
}

// GeneratedByPath tells why a source file counts as generated by its path alone, or "".
func GeneratedByPath(file string) string {
	if declaration.MatchString(file) {
		return "declaration file"
	}
	if generatedPath.MatchString(file) {
		return "generated path"
	}
	return ""
}

type parsedConfig struct {
	configPath  string
	parsed      *tsoptions.ParsedCommandLine
	diagnostics []string
}

type configHost struct {
	fs  vfs.FS
	cwd string
}

func (h *configHost) FS() vfs.FS                  { return h.fs }
func (h *configHost) GetCurrentDirectory() string { return h.cwd }

type extendedCache struct {
	entries map[tspath.Path]*tsoptions.ExtendedConfigCacheEntry
}

func (c *extendedCache) GetExtendedConfig(fileName string, p tspath.Path, stack []tspath.Path, host tsoptions.ParseConfigHost) *tsoptions.ExtendedConfigCacheEntry {
	if entry, ok := c.entries[p]; ok {
		return entry
	}
	entry := tsoptions.ParseExtendedConfig(fileName, p, stack, host, c)
	c.entries[p] = entry
	return entry
}

func parseConfig(configPath string, host *configHost, cache *extendedCache) parsedConfig {
	var diagnostics []string
	parsed, errors := tsoptions.GetParsedCommandLineOfConfigFile(configPath, &core.CompilerOptions{}, nil, host, cache)
	for _, diagnostic := range errors {
		diagnostics = append(diagnostics, DiagnosticText(diagnostic))
	}
	if parsed != nil {
		for _, diagnostic := range parsed.Errors {
			// A config that matches no files is a solution config, not a problem.
			if diagnostic.Code() != 18003 {
				diagnostics = append(diagnostics, DiagnosticText(diagnostic))
			}
		}
	}
	return parsedConfig{configPath: configPath, parsed: parsed, diagnostics: diagnostics}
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

func platformsOf(presets []string, info *PackageInfo) []Platform {
	if !slices.Contains(presets, "react-native") && !slices.Contains(presets, "expo") {
		return []Platform{""}
	}
	if info != nil && info.Dependencies["react-native-web"] {
		return []Platform{"ios", "android", "web"}
	}
	return []Platform{"ios", "android"}
}

// PlatformSuffix is the platform suffix of a file name (ring.ios.ts → ios), or "".
func PlatformSuffix(file string) string {
	match := platformPattern.FindStringSubmatch(path.Base(file))
	if match == nil {
		return ""
	}
	return match[1]
}

// VisibleOn tells whether a file takes part in a pass for platform.
func VisibleOn(file string, platform Platform) bool {
	suffix := PlatformSuffix(file)
	if suffix == "" || platform == "" {
		return true
	}
	if suffix == "native" {
		return platform == "ios" || platform == "android"
	}
	return suffix == string(platform)
}

// Options narrow discovery.
type Options struct {
	// Exclude marks paths, relative to the root, that are not read at all.
	Exclude func(file string) bool
	// Generated marks paths treated as generated: read by the compiler, left out of the model.
	Generated func(file string) bool
}

func resolve(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	absolute, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return absolute
}

// Discover finds the projects of the repository at root.
func Discover(root string, options Options) (*Workspace, error) {
	excluded := options.Exclude
	if excluded == nil {
		excluded = func(string) bool { return false }
	}
	configGenerated := options.Generated
	if configGenerated == nil {
		configGenerated = func(string) bool { return false }
	}
	repository, err := ListFiles(root)
	if err != nil {
		return nil, err
	}
	packages, packageOrder := readPackages(repository)
	var diagnostics []string

	var queue []string
	for _, file := range repository.Files {
		if isConfigName(path.Base(file)) && !excluded(file) {
			queue = append(queue, filepath.Join(repository.Root, file))
		}
	}
	cwd, _ := os.Getwd()
	host := &configHost{fs: cachedvfs.From(osvfs.FS()), cwd: tspath.NormalizePath(cwd)}
	cache := &extendedCache{entries: map[tspath.Path]*tsoptions.ExtendedConfigCacheEntry{}}
	configs := map[string]*parsedConfig{}
	var configOrder []string
	for len(queue) > 0 {
		configPath := resolve(queue[0])
		queue = queue[1:]
		if _, ok := configs[configPath]; ok {
			continue
		}
		relative := RelativeTo(repository.Root, configPath)
		if !isInside(relative) || excluded(relative) {
			continue
		}
		config := parseConfig(configPath, host, cache)
		configs[configPath] = &config
		configOrder = append(configOrder, configPath)
		if config.parsed != nil {
			queue = append(queue, config.parsed.ResolvedProjectReferencePaths()...)
		}
	}
	// A config others extend is a base, not a program: tsconfig.base.json with no include would claim every file.
	bases := map[string]bool{}
	for _, configPath := range configOrder {
		config := configs[configPath]
		if config.parsed == nil {
			continue
		}
		raw, ok := config.parsed.Raw.(*collections.OrderedMap[string, any])
		if !ok {
			continue
		}
		extended, _ := raw.Get("extends")
		entries, isList := extended.([]any)
		if !isList {
			entries = []any{extended}
		}
		for _, entry := range entries {
			text, ok := entry.(string)
			if !ok || !strings.HasPrefix(text, ".") {
				continue
			}
			target := filepath.Join(filepath.Dir(config.configPath), text)
			if !strings.HasSuffix(target, ".json") {
				target += ".json"
			}
			bases[target] = true
		}
	}
	for base := range bases {
		if !configNames[filepath.Base(base)] {
			delete(configs, base)
		}
	}

	generated := map[string]string{}
	known := map[string]bool{}
	for _, file := range repository.Files {
		known[file] = true
	}
	type draft struct {
		config   *parsedConfig
		relative string
		dir      string
		sources  []string
	}
	var drafts []*draft
	for _, configPath := range configOrder {
		config, ok := configs[configPath]
		if !ok {
			continue
		}
		relative := RelativeTo(repository.Root, config.configPath)
		if config.parsed == nil {
			message := strings.Join(config.diagnostics, "; ")
			if message == "" {
				message = "cannot be read"
			}
			diagnostics = append(diagnostics, relative+": "+message)
			continue
		}
		var sources []string
		for _, fileName := range config.parsed.FileNames() {
			file := RelativeTo(repository.Root, resolve(fileName))
			if !isInside(file) || !sourcePattern.MatchString(file) || slices.Contains(strings.Split(file, "/"), "node_modules") || excluded(file) {
				continue
			}
			reason := GeneratedByPath(file)
			if reason == "" && configGenerated(file) {
				reason = "config"
			}
			if reason != "" {
				if !declaration.MatchString(file) {
					generated[file] = reason
				}
				continue
			}
			if !known[file] && repository.Git {
				continue // Ignored by git: build output, vendored code.
			}
			sources = append(sources, file)
		}
		dir := path.Dir(relative)
		if dir == "." {
			dir = ""
		}
		drafts = append(drafts, &draft{config: config, relative: relative, dir: dir, sources: sources})
	}

	owners := map[string]*draft{}
	var allSources []string
	for _, d := range drafts {
		for _, file := range d.sources {
			current, ok := owners[file]
			if !ok {
				allSources = append(allSources, file)
			}
			if !ok || better(file, owner{d.dir, d.relative}, owner{current.dir, current.relative}) {
				owners[file] = d
			}
		}
	}
	for file := range MarkedGenerated(repository, allSources) {
		delete(owners, file)
		generated[file] = "linguist-generated"
	}

	sorted := slices.Clone(drafts)
	slices.SortStableFunc(sorted, func(a, b *draft) int { return textorder.Compare(a.relative, b.relative) })
	var projects []*Project
	for _, d := range sorted {
		var files []string
		for _, file := range d.sources {
			if owners[file] == d {
				files = append(files, file)
			}
		}
		if len(files) == 0 {
			continue
		}
		slices.SortFunc(files, textorder.CodeUnits)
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
			Package:      info,
			Presets:      presets,
			Platforms:    platformsOf(presets, info),
			Diagnostics:  d.config.diagnostics,
		})
	}
	// A file some config's include names but no config has was left out on purpose — by an `exclude`, by default ones
	// (outDir, node_modules) — and is not an orphan. A test is the exception: a build config leaves the tests out
	// (`"exclude": ["**/*.test.ts"]`, typed against Node), and they are still the package's tests.
	leftOut := func(file string) bool {
		if IsTestFile(file) {
			return false
		}
		absolute := filepath.ToSlash(filepath.Join(repository.Root, file))
		for _, d := range drafts {
			if isUnder(file, d.dir) && includes(d.config.parsed, absolute) {
				return true
			}
		}
		return false
	}
	loose := &looseFiles{root: repository.Root, run: scriptRun(packages), known: known, packages: packages, projects: projects}
	orphan := func(file string) bool {
		if _, ok := owners[file]; ok || leftOut(file) || excluded(file) || loose.hiddenAway(file) {
			return false
		}
		if _, skipped := generated[file]; skipped || GeneratedByPath(file) != "" || configGenerated(file) {
			return false
		}
		return !slices.Contains(strings.Split(path.Dir(file), "/"), "node_modules")
	}
	homeless := adoptOrphans(projects, repository, orphan, loose, generated)
	if scripts := scriptProjects(repository, homeless, orphan, loose, projects, packages, generated, host); len(scripts) > 0 {
		projects = append(projects, scripts...)
		slices.SortStableFunc(projects, func(a, b *Project) int { return textorder.Compare(a.Config, b.Config) })
	}
	sum := sha256.Sum256([]byte(strings.Join(repository.Files, "\x00")))
	return &Workspace{
		Root:         repository.Root,
		Projects:     projects,
		Generated:    generated,
		Packages:     packageFolders(packages, packageOrder),
		PackageRoots: packageRoots(packages),
		Manifests:    manifests(repository),
		Listing:      hex.EncodeToString(sum[:]),
		Diagnostics:  diagnostics,
		Files:        repository,
	}, nil
}

// testFile tells test files by their folder or suffix.
var testFile = regexp.MustCompile(`(?:^|/)(?:__tests__|__mocks__|__fixtures__|__e2e__|__testing__|__evals__|tests?|_?e2e|` +
	`jest)/|\.(?:(?:\w+-)?test|(?:\w+-)?spec|e2e|eval|testing|stories)\.[cm]?[jt]sx?$`)

// IsTestFile: a JavaScript or TypeScript test, mock, fixture or story, by its folder or suffix.
func IsTestFile(file string) bool { return testFile.MatchString(file) }

// tsSource is a TypeScript source file: what a project adopts from outside its include.
var tsSource = regexp.MustCompile(`\.[cm]?tsx?$`)

// adoptOrphans gives each TypeScript file no config includes or excludes — a script run with tsx, a tool's entry — to
// the nearest project whose folder holds it, with that project's options: the file is the package's code, read the way
// its own sources are. A hidden folder's file that no project's folder holds goes to the project whose code it uses.
// orphan leaves out files under node_modules, excluded (a hidden folder's files are, but for the code's own: see
// hiddenAway), generated, declaration and git-ignored files. It returns the files that need options of their own, for
// scriptProjects: those a package.json script runs, TypeScript or JavaScript, that no project's folder holds, and the
// JavaScript of a hidden folder that uses a project which allows none (`.storybook/preview.js`).
func adoptOrphans(projects []*Project, repository RepositoryFiles, orphan func(string) bool, loose *looseFiles,
	generated map[string]string) []string {
	adopted := map[*Project][]string{}
	var homeless []string
	for _, file := range repository.Files {
		_, script := loose.run[file]
		folder := hiddenFolder(file)
		if !(tsSource.MatchString(file) || (script || folder != "") && sourcePattern.MatchString(file)) ||
			declaration.MatchString(file) || !orphan(file) {
			continue
		}
		best := nearestProject(projects, file)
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
	for file := range MarkedGenerated(repository, flatten(adopted)) {
		generated[file] = "linguist-generated"
		for project, files := range adopted {
			adopted[project] = slices.DeleteFunc(files, func(f string) bool { return f == file })
		}
	}
	for project, files := range adopted {
		for _, file := range files {
			project.Files = append(project.Files, file)
			project.programFiles = append(project.programFiles, filepath.Join(repository.Root, file))
		}
		slices.SortFunc(project.Files, textorder.CodeUnits)
	}
	return homeless
}

// nearestProject is the project whose folder holds the file most closely, tsconfig.json over other names; nil when none
// does.
func nearestProject(projects []*Project, file string) *Project {
	var best *Project
	for _, project := range projects {
		if !isUnder(file, project.Dir) {
			continue
		}
		if best == nil || len(project.Dir) > len(best.Dir) ||
			(len(project.Dir) == len(best.Dir) && path.Base(project.Config) == "tsconfig.json" &&
				path.Base(best.Config) != "tsconfig.json") {
			best = project
		}
	}
	return best
}

// includes: the config's include patterns match the file, whatever its exclude says.
func includes(parsed *tsoptions.ParsedCommandLine, file string) (matched bool) {
	defer func() {
		if recover() != nil {
			matched = false
		}
	}()
	spec, _ := parsed.GetMatchedIncludeSpec(file)
	return spec != ""
}

func flatten(groups map[*Project][]string) []string {
	var all []string
	for _, files := range groups {
		all = append(all, files...)
	}
	return all
}
