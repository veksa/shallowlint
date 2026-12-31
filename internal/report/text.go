// Package report writes findings as text, JSON, SARIF and GitHub workflow commands, and the model as JSON.
package report

import (
	"fmt"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/rules"
)

// Findings as text in the style of rustc: a headline, the place, then notes and help. With a baseline only the new
// and worse findings are shown in full (all of them with `all`), then the stale keys, then one summary line.

const maxStale = 10

const baseline = "the baseline"

// reference names what the findings were compared with: the baseline or the revision; "" for nothing.
func reference(result ratchet.Result) string {
	if !result.Baselined {
		return ""
	}
	if result.Against != nil {
		if rev, ok := strings.CutPrefix(*result.Against, "rev:"); ok {
			return rev
		}
	}
	return baseline
}

func plural(count int, word string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, word)
	}
	return fmt.Sprintf("%d %ss", count, word)
}

// FormatFinding writes one finding; against names what it was compared with, "" for nothing.
func FormatFinding(finding ratchet.Judged, against string) string {
	lines := []string{
		fmt.Sprintf("%s[%s]: %s", finding.Severity, finding.Rule, finding.Message),
		fmt.Sprintf("  --> %s:%d:%d", finding.File, finding.Line, finding.Column),
	}
	for _, note := range finding.Notes {
		lines = append(lines, fmt.Sprintf("   = %s: %s", note.Kind, note.Text))
	}
	if against != "" {
		was := ""
		if finding.Was != nil {
			was = jsjson.FormatNumber(*finding.Was)
		}
		switch finding.Status {
		case ratchet.New:
			lines = append(lines, "   = note: new: not in "+against)
		case ratchet.Worse:
			lines = append(lines, fmt.Sprintf("   = note: worse than %s: %s → %d", against, was, finding.Metric))
		case ratchet.Better:
			lines = append(lines, fmt.Sprintf("   = note: better than %s: %s → %d", against, was, finding.Metric))
		}
	}
	lines = append(lines, "   = key: "+finding.Key)
	return strings.Join(lines, "\n")
}

// SummaryLine is the last line, for badges: `shallowlint: 3 errors (1 new), 2 warnings (0 new, 1 worse)`.
func SummaryLine(result ratchet.Result) string {
	findings := result.Comparison.Findings
	if len(findings) == 0 {
		return "shallowlint: clean"
	}
	count := func(severity string) string {
		total, fresh, worse := 0, 0, 0
		for _, finding := range findings {
			if finding.Severity != severity {
				continue
			}
			total++
			switch finding.Status {
			case ratchet.New:
				fresh++
			case ratchet.Worse:
				worse++
			}
		}
		text := plural(total, severity)
		switch {
		case !result.Baselined || total == 0:
			return text
		case worse > 0:
			return fmt.Sprintf("%s (%d new, %d worse)", text, fresh, worse)
		}
		return fmt.Sprintf("%s (%d new)", text, fresh)
	}
	return fmt.Sprintf("shallowlint: %s, %s", count("error"), count("warning"))
}

// FormatText writes judged findings as text; all lists the ones that are no worse than what they were compared with too.
func FormatText(result ratchet.Result, all bool) string {
	var blocks []string
	shown := 0
	against := reference(result)
	for _, finding := range result.Comparison.Findings {
		if !result.Baselined || all || ratchet.Changed(finding) {
			blocks = append(blocks, FormatFinding(finding, against))
			shown++
		}
	}
	if result.Baselined {
		if hidden := len(result.Comparison.Findings) - shown; hidden > 0 {
			blocks = append(blocks, plural(hidden, "finding")+" no worse than "+against+" (--all lists them)")
		}
		if count := len(result.Comparison.Stale); count > 0 {
			blocks = append(blocks, gone(result))
		}
	}
	if result.Failed {
		blocks = append(blocks, Help(slices.DeleteFunc(slices.Clone(result.Comparison.Findings), func(finding ratchet.Judged) bool {
			return !result.Fails(finding)
		})))
	}
	blocks = append(blocks, SummaryLine(result))
	return strings.Join(blocks, "\n\n") + "\n"
}

// Help says how to go about findings: what to ask about each of their rules before changing the code.
func Help(findings []ratchet.Judged) string {
	return "Fix them at the root, not with mechanical moves that hide them; `npx shallowlint explain <rule>` says more.\n" +
		strings.TrimSuffix(rules.Advice(func(rule rules.RuleID) bool {
			return slices.ContainsFunc(findings, func(finding ratchet.Judged) bool { return finding.Rule == rule })
		}), "\n")
}

// gone lists the findings that no longer fire. Only a baseline file has to be told: a revision stays what it is.
func gone(result ratchet.Result) string {
	stale := result.Comparison.Stale
	what, help := plural(len(stale), "finding")+" of "+reference(result), ""
	if reference(result) == baseline {
		what, help = plural(len(stale), "baseline key"), "\n   = help: run with --shrink to drop them from the baseline"
	}
	verb := "fire"
	if len(stale) == 1 {
		verb = "fires"
	}
	lines := []string{what + " no longer " + verb + ":"}
	for _, key := range stale[:min(len(stale), maxStale)] {
		lines = append(lines, "  "+key.Key)
	}
	if len(stale) > maxStale {
		lines = append(lines, fmt.Sprintf("  … and %d more", len(stale)-maxStale))
	}
	return strings.Join(lines, "\n") + help
}
