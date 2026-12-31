// Package frontend runs external frontends: programs that read the code of one language and print its part of the
// model. shallowlint reads TypeScript, Go and Python itself; other languages come from a frontend shipped as a
// package of its own, found next to shallowlint, and skipped with one diagnostic when it is not installed.
//
// The protocol, version 1:
//
//   - shallowlint finds the language's projects: folders holding a marker file (a Gradle build or settings file
//     for Kotlin; a Package.swift, an Xcode project or a podspec for Swift; a Cargo.toml for Rust; a .csproj or a Unity
//     project's version file for C#) that own at least one source file, the
//     nearest marker owning a file. Files come from the repository listing, so .gitignore and the config's exclude
//     apply. Excluded files are left out of the output too, whatever a frontend read.
//   - It finds the frontend: the descriptor's variable, then its npm package (one per platform for a native
//     binary) above the repository or beside shallowlint, then, for a native binary, its command on PATH.
//   - It runs the frontend once per repository: `[java -Xmx… -jar] <artifact> --root <abs> --project <dir>...`
//     with `--classpath-file <file>` when the descriptor's classpath variable is set, and `--files-from -` with
//     the projects' source files on stdin, one per line, for a frontend that takes the list instead of walking
//     the folders. Project folders and files are relative to the root, "" for the root itself.
//   - The frontend prints one JSON object on stdout: {protocol, frontend, backend, projects: [{config, dir,
//     files}], modules, items, references, imports, diagnostics}, the model's own records with paths relative to
//     the root. Logs go to stderr; a non-zero exit is a failure, and the check stops with it.
//   - shallowlint merges the records into the model, the projects marked with the language, and caches the output
//     under a key of the artifact's content, the classpath and the content of every input file.
package frontend

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// Protocol is the version of the frontend protocol this build speaks.
const Protocol = 1

// Descriptor tells shallowlint how to find and run the frontend of a language.
type Descriptor struct {
	// Language names the language in the model's projects: "kotlin", "swift", "python", "rust", "csharp", "go".
	Language string
	// Noun is what the projects are called in messages: "Gradle project".
	Noun string
	// Markers are the files that make a folder a project: a name, or a pattern of the path's last segments
	// ("*.xcodeproj/project.pbxproj" makes the folder that holds the .xcodeproj one).
	Markers []string
	// Sources are the extensions of the language's source files: a project is read only when it owns one.
	Sources []string
	// Inputs are the extensions of every file that can change the model, sources of other languages included.
	Inputs []string
	// Skip are folder names whose files never belong to a project: build outputs, build logic.
	Skip []string
	// Ignore matches the source files the language's build never reads, as if they were not there.
	Ignore *regexp.Regexp
	// Tests matches the source files of tests: the frontend reads them as test code, marked in the model's Tests, and
	// a project with only them is none.
	Tests *regexp.Regexp
	// Package is the npm package that carries the artifact, Artifact its path inside the package. {platform} and
	// {arch} in Package stand for Node's names of the running system, for a package per platform.
	Package, Artifact string
	// Meta is the package users install when Package is one per platform: it depends on them all, and npm keeps
	// the one for the running system. "" when users install Package itself.
	Meta string
	// Command is the frontend's name on PATH, looked up last; "" for none.
	Command string
	// FileList: the frontend reads the projects' source files from stdin instead of walking their folders.
	FileList bool
	// Env is the variable that points at the artifact instead.
	Env string
	// ClasspathEnv is the variable naming a file of classpath entries, one per line, passed to the frontend.
	ClasspathEnv string
	// OptionsEnv is the variable with options for the runtime, replacing the heap shallowlint picks.
	OptionsEnv string
	// Runtime is how the artifact runs: "java" for a jar, "" for an executable.
	Runtime string
	// Windows: the artifact is also built for Windows, where its name ends in .exe.
	Windows bool
	// Requirement is what the runtime needs, for the message when it is missing or too old.
	Requirement string
	// Read reads the projects inside shallowlint itself, for a language it reads with no frontend to install; nil
	// for a frontend that runs as a program.
	Read func(options Options, projects []Project) (*Output, error)
	// Loose: source files no marker owns form one more project, at the root, named after its files (`*.py`).
	Loose string
}

