package rules

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// messageMatchers are the functions of state and event libraries that take a message factory to recognise its
// messages: they receive it, never send it.
var messageMatchers = map[string]bool{"isType": true, "isTypeOf": true, "ofType": true, "ofAction": true,
	"isActionOf": true, "case": true, "cases": true, "addCase": true, "addMatcher": true, "on": true,
	"OnEvent": true, "filterAction": true, "matchAction": true}

// isMatcher: a matcher's name, one the config lists, or a variant a library gives it (`isTypeOfAndGetPayload`, `ofTypeOrNull`).
func isMatcher(name string, more map[string]bool) bool {
	return messageMatchers[name] || more[name] || strings.HasPrefix(name, "isTypeOf") || strings.HasPrefix(name, "ofType")
}

// deadHandler reports a message factory — an action creator — that code handles and nothing sends: each handler
// waits for a message no production code ever dispatches. A reference sends when it calls the factory or hands it to
// anything but a library's matcher: a function of the repository, an object, a JSX attribute may dispatch it later.
// It receives when a matcher takes it (`ofType(add)`, `builder.case(add, …)`) or its `match` is called.
func deadHandler(c *context) []Finding {
	matchers := map[string]bool{}
	for _, name := range c.config.Rules.DeadHandler.Matchers {
		matchers[name] = true
	}
	repository := map[string]bool{}
	for _, item := range c.model.Items {
		if (item.Kind == "function" || item.Kind == "method" || item.Kind == "variable") && !c.facts.isTest(item.File) &&
			!matchers[item.Name] {
			repository[item.Name] = true
		}
	}
	testSends := map[string]int{}
	for _, reference := range c.model.ReferenceList() {
		if (c.facts.isTest(reference.File) || reference.Test) && c.isMessage(reference.Target) &&
			sends(reference, repository, matchers) {
			testSends[reference.Target]++
		}
	}
	list := c.model.ItemList()
	items := map[string]*model.Item{}
	for _, item := range list {
		items[item.Key] = item
	}
	var findings []Finding
	for _, item := range list {
		if !item.Message || c.facts.isTest(item.File) || c.facts.inUnparsed(item) {
			continue
		}
		var received []*model.Reference
		sent := false
		for _, reference := range c.facts.into[item.Key] {
			if reference.Test || reference.Access == "type" {
				continue
			}
			switch {
			case receives(reference, repository, matchers):
				received = append(received, reference)
			case sends(reference, repository, matchers):
				sent = true
			}
		}
		if sent || len(received) == 0 {
			continue
		}
		findings = append(findings, deadHandlerFinding(item, items, received, testSends[item.Key] > 0))
	}
	return findings
}

func (c *context) isMessage(key string) bool {
	item := c.facts.items[key]
	return item != nil && item.Message
}

// receives: a library's matcher takes the factory, or the code asks the factory whether a message is its own.
func receives(reference *model.Reference, repository, matchers map[string]bool) bool {
	return reference.Member == "match" || reference.Passed && reference.Argument != "" &&
		isMatcher(reference.Argument, matchers) && !repository[reference.Argument]
}

// sends: the code calls the factory, or hands it on to anything that is not a matcher. A member read off it (its
// `type`, its `match`) neither sends nor receives.
func sends(reference *model.Reference, repository, matchers map[string]bool) bool {
	if reference.Access == "type" || reference.Member != "" || receives(reference, repository, matchers) {
		return false
	}
	return true
}

func deadHandlerFinding(item *model.Item, items map[string]*model.Item, received []*model.Reference, testsSend bool) Finding {
	slices.SortFunc(received, func(a, b *model.Reference) int {
		return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line, a.Column-b.Column)
	})
	name := qualifiedName(item, items)
	var notes []Note
	for i, reference := range received {
		if i == maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(received)-maxPlaces)))
			break
		}
		by := ""
		if reference.From != nil {
			if from := items[*reference.From]; from != nil {
				by = qualifiedName(from, items) + " "
			}
		}
		how := "through " + reference.Argument
		if reference.Member == "match" {
			how = "with match"
		}
		notes = append(notes, note(fmt.Sprintf("%shandles it at %s:%d:%d, %s", by, reference.File, reference.Line,
			reference.Column, how)))
	}
	message := fmt.Sprintf("%s is handled in %d %s, but no code sends it", name, len(received),
		pluralWord(len(received), "place", "places"))
	if testsSend {
		message = fmt.Sprintf("%s is handled in %d %s, but only tests send it", name, len(received),
			pluralWord(len(received), "place", "places"))
	}
	notes = append(notes, help("dispatch it where the event happens, or delete it with the handlers that wait for it"))
	return Finding{
		Rule:     DeadHandler,
		Key:      "dead-handler:" + item.File + "#" + name,
		Severity: "warning",
		Message:  message,
		File:     item.File,
		Line:     item.Line,
		Column:   item.Column,
		Notes:    notes,
		Metric:   len(received),
	}
}
