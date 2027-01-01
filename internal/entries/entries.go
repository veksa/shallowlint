// Package entries reads the ways into the code that no reference in it shows: the files a platform or a tool starts
// by itself, the class names manifests, plists, storyboards and module configs name, and what a published package
// hands to its users. It reads file names and a few small manifests; of the sources, only a Python or JavaScript main
// guard and a first line `#!`.
package entries

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

// Scan reads the entries of the repository at root, from its files (relative to root, / separators).
func Scan(root string, files []string, projects []model.ProjectSummary) *model.Entries {
	s := &scanner{root: root, have: make(map[string]bool, len(files)), files: files, pythonRoots: pythonRoots(files, projects)}
	for _, file := range files {
		s.have[file] = true
		s.unity = s.unity || strings.HasSuffix("/"+file, "/ProjectSettings/ProjectVersion.txt")
	}
	s.packages()
	for _, file := range files {
		s.manifest(file)
		s.byName(file, projects)
	}
	s.mainGuards()
	s.libraries(projects)
	s.unityAssets()
	return &model.Entries{
		Files: sorted(s.entryFiles), Names: sorted(s.names), Surface: sorted(s.surface), Libraries: sorted(s.libraryConfigs),
		Loaded: sorted(s.loaded), Members: sorted(s.members), Objects: sorted(s.objects),
	}
}

type scanner struct {
	root  string
	files []string
	have  map[string]bool
	// What Scan returns, as model.Entries names them.
	entryFiles, names, surface, libraryConfigs, loaded, members, objects []string
	// pythonRoots are the folders a command may name a Python module from.
	pythonRoots []string
	// unity: the repository holds a Unity project, so its scripts and docs may run the editor's `-executeMethod`.
	unity bool
	// scripts are the C# scripts a Unity scene, prefab or asset attaches, by the GUID of their .meta file.
	scripts map[string]bool
	// routed are the project folders whose app/ (and pages/) folders a file router reads.
	routed []string
	// guardable are the JavaScript and TypeScript files that are no entry by their name: a main guard may make one.
	guardable []string
}

// mainGuards adds the guardable files with a main guard, and the files a loader among the JavaScript and TypeScript
// sources loads by a pattern (see loads). Reading every source costs, so the files are read in parallel.
func (s *scanner) mainGuards() {
	guardable := map[string]bool{}
	var sources []string
	for _, file := range s.guardable {
		guardable[file] = true
		sources = append(sources, file)
	}
	for _, file := range s.entryFiles {
		if slices.Contains(sourceExtensions, path.Ext(file)) && !guardable[file] && !skipped(file) {
			guardable[file] = false
			sources = append(sources, file)
		}
	}
	guarded := make([]bool, len(sources))
	patterns := make([][]string, len(sources))
	next := make(chan int)
	var wait sync.WaitGroup
	for range 16 {
		wait.Go(func() {
			for index := range next {
				text := s.read(sources[index])
				guarded[index] = guardable[sources[index]] && jsMain.Match(text)
				if !discover.IsTestFile(sources[index]) {
					patterns[index] = loads(text)
				}
			}
		})
	}
	for index := range sources {
		next <- index
	}
	close(next)
	wait.Wait()
	for index, file := range sources {
		if guarded[index] {
			s.entryFiles = append(s.entryFiles, file)
		}
		if len(patterns[index]) > 0 {
			s.loadedBy(file, patterns[index])
		}
	}
}

var (
	// dynamicLoad is an `import()` or `require()` whose argument is built at run time: a name, a call, a template
	// with a placeholder.
	dynamicLoad = regexp.MustCompile(`\b(?:import|require)\s*\(\s*(?:[A-Za-z_$]|` + "`[^`]*\\$\\{)")
	// loadSuffix is a quoted name suffix with a kind and an extension (`'.eval.ts'`, `".command.js"`); loadGlob is a
	// quoted glob of source files (`'suites/*.eval.ts'`, `'**/*.task.ts'`).
	loadSuffix = regexp.MustCompile("['\"`](\\.[\\w-]+\\.[cm]?[jt]sx?)['\"`]")
	loadGlob   = regexp.MustCompile("['\"`]((?:[\\w@.{},-]*/)*[\\w@.{},-]*\\*[\\w@.*{},-]*\\.[cm]?[jt]sx?)['\"`]")
)

