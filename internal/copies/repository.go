package copies

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/genheader"
)

// Repository is a checkout with the source files of its own code: no tests, nothing generated, no code of others.
type Repository struct {
	Name  string
	Root  string
	Files []string
}

// Folders are the repositories a folder stands for: itself, or those right in it.
func Folders(folder string) []string {
	if isRepository(folder) {
		return []string{folder}
	}
	entries, _ := os.ReadDir(folder)
	var found []string
	for _, entry := range entries {
		if inner := filepath.Join(folder, entry.Name()); entry.IsDir() && isRepository(inner) {
			found = append(found, inner)
		}
	}
	return found
}

func isRepository(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, ".git"))
	return err == nil
}

// notOwn are the folders of code others wrote, and the tests of the languages whose names discover does not know.
var notOwn = regexp.MustCompile(`(?:^|/)(?:vendor|third_party|Pods|\.yarn|testdata|fixtures|tests?|[^/]*Tests)/|` +
	`_test\.(?:go|py)$|(?:^|/)(?:test_[^/]*|conftest)\.py$|Tests?\.(?:swift|kts?|cs)$`)

// Open reads what a repository holds. Its config tells which files are not its own code.
func Open(root string) (Repository, error) {
	loaded, err := config.Load(root)
	if err != nil {
		return Repository{}, err
	}
	listed, err := discover.ListFiles(root)
	if err != nil {
		return Repository{}, err
	}
	excluded, generated := config.GlobMatcher(loaded.Config.Exclude), config.GlobMatcher(loaded.Config.Generated)
	tests := config.GlobMatcher(loaded.Config.Tests)
	files := slices.DeleteFunc(listed.Files, func(file string) bool {
		return clones.Language(file) == "" || notOwn.MatchString(file) || discover.IsTestFile(file) || excluded(file) || tests(file) ||
			generated(file) || discover.GeneratedByPath(file) != "" || hasGeneratedHeader(listed.Root, file)
	})
	marked := discover.MarkedGenerated(listed, files)
	files = slices.DeleteFunc(files, func(file string) bool { return marked[file] })
	return Repository{Name: filepath.Base(listed.Root), Root: listed.Root, Files: files}, nil
}

func hasGeneratedHeader(root, file string) bool {
	opened, err := os.Open(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return false
	}
	defer opened.Close()
	head := make([]byte, 4096)
	read, _ := opened.Read(head)
	return genheader.Has([]byte(strings.TrimPrefix(string(head[:read]), "\uFEFF")))
}
