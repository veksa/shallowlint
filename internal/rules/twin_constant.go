package rules

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// languageNames are the scan's languages as people name them.
var languageNames = map[string]string{"ts": "TypeScript", "kotlin": "Kotlin", "swift": "Swift", "go": "Go",
	"rust": "Rust", "python": "Python", "csharp": "C#"}

// twin is a value written again: the constant that owns it, and a place in another module.
type twin struct{ owner, use model.StringUse }

// twinConstant reports the values a constant declares that another module writes again: as a literal of its own, or as a
// constant of its own. The constant the code uses most is the owner. What two modules both write is one finding: a list
// kept twice is one thing to fix, however long it is.
func twinConstant(c *context) []Finding {
	share := newSharing(c.model.PackageRoots)
	crossLanguage := c.config.Rules.TwinConstant.CrossLanguage
	byValue := map[string][]model.StringUse{}
	var values []string
	for _, use := range c.model.Strings {
		if c.facts.isTest(use.File) || c.testHelper(use.Module) || helperPath.MatchString(use.File) {
			continue
		}
		value := use.Value
		if !crossLanguage {
			// Each language has an owner of its own: one owner for all would hide what the others write twice.
			value += "\x00" + clones.Language(use.File)
		}
		if byValue[value] == nil {
			values = append(values, value)
		}
		byValue[value] = append(byValue[value], use)
	}
	slices.Sort(values)
	declared := map[string]string{}
	for _, item := range c.model.Items {
		declared[item.File+"#"+item.Name] = item.Key
	}
	uses := func(constant model.StringUse) int {
		name := constant.Constant
		if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
			name = name[dot+1:]
		}
		return len(c.facts.into[declared[constant.File+"#"+name]])
	}
	imports := map[string][]string{}
	for _, edge := range c.model.Imports {
		if edge.From != edge.To && (edge.Kind == "value" || edge.Kind == "metadata") {
			imports[edge.From] = append(imports[edge.From], edge.To)
		}
	}
	reached := map[string]map[string]bool{}
	// reaches: module from imports module to, directly or through others. A Go package it reaches cannot import it
	// back: Go refuses import cycles.
	reaches := func(from, to string) bool {
		if reached[from] == nil {
			seen := map[string]bool{}
			pending := []string{from}
			for len(pending) > 0 {
				module := pending[len(pending)-1]
				pending = pending[:len(pending)-1]
				for _, next := range imports[module] {
					if !seen[next] {
						seen[next] = true
						pending = append(pending, next)
					}
				}
			}
			reached[from] = seen
		}
		return reached[from][to]
	}
	between := map[string][]twin{}
	for _, value := range values {
		var owner *model.StringUse
		for i := range byValue[value] {
			use := &byValue[value][i]
			if use.Constant == "" {
				continue
			}
			if owner == nil || uses(*use) > uses(*owner) || uses(*use) == uses(*owner) &&
				cmp.Or(textorder.Compare(use.File, owner.File), use.Line-owner.Line) < 0 {
				owner = use
			}
		}
		if owner == nil {
			continue
		}
		language := clones.Language(owner.File)
		for _, use := range byValue[value] {
			if use.Module == owner.Module {
				continue
			}
			if clones.Language(use.File) == language &&
				(!share.related(share.rootOf(owner.File), share.rootOf(use.File)) || language == "go" && reaches(owner.Module, use.Module)) {
				continue
			}
			// The two in one order: which of them owns a value may change with the references.
			pair := []string{Show(owner.Module), Show(use.Module)}
			slices.SortFunc(pair, textorder.Compare)
			key := strings.Join(pair, "+")
			between[key] = append(between[key], twin{*owner, use})
		}
	}
	var findings []Finding
	for _, pair := range slices.Sorted(maps.Keys(between)) {
		findings = append(findings, twinFinding(pair, between[pair]))
	}
	return findings
}

func twinFinding(pair string, twins []twin) Finding {
	slices.SortFunc(twins, func(a, b twin) int {
		return cmp.Or(textorder.Compare(a.owner.File, b.owner.File), a.owner.Line-b.owner.Line, a.owner.Column-b.owner.Column,
			textorder.Compare(a.use.File, b.use.File), a.use.Line-b.use.Line, a.use.Column-b.use.Column)
	})
	first := twins[0].owner
	constants := map[string]bool{}
	crossed := false
	for _, t := range twins {
		constants[t.owner.File+"#"+t.owner.Constant] = true
		crossed = crossed || clones.Language(t.owner.File) != clones.Language(t.use.File)
	}
	named := func(constant model.StringUse) string {
		return constant.Constant + ", " + strconv.Quote(constant.Value) + ","
	}
	message := fmt.Sprintf("the value of %s is written again in %s", named(first), Show(twins[0].use.Module))
	if len(constants) > 1 {
		message = fmt.Sprintf("%d values are written both in %s and in %s", len(constants), Show(first.Module), Show(twins[0].use.Module))
	}
	var notes []Note
	for i, t := range twins {
		if i == maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(twins)-maxPlaces)))
			break
		}
		what := "it"
		if len(constants) > 1 {
			what = fmt.Sprintf("%s of %s:%d,", named(t.owner), t.owner.File, t.owner.Line)
		}
		does := "writes " + what + " inline"
		if t.use.Constant != "" {
			does = "declares " + what + " again as " + t.use.Constant
		}
		if other := clones.Language(t.use.File); other != clones.Language(t.owner.File) {
			does += ", in " + languageNames[other]
		}
		notes = append(notes, note(fmt.Sprintf("%s:%d:%d %s", t.use.File, t.use.Line, t.use.Column, does)))
	}
	switch {
	case crossed:
		notes = append(notes, help("keep the names both sides read in one file, or generate one side's from the other's, so that they cannot drift apart"))
	case len(constants) > 1:
		notes = append(notes, help("keep each value in one of the two and import it in the other, or move them to a module both can import"))
	default:
		notes = append(notes, help(fmt.Sprintf("use %s where the value is needed, so that it changes in one place", first.Constant)))
	}
	return Finding{
		Rule:     TwinConstant,
		Key:      "twin-constant:" + pair,
		Severity: "warning",
		Message:  message,
		File:     first.File,
		Line:     first.Line,
		Column:   first.Column,
		Notes:    notes,
		Metric:   len(twins),
	}
}
