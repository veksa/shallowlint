package report

import (
	"fmt"
	"strings"

	"github.com/veksa/shallowlint/internal/ratchet"
)

// Findings as GitHub workflow commands: an annotation on the line for each finding — every one without a baseline,
// the new and worse ones with it.

// escapeData escapes the data of a workflow command: `%`, CR and LF.
func escapeData(text string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(text)
}

// escapeProperty escapes a property value: also `:` and `,`.
func escapeProperty(text string) string {
	return strings.NewReplacer(":", "%3A", ",", "%2C").Replace(escapeData(text))
}

// FormatGithub writes judged findings as workflow commands, then the summary line.
func FormatGithub(comparison ratchet.Comparison, baselined bool) string {
	var lines []string
	for _, finding := range comparison.Findings {
		if baselined && !ratchet.Changed(finding) {
			continue
		}
		command := "warning"
		if finding.Severity == "error" {
			command = "error"
		}
		properties := strings.Join([]string{
			"file=" + escapeProperty(finding.File),
			fmt.Sprintf("line=%d", finding.Line),
			fmt.Sprintf("col=%d", finding.Column),
			"title=" + escapeProperty("shallowlint "+string(finding.Rule)),
		}, ",")
		body := []string{finding.Message}
		for _, note := range finding.Notes {
			body = append(body, note.Kind+": "+note.Text)
		}
		body = append(body, "key: "+finding.Key)
		lines = append(lines, fmt.Sprintf("::%s %s::%s", command, properties, escapeData(strings.Join(body, "\n"))))
	}
	lines = append(lines, SummaryLine(comparison, baselined))
	return strings.Join(lines, "\n") + "\n"
}
