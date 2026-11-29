package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/graph"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

const maxTangleNotes = 8

type crossingUse struct {
	from, to *model.Item
	where    string
}

// tangle is `tangle`: items of a module and items of a module below it that reach each other — the parent leans on
// its child and the child on its parent — with no import cycle to show for it (type uses, lazy calls). The tree says
// the child is a part of the parent; the references say they are one piece.
func tangle(c *context) []Finding {
	facts := c.facts
	minItems := c.config.Rules.Tangle.MinItems
	edges := graph.NewEdges()
	examples := map[string]string{}
	for _, reference := range facts.references {
		if reference.From == nil || reference.InDecorator {
			continue
		}
		from := facts.topOf(*reference.From)
		to := facts.topOf(reference.Target)
		if from == nil || to == nil || from.Key == to.Key {
			continue
		}
		edges.Add(from.Key, to.Key)
		id := from.Key + ">" + to.Key
		if _, ok := examples[id]; !ok {
			examples[id] = fmt.Sprintf("%s:%d", reference.File, reference.Line)
		}
	}
	sources := edges.Sources()
	slices.SortStableFunc(sources, textorder.CodeUnits)
	components := cyclesOnly(graph.StronglyConnected(sources, edges))

	findings := []Finding{}
	for _, component := range components {
		var members []*model.Item
		for _, key := range component {
			if item := facts.items[key]; item != nil {
				members = append(members, item)
			}
		}
		modules := newOrderedSet()
		for _, item := range members {
			modules.add(item.Module)
		}
		if modules.len() < 2 {
			continue
		}
		parents := slices.Clone(modules.list)
		slices.SortStableFunc(parents, textorder.CodeUnits)
		for _, parent := range parents {
			var inside, below []*model.Item
			for _, item := range members {
				if item.Module == parent {
					inside = append(inside, item)
				} else if facts.within(item.Module, parent) {
					below = append(below, item)
				}
			}
			if len(inside) < minItems || len(below) < minItems {
				continue
			}
			belowSet := newOrderedSet()
			for _, item := range below {
				belowSet.add(item.Module)
			}
			belowModules := slices.Clone(belowSet.list)
			slices.SortStableFunc(belowModules, textorder.CodeUnits)
			if slices.ContainsFunc(belowModules, func(module string) bool { return c.cyclic(parent, module) }) {
				continue
			}
			crossing := func(a, b []*model.Item) []crossingUse {
				var result []crossingUse
				for _, from := range a {
					for _, to := range b {
						if where, ok := examples[from.Key+">"+to.Key]; ok {
							result = append(result, crossingUse{from, to, where})
						}
					}
				}
				return result
			}
			down := crossing(inside, below)
			up := crossing(below, inside)
			if len(down) == 0 || len(up) == 0 {
				continue
			}
			counts := map[string]int{}
			for _, item := range below {
				counts[item.Module]++
			}
			byCount := slices.Clone(belowModules)
			slices.SortStableFunc(byCount, func(a, b string) int {
				if d := counts[b] - counts[a]; d != 0 {
					return d
				}
				return textorder.Compare(a, b)
			})
			child := ""
			if len(byCount) > 0 {
				child = byCount[0]
			}
			uses := append(slices.Clone(down), up...)
			notes := []Note{}
			for _, use := range uses[:min(len(uses), maxTangleNotes)] {
				notes = append(notes, note(fmt.Sprintf("%s (%s) uses %s (%s) at %s", use.from.Name, Show(use.from.Module), use.to.Name, Show(use.to.Module), use.where)))
			}
			if len(uses) > maxTangleNotes {
				notes = append(notes, note(fmt.Sprintf("… and %d more", len(uses)-maxTangleNotes)))
			}
			notes = append(notes, help("lift what both sides need into one module, or let only one side call the other"))
			anchor := up[0].to
			findings = append(findings, Finding{
				Rule:     Tangle,
				Key:      fmt.Sprintf("tangle:%s>%s", Show(parent), Show(child)),
				Severity: "error",
				Message: fmt.Sprintf("%s and %s below it use each other: %d items above, %d below",
					Show(parent), strings.Join(showAll(belowModules), ", "), len(inside), len(below)),
				File:   anchor.File,
				Line:   anchor.Line,
				Column: anchor.Column,
				Notes:  notes,
				Metric: len(inside) + len(below),
			})
		}
	}
	return findings
}