// loads are the name patterns a loader's text names: a source that loads modules by a path built at run time
// (dynamicLoad) and quotes a suffix with a kind (`'.eval.ts'`) or a glob of source files loads the files they match.
// A bare extension (`'.ts'`) names no kind of file, so it is not read.
func loads(text []byte) []string {
	if !dynamicLoad.Match(text) {
		return nil
	}
	var patterns []string
	for _, match := range loadSuffix.FindAllSubmatch(text, -1) {
		if suffix := string(match[1]); !strings.HasPrefix(suffix, ".d.") {
			patterns = append(patterns, "**/*"+suffix)
		}
	}
	for _, match := range loadGlob.FindAllSubmatch(text, -1) {
		if glob := strings.TrimPrefix(string(match[1]), "./"); namesAKind(glob) {
			patterns = append(patterns, glob)
		}
	}
	return patterns
}

// namesAKind: a glob narrower than every source file — a literal folder in it (`suites/*.ts`) or a kind in the name
// (`*.eval.ts`). `**/*.ts` would make every file an entry.
func namesAKind(glob string) bool {
	return literalFolder(glob) || strings.Count(strings.TrimLeft(path.Base(glob), "*"), ".") >= 2
}

// loadedBy adds the files a loader's patterns match. A pattern with a literal folder (`src/suites/*.ts`) is read from
// the loader's folder and from each folder above it up to its package's, where a script runs it; one with none
// (`**/*.eval.ts`, a suffix) only from the loader's folder, at any depth. A file named as a test (`*.test.ts`) a
// custom runner loads stays a test: the rules tell.
func (s *scanner) loadedBy(loader string, patterns []string) {
	var bases []string
	for at := path.Dir(loader); ; at = path.Dir(at) {
		if at == "." {
			at = ""
		}
		bases = append(bases, at)
		if at == "" || s.have[joinDir(at, "package.json")] {
			break
		}
	}
	for _, pattern := range patterns {
		matcher := globPattern(pattern)
		from := bases
		if !literalFolder(pattern) {
			from = bases[:1]
		}
		for _, file := range s.files {
			if file == loader || !slices.Contains(sourceExtensions, path.Ext(file)) || skipped(file) {
				continue
			}
			for _, base := range from {
				if isUnder(file, base) && matcher.MatchString(strings.TrimPrefix(file, joinDir(base, "")+"/")) {
					s.loaded = append(s.loaded, file)
					break
				}
			}
		}
	}
}

// literalFolder: a glob names a folder by its name, not only by wildcards.
func literalFolder(glob string) bool {
	parts := strings.Split(glob, "/")
	for _, part := range parts[:len(parts)-1] {
		if part != "" && part != "." && part != ".." && !strings.ContainsAny(part, "*?{") {
			return true
		}
	}
	return false
}

func isUnder(file, dir string) bool { return dir == "" || strings.HasPrefix(file, dir+"/") }

// globPattern turns a glob into a regexp: `**/` crosses folders, none included; `*` and `?` stay in one folder name;
// `{a,b}` is either.
func globPattern(glob string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '{':
			b.WriteString("(?:")
		case c == '}':
			b.WriteString(")")
		case c == ',':
			b.WriteString("|")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

func sorted(list []string) []string {
	slices.Sort(list)
	return slices.Compact(list)
}

func (s *scanner) read(file string) []byte {
	data, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(file)))
	if err != nil || len(data) > 4<<20 {
		return nil
	}
	return data
}

