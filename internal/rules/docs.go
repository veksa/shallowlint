package rules

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

// The rules about the Markdown documents of a repository: stale-doc, doc-size and orphan-doc.

// pastDocs are the documents that list what was: they point to what is gone by nature.
var pastDocs = regexp.MustCompile(`(?i)(^|/)(CHANGELOG|CHANGES|HISTORY|RELEASES|RELEASE[_-]?NOTES)[\w.-]*\.md$`)

// staleDoc reports a document that points to what is gone: files git once had, scripts a package.json once had, links
// that lead nowhere, globs of an agent's rule that match nothing. A person or an agent that follows it looks for them in vain, and trusts the rest of it less.
func staleDoc(c *context) []Finding {
	past := config.GlobMatcher(c.config.Rules.StaleDoc.History)
	var findings []Finding
	for _, doc := range c.model.Docs {
		if len(doc.Gone) == 0 || pastDocs.MatchString(doc.File) || past(doc.File) {
			continue
		}
		message := doc.File + ": " + whatIsGone(doc.Gone[0])
		var notes []Note
		if len(doc.Gone) > 1 {
			message = fmt.Sprintf("%s points to %d things that are gone", doc.File, len(doc.Gone))
			for i, gone := range doc.Gone {
				if i == maxPlaces {
					notes = append(notes, note(fmt.Sprintf("… %d more", len(doc.Gone)-maxPlaces)))
					break
				}
				notes = append(notes, note(fmt.Sprintf("line %d: %s", gone.Line, whatIsGone(gone))))
			}
		}
		notes = append(notes, help("say what holds now, or delete it; a document about the past goes in rules.stale-doc.history"))
		findings = append(findings, docFinding(StaleDoc, doc.File, doc.Gone[0].Line, message, len(doc.Gone), notes))
	}
	return findings
}

func whatIsGone(gone model.Gone) string {
	switch gone.Kind {
	case "link":
		return "the link " + gone.Name + " leads nowhere"
	case "glob":
		return "the glob " + gone.Name + " in its paths matches no file"
	case "script":
		return "no package.json has the script " + gone.Name + " any more"
	}
	if gone.Now != "" {
		return "the file " + gone.Name + " is gone; " + gone.Now + " has its name"
	}
	return "the file " + gone.Name + " is gone"
}

// size is how long a document is, in the unit of a limit.
type size struct {
	of   func(model.Doc) int
	unit string
}

var (
	inCharacters = size{func(doc model.Doc) int { return doc.Characters }, "characters"}
	inBytes      = size{func(doc model.Doc) int { return doc.Bytes }, "bytes"}
)

// readers are the tools that read documents by their name, and how much of one each takes in.
var readers = []struct {
	file *regexp.Regexp
	size size
	most int
	says string
}{
	{regexp.MustCompile(`(^|/)CLAUDE(\.local)?\.md$`), inCharacters, 40_000, "Claude Code warns about more than %s"},
	{regexp.MustCompile(`(^|/)AGENTS(\.override)?\.md$`), inBytes, 32_768, "Codex reads no more than %s"},
}

// maxDescription is how much of a skill's description an agent is shown.
const maxDescription = 1024

var skillFile = regexp.MustCompile(`(^|/)SKILL\.md$`)

// docSize reports a document longer than the config allows, or than the tool that reads it takes in when the config
// says nothing of it; and a skill whose description is.
func docSize(c *context) []Finding {
	type limit struct {
		names func(file string) bool
		most  int
	}
	var limits []limit
	for glob, most := range c.config.Rules.DocSize.Limits {
		limits = append(limits, limit{config.GlobMatcher([]string{glob}), most})
	}
	var findings []Finding
	for _, doc := range c.model.Docs {
		size, most, says := inCharacters, 0, "the limit is %s"
		for _, limit := range limits {
			if (most == 0 || limit.most < most) && limit.names(doc.File) {
				most = limit.most
			}
		}
		for _, reader := range readers {
			if most == 0 && reader.file.MatchString(doc.File) {
				size, most, says = reader.size, reader.most, reader.says
			}
		}
		if long := size.of(doc); most > 0 && long > most {
			findings = append(findings, docFinding(DocSize, doc.File, 1,
				fmt.Sprintf("%s is %s %s long; "+says, doc.File, thousands(long), size.unit, thousands(most)), long,
				[]Note{help("keep what every reader needs; move the rest to documents of their own, each with a line here that says when to read it")}))
		}
		if doc.Description > maxDescription && skillFile.MatchString(doc.File) {
			finding := docFinding(DocSize, doc.File, 1,
				fmt.Sprintf("the description of %s is %s characters long; the limit is %s", doc.File, thousands(doc.Description), thousands(maxDescription)),
				doc.Description, []Note{help("say what the skill does and when to use it; the rest belongs in its text")})
			finding.Key += "#description"
			findings = append(findings, finding)
		}
	}
	return findings
}

// orphanDoc reports a document that no other document and no code names: whoever needs it does not know it is there.
func orphanDoc(c *context) []Finding {
	entry := config.GlobMatcher(c.config.Rules.OrphanDoc.Entry)
	var findings []Finding
	for _, doc := range c.model.Docs {
		if doc.Loose && !entry(doc.File) {
			findings = append(findings, docFinding(OrphanDoc, doc.File, 1, "nothing in the repository points to "+doc.File, 1,
				[]Note{help("link it from the document its reader starts with, or delete it. One that is found from outside the repository goes in rules.orphan-doc.entry")}))
		}
	}
	return findings
}

// docGlobWarnings are the config's globs of documents that match none.
func docGlobWarnings(docs []model.Doc, cfg config.Config) []string {
	var warnings []string
	for _, setting := range []struct {
		key   string
		globs []string
		// toCome: the setting is for documents that are not written yet as well.
		toCome bool
	}{
		{"rules.stale-doc.history", cfg.Rules.StaleDoc.History, false},
		{"rules.doc-size.limits", slices.Sorted(maps.Keys(cfg.Rules.DocSize.Limits)), true},
		{"rules.orphan-doc.entry", cfg.Rules.OrphanDoc.Entry, false},
	} {
		for _, glob := range setting.globs {
			if setting.toCome && mayMatchLater(glob) {
				continue
			}
			match := config.GlobMatcher([]string{glob})
			if !slices.ContainsFunc(docs, func(doc model.Doc) bool { return match(doc.File) }) {
				warnings = append(warnings, fmt.Sprintf("%s %q matches no document", setting.key, glob))
			}
		}
	}
	return warnings
}

// mayMatchLater: a glob with a wildcard, such as one for the CLAUDE.md of every folder, that a Markdown document can match.
func mayMatchLater(glob string) bool {
	extension := path.Ext(glob)
	return strings.ContainsAny(glob, "*?") && (extension == "" || strings.EqualFold(extension, ".md"))
}

func docFinding(rule RuleID, file string, line int, message string, metric int, notes []Note) Finding {
	return Finding{
		Rule:     rule,
		Key:      string(rule) + ":" + file,
		Severity: "warning",
		Message:  message,
		File:     file,
		Line:     line,
		Column:   1,
		Notes:    notes,
		Metric:   metric,
	}
}

// thousands writes a number with commas: 15,016.
func thousands(number int) string {
	digits := strconv.Itoa(number)
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	return digits
}
