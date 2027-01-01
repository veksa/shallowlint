package entries

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

func TestEntryFilesByNameAndFolder(t *testing.T) {
	files := []string{
		"web/src/proxy.ts", "web/src/lib/proxy.ts", "web/.storybook/preview.ts", ".tools/release.ts",
		"web/src/lib/format.ts", "web/scripts/seed.ts",
	}
	got := Scan(t.TempDir(), files, []model.ProjectSummary{{Dir: "web"}}).Files
	want := []string{".tools/release.ts", "web/.storybook/preview.ts", "web/scripts/seed.ts", "web/src/proxy.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestFilesAScriptRunsAreEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("server/stand-init.sh", "#!/bin/sh\nyarn tsx src/db/seed.ts --env=local\n")
	write("Dockerfile", "CMD [\"node\", \"server/dist/main.js\"]\nRUN node server/tools/warm.js\n")
	files := []string{"server/stand-init.sh", "Dockerfile", "server/src/db/seed.ts", "server/tools/warm.js", "server/src/db/rows.ts"}
	got := Scan(root, files, nil).Files
	want := []string{"server/src/db/seed.ts", "server/tools/warm.js"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestFilesAToolConfigNamesAreEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "metro.config.js"),
		[]byte("const aliases = {'node:zlib': 'src/browser/no-zlib.ts', sink: `./src/no-sink.ts`};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A tsconfig path and a config of the code itself name files the build already resolves.
	if err := os.WriteFile(filepath.Join(root, "tsconfig.json"),
		[]byte(`{"compilerOptions": {"paths": {"@demo/feed": ["./src/feed/index.ts"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src", "billing"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "billing", "billing.config.ts"),
		[]byte("// the lookups are `src/rows.ts`'s own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := []string{"metro.config.js", "tsconfig.json", "src/browser/no-zlib.ts", "src/no-sink.ts", "src/feed/index.ts",
		"src/billing/billing.config.ts", "src/rows.ts"}
	got := Scan(root, files, nil).Files
	want := []string{"metro.config.js", "src/billing/billing.config.ts", "src/browser/no-zlib.ts", "src/no-sink.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestPythonFilesThatReadTheCommandLineAtModuleLevelAreEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("fix.py", "import sys\n\npath = sys.argv[1]\nprint(path)\n")
	write("bake.py", "import argparse\nparser = argparse.ArgumentParser()\nargs = parser.parse_args()\n")
	write("lib.py", "import sys\n\ndef run():\n    return sys.argv[1:]\n\n# sys.argv is read by run\n")
	got := Scan(root, []string{"bake.py", "fix.py", "lib.py"}, nil).Files
	want := []string{"bake.py", "fix.py"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestAPythonMainFileIsAnEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "function"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"function/main.py", "function/handlers.py"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("def handle(request):\n    return 'ok'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := Scan(root, []string{"function/handlers.py", "function/main.py"}, nil).Files
	if want := []string{"function/main.py"}; !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestScriptsWithAMainGuardAreEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("seed.js", "const run = () => 1;\nif (require.main === module) {\n  run();\n}\n")
	write("warm.ts", "if (import.meta.main) await warm();\n")
	write("rows.ts", "export const rows = (main: unknown) => main;\n")
	got := Scan(root, []string{"rows.ts", "seed.js", "warm.ts"}, nil).Files
	want := []string{"seed.js", "warm.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestClassesJavaCodeAndJVMResourcesNameAreEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("app/src/main/java/demo/Wiring.java", "class Wiring {\n  Registrar registrar() { return new Registrar(Registry.of(1)); }\n  Class<?> c = Plugin.class;\n}\n")
	write("app/src/main/resources/lib.properties", "lib.serializer=com.demo.json.LegacySerializer\n")
	write("app/src/main/resources/application.yaml", "logging:\n  customizer: com.demo.logging.Customizer\n  level: INFO\n")
	files := []string{"app/src/main/java/demo/Wiring.java", "app/src/main/resources/lib.properties", "app/src/main/resources/application.yaml"}
	got := Scan(root, files, nil).Names
	want := []string{"Customizer", "LegacySerializer", "Plugin", "Registrar", "Registry"}
	if !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

func TestClassesAnAndroidManifestAndResourcesNameAreEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("app/src/main/AndroidManifest.xml", `<manifest xmlns:android="http://schemas.android.com/apk/res/android">
  <application android:name=".DemoApplication">
    <activity
        android:name="com.demo.MainActivity"
        android:exported="true" />
    <meta-data android:name="com.demo.startup.Logging" android:value="androidx.startup" />
    <meta-data android:name="dev.ring.art" android:value="com.demo.art.RingArt" />
    <meta-data android:value=".DeepArt" android:name="dev.ring.depth" />
    <meta-data android:name="dev.ring.version" android:value="2.1.Final" />
    <meta-data android:name="dev.ring.title" android:value="@string/Title" />
  </application>
</manifest>
`)
	write("app/src/main/res/layout/screen.xml", "<LinearLayout>\n  <com.demo.ui.RingView android:id=\"@+id/ring\" />\n</LinearLayout>\n")
	write("app/src/main/res/drawable/ring.xml", "<!-- com.demo.ui.Drawn -->\n<vector />\n")
	files := []string{"app/src/main/AndroidManifest.xml", "app/src/main/res/layout/screen.xml", "app/src/main/res/drawable/ring.xml"}
	got := Scan(root, files, nil).Names
	want := []string{"DeepArt", "DemoApplication", "Logging", "MainActivity", "RingArt", "RingView"}
	if !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

func TestFilesALoaderLoadsByAPatternAreLoaded(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cli/package.json", `{"scripts": {"cli": "tsx src/cli/main.ts", "eval": "tsx src/evals/run.ts"}}`)
	// A suffix with a kind, at any depth under the loader's folder.
	write("cli/src/evals/run.ts", "for (const f of files) if (f.endsWith('.eval.ts')) await import(f);\n")
	// A glob with a folder, read from the package's folder too.
	write("cli/src/cli/main.ts", "const found = glob.sync('src/commands/*.ts');\nfor (const f of found) require(path.resolve(f));\n")
	// A bare extension names no kind of file; a literal import loads one file the model already sees.
	write("cli/src/tasks/run.ts", "for (const f of files) if (f.endsWith('.ts')) await import(f);\nawait import('./setup.eval.ts');\n")
	// A test that loads files keeps them out.
	write("cli/src/check.test.ts", "for (const f of files) if (f.endsWith('.task.ts')) await import(f);\n")
	files := []string{
		"cli/package.json", "cli/src/evals/run.ts", "cli/src/evals/suites/tone.eval.ts", "cli/src/score.eval.ts",
		"cli/src/cli/main.ts", "cli/src/commands/build.ts", "cli/src/commands/sub/deep.ts", "cli/src/tasks/run.ts",
		"cli/src/tasks/one.ts", "cli/src/tasks/setup.eval.ts", "cli/src/check.test.ts", "cli/src/tasks/two.task.ts",
	}
	got := Scan(root, files, nil).Loaded
	want := []string{"cli/src/commands/build.ts", "cli/src/evals/suites/tone.eval.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("loaded = %v, want %v", got, want)
	}
}

func writeAll(t *testing.T, files map[string]string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	var names []string
	for name, text := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return root, names
}

func TestUnityScenesNameTheScriptsAndHandlersTheyUse(t *testing.T) {
	root, files := writeAll(t, map[string]string{
		"game/Assets/Code/Spinner.cs.meta": "fileFormatVersion: 2\nguid: 0123456789abcdef0123456789abcdef\n",
		"game/Assets/Code/Spinner.cs":      "class Spinner {}",
		"game/Assets/Code/Unused.cs.meta":  "fileFormatVersion: 2\nguid: fedcba9876543210fedcba9876543210\n",
		"game/Assets/Code/Unused.cs":       "class Unused {}",
		"game/Assets/Main.unity": "MonoBehaviour:\n  m_Script: {fileID: 11500000, guid: 0123456789abcdef0123456789abcdef, type: 3}\n" +
			"      - m_TargetAssemblyTypeName: Demo.Panel+Button, Code\n        m_MethodName: OnPressed\n",
		"game/Assets/Walk.anim": "  m_Events:\n  - functionName: Step\n",
	})
	entries := Scan(root, files, nil)
	if want := []string{"Button", "Spinner"}; !slices.Equal(entries.Names, want) {
		t.Errorf("names = %v, want %v", entries.Names, want)
	}
	if want := []string{"OnPressed", "Step"}; !slices.Equal(entries.Members, want) {
		t.Errorf("members = %v, want %v", entries.Members, want)
	}
}

func TestUnityExecuteMethodNamesTheClassAndMethod(t *testing.T) {
	root, files := writeAll(t, map[string]string{
		"game/ProjectSettings/ProjectVersion.txt": "m_EditorVersion: 6000.0.0f1\n",
		"build.sh":        "unity -batchmode -executeMethod Demo.Tools.Building.Run\n",
		"tools/export.sh": "export_project() { unity -executeMethod \"Demo.Tools.$1\"; }\nexport_project Building.Export\n",
		"tools/store.mjs": "run(['-executeMethod', `Demo.Tools.Store.Export${suffix}`]);\n",
		"docs/notes.md":   "Run `Building.Other` by hand.\n",
	})
	entries := Scan(root, files, nil)
	if len(entries.Names) != 0 {
		t.Errorf("names = %v, want none: a method is kept with its class", entries.Names)
	}
	// `Demo.Tools.$1` adds pairs that name nothing: harmless.
	if want := []string{"Building.Export", "Building.Run", "Store.Export*", "Tools.Building", "Tools.Demo", "Tools.Export", "Tools.Tools"}; !slices.Equal(entries.Members, want) {
		t.Errorf("members = %v, want %v", entries.Members, want)
	}
}

// A config names the methods to the tool that runs `-executeMethod`, and a script may hold the method in a variable.
func TestFullNamesOfUnityMethodsAreKeptWhereverABuildWritesThem(t *testing.T) {
	texts := map[string]string{
		"game/ProjectSettings/ProjectVersion.txt": "m_EditorVersion: 6000.0.0f1\n",
		"release.config.mjs":                      "export default {methods: {android: 'Demo.Tools.Shipping.Android'}};\n",
		"stand.py":                                "# Demo.Tools.Shipping.Stand makes the build this script starts.\n",
		"mac.sh":                                  "[ \"$1\" = build ] && method=Mac || method=Remake\nunity -executeMethod Demo.Tools.Shipping.$method\n",
		"notes.md":                                "`Shipping.Nobody` is of no use; `Json.Parse` and `Demo.Tools` neither.\n",
		"web/src/keys.ts":                         "export const text = (key: string) => `Demo.Tools.Text.${key}`; // Nobody\n",
		// C# code is full of such names: only the command a comment gives to run by hand counts.
		"game/Assets/Editor/Album.cs": "/// <c>unity -executeMethod Demo.Tools.Album.Shoot -into out</c>, not Demo.Tools.Album.Nobody\n",
	}
	root, files := writeAll(t, texts)
	want := []string{"Album.Shoot", "Shipping.Android", "Shipping.Demo", "Shipping.Mac", "Shipping.Remake", "Shipping.Shipping", "Shipping.Stand", "Shipping.Tools"}
	if got := Scan(root, files, nil).Members; !slices.Equal(got, want) {
		t.Errorf("members = %v, want %v", got, want)
	}
	delete(texts, "game/ProjectSettings/ProjectVersion.txt")
	root, files = writeAll(t, texts)
	if got := Scan(root, files, nil).Members; len(got) != 0 {
		t.Errorf("members with no Unity project = %v, want none", got)
	}
}

func TestAPlistNamesTheClassesOfItsModuleUnderAnyKey(t *testing.T) {
	root, files := writeAll(t, map[string]string{
		"App/Info.plist": `<dict>
	<key>UISceneDelegateClassName</key>
	<string>SceneDelegate</string>
	<key>SomeLibraryDelegateClass</key>
	<string>$(PRODUCT_MODULE_NAME).Relay</string>
	<key>OtherLibrary</key>
	<array><string>${PRODUCT_MODULE_NAME}.Beacon</string></array>
	<key>CFBundleDisplayName</key>
	<string>Greeter</string>
	<key>SomeLibraryGroup</key>
	<string>$(PRODUCT_BUNDLE_IDENTIFIER).Group</string>
</dict>
`,
	})
	if got, want := Scan(root, files, nil).Names, []string{"Beacon", "Relay", "SceneDelegate"}; !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

func TestPackedCSharpProjectsAndUnconsumedUnityPackagesAreLibraries(t *testing.T) {
	root, files := writeAll(t, map[string]string{
		"lib/Lib.csproj":                            "<Project><PropertyGroup><PackageId>Demo.Lib</PackageId></PropertyGroup></Project>",
		"app/App.csproj":                            "<Project><PropertyGroup><OutputType>Exe</OutputType><IsPackable>true</IsPackable></PropertyGroup></Project>",
		"tool/Tool.csproj":                          "<Project></Project>",
		"pkg/package.json":                          `{"name": "com.demo.kit", "unity": "6000.0"}`,
		"pkg/Runtime/Kit.cs":                        "class Kit {}",
		"pkg/Samples~/A.cs":                         "class A {}",
		"own/package.json":                          `{"name": "com.demo.own", "unity": "6000.0"}`,
		"own/Own.cs":                                "class Own {}",
		"game/Packages/manifest.json":               `{"dependencies": {"com.demo.own": "file:../../own"}}`,
		"game/Packages/com.demo.inner/package.json": `{"name": "com.demo.inner", "unity": "6000.0"}`,
		"game/Packages/com.demo.inner/Inner.cs":     "class Inner {}",
	})
	projects := []model.ProjectSummary{{Config: "lib/Lib.csproj"}, {Config: "app/App.csproj"}, {Config: "tool/Tool.csproj"}}
	entries := Scan(root, files, projects)
	if want := []string{"lib/Lib.csproj"}; !slices.Equal(entries.Libraries, want) {
		t.Errorf("libraries = %v, want %v", entries.Libraries, want)
	}
	if want := []string{"pkg/Runtime/Kit.cs"}; !slices.Equal(entries.Surface, want) {
		t.Errorf("surface = %v, want %v", entries.Surface, want)
	}
}
