package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/copies"
)

// checkouts makes repositories that all have the file, each with its own line at the top.
func checkouts(t *testing.T, file, text string, names ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range names {
		path := filepath.Join(root, name, filepath.FromSlash(file))
		for _, folder := range []string{filepath.Dir(path), filepath.Join(root, name, ".git")} {
			if err := os.MkdirAll(folder, 0o777); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(path, []byte("// "+name+"\n"+text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func sizes(count int) string {
	var b strings.Builder
	b.WriteString("export const SIZES = {\n")
	for i := range count {
		fmt.Fprintf(&b, "    size%d: %d,\n", i, i)
	}
	return b.String() + "};\n"
}

func TestCopiesListsWhatRepositoriesShare(t *testing.T) {
	root := checkouts(t, "tools/sizes/src/sizes.ts", sizes(30), "bakery", "cinema", "harbor")
	result := runCLI("copies", root)
	equal(t, "code", result.code, 0)
	equal(t, "text", result.out, "tools/sizes: 1 file in 3 repositories, 66 lines to save\n"+
		"      66  sizes.ts: bakery, cinema, harbor\n\n"+
		"shallowlint: 1 copied file in 3 repositories, 66 lines to save\n")

	result = runCLI("copies", "--all", filepath.Join(root, "bakery"), filepath.Join(root, "cinema"))
	equal(t, "every place", strings.Split(result.out, "\n")[1],
		"      33  sizes.ts: bakery/tools/sizes/src/sizes.ts, cinema/tools/sizes/src/sizes.ts")

	var groups []copies.Group
	if err := json.Unmarshal([]byte(runCLI("copies", "--json", root).out), &groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Saved != 66 || len(groups[0].Families[0].Copies) != 3 {
		t.Errorf("groups %+v", groups)
	}
}

func TestCopiesNeedsRepositories(t *testing.T) {
	root := checkouts(t, "a.ts", sizes(3), "bakery")
	for _, tried := range []struct {
		folders []string
		err     string
	}{
		{nil, "copies takes the folders of the repositories, or one that holds them\n"},
		{[]string{root}, "one repository has no copies in another: name two or more\n"},
		{[]string{filepath.Join(root, "bakery", ".git")}, "no git repository at " + filepath.Join(root, "bakery", ".git") + "\n"},
	} {
		result := runCLI(append([]string{"copies"}, tried.folders...)...)
		if result.code != 2 || !strings.HasPrefix(result.err, tried.err) {
			t.Errorf("%q: %d %q", tried.folders, result.code, result.err)
		}
	}

	root = checkouts(t, "a.ts", sizes(3), "bakery", "cinema")
	if err := os.WriteFile(filepath.Join(root, "cinema", "shallowlint.config.json"), []byte(`{"exclude": 1}`), 0o666); err != nil {
		t.Fatal(err)
	}
	if result := runCLI("copies", root); result.code != 2 || !strings.HasPrefix(result.err, "config error: cinema: ") {
		t.Errorf("a wrong config: %d %q", result.code, result.err)
	}
}
