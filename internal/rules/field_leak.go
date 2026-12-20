package rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

const (
	maxPlaces = 8
	// maxNames is how many field names a finding's message and help spell out before it counts the rest.
	maxNames = 4
)

// leak is what one module does from outside to the fields of one type, or to the private names of one module: the
// group one finding reports, so a parser that fills in forty fields of an options struct is one finding, not forty.
type leak struct {
	// owner is the type whose fields leak; nil for a module's private names.
	owner *model.Item
	// home is the module that declares the private names, when owner is nil.
	home string
	// module is where the accesses come from; scope is what it is outside of.
	module, scope string
	fields        []*model.Item
	places        []*model.Reference
	writes, reads int
	// readers are, for each field whose reads leak, every module that reads it.
	readers map[string]*orderedSet
}

func (l *leak) add(field *model.Item, reference *model.Reference) {
	if !slices.Contains(l.fields, field) {
		l.fields = append(l.fields, field)
	}
	l.places = append(l.places, reference)
	if isWrite(reference) {
		l.writes++
	} else {
		l.reads++
	}
}

func isWrite(reference *model.Reference) bool {
	return reference.Access == "write" || reference.Access == "mutate"
}

// fieldLeak is `field-leak`: state that belongs to one module is changed — or, for objects that guard invariants,
// read — from others, or a name its module keeps private is used from outside its package. A write from outside is
// always a leak — except filling in a value the function builds or owns. A read is one when the owner is a class with
// behaviour (not a fully abstract class, which is read like an interface) and the field is read in several places
// across several modules: the field has become part of the interface without being designed as one. The findings
// are grouped: one per type and module that reaches into it.
func fieldLeak(c *context) []Finding {
	facts := c.facts
	settings := c.config.Rules.FieldLeak
	groups := newOrderedMap[*leak]()
	readers := map[string]*orderedSet{}
	group := func(id string, make func() *leak) *leak {
		l, ok := groups.get(id)
		if !ok {
			l = make()
			groups.set(id, l)
		}
		return l
	}

	for _, key := range facts.itemOrder {
		field := facts.items[key]
		if facts.isTest(field.File) {
			continue
		}
		if field.Parent == nil {
			privateUses(facts, field, group)
			continue
		}
		// A static field is a global, not an object's state: shared-mutable-state judges it.
		if (field.Kind != "field" && field.Kind != "property") || field.Visibility == "protected" || field.Static {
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
			// A subclass reaching its inherited field is inside, as Kotlin's `protected` is.
			if !reference.InDecorator && !reference.Subclass && !facts.within(reference.Module, scope) {
				outside = append(outside, reference)
			}
		}
		if len(outside) == 0 {
			continue
		}

		// Filling in a plain object the function itself holds is building it, not reaching into someone's state;
		// so is changing a value the function owns outright, whatever its type.
		built := shape || contract || owner.Kind == "interface" || owner.Kind == "type"
		var places []*model.Reference
		for _, reference := range outside {
			if isWrite(reference) && !reference.Owned && !(built && reference.OnLocal) {
				places = append(places, reference)
			}
		}
		if settings.Reads && readsCount(facts, owner, field, shape || contract) {
			var reads []*model.Reference
			readModules := newOrderedSet()
			for _, reference := range outside {
				if reference.Access == "read" || reference.Access == "call" {
					reads = append(reads, reference)
					readModules.add(reference.Module)
				}
			}
			if len(reads) >= settings.MinPlaces && readModules.len() >= settings.MinModules {
				places = append(places, reads...)
				readers[field.Key] = readModules
			}
		}
		for _, reference := range places {
			group(owner.Key+"\x00"+reference.Module, func() *leak {
				return &leak{owner: owner, module: reference.Module, scope: scope, readers: readers}
			}).add(field, reference)
		}
	}

	findings := make([]Finding, 0, groups.size())
	for _, id := range groups.keys {
		l, _ := groups.get(id)
		findings = append(findings, l.finding(facts))
	}
	slices.SortStableFunc(findings, func(a, b Finding) int { return textorder.Compare(a.Key, b.Key) })
	return findings
}

