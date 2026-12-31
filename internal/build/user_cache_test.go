package build_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/veksa/shallowlint/internal/build"
)

func TestTheCacheOfARepositoryThatIsGoneIsDeleted(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(name, home)
	}
	exists := func(name string) bool {
		_, err := os.Stat(name)
		return err == nil
	}
	kept := func(root string) string {
		folder := build.UserCacheDir(root)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(folder, "kotlin.model.json"), "{}")
		return folder
	}
	here, gone := t.TempDir(), filepath.Join(t.TempDir(), "worktree")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	ofHere, ofGone, recent, old := kept(here), kept(gone), kept("/written/lately"), kept("/written/long/ago")
	past := time.Now().Add(-40 * 24 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(old), "notes")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, past, past); err != nil {
		t.Fatal(err)
	}

	build.TidyUserCache(gone)
	if !exists(ofHere) || !exists(ofGone) || !exists(recent) || exists(old) || !exists(other) {
		t.Error("only what was written long ago, by a version that did not tell for whom, is to go")
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	build.TidyUserCache(here)
	if !exists(filepath.Join(ofHere, "kotlin.model.json")) || exists(ofGone) || !exists(recent) || !exists(other) {
		t.Error("the cache of the folder that is gone is to go, and no other")
	}
	unused := t.TempDir()
	if build.TidyUserCache(unused); exists(build.UserCacheDir(unused)) {
		t.Error("a repository that keeps nothing there got a folder")
	}
}
