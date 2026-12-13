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

const (
	// alikePercent is how alike two same-named bodies must be to count as one function written twice.
	alikePercent = 70
	// minAlikeTokens is the fewest tokens the alike functions of two modules must have together.
	minAlikeTokens = 300
	// minFunctionsFloor is the fewest alike functions two modules need; the config can only raise it.
	minFunctionsFloor = 4
)

// clonedModule reports modules re-written as near copies of each other: two modules that can share code declare
// several functions of the same names whose bodies are mostly alike but not the same. Pairs of modules are joined
// into families, and each family is one finding. Exact copies duplicate-code reports are not counted again.
func clonedModule(c *context) []Finding {
	minFunctions := max(c.config.Rules.ClonedModule.MinFunctions, minFunctionsFloor)
	minExact := max(c.config.Rules.DuplicateCode.MinTokens, clones.Floor)
	share := newSharing(c.model.PackageRoots)
	type pair struct{ a, b string }
	byPair := map[pair][]model.Twin{}
	var order []pair
	for _, twin := range c.model.Twins {
		if c.facts.isTest(twin.A.File) || c.facts.isTest(twin.B.File) || c.testHelper(twin.A.Module) ||
			c.testHelper(twin.B.Module) || !share.related(share.rootOf(twin.A.File), share.rootOf(twin.B.File)) {
			continue
		}
		p := pair{twin.A.Module, twin.B.Module}
		if byPair[p] == nil {
			order = append(order, p)
		}
		byPair[p] = append(byPair[p], twin)
	}
	family := map[string]string{}
	var find func(string) string
	find = func(module string) string {
		if up, ok := family[module]; ok && up != module {
			family[module] = find(up)
			return family[module]
		}
		family[module] = module
		return module
	}
	alikeOf := map[pair][]model.Twin{}
	exactOf := map[pair][]model.Twin{}
	for _, p := range order {
		var alike, exact []model.Twin
		tokens := 0
		for _, twin := range byPair[p] {
			switch {
			case twin.Exact && min(twin.A.Tokens, twin.B.Tokens) >= minExact:
				exact = append(exact, twin)
			case twin.Similarity >= alikePercent:
				alike = append(alike, twin)
				tokens += min(twin.A.Tokens, twin.B.Tokens)
			}
		}
		// Most of the names they share must be alike: modules that only use the same words, like two adapters of
		// one interface, are not copies.
		compared := len(byPair[p]) - len(exact)
		if len(alike) < minFunctions || tokens < minAlikeTokens || 2*len(alike) < compared {
			continue
		}
		alikeOf[p], exactOf[p] = alike, exact
		family[find(p.a)] = find(p.b)
	}
	groups := map[string][]pair{}
	for _, p := range order {
		if alikeOf[p] != nil {
			root := find(p.a)
			groups[root] = append(groups[root], p)
		}
	}
	findings := make([]Finding, 0, len(groups))
	for _, pairs := range groups {
		lowest := map[string]int{}
		exact := map[string]bool{}
		modules := map[string]bool{}
		var anchor *model.TwinSide
		// The tokens of one copy: the module whose alike functions are the most.
		copies := map[string]map[model.TwinSide]bool{}
		for _, p := range pairs {
			modules[p.a], modules[p.b] = true, true
			for _, twin := range alikeOf[p] {
				if value, ok := lowest[twin.Name]; !ok || twin.Similarity < value {
					lowest[twin.Name] = twin.Similarity
				}
				for _, side := range []model.TwinSide{twin.A, twin.B} {
					if copies[side.Module] == nil {
						copies[side.Module] = map[model.TwinSide]bool{}
					}
					copies[side.Module][side] = true
					if anchor == nil || textorder.Compare(side.Module, anchor.Module) < 0 ||
						side.Module == anchor.Module && cmp.Or(textorder.Compare(side.File, anchor.File), side.Line-anchor.Line) < 0 {
						copied := side
						anchor = &copied
					}
				}
			}
			for _, twin := range exactOf[p] {
				exact[twin.Name] = true
			}
		}
		tokens := 0
		for _, sides := range copies {
			sum := 0
			for side := range sides {
				sum += side.Tokens
			}
			tokens = max(tokens, sum)
		}
		findings = append(findings, clonedFinding(sortedKeys(modules), lowest, exact, *anchor, tokens))
	}
	return findings
}

// testHelper: a TypeScript module only tests import.
func (c *context) testHelper(module string) bool {
	return c.facts.languages[module] == "" && c.facts.isTestHelper(module)
}

func sortedKeys(set map[string]bool) []string {
	list := make([]string, 0, len(set))
	for key := range set {
		list = append(list, key)
	}
	slices.SortFunc(list, textorder.Compare)
	return list
}

func clonedFinding(modules []string, lowest map[string]int, exact map[string]bool, anchor model.TwinSide, tokens int) Finding {
	names := make([]string, 0, len(lowest))
	for name := range lowest {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(lowest[b]-lowest[a], strings.Compare(a, b)) })
	alike := make([]string, len(names))
	for i, name := range names {
		alike[i] = fmt.Sprintf("%s (%d%%)", name, lowest[name])
	}
	shown := make([]string, len(modules))
	for i, module := range modules {
		shown[i] = Show(module)
	}
	notes := []Note{
		note("the modules: " + listed(shown, maxPlaces)),
		note("alike: " + listed(alike, maxPlaces)),
	}
	for name := range exact {
		if _, ok := lowest[name]; ok {
			delete(exact, name)
		}
	}
	if len(exact) > 0 {
		notes = append(notes, note("copied exactly, as duplicate-code reports: "+listed(sortedKeys(exact), maxPlaces)))
	}
	notes = append(notes, help("keep what they have in common once, in a module each can use, and pass in what differs"))
	return Finding{
		Rule:     ClonedModule,
		Key:      "cloned-module:" + strings.Join(modules, "+"),
		Severity: "warning",
		Message: fmt.Sprintf("%d modules are near copies of each other: %d functions alike, %d tokens", len(modules),
			len(names), tokens),
		File:   anchor.File,
		Line:   anchor.Line,
		Column: 1,
		Notes:  notes,
		Metric: tokens,
	}
}
