package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// unusedOption reports what a function lets its callers choose and none of them does: an optional parameter no call
// passes, an optional member no call sets in the object it passes, an optional prop no element gives its component. The
// body carries the code for a choice nobody makes. Every use of the function must be a call that shows what it passes;
// a function handed on as a value may be called with anything. What only tests pass is left alone: it is how a test
// puts in a clock or a fake. TypeScript only. One finding for each function, and one for each named type of options.
func unusedOption(c *context) []Finding {
	o := newOffers(c)
	if o == nil {
		return nil
	}
	var findings []Finding
	named := map[string]*bag{}
	var order []*bag
	for _, key := range c.facts.itemOrder {
		item := c.facts.items[key]
		if len(item.Options) == 0 {
			continue
		}
		passed := o.passedTo(item)
		var names []string
		own := map[int]*bag{}
		for _, option := range item.Options {
			switch {
			case !option.Object:
				if passed.known && passed.calls > 0 && option.Index >= passed.most {
					names = append(names, option.Name)
				}
				continue
			case option.Type == "":
				if own[option.Index] == nil {
					own[option.Index] = &bag{}
				}
				own[option.Index].take(option, item, passed)
			default:
				if named[option.Type] == nil {
					named[option.Type] = &bag{of: c.facts.items[option.Type]}
					order = append(order, named[option.Type])
				}
				named[option.Type].take(option, item, passed)
			}
		}
		for _, index := range slices.Sorted(maps.Keys(own)) {
			names = append(names, o.left(own[index])...)
		}
		if len(names) > 0 {
			findings = append(findings, o.functionFinding(item, passed, names))
		}
	}
	for _, b := range order {
		if names := o.left(b); len(names) > 0 && b.of != nil && !o.shared(b) {
			findings = append(findings, o.typeFinding(b, names))
		}
	}
	return findings
}

// offers knows how the functions that leave a choice to their callers are used.
type offers struct {
	c *context
	d *liveness
	// unresolved are the names read off `any`, quoted those written as strings: a member of such a name may be used
	// unseen.
	unresolved, quoted map[string]bool
	variants           map[string]int
	// uses are those of a function, and of the components that wrap it.
	uses map[string][]*model.Reference
}

func newOffers(c *context) *offers {
	o := &offers{
		c: c, unresolved: map[string]bool{}, quoted: map[string]bool{}, variants: map[string]int{},
		uses: map[string][]*model.Reference{},
	}
	offering := map[string]bool{}
	for _, item := range c.facts.all {
		switch item.Kind {
		case "function", "variable", "method", "default", "class":
			o.variants[o.variant(item)]++
			if len(item.Options) > 0 {
				offering[item.Key] = true
			}
		}
	}
	if len(offering) == 0 {
		return nil
	}
	for _, where := range c.model.UnresolvedNames {
		if _, name, ok := strings.Cut(where, ": "); ok {
			o.unresolved[name] = true
		}
	}
	for _, name := range c.model.QuotedNames {
		o.quoted[name] = true
	}
	references := c.model.ReferenceList()
	for _, reference := range references {
		if offering[reference.Target] && wraps(reference) {
			offering[*reference.From] = true
		}
	}
	for _, reference := range references {
		if offering[reference.Target] && reference.Access != "type" {
			o.uses[reference.Target] = append(o.uses[reference.Target], reference)
		}
	}
	o.d = c.live()
	return o
}

// variant names an item across the platform variants of its module (`media.ts`, `media.native.ts`), which declare one
// function several times: its parameters are one signature, and a call goes to one of them.
func (o *offers) variant(item *model.Item) string {
	return item.Module + "\x00" + qualifiedName(item, o.c.facts.items)
}

// componentWrappers take a component and give one with the same props.
var componentWrappers = map[string]bool{"memo": true, "forwardRef": true, "observer": true}

// wraps: the reference makes one component of another, `const Card = memo(CardBase)`.
func wraps(reference *model.Reference) bool {
	return reference.Passed && reference.From != nil && *reference.From != reference.Target && componentWrappers[reference.Argument]
}

// passed is what the callers of a function pass.
type passed struct {
	// known: every use is a call that can be read. dead: there is none, which dead-export reports.
	known, dead bool
	// calls are those outside tests and the function itself; most is the number of arguments of the longest one.
	calls, most int
	// given are, for each parameter, the names of the members some call sets; hidden are the parameters some call
	// gives an object that is not written there.
	given  map[int]map[string]bool
	hidden map[int]bool
}

func (o *offers) passedTo(item *model.Item) passed {
	f := o.c.facts
	p := passed{given: map[int]map[string]bool{}, hidden: map[int]bool{}}
	if item.Implements || item.Abstract || len(item.Decorators) > 0 ||
		f.isTest(item.File) || f.isTestHelper(item.Module) || o.variants[o.variant(item)] > 1 || f.inUnparsed(item) ||
		item.Parent != nil && (o.unresolved[item.Name] || o.quoted[item.Name]) {
		return p
	}
	top := f.topOf(item.Key)
	switch {
	case top == nil:
	case !o.d.alive[top.Key]:
		p.dead = true
	case !hidden(item) && top.Exported && (o.d.api[top.Key] || o.d.libs[o.d.projectOf[top.Module]]):
	default:
		p.known = o.read(item, &p, map[string]bool{})
	}
	return p
}

