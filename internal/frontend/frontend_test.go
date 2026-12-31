package frontend

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

func TestProjectsAreMarkerFoldersThatOwnSources(t *testing.T) {
	files := []string{
		"settings.gradle.kts",
		"app/build.gradle.kts", "app/src/main/kotlin/demo/App.kt", "app/src/main/java/demo/Old.java",
		"lib/build.gradle", "lib/src/main/kotlin/demo/Lib.kt", "lib/build/generated/Gen.kt",
		"docs/build.gradle.kts", "docs/readme.md",
		"buildSrc/build.gradle.kts", "buildSrc/src/main/kotlin/Plugin.kt",
		"scripts/Tool.kt",
		"tested/build.gradle.kts", "tested/src/test/kotlin/T.kt", "tested/src/androidTest/kotlin/U.kt", "tested/src/integrationTest/kotlin/V.kt",
		"vendor/build.gradle.kts", "vendor/src/Vendored.kt",
	}
	excluded := func(file string) bool { return strings.HasPrefix(file, "vendor/") }
	got := Projects(Kotlin, files, excluded)
	want := []Project{
		{Dir: "", Config: "settings.gradle.kts", Files: []string{"scripts/Tool.kt"}},
		{Dir: "app", Config: "app/build.gradle.kts", Files: []string{"app/src/main/kotlin/demo/App.kt"}},
		{Dir: "lib", Config: "lib/build.gradle", Files: []string{"lib/src/main/kotlin/demo/Lib.kt"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestSwiftProjectsComeFromPackagesXcodeProjectsAndPodspecs(t *testing.T) {
	files := []string{
		"Package.swift", "Sources/Core/Core.swift", "Tests/CoreTests/CoreTests.swift",
		"apps/demo/Demo.xcodeproj/project.pbxproj", "apps/demo/Demo/App.swift", "apps/demo/DemoTests/AppTests.swift",
		"apps/demo/DemoUITests/Launch.swift", "apps/demo/build/Generated.swift",
		"pods/kit/Kit.podspec", "pods/kit/ios/Kit.swift", "pods/kit/ios/KitTest.swift",
		"pods/kit/.build/checkouts/Dep/Dep.swift",
		"tools/lint/Package.swift",
		"Pods/Vendored/Vendored.podspec", "Pods/Vendored/Vendored.swift",
	}
	got := Projects(Swift, files, func(string) bool { return false })
	want := []Project{
		{Dir: "", Config: "Package.swift", Files: []string{"Sources/Core/Core.swift"}, Tests: []string{"Tests/CoreTests/CoreTests.swift"}},
		{Dir: "apps/demo", Config: "apps/demo/Demo.xcodeproj/project.pbxproj", Files: []string{"apps/demo/Demo/App.swift"},
			Tests: []string{"apps/demo/DemoTests/AppTests.swift", "apps/demo/DemoUITests/Launch.swift"}},
		{Dir: "pods/kit", Config: "pods/kit/Kit.podspec", Files: []string{"pods/kit/ios/Kit.swift"}, Tests: []string{"pods/kit/ios/KitTest.swift"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestRustProjectsAreCargoPackagesWithTestsBenchesExamplesAndBuildScriptsAsTests(t *testing.T) {
	files := []string{
		"Cargo.toml", "src/main.rs", "build.rs", "tests/api.rs", "benches/speed.rs", "examples/demo.rs",
		"crates/core/Cargo.toml", "crates/core/src/lib.rs", "crates/core/src/model/mod.rs",
		"crates/core/src/tests/mod.rs", "crates/core/tests/flow.rs", "crates/core/target/debug/build/out.rs", "fuzz/Cargo.toml", "fuzz/fuzz_targets/parse.rs",
		"docs/Cargo.toml", "docs/readme.md",
	}
	got := Projects(Rust, files, func(string) bool { return false })
	want := []Project{
		{Dir: "", Config: "Cargo.toml", Files: []string{"src/main.rs"},
			Tests: []string{"build.rs", "tests/api.rs", "benches/speed.rs", "examples/demo.rs"}},
		{Dir: "crates/core", Config: "crates/core/Cargo.toml", Files: []string{"crates/core/src/lib.rs", "crates/core/src/model/mod.rs", "crates/core/src/tests/mod.rs"},
			Tests: []string{"crates/core/tests/flow.rs"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestAMissingRustFrontendNamesTheMetaPackage(t *testing.T) {
	t.Setenv(Rust.Env, "")
	t.Setenv("PATH", "")
	m := &model.Model{Diagnostics: []string{}}
	files := []string{"Cargo.toml", "src/lib.rs", "src/gen.rs", "tests/api.rs"}
	generated := func(file string) string {
		if file == "src/gen.rs" {
			return "config"
		}
		return ""
	}
	extended := Extend(m, Options{Root: t.TempDir(), Files: files, Generated: generated})
	notes, unread := extended.Notes, extended.Unread
	if len(notes) != 1 || !strings.Contains(notes[0], "rust: skipped 1 Cargo package: install @veksa/shallowlint-rust or set SHALLOWLINT_RUST") {
		t.Errorf("notes: %q", notes)
	}
	// The sources of a skipped project: not its tests, not generated files.
	if !reflect.DeepEqual(unread, []string{"src/lib.rs"}) {
		t.Errorf("unread: %q", unread)
	}
}

func TestAMissingSwiftFrontendNamesThePackageToInstall(t *testing.T) {
	t.Setenv(Swift.Env, "")
	t.Setenv("PATH", "")
	m := &model.Model{Diagnostics: []string{}}
	notes := Extend(m, Options{Root: t.TempDir(), Files: []string{"Package.swift", "Sources/A/A.swift"}}).Notes
	if len(notes) != 1 || !strings.Contains(notes[0], "swift: skipped 1 Swift project: install @veksa/shallowlint-swift (needs macOS) or set SHALLOWLINT_SWIFT") {
		t.Errorf("notes: %q", notes)
	}
}

func TestTheSwiftBinaryIsFoundBesideItsMetaPackage(t *testing.T) {
	t.Setenv(Swift.Env, "")
	t.Setenv("PATH", "")
	// pnpm's layout: the meta package is a link into its store folder, where its platform package lies beside it.
	root := t.TempDir()
	store := filepath.Join(root, "node_modules", ".pnpm", "meta", "node_modules")
	binary := filepath.Join(store, filepath.FromSlash(packageName(Swift)), "bin", "shallowlint-swift")
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(store, "@veksa", "shallowlint-swift"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "@veksa"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(store, "@veksa", "shallowlint-swift"), filepath.Join(root, "node_modules", "@veksa", "shallowlint-swift")); err != nil {
		t.Fatal(err)
	}
	located, _ := Locate(Swift, root, "1.0.0")
	got, _ := filepath.EvalSymlinks(located)
	want, _ := filepath.EvalSymlinks(binary)
	if got != want {
		t.Errorf("located %q, want %q", got, want)
	}
}

// installRust puts the package of the Rust frontend into a node_modules folder.
func installRust(t *testing.T, modules, version string) (artifact string) {
	t.Helper()
	home := filepath.Join(modules, filepath.FromSlash(packageName(Rust)))
	artifact = filepath.Join(home, "bin", "shallowlint-rust")
	if runtime.GOOS == "windows" {
		artifact += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(artifact), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{filepath.Join(home, "package.json"): `{"version": "` + version + `"}`, artifact: ""} {
		if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return artifact
}

func TestAFrontendOfAnotherVersionIsRefused(t *testing.T) {
	t.Setenv(Rust.Env, "")
	root := t.TempDir()
	installRust(t, filepath.Join(root, "node_modules"), "1.1.0")
	m := &model.Model{Diagnostics: []string{}}
	extended := Extend(m, Options{Root: root, Version: "1.2.0", Files: []string{"Cargo.toml", "src/lib.rs"}})
	want := "rust: could not read 1 Cargo package: " + packageName(Rust) + " 1.1.0 is installed, this is shallowlint 1.2.0: install the same version of both"
	if !reflect.DeepEqual(extended.Failures, []string{want}) || len(extended.Notes) > 0 || !reflect.DeepEqual(extended.Unread, []string{"src/lib.rs"}) {
		t.Errorf("failures %q, notes %q, unread %q", extended.Failures, extended.Notes, extended.Unread)
	}
}

func TestOfSeveralFrontendsTheOneOfTheSameVersionIsTaken(t *testing.T) {
	t.Setenv(Rust.Env, "")
	above := t.TempDir()
	root := filepath.Join(above, "app")
	installRust(t, filepath.Join(root, "node_modules"), "1.1.0")
	want := installRust(t, filepath.Join(above, "node_modules"), "1.2.0")
	if got, other := Locate(Rust, root, "1.2.0"); got != want || other != "" {
		t.Errorf("located %q, other %q, want %q", got, other, want)
	}
}

func TestAMissingFrontendIsOneNote(t *testing.T) {
	t.Setenv(Kotlin.Env, "")
	root := t.TempDir()
	m := &model.Model{Diagnostics: []string{}}
	notes := Extend(m, Options{Root: root, Files: []string{"build.gradle.kts", "src/main/kotlin/A.kt"}}).Notes
	if len(notes) != 1 || !strings.Contains(notes[0], "kotlin: skipped 1 Gradle project: install @veksa/shallowlint-kotlin") {
		t.Errorf("notes: %q", notes)
	}
	if !reflect.DeepEqual(m.Diagnostics, notes) {
		t.Errorf("diagnostics: %q", m.Diagnostics)
	}
}

func TestOutputsOfAnotherProtocolAreRefused(t *testing.T) {
	if _, err := Decode(Kotlin, strings.NewReader(`{"protocol":2}`)); err == nil || !strings.Contains(err.Error(), "protocol 2") {
		t.Errorf("err: %v", err)
	}
}

func TestAFileModuleTakenByAnotherLanguageKeepsItsExtension(t *testing.T) {
	parent := "src"
	m := &model.Model{Modules: []model.Module{
		{ID: "src", Files: []string{}, Project: "tsconfig.json"},
		{ID: "src/Show", Parent: &parent, Files: []string{"src/Show.ts"}, Project: "tsconfig.json"},
	}}
	output, err := Decode(Kotlin, strings.NewReader(`{"protocol":1,"projects":[{"config":"build.gradle.kts","dir":"","files":1}],
		"modules":[{"id":"src","parent":null,"files":[],"project":"build.gradle.kts"},
		{"id":"src/Show","parent":"src","files":["src/Show.kt"],"project":"build.gradle.kts"}],
		"items":[{"key":"src/Show.kt:4","name":"show","kind":"function","module":"src/Show","file":"src/Show.kt"}],
		"references":[],"imports":[{"from":"src/Show","to":"package:demo.io","kind":"value"}],"diagnostics":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	Merge(Kotlin, m, output)
	var ids []string
	for _, module := range m.Modules {
		ids = append(ids, module.ID)
	}
	if !reflect.DeepEqual(ids, []string{"src", "src/Show", "src/Show.kt"}) {
		t.Errorf("modules: %q", ids)
	}
	if m.Items[0].Module != "src/Show.kt" || m.Imports[0].From != "src/Show.kt" || m.Imports[0].To != "package:demo.io" {
		t.Errorf("item %q, import %+v", m.Items[0].Module, m.Imports[0])
	}
	if m.Projects[0].Language != "kotlin" {
		t.Errorf("project: %+v", m.Projects[0])
	}
}

func TestTheCacheKeyFollowsTheInputs(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	write("frontend.jar", "v1")
	write("build.gradle.kts", "")
	write("src/A.kt", "class A")
	write("notes.md", "a")
	files := []string{"build.gradle.kts", "notes.md", "src/A.kt"}
	projects := Projects(Kotlin, files, func(string) bool { return false })
	key := func() string {
		k, err := cacheKey(Kotlin, filepath.Join(root, "frontend.jar"), root, projects, "", files)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	first := key()
	write("notes.md", "b")
	if key() != first {
		t.Error("a file that is not an input changed the key")
	}
	write("src/A.kt", "class A(val x: Int)")
	second := key()
	if second == first {
		t.Error("a source change kept the key")
	}
	write("frontend.jar", "v2")
	if key() == second {
		t.Error("a new frontend kept the key")
	}
	cache := filepath.Join(root, "cache", "kotlin.model.json")
	out := newCacheWriter(cache, second)
	out.Write([]byte(`{"protocol":1,"frontend":"demo"}`))
	out.close(true)
	if readCache(Kotlin, cache, second) == nil || readCache(Kotlin, cache, first) != nil {
		t.Error("the cache did not answer by key")
	}
}

// fakeFrontend is a Rust frontend made of a shell script, and the repository it reads.
func fakeFrontend(t *testing.T, script string) Options {
	if runtime.GOOS == "windows" {
		t.Skip("the fake frontend is a shell script")
	}
	root := t.TempDir()
	binary := filepath.Join(t.TempDir(), "frontend")
	files := map[string]string{
		filepath.Join(root, "Cargo.toml"): "[package]", filepath.Join(root, "lib.rs"): "fn a() {}", binary: "#!/bin/sh\n" + script,
	}
	for file, text := range files {
		if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(Rust.Env, binary)
	return Options{Root: root, Files: []string{"Cargo.toml", "lib.rs"}, CacheDir: filepath.Join(root, "cache")}
}

const fakeModel = `{"protocol":1,"projects":[{"config":"Cargo.toml","dir":"","files":1}],
"modules":[{"id":"lib","parent":null,"files":["lib.rs"],"project":"Cargo.toml"}],"items":[],
"references":[{"target":"lib.rs:3","from":null,"module":"lib","file":"lib.rs","line":1,"column":4,"access":"call","platforms":[null]},
{"target":"lib.rs:3","from":"lib.rs:3","module":"lib","file":"lib.rs","line":1,"column":9,"access":"read"}],"imports":[],"unresolvedNames":["lib.rs: b"]}`

func TestAnInstalledFrontendThatFailsIsAFailureNotASkip(t *testing.T) {
	options := fakeFrontend(t, "printf '{\"protocol\":1,\"modules\":['; echo broken >&2; exit 3\n")
	extended := Extend(&model.Model{Diagnostics: []string{}}, options)
	if len(extended.Notes) != 0 || len(extended.Failures) != 1 || !strings.Contains(extended.Failures[0], "rust: could not read 1 Cargo package: the frontend failed (exit status 3): broken") {
		t.Errorf("notes %q, failures %q", extended.Notes, extended.Failures)
	}
	// What it printed before it failed is not kept as its last output.
	if left, _ := os.ReadDir(options.CacheDir); len(left) != 0 {
		t.Errorf("left in the cache: %v", left)
	}
}

func TestAFrontendsOutputComesBackFromTheCacheTheSame(t *testing.T) {
	options := fakeFrontend(t, "cat <<'END'\n"+fakeModel+"\nEND\n")
	first, again := &model.Model{Diagnostics: []string{}}, &model.Model{Diagnostics: []string{}}
	if extended := Extend(first, options); !extended.Fresh || len(extended.Failures) != 0 {
		t.Fatalf("first run: %+v", extended)
	}
	if extended := Extend(again, options); extended.Fresh || len(extended.Failures) != 0 {
		t.Fatalf("second run: %+v", extended)
	}
	if len(first.References) != 2 || len(first.UnresolvedNames) != 1 || !reflect.DeepEqual(first, again) {
		t.Errorf("first %+v\nagain %+v", first, again)
	}
}
