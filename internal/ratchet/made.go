package ratchet

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/git"
)

// made is what generators made in a folder and its code reads, such as the client of a database: git ignores it, so a
// checkout comes without it, and what the code does with it would not be understood there.
type made struct {
	root string
	// files are relative to root, which "../" may lead out of, but not out of the repository.
	files []string
}

// maxPathspecs is how many files git is asked about at once: a command line has an end.
const maxPathspecs = 200

// madeOf finds what generators made among the files outside every project that the code reads.
func (p place) madeOf(outside []string) (made, error) {
	found := made{root: filepath.Join(p.top, p.prefix)}
	// Git fails for a path outside its repository, such as a file of a package linked from another one.
	inside := slices.DeleteFunc(slices.Clone(outside), func(file string) bool {
		below, err := filepath.Rel(p.top, filepath.Join(found.root, file))
		return filepath.IsAbs(file) || err != nil || !filepath.IsLocal(below)
	})
	for files := range slices.Chunk(inside, maxPathspecs) {
		output, err := git.Call{Folder: found.root}.Run(slices.Concat([]string{"--literal-pathspecs", "ls-files", "--others", "--ignored",
			"--exclude-standard", "-z", "--"}, files)...)
		if err != nil {
			return made{}, fail("%s", err)
		}
		found.files = append(found.files, strings.FieldsFunc(string(output), func(r rune) bool { return r == 0 })...)
	}
	return found, nil
}

// copyTo puts the files in the same folder of another checkout. Links would lead back: what a generated file imports of
// the repository is looked for beside the file itself.
func (m made) copyTo(folder string) error {
	for _, file := range m.files {
		target := filepath.Join(folder, file)
		if exists(target) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(m.root, file))
		if os.IsNotExist(err) {
			continue // Made anew at this very moment: the check goes on with what is there.
		} else if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o666); err != nil {
			return err
		}
	}
	return nil
}
