package ratchet

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/git"
)

// made is what generators made in a folder and its code reads, such as the client of a database: git ignores it, so a
// checkout comes without it, and what the code does with it would not be understood there.
type made struct {
	root string
	// files are the ones the code reads, relative to root.
	files []string
	// sources are what to copy for them: a file, or its whole folder when git ignores that.
	sources []string
}

// maxPathspecs is how many files git is asked about at once: a command line has an end.
const maxPathspecs = 200

func (p place) madeOf(outside []string) (made, error) {
	found := made{root: filepath.Join(p.top, p.prefix)}
	for files := range slices.Chunk(outside, maxPathspecs) {
		output, err := git.Call{Folder: found.root}.Run(slices.Concat([]string{"--literal-pathspecs", "ls-files", "--others", "--ignored",
			"--exclude-standard", "--directory", "-z", "--"}, files)...)
		if err != nil {
			return made{}, fail("%s", err)
		}
		// A folder it ignores whole ends with a slash.
		ignored := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00")
		for _, file := range files {
			switch {
			case slices.Contains(ignored, file):
				found.sources = append(found.sources, file)
			case slices.ContainsFunc(ignored, func(folder string) bool { return strings.HasSuffix(folder, "/") && strings.HasPrefix(file, folder) }):
				found.sources = append(found.sources, path.Dir(file))
			default:
				continue
			}
			found.files = append(found.files, file)
		}
	}
	return found, nil
}

// readable are the files a program reads. A generator may put engines and archives beside them.
var readable = regexp.MustCompile(`\.(?:[cm]?tsx?|[cm]?jsx?|json)$`)

// maxReadable is the size of a file still copied: what is bigger is data.
const maxReadable = 64 << 20

// copyTo puts it in the same folder of another checkout. Links would lead back: what a generated file imports of the
// repository is looked for beside the file itself.
func (m made) copyTo(folder string) error {
	for _, source := range slices.Compact(m.sources) {
		err := filepath.WalkDir(filepath.Join(m.root, source), func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "node_modules" {
					return fs.SkipDir
				}
				return nil
			}
			target := filepath.Join(folder, relative(m.root, file))
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > maxReadable || !readable.MatchString(file) || exists(target) {
				return err
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o666)
		})
		// Made anew at this very moment: the check goes on with what is there.
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
