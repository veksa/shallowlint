// Package discover finds the files and the TypeScript projects of a repository; the other languages find their own
// projects among those files.
package discover

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/textorder"
)

var skippedFolders = map[string]bool{"node_modules": true, "dist": true, "build": true, "coverage": true, "Pods": true}

func walk(root string) []string {
	var files []string
	pending := []string{""}
	for len(pending) > 0 {
		folder := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		entries, err := os.ReadDir(filepath.Join(root, folder))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") && name != ".gitattributes" {
				continue
			}
			relative := name
			if folder != "" {
				relative = folder + "/" + name
			}
			// A symlink is neither a file nor a folder: it is not followed.
			switch {
			case entry.Type().IsDir():
				if !skippedFolders[name] {
					pending = append(pending, relative)
				}
			case entry.Type().IsRegular():
				files = append(files, relative)
			}
		}
	}
	slices.SortFunc(files, textorder.CodeUnits)
	return files
}

// RepositoryFiles are the files of a repository as git sees them.
type RepositoryFiles struct {
	// Root is the absolute path the files are relative to.
	Root string
	// Files are relative to Root, with / separators, sorted.
	Files []string
	// Git tells whether .gitattributes can be asked.
	Git bool
}

// ListFiles lists tracked plus untracked but not ignored files that are in the working tree; outside git, a walk stands in.
func ListFiles(root string) (RepositoryFiles, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return RepositoryFiles{}, err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return RepositoryFiles{}, err
	}
	output, err := git.Call{Folder: absolute}.Run("ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", ".")
	if err != nil {
		return RepositoryFiles{Root: absolute, Files: walk(absolute)}, nil
	}
	// The index keeps a file deleted from the working tree until the deletion is staged.
	deleted, _ := git.Call{Folder: absolute}.Run("ls-files", "--deleted", "-z", "--", ".")
	seen := map[string]bool{}
	for _, file := range strings.Split(string(deleted), "\x00") {
		seen[file] = true
	}
	var files []string
	for _, file := range strings.Split(string(output), "\x00") {
		if file == "" || seen[file] {
			continue
		}
		seen[file] = true
		if slices.Contains(strings.Split(file, "/"), "node_modules") {
			continue
		}
		files = append(files, file)
	}
	slices.SortFunc(files, textorder.CodeUnits)
	return RepositoryFiles{Root: absolute, Files: files, Git: true}, nil
}

// MarkedGenerated returns the files .gitattributes marks linguist-generated.
func MarkedGenerated(repository RepositoryFiles, files []string) map[string]bool {
	marked := map[string]bool{}
	if !repository.Git || len(files) == 0 {
		return marked
	}
	output, err := git.Call{Folder: repository.Root, Input: []byte(strings.Join(files, "\x00") + "\x00")}.Run("check-attr", "-z", "--stdin", "linguist-generated")
	if err != nil {
		return marked
	}
	fields := strings.Split(string(output), "\x00")
	for index := 0; index+2 < len(fields); index += 3 {
		if value := fields[index+2]; value == "set" || value == "true" {
			marked[fields[index]] = true
		}
	}
	return marked
}
