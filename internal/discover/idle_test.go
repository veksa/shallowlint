package discover

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

func TestAPackageNothingUsesIsIdle(t *testing.T) {
	t.Parallel()
	// app depends on @acme/part, and each case adds what may use it.
	for name, c := range map[string]struct {
		files   map[string]string
		imports []model.ImportEdge
		want    string
	}{
		"nothing": {want: "app: @acme/part:2"},
		"prose": {files: map[string]string{
			"app/README.md": "It is drawn with @acme/part.\n", "app/yarn.lock": "@acme/part@1.0.0:\n",
			"other/package.json": `{"name": "@acme/other"}`, "other/src/index.ts": "import '@acme/part';\n",
		}, want: "app: @acme/part:2"},
		"a longer name": {files: map[string]string{"app/src/a.ts": "import '@acme/part-list';\nimport '../../my-part/src';\n"}, want: "app: @acme/part:2"},
		"an import":     {files: map[string]string{"app/src/a.ts": "import '@acme/part/theme';\n"}},
		"an import by a path": {files: map[string]string{"app/src/a.ts": "import '#part';\n"},
			imports: []model.ImportEdge{{File: "app/src/a.ts", To: "part/src/index"}}},
		"a config":            {files: map[string]string{"app/jest.config.json": `{"preset": "@acme/part"}`}},
		"a path in a config":  {files: map[string]string{"app/tsconfig.json": `{"references": [{"path": "../part"}]}`}},
		"a path from outside": {files: map[string]string{"part/package.json": `{"name": "@acme/none"}`, "sets/part/package.json": `{"name": "@acme/part"}`, "sets/part/src/index.ts": "", "app/run.sh": "node sets/part/src\n"}},
		"a page":              {files: map[string]string{"app/docs/page.md": "# Page\n\nimport { Part } from '@acme/part';\n"}},
		"a command":           {files: map[string]string{"part/package.json": `{"name": "@acme/part", "bin": {"cut": "src/index.ts"}}`, "app/build.sh": "cut --all\n"}},
		"a command of the package's name": {files: map[string]string{"part/package.json": `{"name": "@acme/part", "bin": "src/index.ts"}`,
			"app/package.json": `{"name": "@acme/app", "scripts": {"build": "part build"}, "dependencies": {"@acme/part": "*"}}`}},
		"a setting of the package": {files: map[string]string{
			"app/package.json": `{"name": "@acme/app", "prettier": "@acme/part", "devDependencies": {"@acme/part": "*"}}`}},
		"a name put together": {files: map[string]string{"app/src/a.ts": "const load = (name: string) => import(`@acme/${name}`);\n"}},
		"a peer of its own": {files: map[string]string{
			"app/package.json": `{"name": "@acme/app", "peerDependencies": {"@acme/part": "*"}, "devDependencies": {"@acme/part": "*"}}`}},
		"a platform's package": {files: map[string]string{"app/package.json": `{"name": "@acme/app", "optionalDependencies": {"@acme/part": "*"}}`}},
		"a peer of another": {files: map[string]string{
			"app/package.json": `{"name": "@acme/app", "dependencies": {"@acme/part": "*", "@acme/view": "*"}}`, "app/src/a.ts": "import '@acme/view';\n",
			"view/package.json": `{"name": "@acme/view", "peerDependencies": {"@acme/part": "*"}}`, "view/src/index.ts": "import '@acme/part';\n",
		}},
		"linked for another": {files: map[string]string{
			"app/package.json": `{"name": "@acme/app", "dependencies": {"@acme/part": "link:../part", "@acme/view": "link:../view"}}`, "app/src/a.ts": "import '@acme/view';\n",
			"view/package.json": `{"name": "@acme/view", "dependencies": {"@acme/part": "link:../part"}}`, "view/src/index.ts": "import '@acme/part';\n",
		}},
		"native code":         {files: map[string]string{"part/android/build.gradle": "", "part/expo-module.config.json": "{}"}},
		"no code":             {files: map[string]string{"part/src/index.ts": "", "bare/package.json": `{"name": "@acme/bare"}`, "bare/a.json": "{}", "app/package.json": `{"name": "@acme/app", "dependencies": {"@acme/bare": "*"}}`}},
		"a plugin of a tool":  {files: map[string]string{"part/package.json": `{"name": "@acme/eslint-config"}`, "app/package.json": `{"name": "@acme/app", "devDependencies": {"@acme/eslint-config": "*"}}`, "app/.eslintrc.json": `{"extends": ["@acme"]}`}},
		"a fixture":           {files: map[string]string{"app/package.json": `{"name": "@acme/app"}`, "app/fixtures/one/package.json": `{"name": "@acme/one", "dependencies": {"@acme/part": "file:../../../part"}}`}},
		"a root's own":        {files: map[string]string{"package.json": `{"workspaces": ["*"], "devDependencies": {"@acme/part": "*"}}`, "app/package.json": `{"name": "@acme/app"}`}, want: ".: @acme/part:1"},
		"a root's for others": {files: map[string]string{"package.json": `{"workspaces": ["*"], "devDependencies": {"@acme/part": "*"}}`, "part/package.json": `{"name": "@acme/part", "bin": {"cut": "src/index.ts"}}`, "app/package.json": `{"name": "@acme/app", "scripts": {"build": "cut"}}`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"package.json": `{"workspaces": ["*", "sets/*"]}`, "tsconfig.json": "{}",
				"app/package.json":  "{\"name\": \"@acme/app\", \"dependencies\": {\n  \"@acme/part\": \"1.0.0\"\n}}",
				"part/package.json": `{"name": "@acme/part"}`, "part/src/index.ts": "export const part = 1;\n",
			}
			maps.Copy(files, c.files)
			workspace, err := Discover(written(t, files), Options{})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, root := range workspace.PackageRoots(c.imports) {
				for _, idle := range root.Idle {
					dir := root.Dir
					if dir == "" {
						dir = "."
					}
					got = append(got, dir+": "+idle.Name+":"+itoa(idle.Line))
				}
			}
			slices.Sort(got)
			if strings.Join(got, ", ") != c.want {
				t.Errorf("idle: %v, want %q", got, c.want)
			}
		})
	}
}

