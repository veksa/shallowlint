package rules

import (
	"fmt"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/model"
)

const (
	// minDecisions and linesPerDecision tell a function that decides something all the way through from a long list: the
	// markup of a page, a table of settings, a text.
	minDecisions     = 15
	linesPerDecision = 20
	// lengthStep is how much longer a recorded function may grow before it counts as worse.
	lengthStep = 50
)

// longFunction reports a function with more lines of its own than the limit, the functions inside it left out, when it
// branches or loops at least once in every linesPerDecision of them.
func longFunction(c *context) []Finding {
	most := max(c.config.Rules.LongFunction.MaxLines, clones.LongFloor)
	moduleOf := map[string]string{}
	for _, module := range c.model.Modules {
		for _, file := range module.Files {
			moduleOf[file] = module.ID
		}
	}
	longest := map[string]model.LongFunction{}
	var order []string
	for _, function := range c.model.Long {
		module := moduleOf[function.File]
		if function.Lines <= most || function.Decisions < max(minDecisions, function.Lines/linesPerDecision) || c.facts.isTest(function.File) ||
			c.facts.languages[module] == "" && c.facts.isTestHelper(module) {
			continue
		}
		// Two of one name in a file, as the methods of two classes may be, are one finding.
		key := fmt.Sprintf("long-function:%s#%s", function.File, functionName(function.Name, function.Within))
		known, again := longest[key]
		if !again {
			order = append(order, key)
		}
		if !again || function.Lines > known.Lines {
			longest[key] = function
		}
	}
	var findings []Finding
	for _, key := range order {
		function := longest[key]
		findings = append(findings, Finding{
			Rule:     LongFunction,
			Key:      key,
			Severity: "warning",
			Message: fmt.Sprintf("%s has %d lines of its own, with %d decisions in them", functionName(function.Name, function.Within),
				function.Lines, function.Decisions),
			File:   function.File,
			Line:   function.Line,
			Column: 1,
			Notes: []Note{
				note("the functions inside it are not counted"),
				help("find what it decides that a module of its own could hide — a calculation, a state, a part of the screen — and move that out whole"),
			},
			Metric: function.Lines / lengthStep,
		})
	}
	return findings
}
