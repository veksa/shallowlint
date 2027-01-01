package rules

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// duplicateCode reports function bodies copied into other files or within one: one finding for each set of bodies with
// the same tokens once names are renamed in order of first use and literals made one, and with most of the literals the
// same. Tests and test helpers are left out, and a copy inside a bigger copy already reported is not reported again.
func duplicateCode(c *context) []Finding {
	minTokens := max(c.config.Rules.DuplicateCode.MinTokens, clones.Floor)
	moduleOf := map[string]string{}
	for _, module := range c.model.Modules {
		for _, file := range module.Files {
			moduleOf[file] = module.ID
		}
	}
	classes := map[string][]model.Body{}
	for _, body := range c.model.Bodies {
		module := moduleOf[body.File]
		if body.Tokens < minTokens || c.facts.isTest(body.File) ||
			c.facts.languages[module] == "" && c.facts.isTestHelper(module) {
			continue
		}
		classes[body.Hash] = append(classes[body.Hash], body)
	}
	share := c.sharing()
	var sets [][]model.Body
	for _, class := range classes {
		for _, bodies := range split(share, class, func(body model.Body) string { return body.File }) {
			slices.SortFunc(bodies, func(a, b model.Body) int {
				return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line)
			})
			sets = append(sets, copiesOf(bodies)...)
		}
	}
	// The biggest first, so that the copies inside it are seen as covered.
	slices.SortFunc(sets, func(a, b []model.Body) int {
		return cmp.Or(b[0].Tokens-a[0].Tokens, textorder.Compare(a[0].File, b[0].File), a[0].Line-b[0].Line)
	})
	// Copies between the same files are one finding: a file copied whole is one thing to fix.
	reported := map[string][]model.Body{}
	groups := map[string][][]model.Body{}
	var order []string
	for _, bodies := range sets {
		if !slices.ContainsFunc(bodies, func(body model.Body) bool { return !covered(body, reported) }) {
			continue
		}
		for _, body := range bodies {
			reported[body.File] = append(reported[body.File], body)
		}
		key := strings.Join(filesOf(bodies), "+")
		if groups[key] == nil {
			order = append(order, key)
		}
		groups[key] = append(groups[key], bodies)
	}
	findings := make([]Finding, 0, len(order))
	for _, key := range order {
		if len(filesOf(groups[key][0])) == 1 {
			findings = append(findings, repeatedFinding(key, groups[key]))
		} else {
			findings = append(findings, duplicateFinding(key, groups[key]))
		}
	}
	return findings
}

// copiesOf cuts the bodies with the same tokens into the sets that are copies of one another.
func copiesOf(bodies []model.Body) [][]model.Body {
	var sets [][]model.Body
	for _, body := range bodies {
		at := slices.IndexFunc(sets, func(set []model.Body) bool { return clones.Copies(set[0].Literals, body.Literals) })
		if at < 0 {
			sets = append(sets, []model.Body{body})
		} else {
			sets[at] = append(sets[at], body)
		}
	}
	return slices.DeleteFunc(sets, func(set []model.Body) bool { return len(set) < 2 })
}

// sharing tells which files could share code: those of one package root, or of two package roots where one depends
// on the other or both depend on a third package of the repository. Copies between independent projects — two apps,
// each with its own package.json and lockfile — cannot move into a module both import.
type sharing struct {
	// dirs are the package roots, deepest first.
	dirs []string
	uses map[string]map[string]bool
}

