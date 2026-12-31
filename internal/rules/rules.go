package rules

import (
	"slices"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// Run runs every rule over a model. Rules cannot be turned off, only tuned in the config. The result is never nil.
func Run(m *model.Model, cfg config.Config) []Finding {
	c := &context{model: m, facts: buildFacts(m, config.FileGlobMatcher(cfg.Rules.DeadExport.Entry)), config: cfg}
	findings := []Finding{}
	for _, rule := range catalogue {
		findings = append(findings, rule.run(c)...)
	}
	if len(m.Unparsed) > 0 {
		unparsed := map[string]bool{}
		for _, file := range m.Unparsed {
			unparsed[file.File] = true
		}
		findings = slices.DeleteFunc(findings, func(finding Finding) bool { return unparsed[finding.File] })
	}
	slices.SortStableFunc(findings, func(a, b Finding) int {
		if d := slices.Index(RULES, a.Rule) - slices.Index(RULES, b.Rule); d != 0 {
			return d
		}
		return textorder.Compare(a.Key, b.Key)
	})
	return findings
}