// packageJSON is the part of a package.json the scan reads.
type packageJSON struct {
	Name            string            `json:"name"`
	Private         bool              `json:"private"`
	Main            any               `json:"main"`
	Module          any               `json:"module"`
	Types           any               `json:"types"`
	Typings         any               `json:"typings"`
	Source          any               `json:"source"`
	ReactNative     any               `json:"react-native"`
	Browser         any               `json:"browser"`
	Bin             any               `json:"bin"`
	Exports         any               `json:"exports"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	PeerDeps        map[string]string `json:"peerDependencies"`
	// Unity is the editor version a Unity package needs: a package.json with it is a Unity package.
	Unity any `json:"unity"`
}

// shebang tells a file whose first line is `#!`, reading only its first two bytes.
func (s *scanner) shebang(file string) bool {
	handle, err := os.Open(filepath.Join(s.root, filepath.FromSlash(file)))
	if err != nil {
		return false
	}
	defer handle.Close()
	head := make([]byte, 2)
	n, _ := io.ReadFull(handle, head)
	return n == 2 && string(head) == "#!"
}

func skipped(file string) bool {
	for _, part := range strings.Split(file, "/") {
		if part == "node_modules" || part == "dist" || part == "build" {
			return true
		}
	}
	return false
}

// packages reads every package.json: what starts an app, what a published package exports, which folders a file
// router reads.
func (s *scanner) packages() {
	type found struct {
		dir  string
		info packageJSON
	}
	var all []found
	used := map[string]bool{}
	for _, file := range s.files {
		if path.Base(file) == "manifest.json" && path.Base(path.Dir(file)) == "Packages" {
			// A Unity project's packages: one of the repository it names is used there.
			var manifest packageJSON
			if json.Unmarshal(s.read(file), &manifest) == nil {
				for name := range manifest.Dependencies {
					used[name] = true
				}
			}
			continue
		}
		if path.Base(file) != "package.json" || skipped(file) {
			continue
		}
		var info packageJSON
		if json.Unmarshal(s.read(file), &info) != nil {
			continue
		}
		dir := path.Dir(file)
		if dir == "." {
			dir = ""
		}
		all = append(all, found{dir, info})
		for _, deps := range []map[string]string{info.Dependencies, info.DevDependencies, info.PeerDeps} {
			for name := range deps {
				used[name] = true
			}
		}
	}
	for _, pkg := range all {
		info := pkg.info
		deps := func(name string) bool {
			_, a := info.Dependencies[name]
			_, b := info.DevDependencies[name]
			return a || b
		}
		if deps("expo-router") || deps("next") {
			s.routed = append(s.routed, pkg.dir)
		}
		// A bin is started by hand; a main starts an app. A package another one in the repository depends on is a
		// library there: its users are in the model.
		for _, target := range stringsOf(info.Bin) {
			s.add(&s.entryFiles, pkg.dir, target)
		}
		s.scriptFiles(pkg.dir, info.Scripts)
		inRepo := info.Name != "" && used[info.Name]
		published := !info.Private && info.Name != ""
		// A package embedded in a Unity project (`<project>/Packages/<name>/`) is that project's own code.
		embedded := path.Base(path.Dir(pkg.dir)) == "Packages"
		if info.Unity != nil && published && !inRepo && !embedded {
			// A Unity package no project of the repository takes is published: all of its code is its surface.
			for _, file := range s.files {
				if strings.HasSuffix(file, ".cs") && isUnder(file, pkg.dir) && !strings.Contains(file[len(pkg.dir):], "~/") {
					s.surface = append(s.surface, file)
				}
			}
		}
		surface := []any{info.Main, info.Module, info.Types, info.Typings, info.Source, info.ReactNative, info.Browser, info.Exports}
		for _, field := range surface {
			for _, target := range stringsOf(field) {
				switch {
				case published:
					s.add(&s.surface, pkg.dir, target)
				case !inRepo:
					s.add(&s.entryFiles, pkg.dir, target)
				}
			}
		}
	}
}

var scriptPath = regexp.MustCompile(`(?:^|[\s=])(?:\./)?([\w@./-]+\.(?:ts|tsx|mts|cts|js|jsx|mjs|cjs|py))\b`)

// scriptFiles keeps the source files a package's scripts run by path: `tsx tools/gen.ts`, `node scripts/x.mjs`.
func (s *scanner) scriptFiles(dir string, scripts map[string]string) {
	for _, command := range scripts {
		s.pythonCommands(dir, command)
		for _, match := range scriptPath.FindAllStringSubmatch(command, -1) {
			file := path.Clean(joinDir(dir, match[1]))
			if s.have[file] {
				s.entryFiles = append(s.entryFiles, file)
			}
		}
	}
}

// shellLike tells the files that run commands: shell scripts, Dockerfiles, Procfiles and Makefiles.
func shellLike(base string) bool {
	return strings.HasSuffix(base, ".sh") || strings.HasSuffix(base, ".bash") || base == "Procfile" || base == "Makefile" ||
		base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile")
}

// runFiles adds the source files a command text names. Where the command runs is not known, so a path is read from
// the text's folder and from each folder above it.
func (s *scanner) runFiles(dir, text string) {
	for _, match := range scriptPath.FindAllStringSubmatch(text, -1) {
		for at := dir; ; at = path.Dir(at) {
			if file := path.Clean(joinDir(at, match[1])); s.have[file] {
				s.entryFiles = append(s.entryFiles, file)
				break
			}
			if at == "." || at == "" || at == "/" {
				break
			}
		}
	}
}

// toolConfigFile tells the config of a known tool (`metro.config.js`, `vite.config.ts`): its quoted paths are files
// the tool loads. A `billing.config.ts` of the code itself is not one.
func toolConfigFile(base string) bool {
	tool, rest, _ := strings.Cut(base, ".")
	return toolConfigs[tool] && configScript.MatchString(rest)
}

var configScript = regexp.MustCompile(`^config\.[cm]?[jt]s$`)

var quotedPath = regexp.MustCompile("['\"`](?:\\./)?([\\w@./-]+\\.(?:ts|tsx|mts|cts|js|jsx|mjs|cjs))['\"`]")

// namedFiles adds the source files a config names in quotes, read from its folder.
func (s *scanner) namedFiles(dir, text string) {
	for _, match := range quotedPath.FindAllStringSubmatch(text, -1) {
		if file := path.Clean(joinDir(dir, match[1])); s.have[file] {
			s.entryFiles = append(s.entryFiles, file)
		}
	}
}

// stringsOf collects the string values of a package.json field, nested objects and lists included.
func stringsOf(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case []any:
		var list []string
		for _, entry := range v {
			list = append(list, stringsOf(entry)...)
		}
		return list
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		var list []string
		for _, key := range keys {
			list = append(list, stringsOf(v[key])...)
		}
		return list
	}
	return nil
}

