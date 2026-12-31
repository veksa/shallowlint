package ratchet

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/installed"
)

// packageFolders are the `node_modules` folders of a checkout, relative to it: beside every package.json git knows of.
func packageFolders(checkout string) ([]string, error) {
	output, err := git.Call{Folder: checkout}.Run("ls-files", "--cached", "--others", "--exclude-standard", "-z", "--",
		"package.json", "*/package.json")
	if err != nil {
		return nil, fail("%s", err)
	}
	return installed.Folders(checkout, strings.Split(string(output), "\x00")), nil
}

// linkPackages makes a `node_modules` folder in the worktree with links to the packages the checkout has in the same
// place. A link that leads into the repository itself is one of its own packages, as workspaces install them: in the
// worktree it leads to the package as it was at that revision, or is left out when there was none. Linked back into
// the checkout, its code would be no part of the worktree, and every use of one package by another would be lost.
func linkPackages(checkout, tree, folder string) error {
	if err := os.Mkdir(filepath.Join(tree, folder), 0o777); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(checkout, folder))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			// The package manager's own files, and the caches of tools: a run on the worktree has none to share.
			continue
		}
		inner := filepath.Join(folder, entry.Name())
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "@") {
			if err := linkPackages(checkout, tree, inner); err != nil {
				return err
			}
			continue
		}
		target := filepath.Join(checkout, inner)
		if entry.Type()&os.ModeSymlink != 0 {
			real, err := filepath.EvalSymlinks(target)
			if err != nil {
				continue
			}
			if own, ok := strings.CutPrefix(real, checkout+string(filepath.Separator)); ok && !installed.Inside(own) {
				target = filepath.Join(tree, own)
				if !exists(target) {
					continue
				}
			}
		}
		if err := os.Symlink(target, filepath.Join(tree, inner)); err != nil {
			return err
		}
	}
	return nil
}

func exists(file string) bool {
	_, err := os.Lstat(file)
	return err == nil
}
