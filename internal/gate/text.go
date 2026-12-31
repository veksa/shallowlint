package gate

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/report"
	"github.com/veksa/shallowlint/internal/rules"
)

const (
	// maxFindings is how many characters of a block's reason the findings may take: the rest of it says what to do.
	maxFindings = 6_000
	// maxLines is how many findings a list of one line each names.
	maxLines = 10
	// maxLine is the length of a finding in such a list.
	maxLine = 220
)

// reason is what the agent reads when it is blocked.
func reason(seen []view, start string) string {
	var text strings.Builder
	for _, v := range seen {
		if v.loosened != "" {
			fmt.Fprintf(&text, "shallowlint: this session %s. Only a person moves the gate: put it back and fix the findings "+
				"instead, or ask the user to make that change.\n\n", v.loosened)
		}
	}
	for _, v := range seen {
		if len(v.broken) > 0 {
			var lines []string
			for _, file := range v.broken {
				lines = append(lines, fmt.Sprintf("%s:%d:%d: %s", filepath.Join(v.folder, file.File), file.Line, file.Column, file.Message))
			}
			text.WriteString("shallowlint: files that no longer parse since this session started, so nothing in them is checked. Mend them, " +
				"unless another session working in this folder is in the middle of an edit.\n" + list(lines) + "\n")
		}
	}
	fired := map[rules.RuleID]bool{}
	for i, v := range seen {
		if len(v.failing) == 0 {
			continue
		}
		where := ""
		if i > 0 {
			where = " In " + v.folder + ":"
		}
		text.WriteString("shallowlint: findings that are new or worse since this session started." + where + "\n\n")
		written := 0
		for n, finding := range v.failing {
			fired[finding.Rule] = true
			block := report.FormatFinding(finding, "the code the session started with")
			if written += len(block); n > 0 && written > maxFindings {
				fmt.Fprintf(&text, "… and %d more: `npx shallowlint --base %s` in %s lists them all\n\n", len(v.failing)-n, short(v.start), v.folder)
				break
			}
			text.WriteString(block + "\n\n")
		}
	}
	if len(fired) > 0 {
		text.WriteString("Fix them at the root, not with mechanical moves that hide them; `npx shallowlint explain <rule>` says more.\n" +
			rules.Advice(func(rule rules.RuleID) bool { return fired[rule] }) +
			"If one is about code that another session working in this folder wrote, leave it and say so.\n")
	}
	if older := olderText(seen); older != "" {
		text.WriteString("\n" + older + "They block nothing. Fix one if it is about the code you are changing anyway.\n")
	}
	return text.String()
}

func short(sha string) string { return sha[:min(12, len(sha))] }

// remains says what a session that is not blocked again leaves.
func remains(seen []view) string {
	var parts []string
	failing, broken := 0, 0
	for _, v := range seen {
		if v.loosened != "" {
			parts = append(parts, "this session "+v.loosened)
		}
		failing += len(v.failing)
		broken += len(v.broken)
	}
	switch {
	case failing == 1:
		parts = append(parts, "1 new or worse finding remains")
	case failing > 1:
		parts = append(parts, fmt.Sprintf("%d new or worse findings remain", failing))
	}
	switch {
	case broken == 1:
		parts = append(parts, "1 file does not parse")
	case broken > 1:
		parts = append(parts, fmt.Sprintf("%d files do not parse", broken))
	}
	return strings.Join(parts, ", ")
}

// olderText lists the findings in the files the session changed that it did not add; "" for none.
func olderText(seen []view) string {
	var lines []string
	for _, v := range seen {
		for _, finding := range v.older {
			lines = append(lines, line(finding))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "Older findings in the files this session changed:\n" + list(lines)
}

// leftText is what the agent is told at the start of a session: what earlier ones left, and no baseline lets in.
func leftText(folder string, left []leftover) string {
	accepted, _ := ratchet.ReadBaseline(filepath.Join(folder, ratchet.BaselineFile))
	var lines []string
	for _, l := range left {
		if l.Root == folder && (accepted == nil || !accepted.Covers(l.Key, l.Metric)) {
			lines = append(lines, l.Line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "shallowlint: earlier sessions in this folder added these findings and left them:\n" + list(lines) +
		"`npx shallowlint` tells which still hold, `npx shallowlint explain <rule>` how to fix them. Fix the ones about the code you change, at the root.\n"
}

func list(lines []string) string {
	var text strings.Builder
	for _, line := range lines[:min(len(lines), maxLines)] {
		text.WriteString("- " + line + "\n")
	}
	if len(lines) > maxLines {
		fmt.Fprintf(&text, "- … and %d more\n", len(lines)-maxLines)
	}
	return text.String()
}

// line is a finding in one line.
func line(finding ratchet.Judged) string {
	message := []rune(strings.Join(strings.Fields(finding.Message), " "))
	if len(message) > maxLine {
		message = append(message[:maxLine], '…')
	}
	return fmt.Sprintf("%s: %s (%s:%d)", finding.Rule, string(message), finding.File, finding.Line)
}
