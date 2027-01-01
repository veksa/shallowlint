package discover

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/tsoptions"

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
	// fields is the package.json itself; nil when it is a list.
	fields *jsjson.Object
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
	Files []string
	// Generated are the ones it includes that are left out as generated, sorted: only what they use counts.
	Generated []string
	Package   *PackageInfo
	// Presets, sorted: "expo", "nest", "react", "react-native".
	Presets     []string
	Platforms   []Platform
	Diagnostics []string
}

// Options returns the project's compiler options.
func (p *Project) Options() *core.CompilerOptions { return p.Parsed.CompilerOptions() }

// PackageFolder is one of the repository's own packages. In is the folder whose node_modules links it.
type PackageFolder struct{ Name, Dir, In string }

// Workspace is what discovery found.
type Workspace struct {
	Root     string
	Projects []*Project
	// Generated maps source files skipped as generated to the reason.
	Generated map[string]string
	// Packages are the repository's own packages, sorted by name and the folder that links them.
	Packages []PackageFolder
	// Listing is a hash of which files the repository has.
	Listing     string
	Diagnostics []string
	// Files are the repository's files, as listed.
	Files RepositoryFiles
	// Manifests names more packages the code may import.
	Manifests *model.Manifests
	// packages are the package.json files by their folder.
	packages map[string]*PackageInfo
	// excluded are the files the config leaves out.
	excluded func(file string) bool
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
		packages[dir] = &PackageInfo{Dir: dir, Name: name, Dependencies: dependencies, Specs: specs, Workspaces: workspaces, Scripts: scripts, fields: object}
	}
	return packages, order
}

// get is the value of a key; nil where there is none, or no object at all.
func get(object *jsjson.Object, key string) any {
	if object == nil {
		return nil
	}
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

// packageFolders are the packages an import can name. The root's node_modules links one, for the files of the whole
// repository. Several of one name are each linked where their own workspace has its packages, as the package manager
// does it for projects installed one by one.
func packageFolders(packages map[string]*PackageInfo, order []string) []PackageFolder {
	named := map[string][]string{}
	for _, dir := range order {
		if info := packages[dir]; info.Name != nil && dir != "" {
			named[*info.Name] = append(named[*info.Name], dir)
		}
	}
	workspaceOf := workspaces(packages)
	var result []PackageFolder
	for name, dirs := range named {
		if len(dirs) == 1 {
			result = append(result, PackageFolder{Name: name, Dir: dirs[0]})
			continue
		}
		for _, dir := range dirs {
			in := workspaceOf[dir]
			alone := !slices.ContainsFunc(dirs, func(other string) bool { return other != dir && workspaceOf[other] == in })
			if in != dir && alone {
				result = append(result, PackageFolder{Name: name, Dir: dir, In: in})
			}
		}
	}
	slices.SortFunc(result, func(a, b PackageFolder) int {
		return cmp.Or(textorder.CodeUnits(a.Name, b.Name), textorder.CodeUnits(a.In, b.In))
	})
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

// Discover finds the projects of the repository at root.
func Discover(root string, options Options) (*Workspace, error) {
	repository, err := ListFiles(root)
	if err != nil {
		return nil, err
	}
	packages, packageOrder := readPackages(repository)
	host := newConfigHost()
	sources := newSourceFiles(repository, options)
	var diagnostics []string
	for _, config := range readConfigs(repository, sources.excluded, host) {
		relative := RelativeTo(repository.Root, config.configPath)
		if config.parsed == nil {
			message := strings.Join(config.diagnostics, "; ")
			if message == "" {
				message = "cannot be read"
			}
			diagnostics = append(diagnostics, relative+": "+message)
			continue
		}
		sources.include(config, relative)
	}
	projects := sources.projects(packages)
	loose := &looseFiles{root: repository.Root, run: scriptRun(packages), known: sources.known, packages: packages, projects: projects}
	homeless := adoptOrphans(sources, loose)
	if scripts := scriptProjects(sources, loose, homeless, host); len(scripts) > 0 {
		projects = append(projects, scripts...)
		slices.SortStableFunc(projects, func(a, b *Project) int { return textorder.Compare(a.Config, b.Config) })
	}
	sum := sha256.Sum256([]byte(strings.Join(repository.Files, "\x00")))
	return &Workspace{
		Root:        repository.Root,
		Projects:    projects,
		Generated:   sources.generated,
		Packages:    packageFolders(packages, packageOrder),
		Manifests:   manifests(repository),
		Listing:     hex.EncodeToString(sum[:]),
		Diagnostics: diagnostics,
		Files:       repository,
		packages:    packages,
		excluded:    sources.excluded,
	}, nil
}

// testFile tells test files by their folder or suffix.
var testFile = regexp.MustCompile(`(?:^|/)(?:__tests__|__mocks__|__fixtures__|__e2e__|__testing__|__evals__|tests?|_?e2e|` +
	`jest)/|\.(?:(?:\w+-)?test|(?:\w+-)?spec|e2e|eval|testing|stories)\.[cm]?[jt]sx?$`)

// IsTestFile: a JavaScript or TypeScript test, mock, fixture or story, by its folder or suffix.
func IsTestFile(file string) bool { return testFile.MatchString(file) }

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