func newSharing(roots []model.PackageRoot) sharing {
	s := sharing{uses: map[string]map[string]bool{}}
	for _, root := range roots {
		s.dirs = append(s.dirs, root.Dir)
		s.uses[root.Dir] = map[string]bool{}
		for _, used := range root.Uses {
			s.uses[root.Dir][used] = true
		}
	}
	slices.SortFunc(s.dirs, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	return s
}

// sharing tells which files of the model could share code. A package that has another one only for its tests, as the emulator
// of a service it is tried against, shares with it once its own code imports it: what ships could not find it otherwise.
func (c *context) sharing() sharing {
	s := newSharing(c.model.PackageRoots)
	imported := map[[2]string]bool{}
	for _, edge := range c.model.Imports {
		if c.facts.isTest(edge.File) || helperPath.MatchString(edge.File) || c.testHelper(edge.From) {
			continue
		}
		to := edge.To
		if !strings.HasPrefix(to, "package:") {
			to = s.rootOf(to + "/")
		}
		imported[[2]string{s.rootOf(edge.File), to}] = true
	}
	for _, root := range c.model.PackageRoots {
		for name, dir := range root.ForTests {
			if !imported[[2]string{root.Dir, dir}] && !imported[[2]string{root.Dir, "package:" + name}] {
				delete(s.uses[root.Dir], dir)
			}
		}
	}
	return s
}

// rootOf is the package root a file is in: the nearest folder with a package.json, or "" when none holds it.
func (s sharing) rootOf(file string) string {
	for _, dir := range s.dirs {
		if dir == "" || strings.HasPrefix(file, dir+"/") {
			return dir
		}
	}
	return ""
}

func (s sharing) related(a, b string) bool {
	if a == b || s.uses[a][b] || s.uses[b][a] {
		return true
	}
	for used := range s.uses[a] {
		if s.uses[b][used] {
			return true
		}
	}
	return false
}

// split cuts what is written in several files into the groups whose files could share code, joined through any pair that
// could.
func split[T any](s sharing, items []T, file func(T) string) [][]T {
	group := map[string]string{}
	var find func(string) string
	find = func(root string) string {
		if group[root] != root {
			group[root] = find(group[root])
		}
		return group[root]
	}
	var roots []string
	for _, item := range items {
		root := s.rootOf(file(item))
		if _, seen := group[root]; seen {
			continue
		}
		group[root] = root
		for _, other := range roots {
			if s.related(root, other) {
				group[find(root)] = find(other)
			}
		}
		roots = append(roots, root)
	}
	var order []string
	sets := map[string][]T{}
	for _, item := range items {
		at := find(s.rootOf(file(item)))
		if sets[at] == nil {
			order = append(order, at)
		}
		sets[at] = append(sets[at], item)
	}
	groups := make([][]T, 0, len(order))
	for _, at := range order {
		groups = append(groups, sets[at])
	}
	return groups
}

func filesOf(bodies []model.Body) []string {
	var files []string
	for _, body := range bodies {
		if !slices.Contains(files, body.File) {
			files = append(files, body.File)
		}
	}
	slices.SortFunc(files, textorder.Compare)
	return files
}

// covered: a body reported in the same file holds this one.
func covered(body model.Body, reported map[string][]model.Body) bool {
	return slices.ContainsFunc(reported[body.File], func(outer model.Body) bool {
		return outer.Line <= body.Line && body.EndLine <= outer.EndLine
	})
}

func shownName(body model.Body) string { return functionName(body.Name, body.Within) }

// functionName is how a function is shown: one with no name by the declaration it is in.
func functionName(name, within string) string {
	switch {
	case name != "":
		return name
	case within != "":
		return "a function in " + within
	}
	return "a function"
}

// duplicateFinding is the finding for the sets of copies between one set of files, anchored at the first copy in the
// first file.
func duplicateFinding(key string, sets [][]model.Body) Finding {
	files := filesOf(sets[0])
	var firsts []model.Body
	tokens := 0
	for _, bodies := range sets {
		first := bodies[slices.IndexFunc(bodies, func(body model.Body) bool { return body.File == files[0] })]
		firsts = append(firsts, first)
		tokens += first.Tokens
	}
	slices.SortFunc(firsts, func(a, b model.Body) int { return a.Line - b.Line })
	anchor := firsts[0]
	var notes []Note
	var message string
	if len(sets) == 1 {
		message = fmt.Sprintf("the body of %s is copied in %d files: %s", shownName(anchor), len(files), sizeOf(anchor))
		var others []string
		for _, body := range sets[0] {
			if body != anchor {
				others = append(others, fmt.Sprintf("%s:%d (%s)", body.File, body.Line, shownName(body)))
			}
		}
		notes = append(notes, note("the same body is at "+listed(others, maxPlaces)))
	} else {
		message = fmt.Sprintf("%d function bodies of %s are copied in %d files: %d tokens", len(sets), files[0],
			len(files), tokens)
		notes = append(notes, note("copied: "+listed(namesOf(firsts), maxPlaces)), note("the copies are in "+listed(files[1:], maxPlaces)))
	}
	notes = append(notes, help("keep one copy in a module every place can use and call it from each, or let them differ where they must"))
	return copiesFinding(key, anchor, message, notes, tokens*(len(files)-1))
}

// repeatedFinding is the finding for the sets of bodies written more than once in one file, anchored at the first.
func repeatedFinding(file string, sets [][]model.Body) Finding {
	slices.SortFunc(sets, func(a, b []model.Body) int { return a[0].Line - b[0].Line })
	anchor := sets[0][0]
	message := fmt.Sprintf("the body of %s is written %d times in %s: %s", shownName(anchor), len(sets[0]), file, sizeOf(anchor))
	var notes []Note
	tokens := 0
	for i, bodies := range sets {
		tokens += bodies[0].Tokens * (len(bodies) - 1)
		if i < maxPlaces {
			notes = append(notes, note(fmt.Sprintf("%s has the body of %s", listed(namesOf(bodies[1:]), maxPlaces), namesOf(bodies)[0])))
		}
	}
	if len(sets) > 1 {
		message = fmt.Sprintf("%d function bodies of %s are written more than once in it: %d tokens", len(sets), file, tokens)
	}
	if len(sets) > maxPlaces {
		notes = append(notes, note(fmt.Sprintf("… %d more", len(sets)-maxPlaces)))
	}
	notes = append(notes, help("write it once and pass in what differs, or let them differ where they must"))
	return copiesFinding(file, anchor, message, notes, tokens)
}

func namesOf(bodies []model.Body) []string {
	names := make([]string, len(bodies))
	for i, body := range bodies {
		names[i] = fmt.Sprintf("%s (line %d)", shownName(body), body.Line)
	}
	return names
}

func sizeOf(body model.Body) string {
	lines := body.EndLine - body.Line + 1
	return fmt.Sprintf("%d %s, %d tokens", lines, pluralWord(lines, "line", "lines"), body.Tokens)
}

func copiesFinding(files string, anchor model.Body, message string, notes []Note, metric int) Finding {
	return Finding{
		Rule:     DuplicateCode,
		Key:      "duplicate-code:" + files,
		Severity: "warning",
		Message:  message,
		File:     anchor.File,
		Line:     anchor.Line,
		Column:   1,
		Notes:    notes,
		Metric:   metric,
	}
}
