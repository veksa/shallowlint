package rules

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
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

// twin is a value two modules write that could share a constant for it: the place that owns it, and one in the other
// module.
type twin struct {
	owner, use model.StringUse
	// abroad is the constant of another language that has the value, for an owner that is no constant: this side has none.
	abroad *model.StringUse
}

var (
	// byChance matches what two languages call alike by chance: a path of one word (`/orders` is a page of a site and a route of
	// a server) and a phrase with hyphens (`sign-in` is a mode of a screen and a folder).
	byChance = regexp.MustCompile(`^(?:/[\w-]+|[a-z]+(?:-[a-z]+)+)$`)
	// plainWords matches a value that is a phrase, as `daily_digest`.
	plainWords = regexp.MustCompile(`^[a-z0-9]+(?:[_-][a-z0-9]+)+$`)
	wordStart  = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

// twinConstant reports the values that name something and that two modules of one side both write. A side is a language in
// the packages that can share code. Its constant the code uses most is the owner, and every other module that writes the
// value, as a literal or as a constant of its own, is reported. A side with no constant of its own is told by another
// language's that the value is a name; its first place is the owner then. A name two languages share has to be written
// once in each, and a side that does that is left alone. So is one where a union type lists the value, and a place where a
// dependency's does: the compiler checks it. What two modules both write is one finding: a list kept twice is one thing to
// fix, however long it is.
func twinConstant(c *context) []Finding {
	share := newSharing(c.model.PackageRoots)
	byValue := map[string][]model.StringUse{}
	for _, use := range c.model.Strings {
		if !c.facts.isTest(use.File) && !c.testHelper(use.Module) && !helperPath.MatchString(use.File) {
			byValue[use.Value] = append(byValue[use.Value], use)
		}
	}
	mostUsed := c.mostUsed()
	reaches := c.reaches()
	between := map[string][]twin{}
	for _, value := range slices.Sorted(maps.Keys(byValue)) {
		languages := map[string][]model.StringUse{}
		for _, use := range byValue[value] {
			language := clones.Language(use.File)
			languages[language] = append(languages[language], use)
		}
		for _, language := range slices.Sorted(maps.Keys(languages)) {
			var abroad *model.StringUse
			if c.config.Rules.TwinConstant.CrossLanguage && !byChance.MatchString(value) {
				abroad = mostUsed(slices.DeleteFunc(slices.Clone(byValue[value]), func(use model.StringUse) bool {
					return clones.Language(use.File) == language
				}))
			}
			for _, side := range split(share, languages[language], func(use model.StringUse) string { return use.File }) {
				if slices.ContainsFunc(side, func(use model.StringUse) bool { return use.Typed }) {
					continue
				}
				// What the compiler checks where it is written has no need of a constant; one declared there may still own the rest.
				side = slices.DeleteFunc(side, func(use model.StringUse) bool { return use.Checked && use.Constant == "" })
				owner := mostUsed(side)
				t := twin{}
				switch {
				case owner != nil:
					t.owner = *owner
				case abroad != nil && len(side) > 0:
					t.owner, t.abroad = slices.MinFunc(side, byPlace), abroad
				default:
					continue
				}
				for _, t.use = range side {
					// A Go package the owner's package imports cannot import it back; two that have no constant yet can both import
					// a third.
					if t.use.Checked || t.use.Module == t.owner.Module || !share.related(share.rootOf(t.owner.File), share.rootOf(t.use.File)) ||
						language == "go" && owner != nil && reaches(t.owner.Module, t.use.Module) || differentThings(t.owner, t.use) {
						continue
					}
					// The two in one order: which of them owns a value may change with the references.
					pair := []string{Show(t.owner.Module), Show(t.use.Module)}
					slices.SortFunc(pair, textorder.Compare)
					key := strings.Join(pair, "+")
					between[key] = append(between[key], t)
				}
			}
		}
	}
	var findings []Finding
	for _, pair := range slices.Sorted(maps.Keys(between)) {
		if twins := withoutTypesThatMeet(between[pair]); len(twins) > 0 {
			findings = append(findings, twinFinding(pair, twins))
		}
	}
	return findings
}

// withoutTypesThatMeet leaves out the one value two types of different names share: the states of an order and the kinds of a
// message both list `paid_back`, each for itself. Types that share more are copies of one another.
func withoutTypesThatMeet(twins []twin) []twin {
	shared := map[[2]string]map[string]bool{}
	types := func(t twin) [2]string { return [2]string{t.owner.Type, t.use.Type} }
	for _, t := range twins {
		if shared[types(t)] == nil {
			shared[types(t)] = map[string]bool{}
		}
		shared[types(t)][t.owner.Value] = true
	}
	return slices.DeleteFunc(twins, func(t twin) bool {
		return t.owner.Type != "" && t.use.Type != "" && t.owner.Type != t.use.Type && len(shared[types(t)]) == 1
	})
}

// differentThings tells of two constants that hold one phrase for different ends: the id of a channel and the type of a message
// are both `daily_digest`, and either may change without the other. Their names say so: they have no word in common, and
// neither is called after the phrase.
func differentThings(a, b model.StringUse) bool {
	if a.Constant == "" || b.Constant == "" || !plainWords.MatchString(a.Value) {
		return false
	}
	words := map[string]bool{}
	for _, phrase := range []string{lastName(a.Constant), lastName(b.Constant), a.Value} {
		for word := range wordsOf(phrase) {
			if words[word] {
				return false
			}
			words[word] = true
		}
	}
	return true
}

// wordsOf are the words of a name or a phrase in lower case, a plural as its singular.
func wordsOf(name string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(wordStart.ReplaceAllString(name, "${1}_${2}"), func(r rune) bool { return r == '_' || r == '-' }) {
		words[strings.TrimSuffix(strings.ToLower(word), "s")] = true
	}
	return words
}

// lastName is the name of a constant without what it is a member of.
func lastName(constant string) string {
	return constant[strings.LastIndexByte(constant, '.')+1:]
}

func byPlace(a, b model.StringUse) int {
	return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line, a.Column-b.Column)
}