var sourceExtensions = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// add resolves a package.json target to its source files: a built `dist/x.js` is `src/x.ts`; a `*` takes every file
// under its folder.
func (s *scanner) add(list *[]string, dir, target string) {
	target = strings.TrimPrefix(path.Clean(strings.TrimPrefix(target, "./")), "./")
	if strings.HasPrefix(target, "..") || strings.HasPrefix(target, "/") {
		return
	}
	join := func(rest string) string {
		if dir == "" {
			return rest
		}
		return dir + "/" + rest
	}
	stem := target
	for _, ext := range []string{".d.ts", ".d.mts", ".d.cts", ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs", ".json"} {
		if strings.HasSuffix(stem, ext) {
			stem = strings.TrimSuffix(stem, ext)
			break
		}
	}
	candidates := []string{stem}
	first, rest, nested := strings.Cut(stem, "/")
	if nested {
		switch first {
		case "dist", "lib", "build", "out", "esm", "cjs", "es", "module", "commonjs", "typescript":
			candidates = append(candidates, "src/"+rest, rest)
			// A builder's own folder in dist: dist/esm/x, lib/module/x.
			if _, inner, ok := strings.Cut(rest, "/"); ok {
				candidates = append(candidates, "src/"+inner)
			}
		}
	} else {
		candidates = append(candidates, "src/"+stem)
	}
	if strings.Contains(stem, "*") {
		for _, candidate := range candidates {
			prefix := join(candidate[:strings.Index(candidate, "*")])
			for _, file := range s.files {
				if strings.HasPrefix(file, prefix) && slices.Contains(sourceExtensions, path.Ext(file)) && !skipped(file) {
					*list = append(*list, file)
				}
			}
		}
		return
	}
	for _, candidate := range candidates {
		for _, form := range []string{candidate, candidate + "/index"} {
			for _, ext := range sourceExtensions {
				if file := join(form + ext); s.have[file] {
					*list = append(*list, file)
					return
				}
			}
		}
	}
}

var (
	androidComponent = regexp.MustCompile(`<(?:application|activity|activity-alias|service|receiver|provider|instrumentation)\b[^>]*?\sandroid:name\s*=\s*"([^"]+)"`)
	androidStartup   = regexp.MustCompile(`<meta-data\b[^>]*?\sandroid:name\s*=\s*"([^"]+)"[^>]*?android:value\s*=\s*"androidx\.startup"`)
	// androidMetaClass is a class a manifest hands a library, which reads the value under a key of its own and loads the class.
	androidMetaClass = regexp.MustCompile(`<meta-data\b[^>]*?\sandroid:value\s*=\s*"((?:[a-z_]\w*)?(?:\.[a-z_]\w*)*\.[A-Z][\w$]*)"`)
	// androidResource is a resource that may name classes: a layout its views, a screen of settings its fragments.
	androidResource = regexp.MustCompile(`/src/[\w-]+/res/(?:layout|menu|navigation|transition|values|xml)[\w-]*/[^/]+\.xml$`)
	plistClass      = regexp.MustCompile(`<key>(?:NSExtensionPrincipalClass|NSPrincipalClass|UISceneDelegateClassName|WKExtensionDelegateClassName|WKApplicationDelegateClassName|CLKComplicationPrincipalClass|NSApplicationDelegateClass)</key>\s*<string>([^<]+)</string>`)
	// plistModuleClass is a class a plist names with its module (`$(PRODUCT_MODULE_NAME).Relay`): a library reads it
	// under a key of its own.
	plistModuleClass = regexp.MustCompile(`<string>\s*\$[({]PRODUCT_MODULE_NAME[)}]\.([\w.]+)\s*</string>`)
	customClass      = regexp.MustCompile(`\scustomClass="([^"]+)"`)
)

