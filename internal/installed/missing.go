package installed

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/textorder"
)

const (
	// maxNamed is how many packages of a folder are named: one that was added is told from a folder nothing was
	// installed in, where only the number says something.
	maxNamed = 3
	// maxFolders is how many folders are listed.
	maxFolders = 8
)

// List tells in a few words which packages are missing where, by the folder that lacks them ("" for the root).
func List(missing map[string][]string) string {
	var folders []string
	for _, in := range slices.SortedFunc(maps.Keys(missing), textorder.CodeUnits) {
		if len(folders) == maxFolders {
			folders = append(folders, fmt.Sprintf("… %d more folders", len(missing)-maxFolders))
			break
		}
		names := slices.Compact(slices.SortedFunc(slices.Values(missing[in]), textorder.CodeUnits))
		what := strings.Join(names, ", ")
		if len(names) > maxNamed {
			what = fmt.Sprint(len(names))
		}
		if in == "" {
			in = "the root"
		}
		folders = append(folders, what+" in "+in)
	}
	return strings.Join(folders, "; ")
}
