package rules

import (
	"fmt"
	"slices"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

const maxListed = 12

type use struct {
	item *model.Item
	// jsx: every use by this caller is a JSX element.
	jsx bool
	// handedOver: every use by this caller only passes the item on — registering epics, routes, handlers.
	handedOver bool
}

// orderedMap is a map that enumerates in insertion order and keeps a key's first place when it is set again, as a
// JavaScript Map does.
type orderedMap[V any] struct {
	keys   []string
	values map[string]V
}

func newOrderedMap[V any]() *orderedMap[V] { return &orderedMap[V]{values: map[string]V{}} }

func (m *orderedMap[V]) get(key string) (V, bool) {
	value, ok := m.values[key]
	return value, ok
}

func (m *orderedMap[V]) set(key string, value V) {
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = value
}

func (m *orderedMap[V]) size() int { return len(m.keys) }

// shallowModule is `shallow-module`: a caller has to know more of a module than it can hold in mind, and the module
// hides less than it hands that caller. A module here is any node of the module tree — a file, or a folder with
// everything below it — and the caller is a module outside it.
func shallowModule(c *context) []Finding {
	reach := newReach(c.facts, c.config.Rules.ShallowModule.Types)
	for _, reference := range c.facts.references {
		reach.add(reference)
	}
	hiding := newHiding(c.facts, reach.reached)
	fired := map[string]map[string]bool{}
	findings := []Finding{}
	// Wider subtrees first, so a module inside one that already fired for the same caller is not repeated.
	subtrees := slices.Clone(reach.used.keys)
	slices.SortStableFunc(subtrees, func(a, b string) int {
		if d := len(reach.chainOf(a)) - len(reach.chainOf(b)); d != 0 {
			return d
		}
		return textorder.Compare(a, b)
	})
	for _, subtree := range subtrees {
		callers := reach.used.values[subtree]
		callerOrder := slices.Clone(callers.keys)
		slices.SortStableFunc(callerOrder, textorder.Compare)
		for _, caller := range callerOrder {
			items := grouped(callers.values[caller])
			if items.size() <= c.config.HeldInMind {
				continue
			}
			hidden := hiding.in(subtree)
			if len(hidden) >= items.size() {
				continue
			}
			covered, ok := fired[caller]
			if ok && slices.ContainsFunc(reach.chainOf(subtree), func(outer string) bool { return covered[outer] }) {
				continue
			}
			if !ok {
				fired[caller] = map[string]bool{subtree: true}
			} else {
				covered[subtree] = true
			}
			findings = append(findings, shallowFinding(subtree, caller, items, hidden))
		}
	}
	return findings
}

// reach is what the modules outside each subtree of the module tree use of it.
type reach struct {
	facts *facts
	// countTypes: a use of a type counts too.
	countTypes bool
	// used are, by subtree and caller module, the items it uses by name: same-named items of the subtree's files are one.
	used *orderedMap[*orderedMap[*orderedMap[*use]]]
	// reached are the items used from outside each subtree, by anyone.
	reached map[string]map[string]bool
	ends    map[string]*model.Item
	chains  map[string][]string
	within  map[string]map[string]bool
}

func newReach(facts *facts, countTypes bool) *reach {
	return &reach{facts: facts, countTypes: countTypes, used: newOrderedMap[*orderedMap[*orderedMap[*use]]](), reached: map[string]map[string]bool{},
		ends: map[string]*model.Item{}, chains: map[string][]string{}, within: map[string]map[string]bool{}}
}

// chainOf is the module and what it is in, itself first: every subtree a reference to it can enter.
func (r *reach) chainOf(module string) []string {
	if chain, ok := r.chains[module]; ok {
		return chain
	}
	chain := []string{}
	current, ok := module, true
	for guard := 0; ok && guard < 256; guard++ {
		chain = append(chain, current)
		current, ok = r.facts.parentOf(current)
	}
	r.chains[module] = chain
	return chain
}

// isWithin is the module's chain as a set.
func (r *reach) isWithin(module string) map[string]bool {
	set, ok := r.within[module]
	if !ok {
		set = map[string]bool{}
		for _, outer := range r.chainOf(module) {
			set[outer] = true
		}
		r.within[module] = set
	}
	return set
}

// endOf is the item a chain of forwarders ends at: they count as that item.
func (r *reach) endOf(item *model.Item) *model.Item {
	if cached, ok := r.ends[item.Key]; ok {
		return cached
	}
	current := item
	seen := map[string]bool{}
	for current.ForwardsTo != nil && !seen[current.Key] {
		seen[current.Key] = true
		next := r.facts.topOf(*current.ForwardsTo)
		if next == nil || next.Module != item.Module {
			break
		}
		current = next
	}
	r.ends[item.Key] = current
	return current
}

// add takes in a reference, when it is one more thing its module has to know of another.
func (r *reach) add(reference *model.Reference) {
	facts := r.facts
	if reference.InDecorator || reference.Access == "type" && !r.countTypes {
		return
	}
	target := facts.items[reference.Target]
	top := facts.topOf(reference.Target)
	if target == nil || top == nil || facts.isTest(top.File) {
		return
	}
	// `Tools.Parse()` names a C# static class only to reach its member: the member is what is used.
	if target == top && csharpHolder(facts, top) {
		return
	}
	// Reading a field of an interface is knowing the data, not the module: only a type use, at most. The same for the
	// other data-like types — enums, data classes, abstract contracts — down to a nested one.
	if !r.countTypes && (facts.isDataLike(top) || facts.isDataLike(facts.ownerOf(reference.Target))) {
		return
	}
	// An error class says which failure happened: a caller that tells ten of them apart knows ten names of data, as with
	// an enum. It is still seen from outside, so it is not something the module hides.
	vocabulary := !r.countTypes && facts.isErrorData(top)
	callerChain := r.isWithin(reference.Module)
	id, taken := r.taken(reference, target, top)
	for _, subtree := range r.chainOf(top.Module) {
		if callerChain[subtree] {
			break // The caller is inside this subtree and every one above it.
		}
		set, ok := r.reached[subtree]
		if !ok {
			set = map[string]bool{}
			r.reached[subtree] = set
		}
		set[target.Key] = true
		set[top.Key] = true
		if !vocabulary {
			r.note(subtree, reference.Module, id, taken)
		}
	}
}

// taken is what a reference takes from its target, and the name the caller knows it by.
func (r *reach) taken(reference *model.Reference, target, top *model.Item) (string, use) {
	end := r.endOf(top)
	// A C# static class is a namespace of functions, as a file of top-level ones is elsewhere: each member the caller
	// uses is one more thing to know.
	if target != top && csharpHolder(r.facts, top) {
		end = target
	}
	direct := end.Key == top.Key && target.Key == top.Key
	taken := use{item: end, jsx: reference.JSX && direct, handedOver: reference.HandedOver && direct}
	// Constants and plain data objects — limits, theme tokens, dictionaries — are one lookup table to the caller.
	if end.Constant || isDataObject(end, r.facts.children[end.Key]) ||
		// So are a static class's read-only values.
		end != top && end.Kind == "field" && end.Static && end.Readonly {
		return "#data", taken
	}
	// Same-named exports of several files in the subtree are one shape the caller learns once: platform variants
	// (`files.ts`, `files.native.ts`), a folder of documents or plugins that each export `doc` and `meta`.
	return end.Name, taken
}

// note adds a use to those a caller makes of a subtree.
func (r *reach) note(subtree, caller, id string, taken use) {
	callers, ok := r.used.get(subtree)
	if !ok {
		callers = newOrderedMap[*orderedMap[*use]]()
		r.used.set(subtree, callers)
	}
	items, ok := callers.get(caller)
	if !ok {
		items = newOrderedMap[*use]()
		callers.set(caller, items)
	}
	if known, ok := items.get(id); ok {
		known.jsx = known.jsx && taken.jsx
		known.handedOver = known.handedOver && taken.handedOver
	} else {
		items.set(id, &taken)
	}
}

// hiding is what each subtree of the module tree keeps to itself.
type hiding struct {
	facts *facts
	// reached are the items used from outside each subtree.
	reached map[string]map[string]bool
	// items by module, in model order: a subtree's walk visits its modules, not every item of the repository.
	items *orderedMap[[]*model.Item]
	known map[string][]*model.Item
}

func newHiding(facts *facts, reached map[string]map[string]bool) *hiding {
	h := &hiding{facts: facts, reached: reached, items: newOrderedMap[[]*model.Item](), known: map[string][]*model.Item{}}
	for _, item := range facts.all {
		list, _ := h.items.get(item.Module)
		h.items.set(item.Module, append(list, item))
	}
	return h
}

// in are the items nobody outside the subtree uses.
func (h *hiding) in(subtree string) []*model.Item {
	if hidden, ok := h.known[subtree]; ok {
		return hidden
	}
	byName := newOrderedMap[*model.Item]()
	for _, module := range h.items.keys {
		if !h.facts.within(module, subtree) {
			continue
		}
		for _, item := range h.items.values[module] {
			if h.reached[subtree][item.Key] || h.facts.isTest(item.File) {
				continue
			}
			if item.Parent == nil && item.Kind == "default" || item.Parent != nil && !isHiddenMember(item, h.facts.items) {
				continue
			}
			// Platform variants of one item (`files.ts`, `files.native.ts`) are one thing to hide.
			owner := ""
			if item.Parent != nil {
				if parent := h.facts.items[*item.Parent]; parent != nil {
					owner = parent.Name
				}
				owner += "."
			}
			id := module + "#" + owner + item.Name
			if _, ok := byName.get(id); !ok {
				byName.set(id, item)
			}
		}
	}
	hidden := make([]*model.Item, 0, byName.size())
	for _, key := range byName.keys {
		hidden = append(hidden, byName.values[key])
	}
	h.known[subtree] = hidden
	return hidden
}

// shallowFinding tells what a caller has to know of a subtree, and what that hides.
func shallowFinding(subtree, caller string, items *orderedMap[*model.Item], hidden []*model.Item) Finding {
	names := make([]string, 0, items.size())
	first := items.values[items.keys[0]]
	for _, key := range items.keys {
		item := items.values[key]
		if d := textorder.Compare(item.File, first.File); d < 0 || d == 0 && item.Line < first.Line {
			first = item
		}
		switch key {
		case "#data":
			names = append(names, "constants and data")
		case "#components":
			names = append(names, "components")
		case "#handed":
			names = append(names, "items passed on")
		default:
			names = append(names, item.Name)
		}
	}
	slices.SortStableFunc(names, textorder.CodeUnits)
	hides := "hides nothing"
	if len(hidden) > 0 {
		hides = "hides: " + listed(counted(hidden), maxListed)
	}
	return Finding{
		Rule:     ShallowModule,
		Key:      fmt.Sprintf("shallow-module:%s<-%s", Show(subtree), Show(caller)),
		Severity: "error",
		Message:  fmt.Sprintf("%s uses %d exports of %s, which hides %d", Show(caller), items.size(), Show(subtree), len(hidden)),
		File:     first.File,
		Line:     first.Line,
		Column:   first.Column,
		Notes: []Note{
			note("uses: " + listed(names, maxListed)),
			note(hides),
			help(fmt.Sprintf("find the two or three operations %s really needs and let %s do the rest", Show(caller), Show(subtree))),
		},
		Metric: items.size() - len(hidden),
	}
}

// counted are the names of the items in order, each once, with how many have it when more than one do.
func counted(items []*model.Item) []string {
	counts := map[string]int{}
	for _, item := range items {
		counts[item.Name]++
	}
	names := make([]string, 0, len(counts))
	for name, count := range counts {
		if count > 1 {
			name = fmt.Sprintf("%s ×%d", name, count)
		}
		names = append(names, name)
	}
	slices.SortFunc(names, textorder.CodeUnits)
	return names
}

// grouped is the entries a caller has to keep in mind. Components it only places in JSX are one kit to it — like the
// tags of a markup language — so they count once. So do the items it only passes on, as a list of epics or routes is
// wired up without knowing what each one does.
func grouped(uses *orderedMap[*use]) *orderedMap[*model.Item] {
	entries := newOrderedMap[*model.Item]()
	for _, id := range uses.keys {
		u := uses.values[id]
		key := id
		if u.jsx {
			key = "#components"
		} else if u.handedOver && id != "#data" {
			key = "#handed"
		}
		entries.set(key, u.item)
	}
	return entries
}

// isDataObject: a top-level `const` holding an object literal of plain values.
func isDataObject(item *model.Item, members []*model.Item) bool {
	if item.Kind != "variable" || len(members) == 0 {
		return false
	}
	for _, member := range members {
		if member.Kind != "property" {
			return false
		}
	}
	return true
}

// isHiddenMember: a class member nobody outside may touch, `private` or `#`.
func isHiddenMember(item *model.Item, items map[string]*model.Item) bool {
	if item.Parent == nil {
		return false
	}
	parent := items[*item.Parent]
	if parent == nil || parent.Kind != "class" {
		return false
	}
	return item.Visibility == "private" || item.Visibility == "#private"
}

// csharpHolder: a C# static class with code, a namespace of functions as a file of top-level ones is elsewhere; one
// of constants and read-only values (a table of texts) is one lookup table, as a data object is.
func csharpHolder(facts *facts, item *model.Item) bool {
	return item.Kind == "class" && item.Static && !item.DataShape && facts.languageOf(item.Module) == "csharp"
}
