package discover

import (
	"maps"
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

func TestPackagesThatAreNotInstalledAreTold(t *testing.T) {
	t.Parallel()
	const note = "typescript: packages the code imports are not installed ("
	const hint = "): install them to check what depends on their types"
	imports := func(file string, names ...string) (edges []model.ImportEdge) {
		for _, name := range names {
			edges = append(edges, model.ImportEdge{File: file, To: "package:" + name})
		}
		return edges
	}
	workspace := []string{"packages/app/src/index.ts", "packages/core/src/index.ts"}
	for name, c := range map[string]struct {
		files   map[string]string
		imports []model.ImportEdge
		note    string
		want    []string
	}{
		"nothing is imported":  {},
		"it is there":          {imports: imports("packages/app/src/index.ts", "held")},
		"it is above the root": {files: map[string]string{"../node_modules/gone/index.d.ts": ""}, imports: imports("packages/app/src/index.ts", "gone")},
		"it is in the package": {files: map[string]string{"packages/app/node_modules/gone/index.d.ts": ""}, imports: imports("packages/app/src/index.ts", "gone")},
		"Plug'n'Play has it":   {files: map[string]string{".pnp.cjs": ""}, imports: imports("packages/app/src/index.ts", "gone")},
		"nobody installs it":   {imports: imports("packages/app/src/index.ts", "host", "maybe", "unknown", "node:fs")},
		"it is a name of the code's own": {
			imports: []model.ImportEdge{{File: "packages/app/src/index.ts", To: "package:gone", Own: true}, {File: "packages/app/src/index.ts", To: "packages/core/src"}}},
		"another language":        {imports: imports("packages/app/tool.go", "gone")},
		"the package installs it": {imports: imports("packages/app/src/index.ts", "gone", "gone", "held"), note: "gone in the root", want: workspace},
		"the root installs it":    {imports: imports("packages/core/src/index.ts", "lint"), note: "lint in the root", want: workspace},
		"a project of its own":    {imports: imports("site/page.ts", "four", "one", "three", "two"), note: "4 in site", want: []string{"site/page.ts"}},
		"both": {imports: slices.Concat(imports("site/page.ts", "two", "one"), imports("packages/app/src/index.ts", "gone")),
			note: "gone in the root; one, two in site", want: append(slices.Clone(workspace), "site/page.ts")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"package.json":                   `{"workspaces": ["packages/*"], "devDependencies": {"lint": "1"}}`,
				"tsconfig.json":                  `{"include": ["packages"]}`,
				"node_modules/held/package.json": `{"name": "held"}`,
				"packages/app/package.json": `{"name": "app", "dependencies": {"held": "1", "gone": "1"},
					"peerDependencies": {"host": "1"}, "optionalDependencies": {"maybe": "1"}}`,
				"packages/app/src/index.ts":  "export {};\n",
				"packages/core/package.json": `{"name": "core"}`,
				"packages/core/src/index.ts": "export {};\n",
				"site/package.json":          `{"dependencies": {"one": "1", "two": "1", "three": "1", "four": "1"}}`,
				"site/tsconfig.json":         `{}`,
				"site/page.ts":               "export {};\n",
			}
			maps.Copy(files, c.files)
			inner := map[string]string{}
			for file, text := range files {
				inner["repository/"+file] = text
			}
			workspace, err := Discover(written(t, inner)+"/repository", Options{})
			if err != nil {
				t.Fatal(err)
			}
			got, unread := workspace.Missing(c.imports)
			if c.note != "" {
				c.note = note + c.note + hint
			}
			if got != c.note || !slices.Equal(slices.Sorted(slices.Values(unread)), c.want) {
				t.Errorf("got %q, %q, want %q, %q", got, unread, c.note, c.want)
			}
		})
	}
}