// mostUsed picks the constant the code refers to most, the first by file when nothing tells; nil when none of the places
// is a constant.
func (c *context) mostUsed() func(places []model.StringUse) *model.StringUse {
	declared := map[string]string{}
	for _, item := range c.model.Items {
		declared[item.File+"#"+item.Name] = item.Key
	}
	uses := func(constant model.StringUse) int {
		return len(c.facts.into[declared[constant.File+"#"+lastName(constant.Constant)]])
	}
	return func(places []model.StringUse) *model.StringUse {
		var owner *model.StringUse
		for i := range places {
			place := &places[i]
			if place.Constant == "" {
				continue
			}
			if owner == nil || cmp.Or(uses(*owner)-uses(*place), byPlace(*place, *owner)) < 0 {
				owner = place
			}
		}
		return owner
	}
}

// reaches tells whether module from imports module to, directly or through others. A Go package it reaches cannot import
// it back: Go refuses import cycles.
func (c *context) reaches() func(from, to string) bool {
	imports := map[string][]string{}
	for _, edge := range c.model.Imports {
		if edge.From != edge.To && (edge.Kind == "value" || edge.Kind == "metadata") {
			imports[edge.From] = append(imports[edge.From], edge.To)
		}
	}
	reached := map[string]map[string]bool{}
	return func(from, to string) bool {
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
}

func twinFinding(pair string, twins []twin) Finding {
	slices.SortFunc(twins, func(a, b twin) int { return cmp.Or(byPlace(a.owner, b.owner), byPlace(a.use, b.use)) })
	first := twins[0]
	values := map[string]bool{}
	homeless := 0
	for _, t := range twins {
		values[t.owner.File+"#"+t.owner.Constant+"#"+t.owner.Value] = true
		if t.abroad != nil {
			homeless++
		}
	}
	named := func(place model.StringUse) string {
		if place.Constant == "" {
			return strconv.Quote(place.Value)
		}
		return place.Constant + ", " + strconv.Quote(place.Value) + ","
	}
	message := fmt.Sprintf("the value of %s is written again in %s", named(first.owner), Show(first.use.Module))
	advice := fmt.Sprintf("use %s where the value is needed, so that it changes in one place", first.owner.Constant)
	switch {
	case len(values) > 1:
		message = fmt.Sprintf("%d values are written both in %s and in %s", len(values), Show(first.owner.Module), Show(first.use.Module))
		advice = "keep each value in one of the two and import it in the other, or move them to a module both can import"
	case homeless > 0:
		message = fmt.Sprintf("%s is written both in %s and in %s", named(first.owner), Show(first.owner.Module), Show(first.use.Module))
		advice = "give the name one constant in " + languageNames[clones.Language(first.owner.File)] + " and use that in both"
	}
	var notes []Note
	for i, t := range twins {
		if i == maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(twins)-maxPlaces)))
			break
		}
		what := "it"
		if len(values) > 1 {
			what = fmt.Sprintf("%s of %s:%d,", named(t.owner), t.owner.File, t.owner.Line)
		}
		does := "writes " + what + " inline"
		if t.use.Constant != "" {
			does = "declares " + what + " again as " + t.use.Constant
		}
		if t.abroad != nil {
			does += fmt.Sprintf(" too; %s:%d names it %s, in %s", t.abroad.File, t.abroad.Line, t.abroad.Constant,
				languageNames[clones.Language(t.abroad.File)])
		}
		notes = append(notes, note(fmt.Sprintf("%s:%d:%d %s", t.use.File, t.use.Line, t.use.Column, does)))
	}
	return Finding{
		Rule:     TwinConstant,
		Key:      "twin-constant:" + pair,
		Severity: "warning",
		Message:  message,
		File:     first.owner.File,
		Line:     first.owner.Line,
		Column:   first.owner.Column,
		Notes:    append(notes, help(advice)),
		Metric:   len(twins),
	}
}
