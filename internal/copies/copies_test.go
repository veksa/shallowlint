package copies

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// checkouts writes repositories given as `<repository>/<file>` → text and opens them.
func checkouts(t *testing.T, files map[string]string) []Repository {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		repository, _, _ := strings.Cut(name, "/")
		for _, folder := range []string{filepath.Dir(file), filepath.Join(root, repository, ".git")} {
			if err := os.MkdirAll(folder, 0o777); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	var repositories []Repository
	for _, folder := range Folders(root) {
		repository, err := Open(folder)
		if err != nil {
			t.Fatal(err)
		}
		repositories = append(repositories, repository)
	}
	return repositories
}

// shown is a group in one line: its folder, its families with the places, the lines of each and how many are copied.
func shown(groups []Group) []string {
	var lines []string
	for _, group := range groups {
		for _, family := range group.Families {
			var places []string
			for _, copied := range family.Copies {
				place := copied.Repository + "/" + copied.File
				if copied.Line > 0 {
					place += fmt.Sprintf(":%d", copied.Line)
				}
				places = append(places, fmt.Sprintf("%s %d/%d", place, copied.Same, copied.Lines))
			}
			lines = append(lines, fmt.Sprintf("%s | %s %d | %s", group.Folder, family.Name, family.Saved, strings.Join(places, ", ")))
		}
	}
	return lines
}

// function is a function of about 100 tokens in twelve lines that calls the service it is given a name of.
func function(name, service string) string {
	return "export function " + name + "(list: Entry[], limit: number): Entry[] {\n" +
		"    const kept: Entry[] = [];\n" +
		"    for (const entry of list) {\n" +
		"        if (entry.weight > limit && !entry.hidden) {\n" +
		"            kept.push(" + service + ".load(entry.id));\n" +
		"        } else if (entry.children.length > 0) {\n" +
		"            kept.push(..." + service + ".walk(entry.children, limit - entry.weight));\n" +
		"        } else {\n" +
		"            " + service + ".skip(entry.id, entry.weight, 'too light');\n" +
		"        }\n" +
		"    }\n" +
		"    return kept.sort((a, b) => a.weight - b.weight || a.id.localeCompare(b.id));\n" +
		"}\n"
}

const table = "export const SIZES = {\n    small: 1,\n    medium: 2,\n    large: 3,\n    huge: 4,\n    wide: 5,\n    narrow: 6,\n" +
	"    tall: 7,\n    short: 8,\n    thin: 9,\n    thick: 10,\n    light: 11,\n    heavy: 12,\n    round: 13,\n    square: 14,\n} as const;\n"

func TestFilesCarriedBetweenRepositoriesAreOneFamily(t *testing.T) {
	groups := Find(checkouts(t, map[string]string{
		// The same file: its imports and its comments are other ones.
		"bakery/tools/sizes/src/sizes.ts": "import {z} from '@bakery/kit';\n" + table,
		"cinema/tools/sizes/src/sizes.ts": "// Sizes of a seat.\nimport {z} from '@cinema/kit';\n" + table,
		// A file that went on changing: one of its functions is still the other's.
		"bakery/server/src/_lib/picker.ts": function("pick", "store.items") + function("drop", "shelf"),
		"cinema/server/src/_lib/picker.ts": function("pick", "store.items") + "export function drop(list: Entry[]) {\n    return list.slice(1);\n}\n",
		"harbor/server/src/_lib/picker.ts": function("pick", "store.items") + function("drop", "shelf"),
	}))
	want := []string{
		"server/src/_lib | picker.ts 39 | bakery/server/src/_lib/picker.ts 0/26, cinema/server/src/_lib/picker.ts 13/16, harbor/server/src/_lib/picker.ts 26/26",
		"tools/sizes | sizes.ts 18 | bakery/tools/sizes/src/sizes.ts 0/17, cinema/tools/sizes/src/sizes.ts 18/18",
	}
	if got := shown(groups); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := groups[0].Families[0].Functions, []string{"drop", "pick"}; !slices.Equal(got, want) {
		t.Errorf("functions %q, want %q", got, want)
	}
	if got, want := groups[0].Repositories, []string{"bakery", "cinema", "harbor"}; !slices.Equal(got, want) {
		t.Errorf("repositories %q, want %q", got, want)
	}
}

// One function in files that have nothing else in common is a family of its own.
func TestAFunctionInDifferentFilesIsAFamily(t *testing.T) {
	groups := Find(checkouts(t, map[string]string{
		"bakery/server/src/orders.ts": function("pick", "store") + function("rest", "a.b.c") + function("left", "d.e.f.g"),
		"cinema/server/src/seats.ts":  function("choose", "office") + function("free", "h.i") + function("taken", "k.l.m.n.o"),
	}))
	want := []string{"server/src | pick 13 | bakery/server/src/orders.ts:1 0/13, cinema/server/src/seats.ts:1 13/13"}
	if got := shown(groups); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestCodeOfOneRepositoryOfOthersAndOfTestsIsLeftOut(t *testing.T) {
	whole := function("pick", "store") + table
	groups := Find(checkouts(t, map[string]string{
		"bakery/src/one.ts":              whole,
		"bakery/src/two.ts":              whole,
		"cinema/src/one.test.ts":         whole,
		"cinema/tests/one.ts":            whole,
		"cinema/vendor/one.ts":           whole,
		"cinema/src/one.pb.ts":           "// @generated by a tool\n" + whole,
		"cinema/src/generated/a.ts":      whole,
		"cinema/legacy/one.ts":           whole,
		"cinema/shallowlint.config.json": `{"exclude": ["legacy/**"]}`,
		// Too small to be worth a package.
		"harbor/src/short.ts": "export const A = 1;\n",
		"cinema/src/short.ts": "export const A = 1;\n",
	}))
	if len(groups) != 0 {
		t.Errorf("got %q", shown(groups))
	}
}

func TestAFolderStandsForTheRepositoriesInIt(t *testing.T) {
	repositories := checkouts(t, map[string]string{"bakery/a.ts": table, "cinema/a.ts": table})
	root := filepath.Dir(repositories[0].Root)
	if err := os.Mkdir(filepath.Join(root, "notes"), 0o777); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, folder := range Folders(root) {
		names = append(names, filepath.Base(folder))
	}
	if want := []string{"bakery", "cinema"}; !slices.Equal(names, want) {
		t.Errorf("got %q, want %q", names, want)
	}
	if got := Folders(filepath.Join(root, "bakery")); len(got) != 1 {
		t.Errorf("a repository: %q", got)
	}
	if got := Folders(filepath.Join(root, "notes")); len(got) != 0 {
		t.Errorf("no repository: %q", got)
	}
}