// manifest reads the class names a platform file names.
func (s *scanner) manifest(file string) {
	base := path.Base(file)
	if s.unity && (unityCommand[path.Ext(base)] || shellLike(base)) && !skipped(file) {
		// A Unity batch run is started from a script, a CI file or the commands a doc or a comment lists.
		s.executeMethods(file)
	}
	if (shellLike(base) || commandFile(file)) && !skipped(file) {
		s.commandsOf(file)
	}
	switch {
	case shellLike(base) && !skipped(file):
		s.runFiles(path.Dir(file), string(s.read(file)))
	case toolConfigFile(base) && !skipped(file):
		// A bundler alias (`'node:zlib': 'src/browser/no-zlib.ts'`) or a test setup names the file it loads. A tsconfig
		// path does not: the build already resolves imports through it.
		s.namedFiles(path.Dir(file), string(s.read(file)))
	case base == "AndroidManifest.xml":
		data := s.read(file)
		for _, pattern := range []*regexp.Regexp{androidComponent, androidStartup, androidMetaClass} {
			for _, match := range pattern.FindAllSubmatch(data, -1) {
				s.name(string(match[1]))
			}
		}
	case strings.HasSuffix(base, ".plist"):
		data := s.read(file)
		for _, pattern := range []*regexp.Regexp{plistClass, plistModuleClass} {
			for _, match := range pattern.FindAllSubmatch(data, -1) {
				s.name(string(match[1]))
			}
		}
	case strings.HasSuffix(base, ".storyboard") || strings.HasSuffix(base, ".xib"):
		for _, match := range customClass.FindAllSubmatch(s.read(file), -1) {
			s.name(string(match[1]))
		}
	case base == "expo-module.config.json":
		var config map[string]any
		if json.Unmarshal(s.read(file), &config) != nil {
			return
		}
		delete(config, "platforms")
		for _, value := range stringsOf(config) {
			s.name(value)
		}
	case path.Base(path.Dir(file)) == "services" && path.Base(path.Dir(path.Dir(file))) == "META-INF":
		for _, line := range strings.Split(string(s.read(file)), "\n") {
			if line, _, _ = strings.Cut(line, "#"); strings.TrimSpace(line) != "" {
				s.name(strings.TrimSpace(line))
			}
		}
	case unityAsset[path.Ext(base)] && !skipped(file):
		s.unityAsset(file)
	case base == "pyproject.toml":
		s.pythonScripts(file)
	case path.Ext(base) == ".java" && !skipped(file):
		// Java is not read: the classes its code builds or names (`new Registrar(…)`, `Registrar.class`,
		// `Registry.of(…)`) are used from outside the model.
		for _, match := range javaUse.FindAllSubmatch(s.read(file), -1) {
			for _, group := range match[1:] {
				if len(group) > 0 {
					s.name(string(group))
				}
			}
		}
	case strings.Contains("/"+file, "/src/main/resources/") && jvmConfig[path.Ext(base)] || androidResource.MatchString("/"+file):
		// `serializer=com.demo.json.LegacySerializer`, `customizer: com.demo.logging.Customizer`, `<com.demo.ui.RingView …>`: a
		// framework loads the class by its name.
		for _, match := range qualifiedClass.FindAll(s.read(file), -1) {
			s.name(string(match))
		}
	}
}

var (
	javaUse        = regexp.MustCompile(`\bnew\s+([A-Z]\w*)|\b([A-Z]\w*)(?:\.class\b|::)|\b([A-Z]\w*)\.[a-z]\w*\(`)
	qualifiedClass = regexp.MustCompile(`\b(?:[a-z_][a-z0-9_]*\.){2,}[A-Z][A-Za-z0-9_]*\b`)
	jvmConfig      = map[string]bool{
		".properties": true, ".yaml": true, ".yml": true, ".xml": true, ".imports": true, ".factories": true, ".conf": true,
	}
)

