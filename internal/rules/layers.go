package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// CheckLayers refuses a layer order that splits a module: a module's files are one unit — in Go and Kotlin they use
// each other without imports — so a module must sit in one layer.
func CheckLayers(m *model.Model, cfg config.Config) error {
	order := cfg.Rules.Layers.Order
	if len(order) == 0 {
		return nil
	}
	matchers := make([]func(string) bool, len(order))
	for index, layer := range order {
		matchers[index] = config.GlobMatcher(layer.Paths)
	}
	for _, module := range m.Modules {
		first, firstFile := -1, ""
		for _, file := range module.Files {
			own := slices.IndexFunc(matchers, func(match func(string) bool) bool { return match(file) })
			switch {
			case own < 0:
			case first < 0:
				first, firstFile = own, file
			case own != first:
				return &config.ConfigError{Message: fmt.Sprintf("rules.layers: module %s is split between layers %q "+
					"(%s) and %q (%s); a module sits in one layer — change the layers' paths so that all its files "+
					"fall in one", module.ID, order[first].Name, firstFile, order[own].Name, file)}
			}
		}
	}
	return nil
}

// layers is `layers`: the config orders the code in layers, top first, and a layer may only use the layers below it.
// A use counts whether an import line says so or not — Kotlin and Go code of one package uses its neighbours
// without importing them — so both import edges and references are read. One finding per pair of modules.
func layers(c *context) []Finding {
	order := c.config.Rules.Layers.Order
	if len(order) == 0 {
		return nil
	}
	settings := c.config.Rules.Layers
	facts := c.facts
	matchers := make([]func(string) bool, len(order))
	for index, layer := range order {
		matchers[index] = config.GlobMatcher(layer.Paths)
	}
	// rank is the index of the file's layer, top first; -1 for a file in none.
	ranks := map[string]int{}
	rank := func(file string) int {
		if value, ok := ranks[file]; ok {
			return value
		}
		value := slices.IndexFunc(matchers, func(match func(string) bool) bool { return match(file) })
		ranks[file] = value
		return value
	}
	// A module split across layers is refused before the rules run (CheckLayers): its first layer stands for it.
	moduleRank := map[string]int{}
	for _, module := range c.model.Modules {
		value := -1
		for _, file := range module.Files {
			if value = rank(file); value >= 0 {
				break
			}
		}
		moduleRank[module.ID] = value
	}

	type crossing struct {
		from, to     string
		lower, upper int
		places       []place
		used         *orderedSet
		files        map[string]bool
		lines        map[place]bool
	}
	crossings := map[string]*crossing{}
	var list []*crossing
	upward := func(from, to string, lower, upper int) *crossing {
		if lower < 0 || upper < 0 || upper >= lower || settings.Allowed(order[lower].Name, order[upper].Name) {
			return nil
		}
		id := from + "\x00" + to
		x, ok := crossings[id]
		if !ok {
			x = &crossing{from: from, to: to, lower: lower, upper: upper, used: newOrderedSet(), files: map[string]bool{}, lines: map[place]bool{}}
			crossings[id] = x
			list = append(list, x)
		}
		return x
	}
	for _, reference := range facts.references {
		if reference.InDecorator || (settings.IgnoreTypeImports && reference.Access == "type") {
			continue
		}
		target := facts.items[reference.Target]
		if target == nil || target.Module == reference.Module {
			continue
		}
		top := facts.topOf(reference.Target)
		if top == nil {
			top = target
		}
		// TypeScript erases interfaces and type aliases: reading a member of one is a use only as a type.
		if settings.IgnoreTypeImports && facts.languageOf(target.Module) == "" && (top.Kind == "interface" || top.Kind == "type") {
			continue
		}
		x := upward(reference.Module, target.Module, rank(reference.File), rank(target.File))
		if x == nil {
			continue
		}
		x.files[reference.File] = true
		x.used.add(top.Name)
		// `theme.accent` is two references on one spot: a line is one place.
		line := place{reference.File, reference.Line, 0}
		if x.lines[line] {
			continue
		}
		x.lines[line] = true
		x.places = append(x.places, place{reference.File, reference.Line, reference.Column})
	}
	// An import with no reference behind it still ties the modules: the importing file runs the other's code.
	for _, edge := range c.model.Imports {
		if strings.HasPrefix(edge.To, "package:") || facts.isTest(edge.File) || edge.From == edge.To ||
			(settings.IgnoreTypeImports && edge.Kind == "type") {
			continue
		}
		x := upward(edge.From, edge.To, rank(edge.File), moduleRank[edge.To])
		if x == nil || x.files[edge.File] {
			continue
		}
		x.places = append(x.places, place{edge.File, edge.Line, 0})
		x.files[edge.File] = true
	}

	findings := make([]Finding, 0, len(list))
	for _, x := range list {
		slices.SortFunc(x.places, func(a, b place) int {
			if d := textorder.Compare(a.file, b.file); d != 0 {
				return d
			}
			if d := a.line - b.line; d != 0 {
				return d
			}
			return a.column - b.column
		})
		first := x.places[0]
		notes := []Note{}
		if x.used.len() > 0 {
			notes = append(notes, note("uses "+listed(x.used.list, maxNames)))
		}
		for _, place := range x.places[:min(len(x.places), maxPlaces)] {
			notes = append(notes, note("at "+place.String()))
		}
		if len(x.places) > maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… and %d more", len(x.places)-maxPlaces)))
		}
		lower, upper := order[x.lower].Name, order[x.upper].Name
		notes = append(notes, help(fmt.Sprintf("move what %s needs down into %s or below, or let %s declare an interface "+
			"that %s implements; if %s may use %s, add \"%s -> %s\" to rules.layers.allow",
			Show(x.from), lower, Show(x.from), Show(x.to), lower, upper, lower, upper)))
		findings = append(findings, Finding{
			Rule:     Layers,
			Key:      fmt.Sprintf("layers:%s->%s", Show(x.from), Show(x.to)),
			Severity: "error",
			Message: fmt.Sprintf("%s (layer %s) uses %s (layer %s), a layer above it: %d %s", Show(x.from), lower,
				Show(x.to), upper, len(x.places), pluralWord(len(x.places), "place", "places")),
			File:   first.file,
			Line:   first.line,
			Column: max(first.column, 1),
			Notes:  notes,
			Metric: len(x.places),
		})
	}
	return findings
}

// place is where a use is: an import line has no column.
type place struct {
	file         string
	line, column int
}

func (p place) String() string {
	if p.column == 0 {
		return fmt.Sprintf("%s:%d", p.file, p.line)
	}
	return fmt.Sprintf("%s:%d:%d", p.file, p.line, p.column)
}
