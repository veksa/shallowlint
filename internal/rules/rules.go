package rules

import (
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// RULES are the rules in the order findings are listed.
var RULES = []RuleID{ModuleCycle, Tangle, FieldLeak, ShallowModule, SharedMutableState, Layers, DeadExport, DeadMember, DuplicateCode, ClonedModule, TwinConstant, ScatteredEnv, DeadHandler, WriteOnlyState, UnusedOption, UndeclaredDependency}

// Run runs every rule over a model. Rules cannot be turned off, only tuned in the config. The result is never nil.
func Run(m *model.Model, cfg config.Config) []Finding {
	facts := buildFacts(m, config.FileGlobMatcher(cfg.Rules.DeadExport.Entry))
	cycles := moduleCycle(&context{model: m, facts: facts, config: cfg, cyclic: func(string, string) bool { return false }})
	group := map[string]int{}
	for index, finding := range cycles {
		if finding.Severity != "error" {
			continue
		}
		for _, module := range strings.Split(strings.TrimPrefix(finding.Key, "module-cycle:"), "+") {
			if module == "." {
				module = ""
			}
			group[module] = index
		}
	}
	cyclic := func(a, b string) bool {
		ga, ok := group[a]
		if !ok {
			return false
		}
		gb, ok := group[b]
		return ok && ga == gb
	}
	c := &context{model: m, facts: facts, config: cfg, cyclic: cyclic}
	findings := slices.Concat(cycles, tangle(c), fieldLeak(c), shallowModule(c), sharedMutableState(c), layers(c), deadExport(c), deadMember(c), duplicateCode(c), clonedModule(c), twinConstant(c), scatteredEnv(c), deadHandler(c), writeOnlyState(c), unusedOption(c), undeclaredDependency(c))
	if findings == nil {
		findings = []Finding{}
	}
	slices.SortStableFunc(findings, func(a, b Finding) int {
		if d := slices.Index(RULES, a.Rule) - slices.Index(RULES, b.Rule); d != 0 {
			return d
		}
		return textorder.Compare(a.Key, b.Key)
	})
	return findings
}
