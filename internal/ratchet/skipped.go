package ratchet

import (
	"path"
	"regexp"
	"strings"

	"github.com/veksa/shallowlint/internal/rules"
)

// joint is what stands between the files and the modules a key names.
var joint = regexp.MustCompile(`<-|[+#]`)

// skipped tells the keys of findings in the code that was not read, or not in full, for lack of a frontend or of
// packages. They say nothing here, neither that the finding is there nor that it is gone: a check that has them tells. A
// key names a file, or the module it makes: its path without the extension, or its folder.
func (f Found) skipped() func(key string) bool {
	places := map[string]bool{}
	for _, file := range f.Unread {
		places[file] = true
		places[strings.TrimSuffix(file, path.Ext(file))] = true
		if folder := path.Dir(file); folder != "." {
			places[folder] = true
		}
	}
	return func(key string) bool {
		if len(places) == 0 {
			return false
		}
		rule, named, _ := strings.Cut(key, ":")
		if rule == string(rules.TwinConstant) {
			// A value is looked for in every language, and the one that was not read may own it.
			return true
		}
		starts, ends := []int{0}, []int{}
		for _, at := range joint.FindAllStringIndex(named, -1) {
			starts, ends = append(starts, at[1]), append(ends, at[0])
		}
		ends = append(ends, len(named))
		// A name may hold a plus of its own, as in `String+Trim.swift`.
		for i, start := range starts {
			for _, end := range ends[i:] {
				if places[named[start:end]] {
					return true
				}
			}
		}
		return false
	}
}
