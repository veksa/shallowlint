// Package rules runs the rules over a model: module-cycle, tangle, field-leak, shallow-module, shared-mutable-state,
// layers, dead-export, dead-member, duplicate-code, cloned-module, twin-constant, scattered-env, dead-handler,
// write-only-state, unused-option and undeclared-dependency.
package rules

import (
	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

// RuleID names a rule.
type RuleID string

const (
	ModuleCycle   RuleID = "module-cycle"
	Tangle        RuleID = "tangle"
	FieldLeak     RuleID = "field-leak"
	ShallowModule RuleID = "shallow-module"
	// SharedMutableState and Layers come after the four first rules: their order is the order findings are listed.
	SharedMutableState   RuleID = "shared-mutable-state"
	Layers               RuleID = "layers"
	DeadExport           RuleID = "dead-export"
	DuplicateCode        RuleID = "duplicate-code"
	DeadMember           RuleID = "dead-member"
	ClonedModule         RuleID = "cloned-module"
	TwinConstant         RuleID = "twin-constant"
	ScatteredEnv         RuleID = "scattered-env"
	DeadHandler          RuleID = "dead-handler"
	WriteOnlyState       RuleID = "write-only-state"
	UnusedOption         RuleID = "unused-option"
	UndeclaredDependency RuleID = "undeclared-dependency"
)

// Note is a line under a finding: a `note` or a `help`.
type Note struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Finding is one problem a rule found. The JSON field order is part of the output format: keep it.
type Finding struct {
	Rule RuleID `json:"rule"`
	// Key is structural and survives edits: no line numbers.
	Key      string `json:"key"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Notes    []Note `json:"notes"`
	// Metric is how bad it is, for the ratchet: bigger is worse.
	Metric int `json:"metric"`
}

// context is what every rule gets.
type context struct {
	model  *model.Model
	facts  *facts
	config config.Config
	// cyclic: two modules sit in one import cycle, so the cycle finding already covers them.
	cyclic func(a, b string) bool
	// liveness is what dead-export and dead-member find alive, worked out once.
	liveness *liveness
}

// live works out once what the entry points reach.
func (c *context) live() *liveness {
	if c.liveness == nil {
		c.liveness = newLiveness(c)
		c.liveness.run()
	}
	return c.liveness
}

// Show is a module id for people: the root module is `.`.
func Show(module string) string {
	if module == "" {
		return "."
	}
	return module
}

func note(text string) Note { return Note{Kind: "note", Text: text} }
func help(text string) Note { return Note{Kind: "help", Text: text} }