// Kotlin is the frontend of Kotlin, @veksa/shallowlint-kotlin.
var Kotlin = Descriptor{
	Language:     "kotlin",
	Noun:         "Gradle project",
	Markers:      []string{"build.gradle.kts", "build.gradle", "settings.gradle.kts", "settings.gradle"},
	Sources:      []string{".kt"},
	Inputs:       []string{".kt", ".java", ".kts", ".gradle"},
	Skip:         []string{"build", "buildSrc", ".gradle"},
	Tests:        regexp.MustCompile(`(?:^|/)src/(?:test|androidTest)[^/]*/|(?:^|/)src/[^/]*Tests?/`),
	Package:      "@veksa/shallowlint-kotlin",
	Artifact:     "shallowlint-kotlin.jar",
	Env:          "SHALLOWLINT_KOTLIN_JAR",
	ClasspathEnv: "SHALLOWLINT_KOTLIN_CLASSPATH",
	OptionsEnv:   "SHALLOWLINT_JAVA_OPTS",
	Runtime:      "java",
	Requirement:  "Java 17+",
}

// Swift is the frontend of Swift, @veksa/shallowlint-swift: a native binary built for macOS, where Swift code is.
var Swift = Descriptor{
	Language: "swift",
	Noun:     "Swift project",
	Markers:  []string{"Package.swift", "*.xcodeproj/project.pbxproj", "*.podspec"},
	Sources:  []string{".swift"},
	Inputs:   []string{".swift", ".pbxproj", ".podspec"},
	Skip:     []string{".build", "build", "Pods", "DerivedData", "SourcePackages", "Carthage", ".swiftpm"},
	// Test folders of SwiftPM (Tests/, FooTests/) and Xcode (FooTests/, FooUITests/), and test files elsewhere.
	Tests:       regexp.MustCompile(`(?:^|/)(?:Tests?|[^/]*Tests)/|Tests?\.swift$`),
	Package:     "@veksa/shallowlint-swift-{platform}-{arch}",
	Artifact:    "bin/shallowlint-swift",
	Meta:        "@veksa/shallowlint-swift",
	Command:     "shallowlint-swift",
	FileList:    true,
	Env:         "SHALLOWLINT_SWIFT",
	Requirement: "macOS",
}

// Python is read by shallowlint itself (internal/python): a project is a folder with a packaging file, and the
// scripts no packaging file owns are one project at the root.
var Python = Descriptor{
	Language: "python",
	Noun:     "Python project",
	Markers:  []string{"pyproject.toml", "setup.py", "setup.cfg", "Pipfile"},
	Sources:  []string{".py"},
	Inputs:   []string{".py"},
	Skip: []string{"__pycache__", ".venv", "venv", "site-packages", ".tox", ".nox", ".mypy_cache",
		".pytest_cache", "build", "dist", "node_modules", ".eggs", "migrations"},
	// Test folders, pytest's test files, and its conftest.py.
	Tests: regexp.MustCompile(`(?:^|/)(?:tests?|testing)/|(?:^|/)test_[^/]*\.py$|_test\.py$|(?:^|/)conftest\.py$`),
	Loose: "*.py",
	Read:  readPython,
}

// Rust is the frontend of Rust, @veksa/shallowlint-rust: a native binary for each platform Rust is built on.
var Rust = Descriptor{
	Language: "rust",
	Noun:     "Cargo package",
	Markers:  []string{"Cargo.toml"},
	Sources:  []string{".rs"},
	Inputs:   []string{".rs", ".toml"},
	Skip:     []string{"target"},
	// Integration tests, benches, examples, fuzz targets and build scripts; unit tests are `#[cfg(test)]` code,
	// which the frontend leaves out itself. A crate's tests/ sits beside its src/, never below it: `src/tests/` is a
	// module of the crate, so a folder of those names counts only with no `src` folder above it.
	Tests:    regexp.MustCompile(`^(?:(?:[^/s][^/]*|s|s[^/r][^/]*|sr|sr[^/c][^/]*|src[^/]+)/)*(?:tests|benches|examples|fuzz_targets)/|(?:^|/)build\.rs$`),
	Package:  "@veksa/shallowlint-rust-{platform}-{arch}",
	Artifact: "bin/shallowlint-rust",
	Meta:     "@veksa/shallowlint-rust",
	Command:  "shallowlint-rust",
	FileList: true,
	Env:      "SHALLOWLINT_RUST",
	Windows:  true,
}

