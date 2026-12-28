// Package discover finds the files and the TypeScript projects of a repository; the other languages find their own
// projects among those files.
package discover

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/textorder"
)

var skippedFolders = map[string]bool{"node_modules": true, "dist": true, "build": true, "coverage": true, "Pods": true}

func git(root string, args []string, input string, hasInput bool) ([]byte, bool) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	if hasInput {
		cmd.Stdin = strings.NewReader(input)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	return out.Bytes(), true
}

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
	output, ok := git(absolute, []string{"ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "."}, "", false)
	if !ok {
		return RepositoryFiles{Root: absolute, Files: walk(absolute)}, nil
	}
	// The index keeps a file deleted from the working tree until the deletion is staged.
	deleted, _ := git(absolute, []string{"ls-files", "--deleted", "-z", "--", "."}, "", false)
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
	output, ok := git(repository.Root, []string{"check-attr", "-z", "--stdin", "linguist-generated"}, strings.Join(files, "\x00")+"\x00", true)
	if !ok {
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
