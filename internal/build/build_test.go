package build_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/build"
	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

const version = "0.0.0-test"

func fixture(t *testing.T, name string) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "test", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func discoverAt(t *testing.T, root string) *discover.Workspace {
	t.Helper()
	workspace, err := discover.Discover(root, discover.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func buildAt(t *testing.T, root string) *model.Model {
	t.Helper()
	return build.Build(discoverAt(t, root), version, nil).Model
}

func equal(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", label, got, want)
	}
}

// references lists the references to items named target as `file:line access`, sorted.
func references(m *model.Model, target string) []string {
	names := map[string]string{}
	for _, item := range m.Items {
		names[item.Key] = item.Name
	}
	result := []string{}
	for _, reference := range m.References {
		if names[reference.Target] == target {
			result = append(result, fmt.Sprintf("%s:%d %s", reference.File, reference.Line, reference.Access))
		}
	}
	slices.Sort(result)
	return result
}

func imports(m *model.Model) []string {
	result := []string{}
	for _, edge := range m.Imports {
		line := edge.From + " -> " + edge.To + " " + edge.Kind
		if edge.Reexport {
			line += " reexport"
		}
		result = append(result, line)
	}
	slices.Sort(result)
	return result
}

func platforms(list []model.Platform) []string {
	result := []string{}
	for _, platform := range list {
		result = append(result, string(platform))
	}
	return result
}

func TestModuleOf(t *testing.T) {
	cases := map[string]string{
		"src/queue/index.ts":       "src/queue",
		"src/queue/ring.ios.tsx":   "src/queue/ring",
		"src/queue/ring.native.ts": "src/queue/ring",
		"index.ts":                 "",
		"src/a.mts":                "src/a",
	}
	for file, want := range cases {
		if got := build.ModuleOf(file); got != want {
			t.Errorf("%s: got %q, want %q", file, got, want)
		}
	}
}

func TestASingleProject(t *testing.T) {
	m := buildAt(t, fixture(t, "basic"))

	t.Run("follows path aliases, barrels and re-exports to the declaration", func(t *testing.T) {
		equal(t, "items", references(m, "items"), []string{
			"src/queue/ring.ts:8 mutate",
			"src/sched/policy.ts:14 read",
			"src/sched/policy.ts:6 mutate",
			"src/sched/policy.ts:7 mutate",
			"src/sched/policy.ts:8 read",
		})
		equal(t, "Queue", references(m, "Queue"), []string{"src/sched/policy.ts:14 call", "src/sched/policy.ts:5 type"})
	})

	t.Run("records imports between modules with their kind", func(t *testing.T) {
		equal(t, "imports", imports(m), []string{
			"src/queue -> src/queue/item type reexport",
			"src/queue -> src/queue/ring value reexport",
			"src/queue/ring -> src/queue/item type",
			"src/report -> src/queue/item type",
			"src/sched/policy -> src/queue type",
			"src/sched/policy -> src/queue value",
			"src/sched/policy -> src/report dynamic",
			"src/sched/policy -> src/report value",
		})
	})

	t.Run("leaves out generated files", func(t *testing.T) {
		equal(t, "generated", m.Generated, model.Ordered{
			{Key: "src/proto/banner.ts", Value: "linguist-generated"},
			{Key: "src/schema.ts", Value: "generated header"},
		})
		for _, item := range m.Items {
			if item.File == "src/schema.ts" {
				t.Errorf("item from a generated file: %+v", item)
			}
		}
	})

	t.Run("builds the module tree up to the project folder", func(t *testing.T) {
		parents := map[string]string{}
		for _, module := range m.Modules {
			parents[module.ID] = "<nil>"
			if module.Parent != nil {
				parents[module.ID] = *module.Parent
			}
		}
		equal(t, "parents", parents, map[string]string{
			"":                 "<nil>",
			"src":              "",
			"src/queue":        "src",
			"src/queue/item":   "src/queue",
			"src/queue/ring":   "src/queue",
			"src/report":       "src",
			"src/sched":        "src",
			"src/sched/policy": "src/sched",
		})
	})

	t.Run("keeps references to locals out", func(t *testing.T) {
		keys := map[string]bool{}
		for _, item := range m.Items {
			keys[item.Key] = true
		}
		for _, reference := range m.References {
			if !keys[reference.Target] {
				t.Errorf("reference to a non-item: %+v", reference)
			}
		}
		equal(t, "unresolved", len(m.UnresolvedImports), 0)
		equal(t, "diagnostics", len(m.Diagnostics), 0)
	})
}

func TestReactNativePlatformFilesMergeIntoOneModule(t *testing.T) {
	m := buildAt(t, fixture(t, "native"))
	equal(t, "platforms", platforms(m.Projects[0].Platforms), []string{"ios", "android"})
	var ring *model.Module
	for i := range m.Modules {
		if m.Modules[i].ID == "src/ring" {
			ring = &m.Modules[i]
		}
	}
	if ring == nil {
		t.Fatal("no src/ring module")
	}
	equal(t, "ring files", ring.Files, []string{"src/ring.android.ts", "src/ring.ios.ts"})
	var refs []string
	for _, reference := range m.References {
		refs = append(refs, reference.Target+" "+strings.Join(platforms(reference.Platforms), ","))
	}
	equal(t, "references", refs, []string{"src/ring.ios.ts:16 ios", "src/ring.android.ts:16 android"})
	var edges []string
	for _, edge := range m.Imports {
		edges = append(edges, edge.To+" "+strings.Join(platforms(edge.Platforms), ","))
	}
	equal(t, "imports", edges, []string{"src/ring ios,android"})
}

func projectFiles(workspace *discover.Workspace) []string {
	var result []string
	for _, project := range workspace.Projects {
		result = append(result, project.Config+" "+strings.Join(project.Files, ","))
	}
	return result
}

func TestWorkspaceWithProjectReferences(t *testing.T) {
	root := fixture(t, "workspace")

	t.Run("reads each package as its own project and skips the solution config", func(t *testing.T) {
		var got []string
		for _, project := range discoverAt(t, root).Projects {
			name := "<nil>"
			if project.Package != nil && project.Package.Name != nil {
				name = *project.Package.Name
			}
			got = append(got, fmt.Sprintf("%s %s [%s] %s", project.Config, name, strings.Join(project.Presets, ","),
				strings.Join(project.Files, ",")))
		}
		equal(t, "projects", got, []string{
			"packages/app/tsconfig.json @example/app [nest] packages/app/src/main.ts",
			"packages/core/tsconfig.json @example/core [] packages/core/src/index.ts",
		})
	})

	t.Run("follows an import of a referenced project to its source, not its build output", func(t *testing.T) {
		m := buildAt(t, root)
		equal(t, "imports", imports(m), []string{"packages/app/src/main -> packages/core/src type"})
		equal(t, "value", references(m, "value"), []string{"packages/app/src/main.ts:4 read", "packages/app/src/main.ts:4 write"})
	})
}

func TestMonorepoOwnPackagesWithoutLinkedNodeModules(t *testing.T) {
	workspace := discoverAt(t, fixture(t, "monorepo"))
	equal(t, "packages", workspace.Packages, []discover.PackageFolder{
		{Name: "@demo/app", Dir: "packages/app"},
		{Name: "@demo/core", Dir: "packages/core"},
	})
	m := build.Build(workspace, version, nil).Model
	equal(t, "imports", imports(m), []string{
		"packages/app/src/main -> packages/core/src value",
		"packages/app/src/main -> packages/core/src/money type",
		"packages/core/src -> packages/core/src/money value reexport",
	})
	equal(t, "zero", references(m, "zero"), []string{"packages/app/src/main.ts:4 read"})
	equal(t, "amount", references(m, "amount"), []string{"packages/app/src/main.ts:4 read", "packages/app/src/main.ts:4 read"})
}

// Two projects of a repository that are installed each on its own may both have a package of one name, and neither may be
// installed: a fresh checkout, a worktree.
func TestPackagesOfOneNameInProjectsInstalledApart(t *testing.T) {
	root := t.TempDir()
	const config = `{"compilerOptions": {"module": "esnext", "moduleResolution": "bundler", "strict": true}}`
	for name, text := range map[string]string{
		"package.json":                 `{"private": true}`,
		"site/package.json":            `{"workspaces": ["app", "parts/*"]}`,
		"site/tsconfig.json":           config,
		"site/app/package.json":        `{"name": "@demo/app", "dependencies": {"@demo/core": "*", "@demo/twice": "*"}}`,
		"site/app/main.ts":             "import { add } from '@demo/core';\nimport { one } from '@demo/twice';\n\nadd(one);\n",
		"site/parts/core/package.json": `{"name": "@demo/core", "main": "add.ts"}`,
		"site/parts/core/add.ts":       "export const add = (n: number) => n + 1;\nexport const spare = 1;\n",
		"site/parts/one/package.json":  `{"name": "@demo/twice", "main": "one.ts"}`,
		"site/parts/one/one.ts":        "export const one = 1;\n",
		"site/parts/two/package.json":  `{"name": "@demo/twice", "main": "one.ts"}`,
		"site/parts/two/one.ts":        "export const one = 2;\n",
		"phone/package.json":           `{"workspaces": ["app", "core"]}`,
		"phone/tsconfig.json":          config,
		"phone/app/package.json":       `{"name": "@demo/app", "dependencies": {"@demo/core": "*"}}`,
		"phone/app/main.ts":            "import { spare } from '@demo/core';\n\nconsole.log(spare);\n",
		"phone/core/package.json":      `{"name": "@demo/core", "main": "add.ts"}`,
		"phone/core/add.ts":            "export const add = (n: number) => n + 1;\nexport const spare = 1;\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(root, name), text)
	}
	workspace := discoverAt(t, root)
	equal(t, "packages", workspace.Packages, []discover.PackageFolder{
		{Name: "@demo/app", Dir: "phone/app", In: "phone"},
		{Name: "@demo/app", Dir: "site/app", In: "site"},
		{Name: "@demo/core", Dir: "phone/core", In: "phone"},
		{Name: "@demo/core", Dir: "site/parts/core", In: "site"},
	})
	m := build.Build(workspace, version, nil).Model
	equal(t, "imports", imports(m), []string{
		"phone/app/main -> phone/core/add value",
		"site/app/main -> package:@demo/twice value",
		"site/app/main -> site/parts/core/add value",
	})
	equal(t, "add", references(m, "add"), []string{"site/app/main.ts:4 call"})
	equal(t, "spare", references(m, "spare"), []string{"phone/app/main.ts:3 read"})
}

func TestConfigThatTakesInTheWholeRepository(t *testing.T) {
	workspace := discoverAt(t, fixture(t, "wide-config"))
	equal(t, "projects", projectFiles(workspace), []string{
		"apps/api/tsconfig.json apps/api/src/main.ts",
		"tsconfig.json src/env.ts",
	})
	m := build.Build(workspace, version, nil).Model
	equal(t, "mode", references(m, "mode"), []string{"apps/api/src/main.ts:1 read"})
}

func TestDecoratorMetadataKeepsTypeImportsOnlyInAFileWithDecorators(t *testing.T) {
	equal(t, "imports", imports(buildAt(t, fixture(t, "metadata"))), []string{
		"src -> src/area value reexport",
		"src -> src/shape type reexport",
		"src -> src/store value reexport",
		"src/area -> src type",
		"src/store -> src value",
	})
}

func TestAnImportExportedAgainIsAReexport(t *testing.T) {
	equal(t, "imports", imports(buildAt(t, fixture(t, "rules/dead-export/clean"))), []string{
		"src -> src/greet value reexport",
		"src -> src/render value reexport",
		"src/frame.test -> src/frame value",
		"src/render -> src/frame value",
		"src/render -> src/lazy require",
		"src/render -> src/lazy require",
		"src/render -> src/lazy require",
	})
}

func TestANamespaceIsAnItemThatUsesWhatItsBodyUses(t *testing.T) {
	m := buildAt(t, fixture(t, "rules/dead-export/fires"))
	equal(t, "AppAction", references(m, "AppAction"), []string{"src/app/start.ts:6 read"})
	equal(t, "Reason", references(m, "Reason"), []string{"src/app/action.ts:6 type"})
	for _, reference := range m.References {
		if strings.HasPrefix(reference.Target, "src/app/reason.ts:") && (reference.From == nil || !strings.HasPrefix(*reference.From, "src/app/action.ts:")) {
			t.Errorf("Reason is used from %v, not from the namespace", reference.From)
		}
	}
}

func TestWebConfigAndNativeConfigInOneFolder(t *testing.T) {
	root := fixture(t, "split")
	// The extended base claims nothing; the script no config includes is adopted by the folder's tsconfig.json.
	equal(t, "projects", projectFiles(discoverAt(t, root)), []string{
		"tsconfig.json scripts/stray.ts,src/app.ts,src/store.ts",
		"tsconfig.native.json src/store.native.ts",
	})
	var refs []string
	for _, reference := range buildAt(t, root).References {
		refs = append(refs, reference.Target+" "+strings.Join(platforms(reference.Platforms), ","))
	}
	slices.Sort(refs)
	equal(t, "references", refs, []string{"src/store.native.ts:16 ios,android", "src/store.ts:16 web"})
}