// name keeps a class name by its last segment: `.MainActivity`, `com.demo.Receiver$Inner`,
// `$(PRODUCT_MODULE_NAME).SceneDelegate`.
func (s *scanner) name(value string) {
	value = strings.TrimSpace(value)
	if i := strings.LastIndexAny(value, ".$"); i >= 0 {
		value = value[i+1:]
	}
	if value != "" && !strings.ContainsAny(value, " /(){}") {
		s.names = append(s.names, value)
	}
}

var scriptLine = regexp.MustCompile(`^\s*[\w.-]+\s*=\s*["']([\w.]+):(\w+)`)

// pythonScripts reads `[project.scripts]` and Poetry's scripts: `name = "package.module:function"`.
func (s *scanner) pythonScripts(file string) {
	dir := path.Dir(file)
	inScripts := false
	for _, line := range strings.Split(string(s.read(file)), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			inScripts = trimmed == "[project.scripts]" || trimmed == "[tool.poetry.scripts]" || trimmed == "[project.gui-scripts]"
			continue
		}
		match := scriptLine.FindStringSubmatch(line)
		if !inScripts || match == nil {
			continue
		}
		s.names = append(s.names, match[2])
		module := strings.ReplaceAll(match[1], ".", "/")
		for _, candidate := range []string{module + ".py", module + "/__init__.py", "src/" + module + ".py", "src/" + module + "/__init__.py"} {
			if dir != "." {
				candidate = dir + "/" + candidate
			}
			if s.have[candidate] {
				s.entryFiles = append(s.entryFiles, candidate)
			}
		}
	}
}

var (
	// entryStems are the files a tool starts at a project's root, its src/ or its app/ (`proxy` is the Next.js 16 middleware).
	entryStems = map[string]bool{"main": true, "index": true, "App": true, "app": true, "server": true, "proxy": true}
	// toolFolders hold files run by hand.
	toolFolders = map[string]bool{"scripts": true, "bin": true, "tools": true, "script": true, "_scripts": true}
	// toolConfigs are the tools that load a config file by its name: `webpack.ts`, `metro.config.js`, `jest.setup.ts`.
	toolConfigs = map[string]bool{
		"webpack": true, "metro": true, "babel": true, "vite": true, "vitest": true, "jest": true, "rollup": true,
		"eslint": true, "prettier": true, "tailwind": true, "postcss": true, "playwright": true, "esbuild": true,
		"tsup": true, "react-native": true, "drizzle": true, "knip": true, "wdio": true,
		"detox": true, "storybook": true, "commitlint": true, "lint-staged": true, "svgo": true, "oxlint": true,
	}
	// jsMain is a Node or Deno main guard: the file runs as a program when started by its path.
	jsMain     = regexp.MustCompile(`\brequire\.main\s*===?\s*module\b|\bmodule\s*===?\s*require\.main\b|\bimport\.meta\.main\b`)
	pythonMain = regexp.MustCompile(`(?m)^if\s+__name__\s*==\s*["']__main__["']\s*:`)
	// pythonArgv is module-level code (not indented) that reads the command line: `path = sys.argv[1]`,
	// `args = parser.parse_args()`. With no main guard, the file is run as a script (`python x.py`, `blender --python`).
	pythonArgv = regexp.MustCompile(`(?m)^[^\s#].*(?:\bsys\.argv\b|\.parse_args\(|\.parse_known_args\()`)
)

