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
	write("app/client/inner/types.d.ts", "made")
	write("app/client/engine.node", "made")
	write("app/client/node_modules/tool/index.js", "installed")

	root := filepath.Join(repo, "app")
	outside := []string{"[id]/made.ts", "added.ts", "client/index.d.ts", "gone.ts", "shapes.json"}
	want := map[string]string{"a.ts": "old", "shapes.json": "old", "[id]/made.ts": "made", "client/index.d.ts": "made", "client/inner/types.d.ts": "made"}
	read := func(folder string) map[string]string {
		texts := map[string]string{}
		if err := filepath.WalkDir(folder, func(file string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			data, err := os.ReadFile(file)
			texts[filepath.ToSlash(relative(folder, file))] = string(data)
			if entry.Type()&os.ModeSymlink != 0 {
				t.Errorf("%s is a link", file)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return texts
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
			got := read(folder)
			if _, ok := got["client/index.d.ts"]; ok != (len(outside) > 0) {
				t.Errorf("with %v it reads %v", outside, got)
			}
			return Found{Outside: []string{"shapes.json"}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	// Found before the generator ran, it is found again after; and is remembered then, with what the files are now or not.
	at(nil)
	at(nil)
	if runs != 1 {
		t.Errorf("%d runs before the generator", runs)
	}
	for range 2 {
		if found := at(outside); runs != 2 || !reflect.DeepEqual(found.Outside, []string{"[id]/made.ts", "client/index.d.ts", "shapes.json"}) {
			t.Errorf("%d runs, outside %v", runs, found.Outside)
		}
	}
	if at(nil); runs != 2 {
		t.Errorf("%d runs", runs)
	}
	if list := gitIn(t, repo, "worktree", "list"); strings.Count(list, "\n") != 1 {
		t.Errorf("worktrees:\n%s", list)
	}
}
