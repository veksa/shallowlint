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
	question := GlobMatcher([]string{"./a?c.ts", "x+(y).ts"})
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
		`{"rules": {"module-cycle": {}}}`:            `config.rules: unknown key "module-cycle"`,
		`{"heldInMind": 0}`:                          `config.heldInMind must be a positive integer`,
		`{"heldInMind": 2.5}`:                        `config.heldInMind must be a positive integer`,
		`{"heldInMind": "7"}`:                        `config.heldInMind must be a positive integer`,
		`{"heldInMind": 1e400}`:                      `config.heldInMind must be a positive integer`,
		`{"exclude": "a"}`:                           `config.exclude must be a list of globs`,
		`{"exclude": ["a", 1]}`:                      `config.exclude must be a list of globs`,
		`{"rules": {"field-leak": {"reads": 1}}}`:    `config.rules.field-leak.reads must be true or false`,
		`{"rules": []}`:                              `config.rules must be an object`,
		`{"rules": null}`:                            `config.rules must be an object`,
		`null`:                                       `config must be an object`,
		`{"x": 1, "1": 2}`:                           `config: unknown key "1"`,
		`{"heldInMind": 0, "heldInMind": 3, "y": 1}`: `config: unknown key "y"`,
		`{"rules": {"tangle": {"$schema": 1}}}`:      `config.rules.tangle: unknown key "$schema"`,
		`{"__proto__": 1}`:                           `config.__proto__ must be an object`,
		`{"__proto__": {"x": 1}}`:                    `config.__proto__: unknown key "x"`,
		``:                                           `shallowlint.config.json: Unexpected end of JSON input`,
		`{"a":1,}`:                                   `shallowlint.config.json: Expected double-quoted property name in JSON at position 7 (line 1 column 8)`,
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
	want := `{"heldInMind":7,"exclude":[],"generated":[],"rules":{"field-leak":{"reads":true,"minPlaces":2,"minModules":2},"tangle":{"minItems":2},"shallow-module":{"types":false}}}`
	if string(data) != want {
		t.Errorf("got %s", data)
	}
	var round Config
	if err := json.Unmarshal(data, &round); err != nil || !reflect.DeepEqual(round, Default()) {
		t.Errorf("round trip: %+v %v", round, err)
	}
}
