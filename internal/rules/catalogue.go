package rules

// RuleID names a rule.
type RuleID string

const (
	ModuleCycle          RuleID = "module-cycle"
	Tangle               RuleID = "tangle"
	FieldLeak            RuleID = "field-leak"
	ShallowModule        RuleID = "shallow-module"
	SharedMutableState   RuleID = "shared-mutable-state"
	Layers               RuleID = "layers"
	DeadExport           RuleID = "dead-export"
	DeadMember           RuleID = "dead-member"
	DuplicateCode        RuleID = "duplicate-code"
	ClonedModule         RuleID = "cloned-module"
	TwinConstant         RuleID = "twin-constant"
	ScatteredEnv         RuleID = "scattered-env"
	DeadHandler          RuleID = "dead-handler"
	WriteOnlyState       RuleID = "write-only-state"
	UnusedOption         RuleID = "unused-option"
	UndeclaredDependency RuleID = "undeclared-dependency"
	UnusedDependency     RuleID = "unused-dependency"
	StaleDoc             RuleID = "stale-doc"
	DocSize              RuleID = "doc-size"
	OrphanDoc            RuleID = "orphan-doc"
	LongFunction         RuleID = "long-function"
)

// catalogue is every rule, in the order findings are listed: its name, what it finds in a sentence, and how it runs. A
// new rule is a line here and in the advice, and a page in docs/rules.
var catalogue = []struct {
	id    RuleID
	finds string
	run   func(*context) []Finding
}{
	{ModuleCycle, "Modules import each other in a cycle.", moduleCycle},
	{Tangle, "A folder and a module inside it need each other.", tangle},
	{FieldLeak, "State of one module is changed, or read, from others.", fieldLeak},
	{ShallowModule, "A caller has to know more of a module than the module hides.", shallowModule},
	{SharedMutableState, "A global changed at runtime is shared by several modules.", sharedMutableState},
	{Layers, "A layer uses a layer above it.", layers},
	{DeadExport, "An exported item nothing alive reaches.", deadExport},
	{DeadMember, "A method of a live class that nothing but tests calls.", deadMember},
	{DuplicateCode, "A function body is written more than once.", duplicateCode},
	{ClonedModule, "Modules are near copies of each other.", clonedModule},
	{TwinConstant, "A constant's value is written again in another module.", twinConstant},
	{ScatteredEnv, "An environment variable is read in several modules.", scatteredEnv},
	{DeadHandler, "A message is handled but never sent.", deadHandler},
	{WriteOnlyState, "State is written and never read.", writeOnlyState},
	{UnusedOption, "An optional parameter that no call passes.", unusedOption},
	{UndeclaredDependency, "A package is imported that no package.json declares.", undeclaredDependency},
	{UnusedDependency, "A package.json names a package of the repository that nothing in its folder uses.", unusedDependency},
	{StaleDoc, "A document points to files, scripts or pages that are gone.", staleDoc},
	{DocSize, "A document is longer than its reader takes in.", docSize},
	{OrphanDoc, "Nothing in the repository points to a document.", orphanDoc},
	{LongFunction, "A function is too long to hold in mind.", longFunction},
}

// RULES are the rules in the order findings are listed.
var RULES = func() []RuleID {
	var ids []RuleID
	for _, rule := range catalogue {
		ids = append(ids, rule.id)
	}
	return ids
}()

// Summary is what a rule finds, in a sentence.
func Summary(id RuleID) string {
	for _, rule := range catalogue {
		if rule.id == id {
			return rule.finds
		}
	}
	return ""
}
