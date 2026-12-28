package rules

import (
	"fmt"
	"slices"
	"strings"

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
	facts := c.facts
	heldInMind := c.config.HeldInMind
	countTypes := c.config.Rules.ShallowModule.Types

	// A forwarder chain counts as the item at its end.
	ends := map[string]*model.Item{}
	endOf := func(item *model.Item) *model.Item {
		if cached, ok := ends[item.Key]; ok {
			return cached
		}
		current := item
		seen := map[string]bool{}
		for current.ForwardsTo != nil && !seen[current.Key] {
			seen[current.Key] = true
			next := facts.topOf(*current.ForwardsTo)
			if next == nil || next.Module != item.Module {
				break
			}
			current = next
		}
		ends[item.Key] = current
		return current
	}

	// The ancestors of each module, itself included: every subtree a reference can enter.
	ancestors := map[string][]string{}
	chainOf := func(module string) []string {
		if chain, ok := ancestors[module]; ok {
			return chain
		}
		chain := []string{}
		current, ok := module, true
		for guard := 0; ok && guard < 256; guard++ {
			chain = append(chain, current)
			current, ok = facts.parentOf(current)
		}
		ancestors[module] = chain
		return chain
	}

	chainSets := map[string]map[string]bool{}

	// subtree → caller module → used items, by name: same-named items of the subtree's files are one.
	used := newOrderedMap[*orderedMap[*orderedMap[*use]]]()
	// Items reached from outside each subtree, by anyone.
	reached := map[string]map[string]bool{}
	for _, reference := range facts.references {
		if reference.InDecorator {
			continue
		}
		if reference.Access == "type" && !countTypes {
			continue
		}
		target := facts.items[reference.Target]
		top := facts.topOf(reference.Target)
		if target == nil || top == nil || facts.isTest(top.File) {
			continue
		}
		// `Tools.Parse()` names a C# static class only to reach its member: the member is what is used.
		if target == top && csharpHolder(facts, top) {
			continue
		}
		// Reading a field of an interface is knowing the data, not the module: only a type use, at most. The same
		// for the other data-like types — enums, data classes, abstract contracts — down to a nested one.
		if !countTypes && (facts.isDataLike(top) || facts.isDataLike(facts.ownerOf(reference.Target))) {
			continue
		}
		// An error class says which failure happened: a caller that tells ten of them apart knows ten names of data,
		// as with an enum. It is still seen from outside, so it is not something the module hides.
		vocabulary := !countTypes && facts.isErrorData(top)
		callerChain, ok := chainSets[reference.Module]
		if !ok {
			callerChain = map[string]bool{}
			for _, module := range chainOf(reference.Module) {
				callerChain[module] = true
			}
			chainSets[reference.Module] = callerChain
		}
		for _, subtree := range chainOf(top.Module) {
			if callerChain[subtree] {
				break // The caller is inside this subtree and every one above it.
			}
			set, ok := reached[subtree]
			if !ok {
				set = map[string]bool{}
				reached[subtree] = set
			}
			set[target.Key] = true
			set[top.Key] = true
			if vocabulary {
				continue
			}
			callers, ok := used.get(subtree)
			if !ok {
				callers = newOrderedMap[*orderedMap[*use]]()
				used.set(subtree, callers)
			}
			items, ok := callers.get(reference.Module)
			if !ok {
				items = newOrderedMap[*use]()
				callers.set(reference.Module, items)
			}
			end := endOf(top)
			// A C# static class is a namespace of functions, as a file of top-level ones is elsewhere: each member
			// the caller uses is one more thing to know.
			if target != top && csharpHolder(facts, top) {
				end = target
			}
			// Constants and plain data objects — limits, theme tokens, dictionaries — are one lookup table to the caller.
			data := end.Constant || isDataObject(end, facts.children[end.Key]) ||
				// So are a static class's read-only values.
				end != top && end.Kind == "field" && end.Static && end.Readonly
			// Same-named exports of several files in the subtree are one shape the caller learns once: platform variants
			// (`files.ts`, `files.native.ts`), a folder of documents or plugins that each export `doc` and `meta`.
			id := end.Name
			if data {
				id = "#data"
			}
			direct := end.Key == top.Key && target.Key == top.Key
			jsx := reference.JSX && direct
			handedOver := reference.HandedOver && direct
			if existing, ok := items.get(id); ok {
				existing.jsx = existing.jsx && jsx
				existing.handedOver = existing.handedOver && handedOver
			} else {
				items.set(id, &use{item: end, jsx: jsx, handedOver: handedOver})
			}
		}
	}

	// Items by module, in model order: a subtree's walk visits its modules, not every item of the repository.
	itemsOf := newOrderedMap[[]*model.Item]()
	for _, item := range facts.all {
		list, _ := itemsOf.get(item.Module)
		itemsOf.set(item.Module, append(list, item))
	}
	hiddenCache := map[string][]*model.Item{}
	hiddenIn := func(subtree string) []*model.Item {
		if hidden, ok := hiddenCache[subtree]; ok {
			return hidden
		}
		seen := reached[subtree]
		byName := newOrderedMap[*model.Item]()
		for _, module := range itemsOf.keys {
			if !facts.within(module, subtree) {
				continue
			}
			for _, item := range itemsOf.values[module] {
				if seen[item.Key] || facts.isTest(item.File) {
					continue
				}
				if item.Parent == nil {
					if item.Kind == "default" {
						continue
					}
				} else if !isHiddenMember(item, facts.items) {
					continue
				}
				// Platform variants of one item (`files.ts`, `files.native.ts`) are one thing to hide.
				owner := ""
				if item.Parent != nil {
					parentName := ""
					if parent := facts.items[*item.Parent]; parent != nil {
						parentName = parent.Name
					}
					owner = parentName + "."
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
		hiddenCache[subtree] = hidden
		return hidden
	}

	fired := map[string]map[string]bool{}
	findings := []Finding{}
	// Wider subtrees first, so a module inside one that already fired for the same caller is not repeated.
	subtrees := slices.Clone(used.keys)
	slices.SortStableFunc(subtrees, func(a, b string) int {
		if d := len(chainOf(a)) - len(chainOf(b)); d != 0 {
			return d
		}
		return textorder.Compare(a, b)
	})
	for _, subtree := range subtrees {
		callers := used.values[subtree]
		callerOrder := slices.Clone(callers.keys)
		slices.SortStableFunc(callerOrder, textorder.Compare)
		for _, caller := range callerOrder {
			items := grouped(callers.values[caller])
			if items.size() <= heldInMind {
				continue
			}
			hidden := hiddenIn(subtree)
			if len(hidden) >= items.size() {
				continue
			}
			covered, ok := fired[caller]
			if ok && slices.ContainsFunc(chainOf(subtree), func(outer string) bool { return covered[outer] }) {
				continue
			}
			if !ok {
				fired[caller] = map[string]bool{subtree: true}
			} else {
				covered[subtree] = true
			}

			names := make([]string, 0, items.size())
			for _, key := range items.keys {
				switch key {
				case "#data":
					names = append(names, "constants and data")
				case "#components":
					names = append(names, "components")
				case "#handed":
					names = append(names, "items passed on")
				default:
					names = append(names, items.values[key].Name)
				}
			}
			slices.SortStableFunc(names, textorder.CodeUnits)
			counts := newOrderedMap[int]()
			for _, item := range hidden {
				count, _ := counts.get(item.Name)
				counts.set(item.Name, count+1)
			}
			hiddenNames := make([]string, 0, counts.size())
			for _, name := range counts.keys {
				if count := counts.values[name]; count > 1 {
					hiddenNames = append(hiddenNames, fmt.Sprintf("%s ×%d", name, count))
				} else {
					hiddenNames = append(hiddenNames, name)
				}
			}
			slices.SortStableFunc(hiddenNames, textorder.CodeUnits)
			list := func(values []string) string {
				if len(values) > maxListed {
					return fmt.Sprintf("%s, … %d more", strings.Join(values[:maxListed], ", "), len(values)-maxListed)
				}
				return strings.Join(values, ", ")
			}
			hides := "hides nothing"
			if len(hiddenNames) > 0 {
				hides = "hides: " + list(hiddenNames)
			}
			notes := []Note{
				note("uses: " + list(names)),
				note(hides),
				help(fmt.Sprintf("find the two or three operations %s really needs and let %s do the rest", Show(caller), Show(subtree))),
			}
			values := make([]*model.Item, 0, items.size())
			for _, key := range items.keys {
				values = append(values, items.values[key])
			}
			slices.SortStableFunc(values, func(a, b *model.Item) int {
				if d := textorder.Compare(a.File, b.File); d != 0 {
					return d
				}
				return a.Line - b.Line
			})
			first := values[0]
			findings = append(findings, Finding{
				Rule:     ShallowModule,
				Key:      fmt.Sprintf("shallow-module:%s<-%s", Show(subtree), Show(caller)),
				Severity: "error",
				Message:  fmt.Sprintf("%s uses %d exports of %s, which hides %d", Show(caller), items.size(), Show(subtree), len(hidden)),
				File:     first.File,
				Line:     first.Line,
				Column:   first.Column,
				Notes:    notes,
				Metric:   items.size() - len(hidden),
			})
		}
	}
	return findings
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
