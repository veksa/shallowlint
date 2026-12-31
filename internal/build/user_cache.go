package build

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	// ownerFile, in a folder of the user's cache, has the path of the repository the folder is for.
	ownerFile = "root"
	// maxUnowned is how long a folder without one is kept: versions before 0.6.1 did not write it.
	maxUnowned = 30 * 24 * time.Hour
)

var ownFolder = regexp.MustCompile(`^[0-9a-f]{16}$`)

// UserCacheDir is the folder of a repository in the user's cache, for one with no node_modules, as Gradle ones are; ""
// when the user has none.
func UserCacheDir(root string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(dir, "shallowlint", hex.EncodeToString(sum[:8]))
}

// TidyUserCache notes whose the folder of a repository in the user's cache is, when there is one, and deletes the folders
// of repositories that are gone: a worktree is removed after its work, and nothing else would clear what it left.
func TidyUserCache(root string) {
	own := UserCacheDir(root)
	if own == "" {
		return
	}
	if _, err := os.Stat(own); err != nil {
		return
	}
	if os.WriteFile(filepath.Join(own, ownerFile), []byte(root), 0o666) != nil {
		return
	}
	folders, _ := os.ReadDir(filepath.Dir(own))
	for _, folder := range folders {
		if name := filepath.Join(filepath.Dir(own), folder.Name()); folder.IsDir() && ownFolder.MatchString(folder.Name()) && isLeft(name) {
			os.RemoveAll(name)
		}
	}
}

// isLeft: the repository a folder of the cache is for is gone.
func isLeft(folder string) bool {
	owner, err := os.ReadFile(filepath.Join(folder, ownerFile))
	if err != nil {
		info, err := os.Stat(folder)
		return err == nil && time.Since(info.ModTime()) > maxUnowned
	}
	_, err = os.Stat(string(owner))
	return os.IsNotExist(err)
}
