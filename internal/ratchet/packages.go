package ratchet

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/git"
)

// packageFolders are the `node_modules` folders of a checkout, relative to it: beside every package.json git knows of.
func packageFolders(checkout string) ([]string, error) {
	output, err := git.Call{Folder: checkout}.Run("ls-files", "--cached", "--others", "--exclude-standard", "-z", "--",
		"package.json", "*/package.json")
	if err != nil {
		return nil, fail("%s", err)
	}
	var folders []string
	for _, manifest := range strings.Split(string(output), "\x00") {
		if path.Base(manifest) != "package.json" || inNodeModules(manifest) {
			continue
		}
		folder := filepath.Join(filepath.FromSlash(path.Dir(manifest)), "node_modules")
		if info, err := os.Stat(filepath.Join(checkout, folder)); err == nil && info.IsDir() {
			folders = append(folders, folder)
		}
	}
	slices.Sort(folders)
	return slices.Compact(folders), nil
}

// inNodeModules tells whether a path of the repository lies in a `node_modules`: a package manager's, not its code.
func inNodeModules(file string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(file), "/"), "node_modules")
}

// state are the files a package manager writes about what it installed.
var state = []string{".package-lock.json", ".yarn-state.yml", ".yarn-integrity", ".modules.yaml"}

// installed is a hash of the packages in `node_modules` folders of a checkout: their names, and the package managers'
// own records of the versions.
func installed(checkout string, folders []string) string {
	hash := sha256.New()
	add := func(text string) { hash.Write(append([]byte(text), 0)) }
	for _, folder := range folders {
		add(folder)
		for _, entry := range names(filepath.Join(checkout, folder)) {
			if strings.HasPrefix(entry, ".") {
				continue
			}
			add(entry)
			if strings.HasPrefix(entry, "@") {
				for _, inner := range names(filepath.Join(checkout, folder, entry)) {
					add(inner)
				}
			}
		}
		for _, name := range state {
			if data, err := os.ReadFile(filepath.Join(checkout, folder, name)); err == nil {
				sum := sha256.Sum256(data)
				hash.Write(sum[:])
			}
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func names(folder string) []string {
	entries, _ := os.ReadDir(folder)
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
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
			if own, ok := strings.CutPrefix(real, checkout+string(filepath.Separator)); ok && !inNodeModules(own) {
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