// read adds up the uses of a function; false when one of them is no call that can be read.
func (o *offers) read(item *model.Item, p *passed, seen map[string]bool) bool {
	f := o.c.facts
	seen[item.Key] = true
	for _, use := range o.uses[item.Key] {
		switch {
		case use.Default, use.Member == "displayName", use.JSX && use.Arguments == 0, item.Kind == "class" && use.Member != "":
			// No call: `export default Card`, `Card.displayName = 'Card'`, the Card of `<Card.Header>`, a static member.
			continue
		case wraps(use):
			if wrapper := f.items[*use.From]; !seen[wrapper.Key] && !o.read(wrapper, p, seen) {
				return false
			}
			continue
		case use.Access != "call" && !use.JSX, use.Arguments < 0:
			return false
		}
		p.add(use)
		own := use.From != nil && *use.From == item.Key
		if !own && !use.Test && !f.isTest(use.File) && !f.isTestHelper(use.Module) {
			p.calls++
		}
	}
	return true
}

func (p *passed) add(call *model.Reference) {
	p.most = max(p.most, call.Arguments)
	for i := range call.Arguments {
		if i >= len(call.Given) || call.Given[i].Untold {
			p.hidden[i] = true
			continue
		}
		if p.given[i] == nil {
			p.given[i] = map[string]bool{}
		}
		for _, name := range call.Given[i].Names {
			p.given[i][name] = true
		}
	}
}

// bag is the object functions take their options in: of the type of, or of one written in place.
type bag struct {
	of *model.Item
	// takers are the functions, names the members a caller may leave out, given those some call sets.
	takers       []*model.Item
	names, given []string
	calls        int
	// hidden: some call sets what cannot be seen.
	hidden bool
}

func (b *bag) take(option model.Option, taker *model.Item, p passed) {
	if !slices.Contains(b.names, option.Name) {
		b.names = append(b.names, option.Name)
	}
	if slices.Contains(b.takers, taker) {
		return
	}
	b.takers = append(b.takers, taker)
	b.calls += p.calls
	b.hidden = b.hidden || !p.known && !p.dead || p.hidden[option.Index]
	for name := range p.given[option.Index] {
		b.given = append(b.given, name)
	}
}

// left are the members no call sets.
func (o *offers) left(b *bag) []string {
	if b.hidden || b.calls == 0 {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(b.names), func(name string) bool {
		return o.quoted[name] || slices.Contains(b.given, name)
	})
}

// shared: something else than the functions uses the type, so what they leave out may be of use there. A type made of
// it is theirs too when only they take that.
func (o *offers) shared(b *bag) bool {
	seen := map[string]bool{}
	var elsewhere func(key string) bool
	elsewhere = func(key string) bool {
		seen[key] = true
		return slices.ContainsFunc(o.c.facts.into[key], func(use *model.Reference) bool {
			if use.From == nil {
				return true
			}
			user := o.c.facts.items[*use.From]
			if user != nil && (user.Kind == "interface" || user.Kind == "type") {
				return !seen[user.Key] && elsewhere(user.Key)
			}
			return !slices.Contains(b.takers, user)
		})
	}
	return elsewhere(b.of.Key)
}

func (o *offers) functionFinding(item *model.Item, p passed, names []string) Finding {
	name := qualifiedName(item, o.c.facts.items)
	message := fmt.Sprintf("%s takes an optional %s that no call passes", name, names[0])
	advice := "delete the parameter and keep its default in the body"
	if len(names) > 1 {
		message = fmt.Sprintf("%s takes %d optional parameters that no call passes: %s", name, len(names), listed(names, 6))
		advice = "delete the parameters and keep their defaults in the body"
	}
	return Finding{
		Rule:     UnusedOption,
		Key:      fmt.Sprintf("unused-option:%s#%s", item.File, name),
		Severity: "warning",
		Message:  message,
		File:     item.File,
		Line:     item.Line,
		Column:   item.Column,
		Notes: []Note{
			note(fmt.Sprintf("%d %s, with at most %d %s", p.calls, pluralWord(p.calls, "call", "calls"), p.most,
				pluralWord(p.most, "argument", "arguments"))),
			help(advice),
		},
		Metric: len(names),
	}
}

func (o *offers) typeFinding(b *bag, names []string) Finding {
	takers := make([]string, len(b.takers))
	for i, taker := range b.takers {
		takers[i] = qualifiedName(taker, o.c.facts.items)
	}
	functions := listed(takers, 3)
	message := fmt.Sprintf("%s has an optional %s that no call of %s passes", b.of.Name, names[0], functions)
	advice := "delete it and keep its default in the body"
	if len(names) > 1 {
		message = fmt.Sprintf("%s has %d optional members that no call of %s passes: %s", b.of.Name, len(names), functions, listed(names, 6))
		advice = "delete them and keep their defaults in the body"
	}
	at := b.of
	for _, member := range o.c.facts.children[b.of.Key] {
		if member.Name == names[0] {
			at = member
		}
	}
	return Finding{
		Rule:     UnusedOption,
		Key:      fmt.Sprintf("unused-option:%s#%s", b.of.File, b.of.Name),
		Severity: "warning",
		Message:  message,
		File:     at.File,
		Line:     at.Line,
		Column:   at.Column,
		Notes:    []Note{note(fmt.Sprintf("%d %s", b.calls, pluralWord(b.calls, "call", "calls"))), help(advice)},
		Metric:   len(names),
	}
}
