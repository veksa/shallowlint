package rules

import "strings"

// advice is what to ask about a finding before changing the code: a line for each rule, or for rules that share one.
var advice = []struct {
	rules []RuleID
	text  string
}{
	{[]RuleID{ModuleCycle, Tangle}, "which layer should each module sit on? Which module should know about which?"},
	{[]RuleID{FieldLeak, ShallowModule}, "why do these fields and functions exist, and how are they used? Can they go\n" +
		"    behind a narrow interface? Fix the leaks of one type together, not one at a time."},
	{[]RuleID{SharedMutableState, Layers}, "which module should own this state? Which way should the dependency point?"},
	{[]RuleID{DeadExport}, "delete what nothing reaches, with its tests; if a framework starts it, list it as an entry."},
	{[]RuleID{DeadMember}, "delete the methods nothing calls, with their tests; if a framework calls one by name, say so in the code."},
	{[]RuleID{DuplicateCode}, "which module should own this code? Keep one copy there and call it from each place."},
	{[]RuleID{ClonedModule}, "what do these modules have in common? Write it once and let each pass in what is its own."},
	{[]RuleID{TwinConstant}, "which module owns this name? Keep one constant there and import it everywhere; another language keeps one of its own."},
	{[]RuleID{ScatteredEnv}, "read the variable once, in one config module with one default, and pass the value on."},
	{[]RuleID{DeadHandler}, "is this message still meant to happen? Dispatch it where it happens, or delete it with its handlers."},
	{[]RuleID{WriteOnlyState}, "who was meant to read this? Use the value there, or delete the field with the code that writes it."},
	{[]RuleID{UnusedOption}, "does anyone need this choice? Delete the parameter and keep its default in the body."},
	{[]RuleID{UndeclaredDependency}, "add the package to the package.json of the code that imports it, or stop importing it."},
	{[]RuleID{UnusedDependency}, "was this list copied from another package? Take out what the code here does not need."},
	{[]RuleID{StaleDoc}, "say what holds now, or delete it. Does the document need a list the code already gives?"},
	{[]RuleID{DocSize}, "what does every reader need? Move the rest to documents of their own and point to them."},
	{[]RuleID{OrphanDoc}, "who should read this, and from where do they come? Link it there, or delete it."},
	{[]RuleID{LongFunction}, "what does it decide that a module of its own could hide? Do not cut it into steps that share its variables."},
}

// Advice is a Markdown list, two spaces in, of what to ask about findings of the rules asked for.
func Advice(asked func(RuleID) bool) string {
	var list strings.Builder
	for _, line := range advice {
		var names []string
		wanted := false
		for _, rule := range line.rules {
			names = append(names, "`"+string(rule)+"`")
			wanted = wanted || asked(rule)
		}
		if wanted {
			list.WriteString("  - " + strings.Join(names, ", ") + ": " + line.text + "\n")
		}
	}
	return list.String()
}
