package ratchet

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The client of a database that a generator makes is not in git, but the code is not understood without it.
func TestARevisionGetsWhatAGeneratorMade(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write(".gitignore", "client/\nmade.ts\n")
	write("app/a.ts", "old")
	write("app/shapes.json", "old")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	write("app/a.ts", "new")
	write("app/shapes.json", "new")
	write("app/added.ts", "new")
	write("app/[id]/made.ts", "made")
	write("app/client/index.d.ts", "made")
	write("app/client/engine.node", "made")
	write("shared/client/rows.d.ts", "made")

	root := filepath.Join(repo, "app")
	outside := []string{"../../other/index.d.ts", "../shared/client/rows.d.ts", "[id]/made.ts", "added.ts", "client/index.d.ts", "gone.ts", "shapes.json"}
	made := []string{"../shared/client/rows.d.ts", "[id]/made.ts", "client/index.d.ts"}
	read := func(folder string) map[string]string {
		texts := map[string]string{}
		if err := filepath.WalkDir(filepath.Dir(folder), func(file string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || strings.HasPrefix(entry.Name(), ".git") {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				t.Errorf("%s is a link", file)
			}
			data, err := os.ReadFile(file)
			texts[filepath.ToSlash(relative(folder, file))] = string(data)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return texts
	}
	want := map[string]string{"a.ts": "old", "shapes.json": "old"}
	for _, file := range made {
		want[file] = "made"
	}
	if err := At(root, "HEAD", outside, func(folder string) error {
		if got := read(folder); !reflect.DeepEqual(got, want) {
			t.Errorf("--at reads %v", got)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	runs := 0
	at := func(outside []string) Found {
		t.Helper()
		found, err := FindingsAt(root, "HEAD", outside, nil, "0.0.0", func(folder string) (Found, error) {
			runs++
			if got := read(folder); len(outside) > 0 && !reflect.DeepEqual(got, want) || len(outside) == 0 && len(got) != 2 {
				t.Errorf("with %v it reads %v", outside, got)
			}
			return Found{Outside: []string{"shapes.json"}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	// What was found before the generator ran is found again after; that is remembered, whether its files are there or not.
	for _, step := range []struct {
		outside []string
		runs    int
	}{{nil, 1}, {nil, 1}, {outside, 2}, {outside, 2}, {nil, 2}} {
		found := at(step.outside)
		if runs != step.runs {
			t.Errorf("%d runs, want %d", runs, step.runs)
		}
		if runs == 2 && !reflect.DeepEqual(found.Outside, append(made[:len(made):len(made)], "shapes.json")) {
			t.Errorf("outside %v", found.Outside)
		}
	}
	if list := gitIn(t, repo, "worktree", "list"); strings.Count(list, "\n") != 1 {
		t.Errorf("worktrees:\n%s", list)
	}
}
