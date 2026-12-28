package frontend

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

// excludedCases are a project of each language with a folder inside it that the config excludes, `vendored`.
var excludedCases = []struct {
	descriptor           Descriptor
	marker, own, foreign string
}{
	{Kotlin, "app/build.gradle.kts", "app/src/main/java/demo/App.kt", "app/src/main/java/vendored/audio/Mixer.kt"},
	{Swift, "app/Package.swift", "app/Sources/Demo/App.swift", "app/Sources/Demo/vendored/audio/Mixer.swift"},
	{Rust, "app/Cargo.toml", "app/src/lib.rs", "app/src/vendored/audio/mixer.rs"},
	{CSharp, "app/App.csproj", "app/Demo/App.cs", "app/Demo/vendored/audio/Mixer.cs"},
	{Go, "app/go.mod", "app/demo/app.go", "app/demo/vendored/audio/mixer.go"},
	{Python, "app/pyproject.toml", "app/demo/app.py", "app/demo/vendored/audio/mixer.py"},
}

func vendored(file string) bool { return strings.Contains(file, "/vendored/") }

// writeFiles writes the files under root, an executable one when its text is a script.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o666)
		if strings.HasPrefix(text, "#!") {
			mode = 0o755
		}
		if err := os.WriteFile(file, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
}

// walkedOutput is what a frontend that walks the project's folder itself prints: both files, whatever it was told.
func walkedOutput(marker, own, foreign string) *Output {
	id := func(file string) string { return strings.TrimSuffix(file, path.Ext(file)) }
	folder, inner, outer := path.Dir(own), path.Dir(foreign), path.Dir(path.Dir(foreign))
	output := &Output{
		Protocol: Protocol,
		Modules: []model.Module{
			{ID: folder, Files: []string{}, Project: marker},
			{ID: id(own), Parent: &folder, Files: []string{own}, Project: marker},
			{ID: outer, Parent: &folder, Files: []string{}, Project: marker},
			{ID: inner, Parent: &outer, Files: []string{}, Project: marker},
			{ID: id(foreign), Parent: &inner, Files: []string{foreign}, Project: marker},
		},
		Items: []model.Item{
			{Key: model.DeclKey(own + ":1"), Module: id(own), File: own},
			{Key: model.DeclKey(foreign + ":1"), Module: id(foreign), File: foreign},
		},
		References: []model.Reference{
			{Target: model.DeclKey(own + ":1"), Module: id(foreign), File: foreign},
			{Target: model.DeclKey(foreign + ":1"), Module: id(own), File: own},
		},
		Imports: []model.ImportEdge{
			{From: id(own), To: id(foreign), File: own},
			{From: id(foreign), To: id(own), File: foreign},
		},
		Diagnostics:     []string{},
		UnresolvedNames: []string{own + ": print", foreign + ": print"},
		Tests:           []string{foreign},
	}
	output.Projects = append(output.Projects, struct {
		Config string `json:"config"`
		Dir    string `json:"dir"`
		Files  int    `json:"files"`
	}{marker, path.Dir(marker), 2})
	return output
}

func TestAnExcludedFolderInsideAProjectIsLeftOutInEveryLanguage(t *testing.T) {
	for _, c := range excludedCases {
		t.Run(c.descriptor.Language, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{c.marker: "", c.own: "", c.foreign: ""}
			switch c.descriptor.Language {
			case "go":
				files[c.marker] = "module example.com/app\n\ngo 1.24\n"
				files[c.own] = "package demo\n\nimport \"example.com/app/demo/vendored/audio\"\n\nfunc Run() { audio.Mix() }\n"
				files[c.foreign] = "package audio\n\nfunc Mix() {}\n"
			case "python":
				files[c.own] = "from demo.vendored.audio.mixer import mix\n\n\ndef run():\n    mix()\n"
				files[c.foreign] = "def mix():\n    pass\n"
			default:
				if runtime.GOOS == "windows" {
					t.Skip("the stand-in frontend is a shell script")
				}
				printed, err := json.Marshal(walkedOutput(c.marker, c.own, c.foreign))
				if err != nil {
					t.Fatal(err)
				}
				// Stands for the frontend's binary, and for the java that runs a jar.
				files["tools/bin/java"] = "#!/bin/sh\ncat <<'END'\n" + string(printed) + "\nEND\n"
				t.Setenv("JAVA_HOME", filepath.Join(root, "tools"))
				t.Setenv(c.descriptor.Env, filepath.Join(root, "tools", "bin", "java"))
			}
			writeFiles(t, root, files)

			m := model.Empty("0.0.0", root, nil)
			notes, _, _ := Extend(m, Options{Root: root, Files: []string{c.marker, c.own, c.foreign}, Excluded: vendored})
			if len(notes) != 0 {
				t.Fatalf("notes: %q", notes)
			}
			var read []string
			for _, module := range m.Modules {
				read = append(read, module.Files...)
			}
			if !reflect.DeepEqual(read, []string{c.own}) {
				t.Errorf("files read: %q", read)
			}
			if len(m.Items) == 0 {
				t.Error("the project's own items are gone")
			}
			if len(m.Projects) != 1 || m.Projects[0].Files != 1 {
				t.Errorf("projects: %+v", m.Projects)
			}
			// Nothing else names the folder either: an item, a reference, an import, a module of the folder.
			if c.descriptor.Read == nil {
				data, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(data), "vendored") {
					t.Errorf("the excluded folder is in the model: %s", data)
				}
			}
		})
	}
}

func TestAFolderWithFilesOfItsOwnStaysWhenAnExcludedOneInsideItGoes(t *testing.T) {
	app, audio, vendor := "app", "app/audio", "app/audio/vendored"
	output := &Output{Modules: []model.Module{
		{ID: app, Files: []string{}},
		{ID: audio, Parent: &app, Files: []string{"app/audio/Player.kt"}},
		{ID: vendor, Parent: &audio, Files: []string{"app/audio/vendored/Mixer.kt"}},
	}}
	dropExcluded(output, vendored)
	var ids []string
	for _, module := range output.Modules {
		ids = append(ids, module.ID)
	}
	if !reflect.DeepEqual(ids, []string{app, audio}) {
		t.Errorf("modules: %q", ids)
	}
}

func TestAFolderStaysWhileAModuleInItDoesWhenExcludedModulesAreNested(t *testing.T) {
	app, vendor := "app", "app/vendored"
	output := &Output{Modules: []model.Module{
		{ID: app, Files: []string{}},
		{ID: "app/core", Parent: &app, Files: []string{"app/core/Player.kt"}},
		{ID: vendor, Parent: &app, Files: []string{"app/vendored/Mixer.kt"}},
		{ID: "app/vendored/audio", Parent: &vendor, Files: []string{"app/vendored/audio/Filter.kt"}},
	}}
	dropExcluded(output, vendored)
	var ids []string
	for _, module := range output.Modules {
		ids = append(ids, module.ID)
	}
	if !reflect.DeepEqual(ids, []string{app, "app/core"}) {
		t.Errorf("modules: %q", ids)
	}
}

func TestTheCacheKeyFollowsTheListAFrontendIsGiven(t *testing.T) {
	files := []string{"Package.swift", "Sources/App.swift", "Sources/vendored/Mixer.swift"}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"frontend": "v1", files[0]: "", files[1]: "", files[2]: ""})
	key := func(excluded func(string) bool) string {
		k, err := cacheKey(Swift, filepath.Join(root, "frontend"), root, Projects(Swift, files, excluded), "", files)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if key(vendored) == key(func(string) bool { return false }) {
		t.Error("excluding a folder kept the output read with it")
	}
}
