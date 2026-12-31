// Package copies finds the code that stands in several repositories: files carried from one project to the next, whole
// or in part, and single functions. A check compares the code of one repository; this compares repositories, to find
// what a package they share could hold.
package copies

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/model"
)

// Group is what stands in one folder: the files that would make one package together.
type Group struct {
	Folder string `json:"folder"`
	// Saved is how many lines go when one copy of each file stays.
	Saved        int      `json:"saved"`
	Repositories []string `json:"repositories"`
	Families     []Family `json:"families"`
}

// Family is one piece of code that stands in two repositories or more.
type Family struct {
	// Name is the name most of the files have, or the function's.
	Name string `json:"name"`
	// Saved is how many lines go when one copy stays.
	Saved  int    `json:"saved"`
	Copies []Copy `json:"copies"`
	// Functions are the names of the functions with the same body in two of the copies; none for a family that is one
	// function.
	Functions []string `json:"functions,omitempty"`
}

// Copy is one of the places.
type Copy struct {
	Repository string `json:"repository"`
	File       string `json:"file"`
	// Line is where the function stands, for a family that is one function.
	Line int `json:"line,omitempty"`
	// Lines are those of the file or the function, Same how many of them an earlier copy has too.
	Lines int `json:"lines"`
	Same  int `json:"same"`
}

const (
	// kinPercent is the part of the smaller file's functions two files must share to be one file in two repositories;
	// two of one name are with less, kinTokens.
	kinPercent = 40
	kinTokens  = 100
	// minFunction is the fewest tokens of a function that is worth a family of its own.
	minFunction = 100
	// minSaved is the fewest lines worth a package.
	minSaved = 10
)

// source is a file of one of the repositories.
type source struct {
	clones.Code
	repository int
	// outer is, for each body, the one it is in, or -1.
	outer []int
	// hashes are the bodies by their fingerprint, tokens those of the bodies that are in no other.
	hashes map[string][]int
	tokens int
}

// Find tells what the repositories have in common, by the folder it is in, what saves the most lines first.
func Find(repositories []Repository) []Group {
	var files []*source
	for at, repository := range repositories {
		for _, code := range clones.Read(repository.Root, repository.Files) {
			if code.Tokens > 0 {
				files = append(files, newSource(code, at))
			}
		}
	}
	f := finder{repositories: repositories, files: files}
	return byFolder(append(f.fileFamilies(), f.functionFamilies()...))
}

func byFolder(families []Family) []Group {
	groups := map[string]*Group{}
	for _, family := range families {
		if family.Saved < minSaved {
			continue
		}
		folders := make([]string, len(family.Copies))
		for i, copied := range family.Copies {
			folders[i] = unit(path.Dir(copied.File))
		}
		folder := most(folders)
		group := groups[folder]
		if group == nil {
			group = &Group{Folder: folder}
			groups[folder] = group
		}
		group.Saved += family.Saved
		group.Families = append(group.Families, family)
		for _, copied := range family.Copies {
			if !slices.Contains(group.Repositories, copied.Repository) {
				group.Repositories = append(group.Repositories, copied.Repository)
			}
		}
	}
	list := make([]Group, 0, len(groups))
	for _, group := range groups {
		slices.Sort(group.Repositories)
		slices.SortFunc(group.Families, func(a, b Family) int { return cmp.Or(b.Saved-a.Saved, strings.Compare(a.Name, b.Name)) })
		list = append(list, *group)
	}
	slices.SortFunc(list, func(a, b Group) int { return cmp.Or(b.Saved-a.Saved, strings.Compare(a.Folder, b.Folder)) })
	return list
}

// unit is the folder a file belongs to: above those that hold the parts of a package (`tools/routing/src/_helpers`). An
// app's own (`admin/src/_components`) stay: they are not parts of one thing.
func unit(folder string) string {
	above := folder
	for strings.HasPrefix(path.Base(above), "_") || path.Base(above) == "src" {
		above = path.Dir(above)
	}
	if strings.Contains(above, "/") {
		return above
	}
	return folder
}

// most is the text that comes most often, the first by its letters among equals.
func most(texts []string) string {
	counts := map[string]int{}
	for _, text := range texts {
		counts[text]++
	}
	best := texts[0]
	for text, count := range counts {
		if count > counts[best] || count == counts[best] && text < best {
			best = text
		}
	}
	return best
}

func newSource(code clones.Code, repository int) *source {
	s := &source{Code: code, repository: repository, outer: make([]int, len(code.Bodies)), hashes: map[string][]int{}}
	for i, body := range code.Bodies {
		s.outer[i] = -1
		for j, other := range code.Bodies {
			if i != j && holds(other, body) && (s.outer[i] < 0 || holds(code.Bodies[s.outer[i]], other)) {
				s.outer[i] = j
			}
		}
		if s.outer[i] < 0 {
			s.tokens += body.Tokens
		}
		s.hashes[body.Hash] = append(s.hashes[body.Hash], i)
	}
	return s
}

func holds(outer, inner model.Body) bool {
	return outer.Tokens > inner.Tokens && outer.Line <= inner.Line && inner.EndLine <= outer.EndLine
}

type finder struct {
	repositories []Repository
	files        []*source
	// family is the family each file is in, by its first file.
	family []int
}

