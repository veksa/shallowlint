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

// duplicateCode reports function bodies copied into other files: one finding for each set of bodies with the same
// tokens once names are renamed in order of first use and literals made one. Tests and test helpers are left out,
// and a copy inside a bigger copy already reported is not reported again.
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
	var sets [][]model.Body
	for _, bodies := range classes {
		files := map[string]bool{}
		for _, body := range bodies {
			files[body.File] = true
		}
		if len(files) < 2 {
			continue
		}
		slices.SortFunc(bodies, func(a, b model.Body) int {
			return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line)
		})
		sets = append(sets, bodies)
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
		findings = append(findings, duplicateFinding(key, groups[key]))
	}
	return findings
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

func shownName(body model.Body) string {
	switch {
	case body.Name != "":
		return body.Name
	case body.Within != "":
		return "a function in " + body.Within
	}
	return "a function"
}

// duplicateFinding is the finding for the sets of copies between one set of files, anchored at the first copy in
// the first file.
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
		lines := anchor.EndLine - anchor.Line + 1
		message = fmt.Sprintf("the body of %s is copied in %d files: %d %s, %d tokens", shownName(anchor), len(files),
			lines, pluralWord(lines, "line", "lines"), anchor.Tokens)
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
		names := make([]string, len(firsts))
		for i, body := range firsts {
			names[i] = fmt.Sprintf("%s (line %d)", shownName(body), body.Line)
		}
		notes = append(notes, note("copied: "+listed(names, maxPlaces)), note("the copies are in "+listed(files[1:], maxPlaces)))
	}
	notes = append(notes, help("keep one copy in a module every place can use and call it from each, or let them differ where they must"))
	return Finding{
		Rule:     DuplicateCode,
		Key:      "duplicate-code:" + key,
		Severity: "warning",
		Message:  message,
		File:     anchor.File,
		Line:     anchor.Line,
		Column:   1,
		Notes:    notes,
		Metric:   tokens * (len(files) - 1),
	}
}
