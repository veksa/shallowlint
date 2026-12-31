package ratchet

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/rules"
)

// repository is an empty git repository and a function that writes files into it.
func repository(t *testing.T) (string, func(name, text string)) {
	t.Helper()
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "--quiet", "-b", "main")
	return repo, func(name, text string) {
		t.Helper()
		file := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func snapshotOf(t *testing.T, root string) string {
	t.Helper()
	commit, err := Snapshot(root)
	if err != nil {
		t.Fatal(err)
	}
	return commit
}

func TestSnapshotTakesTheWorkingTreeAndLeavesTheIndexAlone(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write(".gitignore", "ignored.ts\n")
	write("app/kept.ts", "kept")
	write("app/edited.ts", "1")
	write("app/deleted.ts", "1")
	write("app/staged.ts", "1")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	head := strings.TrimSpace(gitIn(t, repo, "rev-parse", "HEAD"))
	if got := snapshotOf(t, repo); got != head {
		t.Errorf("nothing changed: %s, HEAD is %s", got, head)
	}

	write("app/edited.ts", "2")
	write("app/staged.ts", "2")
	gitIn(t, repo, "add", "app/staged.ts")
	write("app/staged.ts", "3")
	if err := os.Remove(filepath.Join(repo, "app/deleted.ts")); err != nil {
		t.Fatal(err)
	}
	write("app/untracked.ts", "new")
	write("ignored.ts", "ignored")
	write("picture.bin", "a\x00b")
	write("large.txt", strings.Repeat("a", maxUntracked+1))
	write("tool/node_modules/lib/index.ts", "installed")
	status := gitIn(t, repo, "status", "--porcelain")

	commit := snapshotOf(t, filepath.Join(repo, "app"))
	if got := gitIn(t, repo, "status", "--porcelain"); got != status {
		t.Errorf("status\n%s\nwas\n%s", got, status)
	}
	if got := snapshotOf(t, repo); got != commit {
		t.Errorf("the same files gave %s, then %s", commit, got)
	}
	listed := strings.Fields(gitIn(t, repo, "ls-tree", "-r", "--name-only", commit))
	if want := []string{".gitignore", "app/edited.ts", "app/kept.ts", "app/staged.ts", "app/untracked.ts"}; !reflect.DeepEqual(listed, want) {
		t.Errorf("files %v", listed)
	}
	for file, want := range map[string]string{"app/edited.ts": "2", "app/staged.ts": "3", "app/untracked.ts": "new"} {
		if got := gitIn(t, repo, "show", commit+":"+file); got != want {
			t.Errorf("%s is %q", file, got)
		}
	}
	if parent := strings.TrimSpace(gitIn(t, repo, "rev-parse", commit+"^")); parent != head {
		t.Errorf("parent %s", parent)
	}

	changed, err := ChangedFiles(filepath.Join(repo, "app"), head, commit)
	if want := []string{"deleted.ts", "edited.ts", "staged.ts", "untracked.ts"}; err != nil || !reflect.DeepEqual(changed, want) {
		t.Errorf("changed %v, %v", changed, err)
	}
	if same, err := SameFiles(repo, head, commit); err != nil || same {
		t.Errorf("the same files: %v, %v", same, err)
	}
}

// Git tells an edit from the size and the time of a file, and reads the file only when it may have been written after the
// index was. An edit in the very second of the index must be read, though it keeps the size.
func TestSnapshotSeesAnEditInTheSecondOfTheIndex(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	gitIn(t, repo, "config", "core.trustCtime", "false")
	second := time.Now().Add(-time.Hour).Truncate(time.Second)
	at := func(name string) {
		t.Helper()
		if err := os.Chtimes(filepath.Join(repo, name), second, second); err != nil {
			t.Fatal(err)
		}
	}
	write("a.ts", "one")
	at("a.ts")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	at(".git/index")
	write("a.ts", "two")
	at("a.ts")
	if got := gitIn(t, repo, "show", snapshotOf(t, repo)+":a.ts"); got != "two" {
		t.Errorf("a.ts is %q", got)
	}
}

func TestSnapshotOfARepositoryInAnUnusualState(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write("a.ts", "1")
	first := snapshotOf(t, repo)
	if got := gitIn(t, repo, "show", first+":a.ts"); got != "1" {
		t.Errorf("before the first commit: %q", got)
	}

	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	gitIn(t, repo, "checkout", "--quiet", "-b", "side")
	write("a.ts", "side")
	gitIn(t, repo, "commit", "--quiet", "-am", "side")
	gitIn(t, repo, "checkout", "--quiet", "main")
	write("a.ts", "main")
	gitIn(t, repo, "commit", "--quiet", "-am", "main")
	if _, err := git.Line(repo, "merge", "--quiet", "side"); err == nil {
		t.Fatal("no conflict to test with")
	}
	commit := snapshotOf(t, repo)
	if got := gitIn(t, repo, "show", commit+":a.ts"); !strings.Contains(got, "<<<<<<<") {
		t.Errorf("a.ts is %q", got)
	}
	if !strings.Contains(gitIn(t, repo, "status", "--porcelain"), "UU a.ts") {
		t.Error("the conflict is gone from the index")
	}
}

func TestFindingsNowAreRememberedByTheFilesTheyWereFoundIn(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write("a.ts", "1")
	runs := 0
	now := func(meanwhile func()) int {
		t.Helper()
		found, err := FindingsNow(repo, snapshotOf(t, repo), nil, "0.0.0", func() ([]rules.Finding, error) {
			runs++
			data, err := os.ReadFile(filepath.Join(repo, "a.ts"))
			if err != nil {
				return nil, err
			}
			if meanwhile != nil {
				meanwhile()
			}
			return []rules.Finding{finding("a", int(data[0]-'0'))}, nil
		})
		if err != nil || len(found) != 1 {
			t.Fatalf("%v, %v", found, err)
		}
		return found[0].Metric
	}
	if metric := now(nil); metric != 1 || runs != 1 {
		t.Errorf("first: %d after %d runs", metric, runs)
	}
	if metric := now(nil); metric != 1 || runs != 1 {
		t.Errorf("again: %d after %d runs", metric, runs)
	}
	// They are also what a comparison with a revision of the same files takes.
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	at, err := FindingsAt(repo, "HEAD", nil, "0.0.0", func(string) ([]rules.Finding, error) { runs++; return nil, nil })
	if err != nil || runs != 1 || !reflect.DeepEqual(at, []rules.Finding{finding("a", 1)}) {
		t.Errorf("at HEAD: %v, %v after %d runs", at, err, runs)
	}
	// A file changed while the check ran: whose findings they are is not known.
	write("a.ts", "2")
	if metric := now(func() { write("a.ts", "3") }); metric != 2 || runs != 2 {
		t.Errorf("edited: %d after %d runs", metric, runs)
	}
	write("a.ts", "2")
	if metric := now(nil); metric != 2 || runs != 3 {
		t.Errorf("not remembered: %d after %d runs", metric, runs)
	}
}
