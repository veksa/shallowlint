// Package installed tells which packages a package manager has put in the `node_modules` folders of a repository. Names
// mean something through them, and no file of the repository changes with them.
package installed

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Folders are the `node_modules` folders beside the package.json files among files, relative to root as files are.
func Folders(root string, files []string) []string {
	var folders []string
	for _, manifest := range files {
		if path.Base(manifest) != "package.json" || Inside(manifest) {
			continue
		}
		folder := filepath.Join(filepath.FromSlash(path.Dir(manifest)), "node_modules")
		if isFolder(filepath.Join(root, folder)) {
			folders = append(folders, folder)
		}
	}
	slices.Sort(folders)
	return slices.Compact(folders)
}

// Inside tells whether a path of the repository lies in a `node_modules`: a package manager's, not its code.
func Inside(file string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(file), "/"), "node_modules")
}

// state are the files a package manager writes about what it installed.
var state = []string{".package-lock.json", ".yarn-state.yml", ".yarn-integrity", ".modules.yaml"}

// Packages is a hash of the packages in the folders and in the ones above root, where an import is looked for too: their
// names, and the package managers' own records of the versions.
func Packages(root string, folders []string) string {
	hash := sha256.New()
	add := func(text string) { hash.Write(append([]byte(text), 0)) }
	for _, folder := range slices.Concat(folders, above(root)) {
		add(folder)
		for _, entry := range names(filepath.Join(root, folder)) {
			if strings.HasPrefix(entry, ".") {
				continue
			}
			add(entry)
			if strings.HasPrefix(entry, "@") {
				for _, inner := range names(filepath.Join(root, folder, entry)) {
					add(inner)
				}
			}
		}
		for _, name := range state {
			if data, err := os.ReadFile(filepath.Join(root, folder, name)); err == nil {
				sum := sha256.Sum256(data)
				hash.Write(sum[:])
			}
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func above(root string) []string {
	var folders []string
	for up := ".."; ; up = filepath.Join("..", up) {
		folder := filepath.Join(root, up)
		if isFolder(filepath.Join(folder, "node_modules")) {
			folders = append(folders, filepath.Join(up, "node_modules"))
		}
		if folder == filepath.Dir(folder) {
			return folders
		}
	}
}

func isFolder(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func names(folder string) []string {
	entries, _ := os.ReadDir(folder)
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}
