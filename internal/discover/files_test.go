package discover

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestAFileDeletedButNotStagedIsNotListed(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"kept.ts", "gone.test.ts"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("export {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.Remove(filepath.Join(root, "gone.test.ts")); err != nil {
		t.Fatal(err)
	}
	listed, err := ListFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"kept.ts"}; !slices.Equal(listed.Files, want) {
		t.Fatalf("listed %v, want %v", listed.Files, want)
	}
}
