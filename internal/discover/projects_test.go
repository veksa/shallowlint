package discover

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestAFileAConfigExcludesIsNotAdoptedAsAnOrphan(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"package.json":        `{"name": "demo"}`,
		"tsconfig.json":       `{"compilerOptions": {"strict": true}, "include": ["src"], "exclude": ["src/vendored", "src/**/*.test.ts"]}`,
		"src/index.ts":        "export const one = 1;\n",
		"src/index.test.ts":   "import { one } from './index';\n",
		"src/vendored/lib.ts": "export const lib = 1;\n",
		"scripts/seed.ts":     "console.log('seed');\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	workspace, err := Discover(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.Projects) != 1 {
		t.Fatalf("projects: %d", len(workspace.Projects))
	}
	// The script is outside every include: an orphan, read with the project's options. The vendored file is excluded;
	// the test the build config leaves out is still the package's test.
	if got, want := workspace.Projects[0].Files, []string{"scripts/seed.ts", "src/index.test.ts", "src/index.ts"}; !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

func TestAScriptInAHiddenFolderIsAdoptedAsAnOrphan(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"package.json":             `{"name": "site", "scripts": {"docs": "tsx .gen/docs.ts"}}`,
		"tsconfig.json":            `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}, "include": ["**/*.ts"]}`,
		"src/index.ts":             "export const intro = 'x';\n",
		".gen/docs.ts":             "import { intro } from '../src/index';\nconsole.log(intro);\n",
		".scripts/build.ts":        "console.log('build');\n",
		".github/check.ts":         "import { run } from './run';\nrun();\n",
		".github/run.ts":           "import path from 'node:path';\nexport const run = () => path.sep;\n",
		".storybook/preview.ts":    "import { intro } from '../src/index';\nconsole.log(intro);\n",
		".storybook/main.ts":       "import { intro } from '@/index';\nconsole.log(intro);\n",
		".vitepress/theme.ts":      "import { intro } from 'site/src/index';\nconsole.log(intro);\n",
		".yarn/.scripts/plugin.ts": "import { intro } from '../../src/index';\nconsole.log(intro);\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// git lists hidden folders; the walk that stands in outside git skips them.
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	workspace, err := Discover(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.Projects) != 1 {
		t.Fatalf("projects: %d", len(workspace.Projects))
	}
	// The wildcard skips hidden folders. A script a package.json script runs, one in a script folder and a file that
	// uses the repository's code are the package's; a hidden folder that keeps to itself and a tool's folder are not.
	want := []string{
		".gen/docs.ts", ".scripts/build.ts", ".storybook/main.ts", ".storybook/preview.ts", ".vitepress/theme.ts", "src/index.ts",
	}
	if got := workspace.Projects[0].Files; !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}
