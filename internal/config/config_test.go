package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/veksa/shallowlint/internal/jsjson"
)

func TestGlobsMatchAtAnyDepthInsideFoldersAndWithDoubleStars(t *testing.T) {
	matches := GlobMatcher([]string{"fixtures", "src/**/*.gen.ts", "dist/"})
	for file, want := range map[string]bool{
		"test/fixtures/basic/src/a.ts": true,
		"src/a/b/c.gen.ts":             true,
		"src/c.gen.ts":                 true,
		"dist/index.js":                true,
		"src/fixtures.ts":              false,
	} {
		if got := matches(file); got != want {
			t.Errorf("%s: got %v", file, got)
		}
	}
	if GlobMatcher(nil)("anything") {
		t.Error("no patterns match nothing")
	}
	question := GlobMatcher([]string{"a?c.ts", "x+(y).ts"})
	if !question("a/abc.ts") || question("a/ab/c.ts") || !question("x+(y).ts") {
		t.Error("? and escaped characters")
	}
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func message(t *testing.T, root string) string {
	t.Helper()
	_, err := Load(root)
	var configError *ConfigError
	if !errors.As(err, &configError) {
		t.Fatalf("want a ConfigError, got %v", err)
	}
	return configError.Message
}

func TestDefaultsPackageJSONAndUnknownKeys(t *testing.T) {
	root := t.TempDir()
	loaded, err := Load(root)
	if err != nil || loaded.Source != "" || !reflect.DeepEqual(loaded.Config, Default()) {
		t.Fatalf("defaults: %+v %v", loaded, err)
	}
	write(t, root, "package.json", `{"shallowlint": {"heldInMind": 5, "rules": {"tangle": {"minItems": 3}}}}`)
	loaded, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Source != "package.json" || loaded.Config.HeldInMind != 5 || loaded.Config.Rules.Tangle.MinItems != 3 ||
		loaded.Config.Rules.FieldLeak != Default().Rules.FieldLeak {
		t.Errorf("package.json: %+v", loaded)
	}
	cases := map[string]string{
		`{"rules": {"module-cycle": {}}}`:                       `config.rules: unknown key "module-cycle"`,
		`{"heldInMind": 0}`:                                     `config.heldInMind must be a positive integer`,
		`{"heldInMind": 2.5}`:                                   `config.heldInMind must be a positive integer`,
		`{"heldInMind": "7"}`:                                   `config.heldInMind must be a positive integer`,
		`{"heldInMind": 1e400}`:                                 `config.heldInMind must be a positive integer`,
		`{"rules": {"doc-size": {"limits": 5000}}}`:             `config.rules.doc-size.limits must be an object of globs, each with a number of characters`,
		`{"rules": {"doc-size": {"limits": {"docs/*.md": 0}}}}`: `config.rules.doc-size.limits.docs/*.md must be a positive integer`,
		`{"exclude": "a"}`:                                      `config.exclude must be a list of globs`,
		`{"exclude": ["a", 1]}`:                                 `config.exclude must be a list of globs`,
		`{"rules": {"dead-export": {"annotations": "Inject"}}}`: `config.rules.dead-export.annotations must be a list of names`,
		`{"rules": {"dead-export": {"baseTypes": [1]}}}`:        `config.rules.dead-export.baseTypes must be a list of names`,
		`{"rules": {"field-leak": {"reads": 1}}}`:               `config.rules.field-leak.reads must be true or false`,
		`{"rules": []}`:                                         `config.rules must be an object`,
		`{"rules": null}`:                                       `config.rules must be an object`,
		`null`:                                                  `config must be an object`,
		`{"x": 1, "1": 2}`:                                      `config: unknown key "1"`,
		`{"heldInMind": 0, "heldInMind": 3, "y": 1}`:            `config: unknown key "y"`,
		`{"rules": {"tangle": {"$schema": 1}}}`:                 `config.rules.tangle: unknown key "$schema"`,
		`{"__proto__": 1}`:                                      `config.__proto__ must be an object`,
		`{"__proto__": {"x": 1}}`:                               `config.__proto__: unknown key "x"`,
		``:                                                      `shallowlint.config.json: Unexpected end of JSON input`,
		`{"a":1,}`:                                              `shallowlint.config.json: Expected double-quoted property name in JSON at position 7 (line 1 column 8)`,
	}
	for text, want := range cases {
		write(t, root, "shallowlint.config.json", text)
		if got := message(t, root); got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
	write(t, root, "shallowlint.config.json", `{"$schema": "x", "toString": 1, "heldInMind": 1e2, "exclude": ["a/"]}`)
	loaded, err = Load(root)
	if err != nil || loaded.Source != "shallowlint.config.json" || loaded.Config.HeldInMind != 100 || loaded.Config.Exclude[0] != "a/" {
		t.Errorf("own file: %+v %v", loaded, err)
	}
}

func TestBrokenPackageJSONIsAnError(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", "{")
	if got := message(t, root); got != "package.json: Expected property name or '}' in JSON at position 1 (line 1 column 2)" {
		t.Errorf("got %q", got)
	}
	write(t, root, "package.json", `{"shallowlint": null}`)
	if got := message(t, root); got != "config must be an object" {
		t.Errorf("got %q", got)
	}
}

// The settings JSON keeps its key order: the base-revision cache and the agent gate hash it.
func TestSettingsJSONKeepsItsKeyOrder(t *testing.T) {
	data, err := jsjson.Marshal(Default())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"heldInMind":7,"exclude":[],"generated":[],"tests":[],"rules":{"field-leak":{"reads":true,"minPlaces":2,"minModules":2},"tangle":{"minItems":2},"shallow-module":{"types":false},"layers":{"order":[],"allow":[],"ignoreTypeImports":false},"dead-export":{"mode":"auto","entry":[],"annotations":[],"baseTypes":[]},"duplicate-code":{"minTokens":60},"cloned-module":{"minFunctions":4},"twin-constant":{"crossLanguage":true},"scattered-env":{"minModules":3},"dead-handler":{"matchers":[]},"undeclared-dependency":{"ignore":[]},"unused-dependency":{"ignore":[]},"stale-doc":{"history":[]},"doc-size":{"limits":{}},"orphan-doc":{"entry":[]},"long-function":{"maxLines":150}}}`
	if string(data) != want {
		t.Errorf("got %s", data)
	}
	var round Config
	if err := json.Unmarshal(data, &round); err != nil || !reflect.DeepEqual(round, Default()) {
		t.Errorf("round trip: %+v %v", round, err)
	}
}

func TestLayersAreReadAndChecked(t *testing.T) {
	root := t.TempDir()
	write(t, root, "shallowlint.config.json", `{"rules": {"layers": {
		"order": [{"name": "ui", "paths": ["src/ui/"]}, {"name": " domain ", "paths": ["src/domain/"]}],
		"allow": ["domain -> ui"], "ignoreTypeImports": true}}}`)
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	layers := loaded.Config.Rules.Layers
	want := []Layer{{Name: "ui", Paths: []string{"src/ui/"}}, {Name: "domain", Paths: []string{"src/domain/"}}}
	if !reflect.DeepEqual(layers.Order, want) || !layers.IgnoreTypeImports || !layers.Allowed("domain", "ui") || layers.Allowed("ui", "domain") {
		t.Errorf("layers: %+v", layers)
	}
	for text, want := range map[string]string{
		`{"rules": {"layers": {"order": {}}}}`:                                                               "config.rules.layers.order must be a list of layers, top first",
		`{"rules": {"layers": {"order": [{"name": "ui"}]}}}`:                                                 "config.rules.layers.order[0].paths must list at least one glob",
		`{"rules": {"layers": {"order": [{"name": "ui", "paths": ["a/"], "x": 1}]}}}`:                        `config.rules.layers.order[0]: unknown key "x"`,
		`{"rules": {"layers": {"order": [{"name": "a", "paths": ["a/"]}, {"name": "a", "paths": ["b/"]}]}}}`: `config.rules.layers.order: layer "a" is named twice`,
		`{"rules": {"layers": {"allow": ["ui"]}}}`:                                                           `config.rules.layers.allow must be a list of "lower -> upper"`,
		`{"rules": {"layers": {"order": [{"name": "ui", "paths": ["a/"]}], "allow": ["data -> ui"]}}}`:       `config.rules.layers.allow: no layer named "data"`,
	} {
		write(t, root, "shallowlint.config.json", text)
		if got := message(t, root); got != want {
			t.Errorf("%s: got %q", text, got)
		}
	}
}

func TestLoadFileReadsAConfigFromAnyPath(t *testing.T) {
	root := t.TempDir()
	write(t, root, "elsewhere.json", `{"heldInMind": 4}`)
	loaded, err := LoadFile(filepath.Join(root, "elsewhere.json"))
	if err != nil || loaded.Config.HeldInMind != 4 {
		t.Fatalf("%+v %v", loaded, err)
	}
	if _, err := LoadFile(filepath.Join(root, "missing.json")); err == nil || err.Error() != "missing.json: no such file" {
		t.Errorf("missing: %v", err)
	}
}

// FileGlobMatcher keeps only the globs that name files, and matches a file only as a whole.
func TestFileGlobMatcherNamesFilesOnly(t *testing.T) {
	match := FileGlobMatcher([]string{"src/quality/**/suites/*.eval.ts", "src/jobs/**", "src/tools/", "fixtures", "src/main.ts",
		"scripts/{seed,sync}.ts", "bin/{run.ts,jobs/**}"})
	for file, want := range map[string]bool{
		"src/quality/text/suites/tone.eval.ts":   true,
		"src/quality/suites/tone.eval.ts":        true,
		"src/quality/text/suites/deep/x.eval.ts": false,
		"src/jobs/nightly.test.ts":               false,
		"src/tools/seed.test.ts":                 false,
		"a/fixtures/x.test.ts":                   false,
		"src/main.ts":                            true,
		"src/main.ts/inner.ts":                   false,
		"scripts/sync.ts":                        true,
		"bin/run.ts":                             true,
		"bin/jobs/nightly.ts":                    false,
	} {
		if got := match(file); got != want {
			t.Errorf("%s: got %v, want %v", file, got, want)
		}
	}
}

// Globs as the README says: `**` in the middle crosses any number of folders, none included; `*` and `?` stay within
// one segment; a leading `./` or `/` is the root; a pattern with a `/` is anchored at the root, one without matches at
// any depth; a match may be a folder that holds the file; `{a,b}` is each of its choices, nested ones too.
func TestGlobsAsTheDocsSay(t *testing.T) {
	cases := []struct {
		glob string
		file string
		want bool
	}{
		{"server/src/**/suites/*.eval.ts", "server/src/suites/a.eval.ts", true},
		{"server/src/**/suites/*.eval.ts", "server/src/x/y/suites/a.eval.ts", true},
		{"server/src/**/suites/*.eval.ts", "server/src/x/suites/deep/a.eval.ts", false},
		{"server/src/**/suites/*.eval.ts", "other/server/src/suites/a.eval.ts", false},
		{"src/*.ts", "src/a.ts", true},
		{"src/*.ts", "src/a/b.ts", false},
		{"src/a*.ts", "src/abc.ts", true},
		{"src/a*.ts", "src/b/a.ts", false},
		{"src/?.ts", "src/a.ts", true},
		{"src/?.ts", "src/ab.ts", false},
		{"./src/main.ts", "src/main.ts", true},
		{"/src/main.ts", "src/main.ts", true},
		{"/src/main.ts", "app/src/main.ts", false},
		{"src/main.ts", "app/src/main.ts", false},
		{"main.ts", "app/src/main.ts", true},
		{"src/jobs", "src/jobs/nightly.ts", true},
		{"src/jobs/", "src/jobs/a/nightly.ts", true},
		{"src/jobs/**", "src/jobs/nightly.ts", true},
		{"landing/.scripts/**", "landing/.scripts/gen.ts", true},
		{"/main.ts", "main.ts", true},
		{"/main.ts", "app/main.ts", false},
		{"./main.ts", "app/main.ts", false},
		{"/fixtures", "fixtures/a/b.ts", true},
		{"/fixtures", "app/fixtures/b.ts", false},
		{"{legacy,old}/**", "legacy/a.ts", true},
		{"{legacy,old}/**", "old/deep/b.ts", true},
		{"{legacy,old}/**", "src/old/b.ts", false},
		{"{legacy,old}/**", "older/b.ts", false},
		{"src/*.{ts,tsx}", "src/a.tsx", true},
		{"src/*.{ts,tsx}", "src/a.js", false},
		{"src/{app,lib/{a,b}}/*.ts", "src/app/x.ts", true},
		{"src/{app,lib/{a,b}}/*.ts", "src/lib/b/x.ts", true},
		{"src/{app,lib/{a,b}}/*.ts", "src/lib/x.ts", false},
		{"{a,b}-{c,d}.ts", "src/b-c.ts", true},
		{"{a,b}-{c,d}.ts", "src/b-a.ts", false},
		{"{,app/}main.ts", "app/main.ts", true},
		{"{gen,src/gen}", "app/gen/a.ts", true},
		{"{gen,src/gen}", "app/src/gen/a.ts", true},
		{"{src/gen,src/out}", "app/src/gen/a.ts", false},
		{"src/{a}.ts", "src/{a}.ts", true},
		{"src/{a}.ts", "src/a.ts", false},
		{"src/{a,b.ts", "src/{a,b.ts", true},
		{"src/a,b.ts", "src/a.ts", false},
		{"src/{a{b,c}}.ts", "src/{ac}.ts", true},
	}
	for _, c := range cases {
		if got := GlobMatcher([]string{c.glob})(c.file); got != c.want {
			t.Errorf("%s on %s: got %v, want %v", c.glob, c.file, got, c.want)
		}
	}
}