// CSharp is the frontend of C#, @veksa/shallowlint-csharp: a native binary with Roslyn inside for each platform .NET
// compiles ahead of time to. A project is a .csproj or a Unity project (its ProjectSettings/ProjectVersion.txt); the
// .csproj files in a Unity project's folder are its editor's output and make none. C# files neither owns are one more
// project at the root, read the way Unity reads code under an assembly definition.
var CSharp = Descriptor{
	Language: "csharp",
	Noun:     "C# project",
	Markers:  []string{"*.csproj", "ProjectSettings/ProjectVersion.txt"},
	Sources:  []string{".cs"},
	// The build files that say which assembly a source is compiled in and what it sees. A .meta file of an assembly
	// definition carries the GUID other definitions may name it by; it is left out, as it never changes.
	Inputs: []string{".cs", ".csproj", ".props", ".asmdef", ".asmref"},
	Skip:   []string{"obj", "bin"},
	// Unity skips folders whose name ends in `~` (`Samples~`) or starts with a dot.
	Ignore:       regexp.MustCompile(`(?:^|/)(?:[^/]*~|\.[^/]*)/`),
	Package:      "@veksa/shallowlint-csharp-{platform}-{arch}",
	Artifact:     "bin/shallowlint-csharp",
	Meta:         "@veksa/shallowlint-csharp",
	Command:      "shallowlint-csharp",
	FileList:     true,
	Env:          "SHALLOWLINT_CSHARP",
	ClasspathEnv: "SHALLOWLINT_CSHARP_REFERENCES",
	Windows:      true,
	Requirement:  "macOS, Linux with glibc 2.35 or later, or Windows x64",
	Loose:        "*.cs",
}

// Go is read inside shallowlint, by package golang: no frontend to install.
var Go = Descriptor{
	Language: "go",
	Noun:     "Go module",
	Markers:  []string{"go.mod"},
	Sources:  []string{".go"},
	Skip:     []string{"vendor", "testdata"},
	Tests:    regexp.MustCompile(`_test\.go$`),
	// The folders the go command ignores: `_` and `.` ones.
	Ignore: regexp.MustCompile(`(?:^|/)[_.][^/]*/`),
	Read:   readGo,
}

// All are the frontends shallowlint knows, in the order they run.
var All = []Descriptor{Kotlin, Swift, Rust, CSharp, Go, Python}

// Project is a folder the frontend reads, and the source files it owns; Config is the marker that makes it one.
// Tests are its test sources, apart from Files.
type Project struct {
	Dir    string
	Config string
	Files  []string
	Tests  []string
}

// sources are the project's files and its tests.
func (p Project) sources() []string { return append(slices.Clip(p.Files), p.Tests...) }

