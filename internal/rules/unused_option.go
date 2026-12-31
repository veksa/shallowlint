package rules

import (
	"fmt"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// unusedOption reports an optional parameter no call passes: the function offers a choice nobody makes, and its body
// carries the code for it. Every use of the function must be a call whose arguments can be counted; a function
// handed on as a value may be called with anything. A parameter only tests pass is left alone: it is how a test puts
// in a clock or a fake. TypeScript only. One finding per function, listing its parameters.
func unusedOption(c *context) []Finding {
	f := c.facts
	unresolved := map[string]bool{}
	for _, where := range c.model.UnresolvedNames {
		if _, name, ok := strings.Cut(where, ": "); ok {
			unresolved[name] = true
		}
	}
	quoted := map[string]bool{}
	for _, name := range c.model.QuotedNames {
		quoted[name] = true
	}
	// Platform variants of a module (`media.ts`, `media.native.ts`) declare one function several times: its parameters
	// are one signature, and a call goes to one of them.
	variants := map[string]int{}
	variant := func(item *model.Item) string { return item.Module + "\x00" + qualifiedName(item, f.items) }
	offers := false
	for _, item := range f.all {
		if item.Kind == "function" || item.Kind == "variable" || item.Kind == "method" {
			variants[variant(item)]++
			offers = offers || len(item.Options) > 0
		}
	}
	if !offers {
		return nil
	}
	uses := map[string][]*model.Reference{}
	for _, reference := range c.model.ReferenceList() {
		if item := f.items[reference.Target]; item != nil && len(item.Options) > 0 && reference.Access != "type" {
			uses[reference.Target] = append(uses[reference.Target], reference)
		}
	}
	d := c.live()
	var findings []Finding
	for _, key := range f.itemOrder {
		item := f.items[key]
		if len(item.Options) == 0 || item.Implements || item.Abstract || len(item.Decorators) > 0 ||
			f.isTest(item.File) || f.isTestHelper(item.Module) || variants[variant(item)] > 1 || f.inUnparsed(item) ||
			item.Parent != nil && (unresolved[item.Name] || quoted[item.Name]) {
			continue
		}
		top := f.topOf(key)
		if top == nil || !d.alive[top.Key] ||
			!hidden(item) && top.Exported && (d.api[top.Key] || d.libs[d.projectOf[top.Module]]) {
			continue
		}
		most, calls, countable := 0, 0, true
		for _, use := range uses[key] {
			if use.Access != "call" || use.Arguments < 0 {
				countable = false
				break
			}
			most = max(most, use.Arguments)
			own := use.From != nil && *use.From == key
			if !own && !use.Test && !f.isTest(use.File) && !f.isTestHelper(use.Module) {
				calls++
			}
		}
		if !countable || calls == 0 {
			continue
		}
		var names []string
		for _, option := range item.Options {
			if option.Index >= most {
				names = append(names, option.Name)
			}
		}
		if len(names) == 0 {
			continue
		}
		name := qualifiedName(item, f.items)
		message := fmt.Sprintf("%s takes an optional %s that no call passes", name, names[0])
		advice := "delete the parameter and keep its default in the body"
		if len(names) > 1 {
			message = fmt.Sprintf("%s takes %d optional parameters that no call passes: %s", name, len(names), listed(names, 6))
			advice = "delete the parameters and keep their defaults in the body"
		}
		findings = append(findings, Finding{
			Rule:     UnusedOption,
			Key:      fmt.Sprintf("unused-option:%s#%s", item.File, name),
			Severity: "warning",
			Message:  message,
			File:     item.File,
			Line:     item.Line,
			Column:   item.Column,
			Notes: []Note{
				note(fmt.Sprintf("%d %s, with at most %d %s", calls, pluralWord(calls, "call", "calls"), most,
					pluralWord(most, "argument", "arguments"))),
				help(advice),
			},
			Metric: len(names),
		})
	}
	return findings
}
