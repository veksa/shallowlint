package frontend

import (
	"os"
	"path/filepath"
	"reflect"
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
	notes, _, unread := Extend(m, Options{Root: t.TempDir(), Files: files, Generated: generated})
	if len(notes) != 1 || !strings.Contains(notes[0], "rust: skipped 1 Cargo package: install @veksa/shallowlint-rust or set SHALLOWLINT_RUST") {
		t.Errorf("notes: %q", notes)
	}
	// The copy scan reads the sources of a skipped project itself: not its tests, not generated files.
	if !reflect.DeepEqual(unread, []string{"src/lib.rs"}) {
		t.Errorf("unread: %q", unread)
	}
}

func TestAMissingSwiftFrontendNamesThePackageToInstall(t *testing.T) {
	t.Setenv(Swift.Env, "")
	t.Setenv("PATH", "")
	m := &model.Model{Diagnostics: []string{}}
	notes, _, _ := Extend(m, Options{Root: t.TempDir(), Files: []string{"Package.swift", "Sources/A/A.swift"}})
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
	got, _ := filepath.EvalSymlinks(Locate(Swift, root))
	want, _ := filepath.EvalSymlinks(binary)
	if got != want {
		t.Errorf("located %q, want %q", got, want)
	}
}

func TestAMissingFrontendIsOneNote(t *testing.T) {
	t.Setenv(Kotlin.Env, "")
	root := t.TempDir()
	m := &model.Model{Diagnostics: []string{}}
	notes, _, _ := Extend(m, Options{Root: root, Files: []string{"build.gradle.kts", "src/main/kotlin/A.kt"}})
	if len(notes) != 1 || !strings.Contains(notes[0], "kotlin: skipped 1 Gradle project: install @veksa/shallowlint-kotlin") {
		t.Errorf("notes: %q", notes)
	}
	if !reflect.DeepEqual(m.Diagnostics, notes) {
		t.Errorf("diagnostics: %q", m.Diagnostics)
	}
}

func TestOutputsOfAnotherProtocolAreRefused(t *testing.T) {
	if _, err := Decode(Kotlin, []byte(`{"protocol":2}`)); err == nil || !strings.Contains(err.Error(), "protocol 2") {
		t.Errorf("err: %v", err)
	}
}

func TestAFileModuleTakenByAnotherLanguageKeepsItsExtension(t *testing.T) {
	parent := "src"
	m := &model.Model{Modules: []model.Module{
		{ID: "src", Files: []string{}, Project: "tsconfig.json"},
		{ID: "src/Show", Parent: &parent, Files: []string{"src/Show.ts"}, Project: "tsconfig.json"},
	}}
	output, err := Decode(Kotlin, []byte(`{"protocol":1,"projects":[{"config":"build.gradle.kts","dir":"","files":1}],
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
	writeCache(cache, second, &Output{Protocol: Protocol, Frontend: "demo"})
	if readCache(Kotlin, cache, second) == nil || readCache(Kotlin, cache, first) != nil {
		t.Error("the cache did not answer by key")
	}
}