// Projects finds the descriptor's projects among the repository's files: marker folders that own a source file.
func Projects(d Descriptor, files []string, excluded func(string) bool) []Project {
	markers := map[string]string{}
	isMarker := map[string]bool{}
	for _, file := range files {
		if folder, ok := markerDir(d, file); ok && !excluded(file) && !skipped(d, folder+"/") {
			if _, seen := markers[folder]; !seen {
				markers[folder] = file
			}
			isMarker[file] = true
		}
	}
	owned := map[string][]string{}
	tests := map[string][]string{}
	var loose, looseTests []string
	for _, file := range files {
		if !slices.Contains(d.Sources, path.Ext(file)) || isMarker[file] || excluded(file) || skipped(d, file) ||
			(d.Ignore != nil && d.Ignore.MatchString(file)) {
			continue
		}
		test := d.Tests != nil && d.Tests.MatchString(file)
		for folder := dir(file); ; folder = parent(folder) {
			if _, ok := markers[folder]; ok {
				if test {
					tests[folder] = append(tests[folder], file)
				} else {
					owned[folder] = append(owned[folder], file)
				}
				break
			}
			if folder == "" {
				if d.Loose != "" && test {
					looseTests = append(looseTests, file)
				} else if d.Loose != "" {
					loose = append(loose, file)
				}
				break
			}
		}
	}
	projects := make([]Project, 0, len(owned)+1)
	for folder, sources := range owned {
		projects = append(projects, Project{Dir: folder, Config: markers[folder], Files: sources, Tests: tests[folder]})
	}
	if len(loose) > 0 {
		projects = append(projects, Project{Dir: "", Config: d.Loose, Files: loose, Tests: looseTests})
	}
	slices.SortFunc(projects, func(a, b Project) int { return strings.Compare(a.Dir, b.Dir) })
	return projects
}

// markerDir is the project folder a marker file makes, and whether the file is a marker.
func markerDir(d Descriptor, file string) (string, bool) {
	segments := strings.Split(file, "/")
	for _, marker := range d.Markers {
		k := strings.Count(marker, "/") + 1
		if len(segments) < k {
			continue
		}
		if ok, _ := path.Match(marker, strings.Join(segments[len(segments)-k:], "/")); ok {
			return strings.Join(segments[:len(segments)-k], "/"), true
		}
	}
	return "", false
}

func dir(file string) string {
	folder := path.Dir(file)
	if folder == "." {
		return ""
	}
	return folder
}

func parent(folder string) string { return dir(folder) }

func skipped(d Descriptor, file string) bool {
	for _, part := range strings.Split(path.Dir(file), "/") {
		if slices.Contains(d.Skip, part) {
			return true
		}
	}
	return false
}

// Locate finds the artifact: the descriptor's variable, then the package in a node_modules above the repository, then one
// beside the running shallowlint's own package, then the command on PATH. A package of another version than this
// shallowlint's is passed over, for its model would make findings of its own; other names it when it is all there is.
// Both are "" when nothing is installed.
func Locate(d Descriptor, root, version string) (artifact, other string) {
	if value := os.Getenv(d.Env); value != "" {
		return value, ""
	}
	file := d.Artifact
	if d.Windows && runtime.GOOS == "windows" {
		file += ".exe"
	}
	name := packageName(d)
	for _, modules := range modulesFolders(d, root) {
		home := filepath.Join(modules, filepath.FromSlash(name))
		found := filepath.Join(home, filepath.FromSlash(file))
		if info, err := os.Stat(found); err != nil || info.IsDir() {
			continue
		}
		has := versionOf(home)
		if has == version || has == "" || version == "" {
			return found, ""
		}
		if other == "" {
			other = name + " " + has
		}
	}
	if d.Command != "" && other == "" {
		if found, err := exec.LookPath(d.Command); err == nil {
			return found, ""
		}
	}
	return "", other
}

// modulesFolders are the node_modules folders the package may be in, the repository's before those of the running
// shallowlint.
func modulesFolders(d Descriptor, root string) []string {
	starts := []string{root}
	if d.Meta != "" {
		// pnpm keeps a package's dependencies beside its real folder, not in the node_modules that links it.
		for _, folder := range upwards(root) {
			if real, err := filepath.EvalSymlinks(filepath.Join(folder, "node_modules", filepath.FromSlash(d.Meta))); err == nil {
				starts = append(starts, real)
			}
		}
	}
	if self, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(self); err == nil {
			self = resolved
		}
		starts = append(starts, filepath.Dir(self))
	}
	var folders []string
	for _, start := range starts {
		for _, folder := range upwards(start) {
			folders = append(folders, filepath.Join(folder, "node_modules"))
			if filepath.Base(folder) == "node_modules" {
				folders = append(folders, folder)
			}
		}
	}
	return folders
}

