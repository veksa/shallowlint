package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// writeOnlyState reports state that code keeps up to date and nothing reads: a field assigned in at least one place
// whose every reference is a write that drops its value. Two kinds of fields are the code's own state: a field of a
// class with behaviour, and a field of a type that a reducer changes through an immer draft. A field of any other
// type may belong to a value built for someone else — a request's body, a browser's object — so it is left alone.
// TypeScript only. One finding per type, listing its fields.
func writeOnlyState(c *context) []Finding {
	f := c.facts
	// Names code may read in a way the model does not resolve: off `any`, or by a string.
	byName := map[string]bool{}
	for _, name := range c.model.QuotedNames {
		byName[name] = true
	}
	for _, where := range c.model.UnresolvedNames {
		if _, name, ok := strings.Cut(where, ": "); ok {
			byName[name] = true
		}
	}
	tested := map[string]bool{}
	for _, reference := range c.model.ReferenceList() {
		if reference.Access != "write" && reference.Access != "type" && (f.isTest(reference.File) || f.isTestHelper(reference.Module)) {
			tested[reference.Target] = true
		}
	}
	// shapes are the object types code reads, by each member read: the named ones, and those with no name that nothing
	// says whose value is taken for.
	shapes := map[string][]shape{}
	for _, item := range f.all {
		if (item.Kind != "interface" && item.Kind != "type") || f.languageOf(item.Module) != "" {
			continue
		}
		named := shape{key: item.Key}
		for _, member := range f.children[item.Key] {
			named.members = append(named.members, member.Name)
		}
		for _, member := range f.children[item.Key] {
			if into := f.into[member.Key]; len(into) > 0 && !onlyWritten(into) {
				shapes[member.Name] = append(shapes[member.Name], named)
			}
		}
	}
	for _, members := range c.model.Shapes {
		for _, name := range members {
			shapes[name] = append(shapes[name], shape{members: members})
		}
	}
	fields := map[string][]*model.Item{}
	var order []*model.Item
	for _, key := range f.itemOrder {
		field := f.items[key]
		if field.Kind != "field" || field.Parent == nil || byName[field.Name] || f.inUnparsed(field) || f.languageOf(field.Module) != "" ||
			f.isTest(field.File) || f.isTestHelper(field.Module) || len(field.Decorators) > 0 || field.Implements {
			continue
		}
		owner := f.items[*field.Parent]
		if owner == nil || !onlyWritten(f.into[key]) || !c.keepsState(owner, field, f.into[key]) ||
			!hidden(field) && readThroughAnother(f, owner, shapes[field.Name]) {
			continue
		}
		if fields[owner.Key] == nil {
			order = append(order, owner)
		}
		fields[owner.Key] = append(fields[owner.Key], field)
	}
	findings := make([]Finding, 0, len(order))
	for _, owner := range order {
		findings = append(findings, writeOnlyFinding(f, owner, fields[owner.Key], tested))
	}
	return findings
}

// onlyWritten: there is a write, and every reference is one whose value nothing reads.
func onlyWritten(references []*model.Reference) bool {
	for _, reference := range references {
		if reference.Access != "write" || reference.Valued {
			return false
		}
	}
	return len(references) > 0
}

func hidden(field *model.Item) bool {
	return field.Visibility == "private" || field.Visibility == "#private"
}

// keepsState: the field is state the code keeps for itself, not part of a value it hands to someone else.
func (c *context) keepsState(owner, field *model.Item, writes []*model.Reference) bool {
	switch owner.Kind {
	case "interface", "type":
		return slices.ContainsFunc(writes, func(write *model.Reference) bool { return write.Draft })
	case "class":
		if hidden(field) {
			return true
		}
		// A base class, a decorator's framework, a library's user may read a field that is not private.
		if c.facts.isDataShape(owner) || owner.Extends != nil || len(owner.Supertypes) > 0 || len(owner.Decorators) > 0 ||
			field.Static {
			return false
		}
		d := c.live()
		return !d.api[owner.Key] && !(owner.Exported && d.libs[d.projectOf[owner.Module]])
	}
	return false
}

// shape is an object type by the names of its members, and its item's key when it is one.
type shape struct {
	key     string
	members []string
}

// readThroughAnother: one of the types off which code reads the field's name has no field the owner lacks. TypeScript
// checks types by shape, so an owner's value may be passed as that type.
func readThroughAnother(f *facts, owner *model.Item, types []shape) bool {
	names := map[string]bool{}
	for _, member := range f.children[owner.Key] {
		names[member.Name] = true
	}
	return slices.ContainsFunc(types, func(other shape) bool {
		return other.key != owner.Key && !slices.ContainsFunc(other.members, func(name string) bool { return !names[name] })
	})
}

func writeOnlyFinding(f *facts, owner *model.Item, fields []*model.Item, tested map[string]bool) Finding {
	typeName := qualifiedName(owner, f.items)
	var names []string
	var notes []Note
	testOnly := 0
	for i, field := range fields {
		names = append(names, field.Name)
		if tested[field.Key] {
			testOnly++
		}
		if i == maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(fields)-maxPlaces)))
		}
		if i >= maxPlaces {
			continue
		}
		writes := f.into[field.Key]
		first := writes[0]
		text := fmt.Sprintf("%s is written at %s:%d:%d", field.Name, first.File, first.Line, first.Column)
		if len(writes) > 1 {
			text += fmt.Sprintf(" and %d more %s", len(writes)-1, pluralWord(len(writes)-1, "place", "places"))
		}
		if tested[field.Key] {
			text += "; only tests read it"
		}
		notes = append(notes, note(text))
	}
	reader := "nothing reads"
	if testOnly == len(fields) {
		reader = "only tests read"
	}
	message := fmt.Sprintf("%s.%s is written, but %s it", typeName, names[0], reader)
	if len(fields) > 1 {
		message = fmt.Sprintf("%d fields of %s are written, but %s them: %s", len(fields), typeName, reader, listed(names, 6))
	}
	notes = append(notes, help("show or use the value where it was meant to be, or delete the field with the code that writes it"))
	return Finding{
		Rule:     WriteOnlyState,
		Key:      fmt.Sprintf("write-only-state:%s#%s", owner.File, typeName),
		Severity: "warning",
		Message:  message,
		File:     fields[0].File,
		Line:     fields[0].Line,
		Column:   fields[0].Column,
		Notes:    notes,
		Metric:   len(fields),
	}
}