// readsCount: reading this field from outside can leak — a public instance field of a class with behaviour that is
// not what the class is made to hand out.
func readsCount(facts *facts, owner, field *model.Item, shapeOrContract bool) bool {
	return owner.Kind == "class" &&
		// A data shape is read for what it is; a fully abstract class is read like an interface.
		!shapeOrContract &&
		// An error's fields are what it is thrown to tell; a `$` field is a stream made to be subscribed to.
		!isErrorType(owner) &&
		!strings.HasSuffix(field.Name, "$") &&
		// Observed state (Swift's @Observable and @Published) is made for views to read.
		!slices.Contains(field.Decorators, "observed") &&
		!readIsAPI(facts, field) &&
		field.Kind == "field" &&
		!field.Static &&
		isPublic(field)
}

// readIsAPI: reading this field is part of the owner's interface. A field that can never be reassigned (a
// TypeScript `readonly`, a Kotlin `val`, a Swift `let`, a frozen Python field) reads like a getter: reading it is
// calling the class's API. A Rust field is private unless marked, so a `pub` one is handed out on purpose. Rust and Go
// have no keyword for a field fixed at construction, so there the code says it: a field nothing writes after the
// struct literal that built it is read the way a `val` is. A field anything changes keeps its reads counted, so
// `pub(crate)` state that moves stays a leak.
func readIsAPI(facts *facts, field *model.Item) bool {
	if field.Readonly {
		return true
	}
	switch facts.languageOf(field.Module) {
	case "rust":
		return field.Visibility == "public" || neverWritten(facts, field)
	case "go":
		return neverWritten(facts, field)
	case "csharp":
		// A Unity script's serialized fields and a settable property filled in by an object initializer cannot be
		// readonly, yet nothing changes them once the object is built.
		return neverChanged(facts, field)
	}
	return false
}

// neverChanged: no code writes or mutates the field except while building the value that holds it — an object
// initializer, or a value the function owns outright.
func neverChanged(facts *facts, field *model.Item) bool {
	for _, reference := range facts.into[field.Key] {
		if isWrite(reference) && !reference.Owned {
			return false
		}
	}
	return true
}

// neverWritten: no code assigns or mutates the field anywhere — struct literals are building it, not writing it.
func neverWritten(facts *facts, field *model.Item) bool {
	for _, reference := range facts.into[field.Key] {
		if isWrite(reference) {
			return false
		}
	}
	return true
}

// isErrorType: a class that extends `…Error` or `…Exception`, or a type its frontend marks an error (a Go type
// that implements `error`).
func isErrorType(owner *model.Item) bool {
	extends := ""
	if owner.Extends != nil {
		extends = *owner.Extends
	}
	return strings.HasSuffix(extends, "Error") || strings.HasSuffix(extends, "Exception") ||
		slices.Contains(owner.Decorators, "error")
}

// privateUses groups the uses of a top-level name its module keeps private (Python's `_name`) from outside the
// module's package: the package may share it among its files, the rest of the code may not. Languages whose
// compilers enforce privacy never produce one.
func privateUses(facts *facts, item *model.Item, group func(string, func() *leak) *leak) {
	if item.Visibility != "private" && item.Visibility != "#private" {
		return
	}
	scope := item.Module
	if parent, ok := facts.parentOf(item.Module); ok {
		scope = parent
	}
	for _, reference := range facts.into[item.Key] {
		if reference.InDecorator || facts.within(reference.Module, scope) {
			continue
		}
		group("private:"+item.Module+"\x00"+reference.Module, func() *leak {
			return &leak{home: item.Module, module: reference.Module, scope: scope}
		}).add(item, reference)
	}
}