// byName tells an entry file by its name and place.
func (s *scanner) byName(file string, projects []model.ProjectSummary) {
	ext := path.Ext(file)
	base := path.Base(file)
	stem := strings.TrimSuffix(base, ext)
	// x.ios.ts, x.native.tsx: the platform suffix is not part of the name.
	for _, suffix := range []string{".native", ".ios", ".android", ".web", ".macos", ".windows"} {
		stem = strings.TrimSuffix(stem, suffix)
	}
	parts := strings.Split(file, "/")
	entry := false
	js := false
	switch ext {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		if skipped(file) || strings.HasSuffix(stem, ".d") {
			return
		}
		js = true
		tool, _, _ := strings.Cut(stem, ".")
		entry = strings.Contains(stem, ".config") || (toolConfigs[tool] && tool != stem) || toolConfigs[stem] ||
			stem == "main" || strings.HasPrefix(stem, "_layout") || strings.HasPrefix(stem, "+") ||
			strings.HasSuffix(stem, ".stories") || strings.HasSuffix(stem, ".worker") || stem == "app.plugin" ||
			stem == "middleware" || stem == "instrumentation"
		if entryStems[stem] {
			dir := path.Dir(file)
			for _, project := range projects {
				root := project.Dir
				for _, inner := range []string{"", "src", "app"} {
					want := joinDir(root, inner)
					if dir == want || (want == "" && dir == ".") {
						entry = true
					}
				}
			}
		}
		for _, dir := range s.routed {
			for _, folder := range []string{"app", "pages", "src/app", "src/pages"} {
				if strings.HasPrefix(file, joinDir(dir, folder)+"/") {
					entry = true
				}
			}
		}
	case ".py":
		// main.py is what `python main.py`, Cloud Functions and App Engine start.
		entry = base == "__main__.py" || base == "main.py" || base == "manage.py" || base == "wsgi.py" || base == "asgi.py" || base == "setup.py" ||
			base == "conftest.py" || pythonMain.Match(s.read(file)) || pythonArgv.Match(s.read(file))
	case ".rs":
		entry = base == "main.rs" || base == "build.rs" || slices.Contains(parts, "bin") ||
			slices.Contains(parts, "examples") || slices.Contains(parts, "benches")
	case ".swift":
		entry = base == "main.swift" || base == "Package.swift"
	default:
		return
	}
	// A file that starts with `#!` is run as a program.
	entry = entry || s.shebang(file)
	for _, part := range parts[:len(parts)-1] {
		// A hidden folder (`.storybook`, `.github`) holds what a tool loads by itself.
		if toolFolders[part] && ext != ".rs" || strings.HasPrefix(part, ".") && len(part) > 1 {
			entry = true
		}
	}
	if entry {
		s.entryFiles = append(s.entryFiles, file)
	} else if js && !strings.Contains(stem, ".test") && !strings.Contains(stem, ".spec") {
		s.guardable = append(s.guardable, file)
	}
}

func joinDir(dir, inner string) string {
	switch {
	case dir == "" || dir == ".":
		return inner
	case inner == "":
		return dir
	}
	return dir + "/" + inner
}

var (
	gradlePublishes = regexp.MustCompile(`maven-publish|java-library|java-gradle-plugin|\bpublishing\s*\{`)
	cargoBin        = regexp.MustCompile(`(?m)^\[\[bin\]\]`)
	csprojPacked    = regexp.MustCompile(`<PackageId>|<IsPackable>\s*true|<GeneratePackageOnBuild>\s*true`)
	csprojProgram   = regexp.MustCompile(`<OutputType>\s*(?:Exe|WinExe)\s*<|<IsTestProject>\s*true|<IsPackable>\s*false`)
)

// libraries tells the projects that read as libraries by their build files.
func (s *scanner) libraries(projects []model.ProjectSummary) {
	for _, project := range projects {
		config := project.Config
		library := false
		switch {
		case strings.HasSuffix(config, ".podspec"):
			library = true
		case path.Base(config) == "Package.swift":
			library = strings.Contains(string(s.read(config)), ".library(")
		case strings.HasSuffix(config, ".gradle") || strings.HasSuffix(config, ".gradle.kts"):
			library = gradlePublishes.Match(s.read(config))
		case strings.HasSuffix(config, ".csproj"):
			// A project packed for NuGet hands its public types to its users; a program or a test project is no library.
			text := s.read(config)
			library = csprojPacked.Match(text) && !csprojProgram.Match(text)
		case path.Base(config) == "Cargo.toml":
			dir := joinDir(path.Dir(config), "")
			if dir == "." {
				dir = ""
			}
			lib := s.have[joinDir(dir, "src/lib.rs")]
			bin := s.have[joinDir(dir, "src/main.rs")] || cargoBin.Match(s.read(config))
			library = lib && !bin
		}
		if library {
			s.libraryConfigs = append(s.libraryConfigs, config)
		}
	}
}