// fileFamilies are the files that are one in several repositories.
func (f *finder) fileFamilies() []Family {
	f.family = make([]int, len(f.files))
	for i := range f.family {
		f.family[i] = i
	}
	for _, pair := range f.pairs() {
		if a, b := f.first(pair[0]), f.first(pair[1]); a != b && f.kin(pair[0], pair[1]) {
			f.family[max(a, b)] = min(a, b)
		}
	}
	members := map[int][]int{}
	for i := range f.files {
		members[f.first(i)] = append(members[f.first(i)], i)
	}
	var families []Family
	for i := range f.files {
		if f.family[i] == i && f.apart(members[i]) {
			families = append(families, f.fileFamily(members[i]))
		} else if f.family[i] == i {
			// Copies within one repository are what its own check reports.
			for _, member := range members[i] {
				f.family[member] = -1
			}
		}
	}
	return families
}

func (f *finder) first(i int) int {
	for f.family[i] != i {
		i = f.family[i]
	}
	return i
}

// apart: the files are of two repositories or more.
func (f *finder) apart(files []int) bool {
	return slices.ContainsFunc(files, func(i int) bool { return f.files[i].repository != f.files[files[0]].repository })
}

// pairs are the files of different repositories that share a body or are the same as a whole.
func (f *finder) pairs() [][2]int {
	places := map[string][]int{}
	for i, file := range f.files {
		if file.Tokens >= clones.Floor {
			places["="+file.Hash] = append(places["="+file.Hash], i)
		}
		for hash := range file.hashes {
			places[hash] = append(places[hash], i)
		}
	}
	seen := map[[2]int]bool{}
	var pairs [][2]int
	for _, files := range places {
		for at, a := range files {
			for _, b := range files[at+1:] {
				if pair := [2]int{a, b}; f.files[a].repository != f.files[b].repository && !seen[pair] {
					seen[pair] = true
					pairs = append(pairs, pair)
				}
			}
		}
	}
	return pairs
}

// kin: the two files are one that was carried from one repository to the other, whatever was changed in it since.
func (f *finder) kin(a, b int) bool {
	one, other := f.files[a], f.files[b]
	if one.Hash == other.Hash {
		return true
	}
	shared := 0
	for i, body := range one.Bodies {
		// A body inside a shared one is shared with it.
		if len(other.hashes[body.Hash]) > 0 && (one.outer[i] < 0 || len(other.hashes[one.Bodies[one.outer[i]].Hash]) == 0) {
			shared += body.Tokens
		}
	}
	return shared*100 >= kinPercent*min(one.tokens, other.tokens) ||
		shared >= kinTokens && path.Base(one.File) == path.Base(other.File)
}

func (f *finder) fileFamily(members []int) Family {
	var family Family
	var names []string
	seen, functions := map[string]bool{}, map[string]bool{}
	for _, member := range members {
		file := f.files[member]
		names = append(names, path.Base(file.File))
		copied := Copy{Repository: f.repositories[file.repository].Name, File: file.File, Lines: file.Lines}
		until := 0
		for _, body := range file.Bodies {
			if !seen[body.Hash] {
				continue
			}
			if body.Name != "" {
				functions[body.Name] = true
			}
			if body.EndLine > until {
				copied.Same += body.EndLine - max(body.Line-1, until)
				until = body.EndLine
			}
		}
		if seen[file.Hash] {
			copied.Same = file.Lines
		}
		seen[file.Hash] = true
		for _, body := range file.Bodies {
			seen[body.Hash] = true
		}
		family.Saved += copied.Same
		family.Copies = append(family.Copies, copied)
	}
	family.Name = most(names)
	family.Functions = slices.Sorted(maps.Keys(functions))
	return family
}

// place is a body of a file.
type place struct{ file, body int }

// functionFamilies are the functions that stand in files that are otherwise different.
func (f *finder) functionFamilies() []Family {
	places := map[string][]place{}
	var order []string
	for i, file := range f.files {
		for at, body := range file.Bodies {
			if body.Tokens < minFunction {
				continue
			}
			if places[body.Hash] == nil {
				order = append(order, body.Hash)
			}
			places[body.Hash] = append(places[body.Hash], place{i, at})
		}
	}
	// A function in one that is copied too goes with it.
	inside := func(p place) bool {
		outer := f.files[p.file].outer[p.body]
		return outer >= 0 && len(places[f.files[p.file].Bodies[outer].Hash]) > 1
	}
	var families []Family
	for _, hash := range order {
		if at := places[hash]; f.loose(at) && slices.ContainsFunc(at, func(p place) bool { return !inside(p) }) {
			families = append(families, f.functionFamily(at))
		}
	}
	return families
}

// loose: the places are of several repositories, and not all in the files of one family.
func (f *finder) loose(places []place) bool {
	files := make([]int, len(places))
	for i, p := range places {
		files[i] = p.file
	}
	return f.apart(files) && slices.ContainsFunc(files, func(i int) bool {
		return f.family[i] < 0 || f.family[files[0]] < 0 || f.first(i) != f.first(files[0])
	})
}

func (f *finder) functionFamily(places []place) Family {
	var family Family
	for i, p := range places {
		file := f.files[p.file]
		body := file.Bodies[p.body]
		copied := Copy{Repository: f.repositories[file.repository].Name, File: body.File, Line: body.Line, Lines: body.EndLine - body.Line + 1}
		if i > 0 {
			copied.Same = copied.Lines
		}
		if family.Name == "" {
			family.Name = body.Name
		}
		family.Saved += copied.Same
		family.Copies = append(family.Copies, copied)
	}
	return family
}