// TestPackageRootsTellWhatOnlyTestsCountOn: what only a development dependency or an optional peer stands for may be missing where the
// package is installed.
func TestPackageRootsTellWhatOnlyTestsCountOn(t *testing.T) {
	files := map[string]string{"package.json": `{"workspaces": ["*"]}`, "tsconfig.json": "{}",
		"app/package.json": `{"name": "@acme/app",
			"dependencies": {"@acme/bound": "*", "left-pad": "*"}, "optionalDependencies": {"@acme/extra": "*"},
			"peerDependencies": {"@acme/peer": "*", "@acme/spare": "*"}, "peerDependenciesMeta": {"@acme/spare": {"optional": true}},
			"devDependencies": {"@acme/peer": "*", "@acme/spare": "*", "@acme/tool": "*", "@acme/bound": "*"}}`}
	for _, name := range []string{"bound", "peer", "extra", "tool", "spare"} {
		files[name+"/package.json"] = `{"name": "@acme/` + name + `"}`
	}
	workspace, err := Discover(written(t, files), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, packageRoot := range workspace.PackageRoots(nil) {
		if packageRoot.Dir != "app" {
			if len(packageRoot.ForTests) != 0 {
				t.Errorf("%s has %v for its tests", packageRoot.Dir, packageRoot.ForTests)
			}
			continue
		}
		if want := []string{"bound", "extra", "peer", "spare", "tool"}; !slices.Equal(packageRoot.Uses, want) {
			t.Errorf("app uses %v, want %v", packageRoot.Uses, want)
		}
		if want := map[string]string{"@acme/spare": "spare", "@acme/tool": "tool"}; !maps.Equal(packageRoot.ForTests, want) {
			t.Errorf("app has %v for its tests, want %v", packageRoot.ForTests, want)
		}
	}
}
