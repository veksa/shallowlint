package rules

import (
	"fmt"
	"slices"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// sharedMutableState is `shared-mutable-state`: a global — a top-level variable or a static member — that code
// changes while the program runs, touched from more than one module. Whoever reads it depends on whoever writes it,
// with nothing in any signature saying so: the coupling is hidden. Setting it where it is declared does not count;
// only writes inside functions do. A constant, or a value nothing changes after it is built, never counts. Written
// from a module other than its own, it is an error, as any field written from outside is; changed only by its own
// module and read by others, a warning.
func sharedMutableState(c *context) []Finding {
	facts := c.facts
	var findings []Finding
	for _, key := range facts.itemOrder {
		item := facts.items[key]
		if !isGlobal(item) || facts.isTest(item.File) {
			continue
		}
		// users are the modules whose code touches it; modules adds its own.
		users := newOrderedSet()
		var writes []*model.Reference
		for _, reference := range facts.into[item.Key] {
			if reference.InDecorator || facts.isTest(reference.File) {
				continue
			}
			users.add(reference.Module)
			if isWrite(reference) && reference.InFunction {
				writes = append(writes, reference)
			}
		}
		modules := users.len()
		if !users.has(item.Module) {
			modules++
		}
		if len(writes) == 0 || modules < 2 {
			continue
		}
		findings = append(findings, sharedFinding(facts, item, writes, users, modules))
	}
	slices.SortStableFunc(findings, func(a, b Finding) int { return textorder.Compare(a.Key, b.Key) })
	return findings
}

// isGlobal: a value one per program — a top-level variable, or a static field or property of a type (a Kotlin
// `object` or companion member, a Swift `static var`, a Python class attribute).
func isGlobal(item *model.Item) bool {
	if item.Parent == nil {
		return item.Kind == "variable"
	}
	return (item.Kind == "field" || item.Kind == "property") && item.Static && !item.Constant
}

func sharedFinding(facts *facts, item *model.Item, writes []*model.Reference, users *orderedSet, count int) Finding {
	slices.SortStableFunc(writes, func(a, b *model.Reference) int {
		if d := textorder.Compare(a.File, b.File); d != 0 {
			return d
		}
		if d := a.Line - b.Line; d != 0 {
			return d
		}
		return a.Column - b.Column
	})
	name := qualifiedName(item, facts.items)
	writers := newOrderedSet()
	notes := []Note{}
	for index, reference := range writes {
		writers.add(reference.Module)
		if index >= maxPlaces {
			continue
		}
		verb := "writes"
		if reference.Access == "mutate" {
			verb = "mutates"
		}
		who := ""
		if reference.From != nil {
			if from := facts.items[*reference.From]; from != nil {
				who = qualifiedName(from, facts.items) + " "
			}
		}
		notes = append(notes, note(fmt.Sprintf("%s%s it at %s:%d:%d", who, verb, reference.File, reference.Line, reference.Column)))
	}
	if len(writes) > maxPlaces {
		notes = append(notes, note(fmt.Sprintf("… and %d more", len(writes)-maxPlaces)))
	}
	var readers []string
	for _, module := range users.list {
		if !writers.has(module) {
			readers = append(readers, Show(module))
		}
	}
	if len(readers) > 0 {
		notes = append(notes, note("read by "+listed(readers, maxPlaces)))
	}
	home := Show(item.Module)
	severity := "warning"
	if slices.ContainsFunc(writers.list, func(module string) bool { return module != item.Module }) {
		severity = "error"
		notes = append(notes, help(fmt.Sprintf("keep %s inside %s and give it operations for the changes, or pass the state to the code that needs it", item.Name, home)))
	} else {
		notes = append(notes, help(fmt.Sprintf("hand %s out through %s's operations, or pass the state to the code that needs it, instead of a global others read", item.Name, home)))
	}
	return Finding{
		Rule:     SharedMutableState,
		Key:      fmt.Sprintf("shared-mutable-state:%s#%s", item.File, name),
		Severity: severity,
		Message: fmt.Sprintf("%s is global state changed at runtime and shared by %d modules: %d %s",
			name, count, len(writes), pluralWord(len(writes), "write", "writes")),
		File:   item.File,
		Line:   item.Line,
		Column: item.Column,
		Notes:  notes,
		Metric: count,
	}
}