func (l *leak) finding(facts *facts) Finding {
	slices.SortStableFunc(l.places, func(a, b *model.Reference) int {
		if d := textorder.Compare(a.File, b.File); d != 0 {
			return d
		}
		if d := a.Line - b.Line; d != 0 {
			return d
		}
		return a.Column - b.Column
	})
	many := len(l.fields) > 1
	names := make([]string, len(l.fields))
	for i, field := range l.fields {
		names[i] = field.Name
	}
	describe := func(reference *model.Reference) string {
		verb := "reads"
		switch {
		case reference.Access == "write":
			verb = "writes"
		case reference.Access == "mutate":
			verb = "mutates"
		case l.owner == nil:
			verb = "uses"
		}
		who := ""
		if reference.From != nil {
			if from := facts.items[*reference.From]; from != nil {
				who = qualifiedName(from, facts.items) + " "
			}
		}
		what := "it"
		if many {
			what = facts.items[reference.Target].Name
		}
		return fmt.Sprintf("%s%s %s at %s:%d:%d", who, verb, what, reference.File, reference.Line, reference.Column)
	}
	notes := []Note{}
	if many {
		notes = append(notes, note("fields: "+listed(names, len(names))))
	}
	for _, reference := range l.places[:min(len(l.places), maxPlaces)] {
		notes = append(notes, note(describe(reference)))
	}
	if len(l.places) > maxPlaces {
		notes = append(notes, note(fmt.Sprintf("… and %d more", len(l.places)-maxPlaces)))
	}
	count := fmt.Sprintf("%d %s", len(l.places), pluralWord(len(l.places), "place", "places"))
	first := l.fields[0]
	finding := Finding{Rule: FieldLeak, Severity: "error", File: first.File, Line: first.Line, Column: first.Column, Metric: len(l.places)}

	if l.owner == nil {
		subject := fmt.Sprintf("%s of %s is", first.Name, Show(l.home))
		if many {
			subject = fmt.Sprintf("%d private names of %s are", len(names), Show(l.home))
			notes[0] = note("names: " + listed(names, len(names)))
		}
		finding.Message = fmt.Sprintf("%s used by %s, outside %s: %s", subject, Show(l.module), Show(l.scope), count)
		finding.Key = fmt.Sprintf("field-leak:%s#(private)<-%s", first.File, Show(l.module))
		finding.Notes = append(notes, help(fmt.Sprintf("give %s a public name for what %s needs, or keep %s inside %s",
			Show(l.home), Show(l.module), listed(names, maxNames), Show(l.scope))))
		return finding
	}

	owner := qualifiedName(l.owner, facts.items)
	what := "read"
	switch {
	case l.writes > 0 && l.reads > 0:
		what = "changed and read"
	case l.writes > 0:
		what = "changed"
	}
	subject := qualifiedName(first, facts.items) + " is"
	if many {
		subject = fmt.Sprintf("%d fields of %s are", len(names), owner)
	}
	finding.Message = fmt.Sprintf("%s %s by %s, outside %s: %s", subject, what, Show(l.module), Show(l.scope), count)
	finding.Key = fmt.Sprintf("field-leak:%s#%s<-%s", l.owner.File, owner, Show(l.module))
	if l.reads > 0 {
		// A read leaks because of every module that reads the field; name the others.
		others := newOrderedSet()
		for _, field := range l.fields {
			if modules := l.readers[field.Key]; modules != nil {
				for _, module := range modules.list {
					if module != l.module {
						others.add(Show(module))
					}
				}
			}
		}
		if others.len() > 0 {
			notes = append(notes, note("also read by "+listed(others.list, maxPlaces)))
		}
	}
	if l.owner.Kind == "class" {
		var kept []string
		for _, member := range facts.children[l.owner.Key] {
			if member.Kind != "field" || slices.Contains(l.fields, member) {
				continue
			}
			if slices.ContainsFunc(facts.into[member.Key], func(reference *model.Reference) bool {
				return !facts.within(reference.Module, l.scope)
			}) {
				continue
			}
			kept = append(kept, member.Name)
		}
		if len(kept) > 0 {
			notes = append(notes, note("still kept inside: "+listed(kept, maxPlaces)))
		}
	}
	if l.writes > 0 {
		notes = append(notes, help(fmt.Sprintf("give %s an operation that makes the change, and keep %s inside", Show(l.scope), listed(names, maxNames))))
	} else {
		notes = append(notes, help(fmt.Sprintf("ask %s for what %s needs instead of handing out %s", l.owner.Name, Show(l.module), listed(names, maxNames))))
	}
	finding.Notes = notes
	return finding
}

// listed joins names, spelling out at most limit of them and counting the rest.
func listed(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s, … %d more", strings.Join(names[:limit], ", "), len(names)-limit)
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