// upwards are the folder and all the ones above it.
func upwards(folder string) []string {
	folders := []string{folder}
	for filepath.Dir(folder) != folder {
		folder = filepath.Dir(folder)
		folders = append(folders, folder)
	}
	return folders
}

// versionOf is the version of the npm package in a folder, "" when it tells none.
func versionOf(home string) string {
	var manifest struct {
		Version string `json:"version"`
	}
	data, err := os.ReadFile(filepath.Join(home, "package.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil {
		return ""
	}
	return manifest.Version
}

// packageName is the descriptor's package for the running system, in Node's names.
func packageName(d Descriptor) string {
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	arch := map[string]string{"amd64": "x64", "386": "ia32"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	return strings.NewReplacer("{platform}", platform, "{arch}", arch).Replace(d.Package)
}

// Output is what a frontend prints.
type Output struct {
	Protocol int    `json:"protocol"`
	Frontend string `json:"frontend"`
	Backend  string `json:"backend"`
	Projects []struct {
		Config string `json:"config"`
		Dir    string `json:"dir"`
		Files  int    `json:"files"`
	} `json:"projects"`
	Modules     []model.Module     `json:"modules"`
	Items       []model.Item       `json:"items"`
	References  []model.Reference  `json:"references"`
	Imports     []model.ImportEdge `json:"imports"`
	Diagnostics []string           `json:"diagnostics"`
	// Unparsed are optional: the source files with a syntax error (model.Model.Unparsed).
	Unparsed []model.Unparsed `json:"unparsed,omitempty"`
	// Generated and UnresolvedImports are optional: files left out as generated, with the reason, and imports
	// nothing provides, as `file: specifier`.
	Generated         model.Ordered `json:"generated,omitempty"`
	UnresolvedImports []string      `json:"unresolvedImports,omitempty"`
	// LeftOutUses are optional: what the files left out of the model use (model.Model.LeftOutUses).
	LeftOutUses []model.LeftOutUse `json:"leftOutUses,omitempty"`
	// UnresolvedNames are optional: names called or read that the frontend could not resolve, as `file: name`.
	UnresolvedNames []string `json:"unresolvedNames,omitempty"`
	// Missing are the packages from outside the repository that a language shallowlint reads itself would read too and
	// that are not on disk, by the folder of the project that imports them.
	Missing map[string][]string `json:"-"`
	// Tests are optional: source files the frontend knows to be tests beyond the language's test pattern (a Swift
	// test target named in its manifest, a Python file that imports pytest).
	Tests []string `json:"tests,omitempty"`
	// Scripts are optional: files that do something when they are run (model.Model.Scripts).
	Scripts []string `json:"scripts,omitempty"`
}

// Decode reads a frontend's output and checks that it speaks this protocol. It takes one record at a time: the output
// of a large repository is hundreds of megabytes, and the paths and keys in it repeat in every record, so each is
// kept once.
func Decode(d Descriptor, r io.Reader) (*Output, error) {
	output, err := decode(json.NewDecoder(r))
	if err != nil {
		return nil, fmt.Errorf("%s: the frontend printed no model: %v", d.Language, err)
	}
	if output.Protocol != Protocol {
		return nil, fmt.Errorf("%s: the frontend speaks protocol %d, this shallowlint %d: install the same version of both",
			d.Language, output.Protocol, Protocol)
	}
	return output, nil
}

func decode(dec *json.Decoder) (*Output, error) {
	var output Output
	strs := interner{}
	if err := expect(dec, json.Delim('{')); err != nil {
		return nil, err
	}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch token {
		case "items":
			err = records(dec, &output.Items, func(item *model.Item) { item.Share(strs.intern) })
		case "references":
			err = records(dec, &output.References, func(reference *model.Reference) { reference.Share(strs.intern) })
		case "protocol":
			err = dec.Decode(&output.Protocol)
		default:
			// A short part of the output: decoded whole, by its field's name.
			var value json.RawMessage
			if err = dec.Decode(&value); err == nil {
				name, _ := json.Marshal(token)
				err = json.Unmarshal(slices.Concat([]byte("{"), name, []byte(":"), value, []byte("}")), &output)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return &output, expect(dec, json.Delim('}'))
}

// records decodes a list one record at a time.
func records[T any](dec *json.Decoder, into *[]T, each func(*T)) error {
	token, err := dec.Token()
	if err != nil || token == nil {
		return err
	}
	if token != json.Delim('[') {
		return fmt.Errorf("a list expected, not %v", token)
	}
	for dec.More() {
		var record T
		if err := dec.Decode(&record); err != nil {
			return err
		}
		each(&record)
		*into = append(*into, record)
	}
	return expect(dec, json.Delim(']'))
}

func expect(dec *json.Decoder, delim json.Delim) error {
	token, err := dec.Token()
	if err == nil && token != delim {
		err = fmt.Errorf("%v expected, not %v", delim, token)
	}
	return err
}

// interner keeps one copy of each string.
type interner map[string]string

func (in interner) intern(s *string) {
	if kept, ok := in[*s]; ok {
		*s = kept
		return
	}
	in[*s] = *s
}

// heapMB is the heap the JVM gets: about 0.5 MB a source file over a base, measured on the frontend's own runs (4,700
// files need 2.3 GB).
func heapMB(files int) int {
	return min(max(768+files/2, 1024), 8192)
}

// command is the frontend's command line, or an error that says what is missing.
func command(d Descriptor, artifact, root string, projects []Project, classpath string) (*exec.Cmd, error) {
	args := []string{"--root", root, "--tests"}
	files := 0
	for _, project := range projects {
		args = append(args, "--project", project.Dir)
		files += len(project.sources())
	}
	if classpath != "" {
		args = append(args, "--classpath-file", classpath)
	}
	if d.FileList {
		args = append(args, "--files-from", "-")
	}
	if d.Runtime == "" {
		return exec.Command(artifact, args...), nil
	}
	java := ""
	if home := os.Getenv("JAVA_HOME"); home != "" {
		candidate := filepath.Join(home, "bin", "java")
		if _, err := os.Stat(candidate); err == nil {
			java = candidate
		}
	}
	if java == "" {
		found, err := exec.LookPath("java")
		if err != nil {
			return nil, fmt.Errorf("no java on PATH or in JAVA_HOME")
		}
		java = found
	}
	// The parallel collector: a run is a batch, and in a heap this close to what it needs G1 costs a fifth more CPU.
	options := []string{"-Xmx" + strconv.Itoa(heapMB(files)) + "m", "-XX:+UseParallelGC"}
	if value := strings.TrimSpace(os.Getenv(d.OptionsEnv)); value != "" {
		options = strings.Fields(value)
	}
	return exec.Command(java, append(append(options, "-jar", artifact), args...)...), nil
}

// run runs the frontend and decodes its output as it is printed, copying it to `copied` on the way.
func run(d Descriptor, artifact, root string, projects []Project, classpath string, copied io.Writer) (*Output, error) {
	cmd, err := command(d, artifact, root, projects, classpath)
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if d.FileList {
		var list strings.Builder
		for _, project := range projects {
			for _, file := range project.sources() {
				list.WriteString(file + "\n")
			}
		}
		cmd.Stdin = strings.NewReader(list.String())
	}
	// Building the TypeScript model leaves most of the heap empty: it goes back to the system before the frontend, which
	// may need gigabytes of its own, starts.
	debug.FreeOSMemory()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("the frontend did not start: %v", err)
	}
	printed := io.TeeReader(stdout, copied)
	output, decodeError := Decode(d, printed)
	// Read to the end whatever the model was: a frontend whose pipe is closed early fails for that alone.
	io.Copy(io.Discard, printed)
	if err := cmd.Wait(); err != nil {
		log := strings.TrimSpace(stderr.String())
		if strings.Contains(log, "UnsupportedClassVersionError") {
			return nil, fmt.Errorf("the frontend needs %s", d.Requirement)
		}
		if strings.Contains(log, "OutOfMemoryError") {
			return nil, fmt.Errorf("the frontend ran out of memory: give it more with %s=-Xmx<size>", d.OptionsEnv)
		}
		lines := strings.Split(log, "\n")
		return nil, fmt.Errorf("the frontend failed (%v): %s", err, strings.Join(lines[max(0, len(lines)-3):], " | "))
	}
	return output, decodeError
}

// cacheKey is the hash of everything the output depends on.
func cacheKey(d Descriptor, artifact, root string, projects []Project, classpath string, files []string) (string, error) {
	hash := sha256.New()
	fmt.Fprintf(hash, "protocol %d\nlanguage %s\nroot %s\n", Protocol, d.Language, root)
	for _, source := range []string{artifact, classpath} {
		if source == "" {
			continue
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(hash, "file %s %x\n", source, sum)
	}
	for _, project := range projects {
		fmt.Fprintf(hash, "project %s\n", project.Dir)
		if !d.FileList {
			continue
		}
		// The list the frontend is given: the config's exclude changes it with no file changed.
		for _, file := range project.sources() {
			fmt.Fprintf(hash, "source %s\n", file)
		}
	}
	for _, file := range files {
		if _, marker := markerDir(d, file); !slices.Contains(d.Inputs, path.Ext(file)) && !marker {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(hash, "input %s %x\n", file, sum)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// Options are what Extend needs besides the model.
type Options struct {
	Root string
	// Version is the one of this shallowlint: the frontends out of npm packages must have it too. "" takes any.
	Version string
	// Files are the repository's files, relative to Root with / separators.
	Files    []string
	Excluded func(string) bool
	// CacheDir is where outputs are kept; "" keeps none.
	CacheDir string
	// Generated is why a file is left out as generated — its path, the config or .gitattributes — or "" when it is
	// not. Frontends shallowlint runs inside itself read it; the output of the others is filtered by it.
	Generated func(string) string
}

// Extended is what the frontends added besides the model.
type Extended struct {
	// Notes are the languages left out because their frontend is not installed.
	Notes []string
	// Failures are the languages whose frontend is installed and could not read the code. A check without them would
	// pass over every finding of that language.
	Failures []string
	// Fresh tells whether any frontend read code afresh rather than taking its last output from the cache.
	Fresh bool
	// Unread are the source files of the languages in Notes and Failures.
	Unread []string
	// Partial are the source files that were read without packages they need; Notes tells which.
	Partial []string
}

// Extend runs every frontend whose language the repository has and merges its model into m.
func Extend(m *model.Model, options Options) Extended {
	var all Extended
	for _, d := range All {
		one := extend(d, m, options)
		for _, told := range slices.Concat(one.Notes, one.Failures) {
			m.Note(told)
		}
		all.Notes = append(all.Notes, one.Notes...)
		all.Failures = append(all.Failures, one.Failures...)
		all.Unread = append(all.Unread, one.Unread...)
		all.Partial = append(all.Partial, one.Partial...)
		all.Fresh = all.Fresh || one.Fresh
	}
	return all
}

// sourcesOf are the source files of projects, generated ones left out.
func sourcesOf(projects []Project, generated func(string) string) []string {
	var files []string
	for _, project := range projects {
		for _, file := range project.Files {
			if generated == nil || generated(file) == "" {
				files = append(files, file)
			}
		}
	}
	return files
}

// excluded is the Excluded matcher, one that leaves nothing out when there is none.
func (options Options) excluded() func(string) bool {
	if options.Excluded == nil {
		return func(string) bool { return false }
	}
	return options.Excluded
}

// Found tells whether the repository has projects of any frontend's language.
func Found(options Options) bool {
	for _, d := range All {
		if len(Projects(d, options.Files, options.Excluded)) > 0 {
			return true
		}
	}
	return false
}

// extend runs one frontend.
func extend(d Descriptor, m *model.Model, options Options) Extended {
	projects := Projects(d, options.Files, options.excluded())
	if len(projects) == 0 {
		return Extended{}
	}
	skipped := func(reason string) Extended {
		note := fmt.Sprintf("%s: skipped %d %s: %s", d.Language, len(projects), plural(len(projects), d.Noun), reason)
		return Extended{Notes: []string{note}, Unread: sourcesOf(projects, options.Generated)}
	}
	if d.Read != nil {
		output, err := d.Read(options, projects)
		if err != nil {
			return skipped(err.Error())
		}
		dropExcluded(output, options.excluded())
		Merge(d, m, output)
		read := Extended{Fresh: true}
		if len(output.Missing) > 0 {
			read.Notes = []string{notDownloaded(output.Missing)}
			read.Partial = sourcesOf(slices.DeleteFunc(projects, func(p Project) bool { return output.Missing[p.Dir] == nil }), options.Generated)
		}
		return read
	}
	failed := func(err error) Extended {
		failure := fmt.Sprintf("%s: could not read %d %s: %v", d.Language, len(projects), plural(len(projects), d.Noun), err)
		return Extended{Failures: []string{failure}, Unread: sourcesOf(projects, options.Generated)}
	}
	artifact, other := Locate(d, options.Root, options.Version)
	if other != "" {
		return failed(fmt.Errorf("%s is installed, this is shallowlint %s: install the same version of both", other, options.Version))
	}
	if artifact == "" {
		name := d.Package
		if d.Meta != "" {
			name = d.Meta
		}
		needs := ""
		if d.Requirement != "" {
			needs = " (needs " + d.Requirement + ")"
		}
		return skipped(fmt.Sprintf("install %s%s or set %s to check them", name, needs, d.Env))
	}
	classpath := os.Getenv(d.ClasspathEnv)
	var output *Output
	cacheFile, key := "", ""
	if options.CacheDir != "" {
		cacheFile = filepath.Join(options.CacheDir, d.Language+".model.json")
		if k, err := cacheKey(d, artifact, options.Root, projects, classpath, options.Files); err == nil {
			key = k
			output = readCache(d, cacheFile, key)
		}
	}
	fresh := output == nil
	if fresh {
		var err error
		cache := newCacheWriter(cacheFile, key)
		output, err = run(d, artifact, options.Root, projects, classpath, cache)
		cache.close(err == nil)
		if err != nil {
			return failed(err)
		}
	}
	dropExcluded(output, options.excluded())
	if options.Generated != nil {
		dropGenerated(output, options.Generated, testsOf(d, output))
	}
	Merge(d, m, output)
	return Extended{Fresh: fresh}
}

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

// A cache file is its key on the first line, then the output as the frontend printed it.
func readCache(d Descriptor, file, key string) *Output {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReader(f)
	if line, err := r.ReadString('\n'); err != nil || line != key+"\n" {
		return nil
	}
	output, err := Decode(d, r)
	if err != nil {
		return nil
	}
	return output
}

// cacheWriter takes the output as it is printed. It writes aside, and keep moves the file into place, as the build's
// own state is. A cache that cannot be written is dropped quietly: the run goes on.
type cacheWriter struct {
	file, partial string
	out           *os.File
	failed        bool
}

func newCacheWriter(file, key string) *cacheWriter {
	w := &cacheWriter{file: file, partial: file + "." + strconv.Itoa(os.Getpid())}
	if file == "" || key == "" || os.MkdirAll(filepath.Dir(file), 0o777) != nil {
		w.failed = true
		return w
	}
	out, err := os.Create(w.partial)
	if err != nil {
		w.failed = true
		return w
	}
	w.out = out
	w.Write([]byte(key + "\n"))
	return w
}

func (w *cacheWriter) Write(data []byte) (int, error) {
	if !w.failed {
		_, err := w.out.Write(data)
		w.failed = err != nil
	}
	return len(data), nil
}

// close ends the file: moved into place when the output is whole, removed when it is not.
func (w *cacheWriter) close(whole bool) {
	if w.out == nil {
		return
	}
	if w.out.Close() != nil || w.failed || !whole || os.Rename(w.partial, w.file) != nil {
		os.Remove(w.partial)
	}
}