var (
	// unityAsset are the serialized files of a Unity project: what they attach and call is code used by the engine.
	unityAsset = map[string]bool{
		".unity": true, ".prefab": true, ".asset": true, ".controller": true, ".overrideController": true, ".anim": true,
		".playable": true, ".mat": true, ".preset": true, ".mixer": true, ".signal": true, ".lighting": true,
	}
	// unityScript is a serialized reference to a script: `m_Script: {fileID: 11500000, guid: 0123…, type: 3}`.
	unityScript = regexp.MustCompile(`m_Script:\s*\{[^}]*guid:\s*([0-9a-f]{32})`)
	// unityCall is a member a UnityEvent or an animation event calls by name, and the type a UnityEvent names.
	unityCall    = regexp.MustCompile(`(?m)^[\s-]*(?:m_MethodName|functionName):\s*([A-Za-z_]\w*)\s*$`)
	unityType    = regexp.MustCompile(`(?m)^[\s-]*m_TargetAssemblyTypeName:\s*([\w.+]+)`)
	metaGUID     = regexp.MustCompile(`(?m)^guid:\s*([0-9a-f]{32})`)
	unityCommand = map[string]bool{
		".md": true, ".yml": true, ".yaml": true, ".json": true, ".ps1": true, ".cmd": true, ".bat": true, ".js": true,
		".mjs": true, ".cjs": true, ".ts": true, ".mts": true, ".py": true, ".cs": true,
	}
	// typeMethod is a method as a script, a config or a doc names it to what starts it: whole (`Tools.Build.Run`), by
	// the start of a name it builds (`Build.Run${suffix}`), or by its type alone, before a variable that holds the
	// method (`Tools.Build.$method`, `'Tools.Build.' + method`).
	typeMethod = regexp.MustCompile("\\b((?:[A-Z]\\w*\\.)+)(?:([A-Z]\\w*)([${%]?)|[${%]|['\"`]\\s*\\+)")
	// runByHand is a method in the command a comment of the C# code gives to run it.
	runByHand = regexp.MustCompile(`-executeMethod\s+(?:[A-Z]\w*\.)*([A-Z]\w*\.[A-Z]\w*)`)
	// fullName is in every text that holds a `Namespace.Type.Method`: a quicker test than typeMethod.
	fullName    = regexp.MustCompile(`\.[A-Z]\w*\.[A-Z]`)
	capitalized = regexp.MustCompile(`\b[A-Z]\w*`)
)

// unityAsset keeps the scripts a serialized Unity file attaches, by their GUIDs, and the members its events call.
func (s *scanner) unityAsset(file string) {
	data := s.read(file)
	if s.scripts == nil {
		s.scripts = map[string]bool{}
	}
	for _, match := range unityScript.FindAllSubmatch(data, -1) {
		s.scripts[string(match[1])] = true
	}
	for _, match := range unityCall.FindAllSubmatch(data, -1) {
		s.members = append(s.members, string(match[1]))
	}
	for _, match := range unityType.FindAllSubmatch(data, -1) {
		s.name(strings.ReplaceAll(string(match[1]), "+", "."))
	}
}

// unityAssets names the scripts the serialized files attach: a script's class is named after its file, and its
// GUID is in the .meta file beside it.
func (s *scanner) unityAssets() {
	if len(s.scripts) == 0 {
		return
	}
	for _, file := range s.files {
		if !strings.HasSuffix(file, ".cs.meta") {
			continue
		}
		if match := metaGUID.FindSubmatch(s.read(file)); match != nil && s.scripts[string(match[1])] {
			s.names = append(s.names, strings.TrimSuffix(path.Base(file), ".cs.meta"))
		}
	}
}

// executeMethods keeps the methods a build may start through Unity's `-executeMethod`, each with its type: every
// `Type.Method` of a file that uses it, and every `Namespace.Type.Method` of another one, which may be the config of a
// tool that does. C# code names methods for other reasons too: there it is the command alone.
func (s *scanner) executeMethods(file string) {
	data := s.read(file)
	if path.Ext(file) == ".cs" {
		for _, match := range runByHand.FindAllSubmatch(data, -1) {
			s.members = append(s.members, string(match[1]))
		}
		return
	}
	runs := bytes.Contains(data, []byte("-executeMethod"))
	if !runs && !fullName.Match(data) {
		return
	}
	for _, match := range typeMethod.FindAllSubmatch(data, -1) {
		qualifier := strings.Split(strings.TrimSuffix(string(match[1]), "."), ".")
		if !runs && len(qualifier) < 2 {
			continue
		}
		name, method := qualifier[len(qualifier)-1]+".", string(match[2])
		switch {
		case method != "" && len(match[3]) > 0:
			s.members = append(s.members, name+method+"*")
		case method != "":
			s.members = append(s.members, name+method)
		case runs:
			// The variable holds a name the file writes somewhere.
			for _, word := range capitalized.FindAll(data, -1) {
				s.members = append(s.members, name+string(word))
			}
		}
	}
}
