package rules

import (
	"cmp"
	"fmt"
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

// twinConstant reports a value a constant declares that another module writes again: as a literal of its own, or as
// a constant of its own. The constant the code uses most is the owner; the other places are listed under it.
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
	var findings []Finding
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
		var others []model.StringUse
		for _, use := range byValue[value] {
			if use.Module == owner.Module {
				continue
			}
			if clones.Language(use.File) == language &&
				(!share.related(share.rootOf(owner.File), share.rootOf(use.File)) || language == "go" && reaches(owner.Module, use.Module)) {
				continue
			}
			others = append(others, use)
		}
		if len(others) > 0 {
			findings = append(findings, twinFinding(*owner, others))
		}
	}
	return findings
}

func twinFinding(owner model.StringUse, others []model.StringUse) Finding {
	slices.SortFunc(others, func(a, b model.StringUse) int {
		return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line, a.Column-b.Column)
	})
	language := clones.Language(owner.File)
	modules := map[string]bool{}
	crossed := false
	var places []string
	for _, use := range others {
		modules[use.Module] = true
		where := fmt.Sprintf("%s:%d:%d", use.File, use.Line, use.Column)
		suffix := ""
		if other := clones.Language(use.File); other != language {
			crossed = true
			suffix = ", in " + languageNames[other]
		}
		if use.Constant != "" {
			places = append(places, fmt.Sprintf("%s declares it again as %s%s", where, use.Constant, suffix))
		} else {
			places = append(places, fmt.Sprintf("%s writes it inline%s", where, suffix))
		}
	}
	var notes []Note
	for i, place := range places {
		if i == maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(places)-maxPlaces)))
			break
		}
		notes = append(notes, note(place))
	}
	if crossed {
		notes = append(notes, help("keep the names both sides read in one file, or generate one side's from the other's, so that they cannot drift apart"))
	} else {
		notes = append(notes, help(fmt.Sprintf("use %s where the value is needed, so that it changes in one place", owner.Constant)))
	}
	count := len(modules)
	return Finding{
		Rule:     TwinConstant,
		Key:      "twin-constant:" + owner.File + "#" + owner.Constant,
		Severity: "warning",
		Message: fmt.Sprintf("the value of %s, %s, is written again in %d other %s", owner.Constant,
			strconv.Quote(owner.Value), count, pluralWord(count, "module", "modules")),
		File:   owner.File,
		Line:   owner.Line,
		Column: owner.Column,
		Notes:  notes,
		Metric: len(others),
	}
}
