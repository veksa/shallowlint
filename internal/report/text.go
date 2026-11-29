// Package report writes findings as text, JSON, SARIF and GitHub workflow commands, and the model as JSON.
package report

import (
	"fmt"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/rules"
)

// Findings as text in the style of rustc: a headline, the place, then notes and help. With a baseline only the new
// and worse findings are shown in full (all of them with `all`), then the stale keys, then one summary line.

const maxStale = 10

func plural(count int, word string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, word)
	}
	return fmt.Sprintf("%d %ss", count, word)
}

func block(finding ratchet.Judged, baselined bool) string {
	lines := []string{
		fmt.Sprintf("%s[%s]: %s", finding.Severity, finding.Rule, finding.Message),
		fmt.Sprintf("  --> %s:%d:%d", finding.File, finding.Line, finding.Column),
	}
	for _, note := range finding.Notes {
		lines = append(lines, fmt.Sprintf("   = %s: %s", note.Kind, note.Text))
	}
	if baselined {
		was := ""
		if finding.Was != nil {
			was = jsjson.FormatNumber(*finding.Was)
		}
		switch finding.Status {
		case ratchet.New:
			lines = append(lines, "   = note: new: not in the baseline")
		case ratchet.Worse:
			lines = append(lines, fmt.Sprintf("   = note: worse than the baseline: %s → %d", was, finding.Metric))
		case ratchet.Better:
			lines = append(lines, fmt.Sprintf("   = note: better than the baseline: %s → %d", was, finding.Metric))
		}
	}
	lines = append(lines, "   = key: "+finding.Key)
	return strings.Join(lines, "\n")
}

// SummaryLine is the last line, for badges: `shallowlint: 3 errors (1 new), 0 warnings`.
func SummaryLine(comparison ratchet.Comparison, baselined bool) string {
	findings := comparison.Findings
	if len(findings) == 0 {
		return "shallowlint: clean"
	}
	errors, fresh, worse := 0, 0, 0
	for _, finding := range findings {
		if finding.Severity != "error" {
			continue
		}
		errors++
		switch finding.Status {
		case ratchet.New:
			fresh++
		case ratchet.Worse:
			worse++
		}
	}
	warnings := len(findings) - errors
	if !baselined {
		return fmt.Sprintf("shallowlint: %s, %s", plural(errors, "error"), plural(warnings, "warning"))
	}
	worseText := ""
	if worse > 0 {
		worseText = fmt.Sprintf(", %d worse", worse)
	}
	return fmt.Sprintf("shallowlint: %s (%d new%s), %s", plural(errors, "error"), fresh, worseText, plural(warnings, "warning"))
}

// FormatComparison writes judged findings as text; all lists the findings the baseline covers too.
func FormatComparison(comparison ratchet.Comparison, baselined, all bool) string {
	var blocks []string
	shown := 0
	for _, finding := range comparison.Findings {
		if !baselined || all || ratchet.Changed(finding) {
			blocks = append(blocks, block(finding, baselined))
			shown++
		}
	}
	if baselined {
		if hidden := len(comparison.Findings) - shown; hidden > 0 {
			blocks = append(blocks, plural(hidden, "finding")+" no worse than the baseline (--all lists them)")
		}
		if count := len(comparison.Stale); count > 0 {
			verb := "fire"
			if count == 1 {
				verb = "fires"
			}
			lines := []string{fmt.Sprintf("%s no longer %s:", plural(count, "baseline key"), verb)}
			for _, stale := range comparison.Stale[:min(count, maxStale)] {
				lines = append(lines, "  "+stale.Key)
			}
			if count > maxStale {
				lines = append(lines, fmt.Sprintf("  … and %d more", count-maxStale))
			}
			lines = append(lines, "   = help: run with --shrink to drop them from the baseline")
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}
	blocks = append(blocks, SummaryLine(comparison, baselined))
	return strings.Join(blocks, "\n\n") + "\n"
}

// FormatFindings writes findings without a baseline.
func FormatFindings(findings []rules.Finding) string {
	return FormatComparison(ratchet.Compare(findings, nil), false, false)
}
