package ratchet

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/installed"
)

const (
	// maxUntracked is the size of an untracked file a snapshot still takes: code is smaller, and what is bigger is data.
	maxUntracked = 1 << 20
	// maxUntrackedFiles is how many of them a snapshot takes: more are a folder somebody forgot to ignore.
	maxUntrackedFiles = 20_000
)

// Snapshot is the working tree as a commit no branch holds: the tracked files as they are now, and the untracked ones
// git does not ignore, for a check reads those too. The repository's index and files stay as they are. The same files
// over the same HEAD are the same commit, and HEAD itself when nothing differs from it.
func Snapshot(root string) (string, error) {
	paths, err := run(root, "rev-parse", "--show-toplevel", "--git-path", "index")
	if err != nil {
		return "", err
	}
	top, index, _ := strings.Cut(paths, "\n")
	if !filepath.IsAbs(index) {
		index = filepath.Join(root, index)
	}
	scratch, err := os.MkdirTemp("", "shallowlint-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	own := filepath.Join(scratch, "index")
	// A repository where nothing was ever staged has no index.
	if info, err := os.Stat(index); err == nil {
		if err := copyIndex(index, own, info.ModTime()); err != nil {
			return "", err
		}
	}
	aside := git.Call{Folder: top, Env: append(slices.Clone(signature), "GIT_INDEX_FILE="+own)}

	if _, err := aside.Run("add", "--update"); err != nil {
		return "", fail("%s", err)
	}
	untracked, err := aside.Run("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", fail("%s", err)
	}
	adding := aside
	if adding.Input = textFiles(top, untracked); len(adding.Input) > 0 {
		if _, err := adding.Run("update-index", "--add", "-z", "--stdin"); err != nil {
			return "", fail("%s", err)
		}
	}
	tree, err := aside.Run("write-tree")
	if err != nil {
		return "", fail("%s", err)
	}
	commit := []string{"commit-tree", string(bytes.TrimSpace(tree)), "-m", "shallowlint: the working tree"}
	// A repository with no commit yet has no HEAD.
	if head, err := run(top, "rev-parse", "HEAD", "HEAD^{tree}"); err == nil {
		head, files, _ := strings.Cut(head, "\n")
		if files == commit[1] {
			return head, nil
		}
		commit = append(commit, "-p", head)
	}
	sha, err := aside.Run(commit...)
	if err != nil {
		return "", fail("%s", err)
	}
	return string(bytes.TrimSpace(sha)), nil
}

// copyIndex keeps the time the index was written: git reads the files written since, whose size and time may tell no edit.
func copyIndex(from, to string, written time.Time) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.WriteFile(to, data, 0o600); err != nil {
		return err
	}
	return os.Chtimes(to, written, written)
}

// signature is whose commit a snapshot is, and when: nobody's, at one moment, so that it depends on the files alone.
var signature = []string{
	"GIT_AUTHOR_NAME=shallowlint", "GIT_AUTHOR_EMAIL=shallowlint@localhost", "GIT_AUTHOR_DATE=1000000000 +0000",
	"GIT_COMMITTER_NAME=shallowlint", "GIT_COMMITTER_EMAIL=shallowlint@localhost", "GIT_COMMITTER_DATE=1000000000 +0000",
}

// textFiles keeps, of a list of files ended by NUL each, the small ones that are text.
func textFiles(top string, files []byte) []byte {
	var kept []byte
	count := 0
	for _, file := range strings.Split(string(files), "\x00") {
		// A folder is a repository of its own.
		if file == "" || strings.HasSuffix(file, "/") || installed.Inside(file) ||
			!isText(filepath.Join(top, filepath.FromSlash(file))) {
			continue
		}
		if count++; count > maxUntrackedFiles {
			break
		}
		kept = append(append(kept, file...), 0)
	}
	return kept
}

// isText looks for a NUL near the start of a file, as git does.
func isText(file string) bool {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxUntracked {
		return false
	}
	handle, err := os.Open(file)
	if err != nil {
		return false
	}
	defer handle.Close()
	head := make([]byte, 8000)
	n, _ := io.ReadFull(handle, head)
	return bytes.IndexByte(head[:n], 0) < 0
}

// SameFiles tells whether two revisions hold the same files.
func SameFiles(root, one, other string) (bool, error) {
	trees, err := run(root, "rev-parse", one+"^{tree}", other+"^{tree}")
	if err != nil {
		return false, err
	}
	first, second, _ := strings.Cut(trees, "\n")
	return first == second, nil
}

// ChangedFiles are the files under root that differ between two revisions, relative to root.
func ChangedFiles(root, from, to string) ([]string, error) {
	output, err := git.Call{Folder: root}.Run("diff", "--name-only", "--no-renames", "--relative", "-z", from, to)
	if err != nil {
		return nil, fail("%s", err)
	}
	files := strings.Split(string(output), "\x00")
	return files[:len(files)-1], nil
}
