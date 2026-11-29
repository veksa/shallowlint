package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

const maxPlaces = 8

// fieldLeak is `field-leak`: state that belongs to one module is changed — or, for objects that guard invariants,
// read — from others. A write from outside is always a leak — except filling in a data shape, interface or type held
// in a local variable, which is building the value. A read is one when the owner is a class with behaviour (not a
// fully abstract class, which is read like an interface) and the field is read in several places across several
// modules: the field has become part of the interface without being designed as one.
func fieldLeak(c *context) []Finding {
	facts := c.facts
	settings := c.config.Rules.FieldLeak
	findings := []Finding{}

	for _, key := range facts.itemOrder {
		field := facts.items[key]
		if (field.Kind != "field" && field.Kind != "property") || field.Parent == nil {
			continue
		}
		if field.Visibility == "protected" || facts.isTest(field.File) {
			continue
		}
		// The field's own type: a nested class is judged by itself, not by the class around it.
		owner := facts.ownerOf(*field.Parent)
		if owner == nil {
			continue
		}
		shape := facts.isDataShape(owner)
		contract := facts.isAbstractContract(owner)
		// A data shape is shared by the files of its folder; an object's state by its own module.
		scope := field.Module
		if shape {
			if parent, ok := facts.parentOf(field.Module); ok {
				scope = parent
			}
		}
		var outside []*model.Reference
		for _, reference := range facts.into[field.Key] {
			if !reference.InDecorator && !facts.within(reference.Module, scope) {
				outside = append(outside, reference)
			}
		}
		if len(outside) == 0 {
			continue
		}

		// Filling in a plain object the function itself holds is building it, not reaching into someone's state.
		built := shape || contract || owner.Kind == "interface" || owner.Kind == "type"
		var writes []*model.Reference
		for _, reference := range outside {
			if (reference.Access == "write" || reference.Access == "mutate") && !(built && reference.OnLocal) {
				writes = append(writes, reference)
			}
		}
		extends := ""
		if owner.Extends != nil {
			extends = *owner.Extends
		}
		readsCount := settings.Reads &&
			owner.Kind == "class" &&
			!shape &&
			// A fully abstract class is read like an interface: its fields are the designed contract.
			!contract &&
			// An error's fields are what it is thrown to tell; a `$` field is a stream made to be subscribed to.
			!strings.HasSuffix(extends, "Error") && !strings.HasSuffix(extends, "Exception") &&
			!strings.HasSuffix(field.Name, "$") &&
			// Observed state (Swift's @Observable and @Published) is made for views to read.
			!slices.Contains(field.Decorators, "observed") &&
			field.Kind == "field" &&
			!field.Static &&
			isPublic(field)
		var reads []*model.Reference
		if readsCount {
			for _, reference := range outside {
				if reference.Access == "read" || reference.Access == "call" {
					reads = append(reads, reference)
				}
			}
		}
		readModules := newOrderedSet()
		for _, reference := range reads {
			readModules.add(reference.Module)
		}
		readLeak := len(reads) >= settings.MinPlaces && readModules.len() >= settings.MinModules
		if len(writes) == 0 && !readLeak {
			continue
		}

		places := slices.Clone(writes)
		if readLeak {
			places = append(places, reads...)
		}
		slices.SortStableFunc(places, func(a, b *model.Reference) int {
			if d := textorder.Compare(a.File, b.File); d != 0 {
				return d
			}
			if d := a.Line - b.Line; d != 0 {
				return d
			}
			return a.Column - b.Column
		})
		name := qualifiedName(field, facts.items)
		describe := func(reference *model.Reference) string {
			var from *model.Item
			if reference.From != nil {
				from = facts.items[*reference.From]
			}
			verb := "reads"
			switch reference.Access {
			case "write":
				verb = "writes"
			case "mutate":
				verb = "mutates"
			}
			who := ""
			if from != nil {
				who = qualifiedName(from, facts.items) + " "
			}
			return fmt.Sprintf("%s%s it at %s:%d:%d", who, verb, reference.File, reference.Line, reference.Column)
		}
		notes := []Note{}
		for _, reference := range places[:min(len(places), maxPlaces)] {
			notes = append(notes, note(describe(reference)))
		}
		if len(places) > maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… and %d more", len(places)-maxPlaces)))
		}

		if owner.Kind == "class" {
			var kept []string
			for _, member := range facts.children[owner.Key] {
				if member.Kind != "field" || member.Key == field.Key {
					continue
				}
				if slices.ContainsFunc(facts.into[member.Key], func(reference *model.Reference) bool {
					return !facts.within(reference.Module, scope)
				}) {
					continue
				}
				kept = append(kept, member.Name)
			}
			if len(kept) > 0 {
				listed := strings.Join(kept, ", ")
				if len(kept) > maxPlaces {
					listed = fmt.Sprintf("%s, … %d more", strings.Join(kept[:maxPlaces], ", "), len(kept)-maxPlaces)
				}
				notes = append(notes, note("still kept inside: "+listed))
			}
		}
		if len(writes) > 0 {
			notes = append(notes, help(fmt.Sprintf("give %s an operation that makes the change, and keep %s inside", Show(scope), field.Name)))
		} else {
			notes = append(notes, help(fmt.Sprintf("ask %s for what the callers need instead of handing out %s", owner.Name, field.Name)))
		}

		modules := newOrderedSet()
		for _, reference := range places {
			modules.add(reference.Module)
		}
		what := "is read"
		switch {
		case len(writes) > 0 && readLeak:
			what = "is changed and read"
		case len(writes) > 0:
			what = "is changed"
		}
		findings = append(findings, Finding{
			Rule:     FieldLeak,
			Key:      fmt.Sprintf("field-leak:%s#%s", field.File, name),
			Severity: "error",
			Message: fmt.Sprintf("%s %s outside %s: %d %s in %d %s", name, what, Show(scope),
				len(places), pluralWord(len(places), "place", "places"), modules.len(), pluralWord(modules.len(), "module", "modules")),
			File:   field.File,
			Line:   field.Line,
			Column: field.Column,
			Notes:  notes,
			Metric: len(places),
		})
	}
	slices.SortStableFunc(findings, func(a, b Finding) int { return textorder.Compare(a.Key, b.Key) })
	return findings
}

// isPublic: visible to other modules — public, or Kotlin's `internal`, visible to the whole Gradle module.
func isPublic(item *model.Item) bool {
	return item.Visibility == "public" || item.Visibility == "internal"
}

// qualifiedName is an item's name with the names of the items around it: `Store.items`.
func qualifiedName(item *model.Item, items map[string]*model.Item) string {
	names := []string{item.Name}
	current := item
	for guard := 0; current.Parent != nil && guard < 64; guard++ {
		parent := items[*current.Parent]
		if parent == nil {
			break
		}
		names = append([]string{parent.Name}, names...)
		current = parent
	}
	return strings.Join(names, ".")
}
