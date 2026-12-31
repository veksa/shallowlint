package rules

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

func messages(findings []Finding) []string {
	var list []string
	for _, finding := range findings {
		list = append(list, fmt.Sprintf("%s (%d)", finding.Message, finding.Metric))
	}
	return list
}

// What git and the package.json files once had is known from the history, which a fixture has none of.
func TestStaleDocSaysWhatIsGone(t *testing.T) {
	m := &model.Model{Docs: []model.Doc{
		{File: "README.md", Gone: []model.Gone{{Kind: "file", Name: "src/ring.ts", Line: 4, Now: "core/ring.ts"}}},
		{File: "docs/map.md", Gone: []model.Gone{{Kind: "script", Name: "check-db", Line: 9}, {Kind: "file", Name: "src/old.ts", Line: 2}}},
		{File: ".claude/rules/queue.md", Gone: []model.Gone{{Kind: "glob", Name: "src/old/**", Line: 3}}},
		{File: "docs/fine.md"},
		{File: "app/CHANGELOG.md", Gone: []model.Gone{{Kind: "file", Name: "src/old.ts", Line: 1}}},
		{File: "docs/plans/first.md", Gone: []model.Gone{{Kind: "file", Name: "src/old.ts", Line: 1}}},
	}}
	cfg := config.Default()
	cfg.Rules.StaleDoc.History = []string{"docs/plans/"}
	findings := Run(m, cfg)
	want := []string{
		".claude/rules/queue.md: the glob src/old/** in its paths matches no file (1)",
		"docs/map.md points to 2 things that are gone (2)",
		"README.md: the file src/ring.ts is gone; core/ring.ts has its name (1)",
	}
	if got := messages(findings); !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	var notes []string
	for _, note := range findings[1].Notes {
		notes = append(notes, note.Text)
	}
	if got := strings.Join(notes[:2], "|"); got != "line 9: no package.json has the script check-db any more|line 2: the file src/old.ts is gone" {
		t.Errorf("notes %q", got)
	}
}

func TestStaleDocListsTheFirstPlacesOfALongList(t *testing.T) {
	doc := model.Doc{File: "docs/map.md"}
	for i := range 30 {
		doc.Gone = append(doc.Gone, model.Gone{Kind: "file", Name: fmt.Sprintf("src/%d.ts", i), Line: i + 1})
	}
	notes := Run(&model.Model{Docs: []model.Doc{doc}}, config.Default())[0].Notes
	if len(notes) != maxPlaces+2 || notes[maxPlaces].Text != fmt.Sprintf("… %d more", 30-maxPlaces) {
		t.Errorf("notes %+v", notes)
	}
}

func TestDocSizeKnowsWhoReadsADocument(t *testing.T) {
	m := &model.Model{Docs: []model.Doc{
		{File: "AGENTS.md", Characters: 20_000, Bytes: 40_000},
		{File: "CLAUDE.md", Characters: 40_001, Bytes: 80_000},
		{File: "app/AGENTS.md", Characters: 32_768, Bytes: 32_768},
		{File: "app/CLAUDE.md", Characters: 40_000, Bytes: 80_000},
		{File: "docs/long.md", Characters: 1_234_567, Bytes: 1_234_567},
		{File: "docs/about.md", Characters: 10, Bytes: 10, Description: 2_000},
	}}
	want := []string{
		"AGENTS.md is 40,000 bytes long; Codex reads no more than 32,768 (40000)",
		"CLAUDE.md is 40,001 characters long; Claude Code warns about more than 40,000 (40001)",
	}
	if got := messages(Run(m, config.Default())); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}

	// What the config says of a document holds instead, also when it allows more.
	cfg := config.Default()
	cfg.Rules.DocSize.Limits = map[string]int{"/CLAUDE.md": 50_000, "*/**/CLAUDE.md": 5_000, "AGENTS.md": 60_000, "docs/": 1_000_000, "**/long.md": 2_000_000}
	want = []string{
		"app/CLAUDE.md is 40,000 characters long; the limit is 5,000 (40000)",
		"docs/long.md is 1,234,567 characters long; the limit is 1,000,000 (1234567)",
	}
	if got := messages(Run(m, cfg)); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestGlobsOfDocumentsThatMatchNoneAreWarned(t *testing.T) {
	cfg := config.Default()
	cfg.Rules.StaleDoc.History = []string{"docs/plans/", "docs/"}
	// A limit for the documents of a kind waits for the first of them.
	cfg.Rules.DocSize.Limits = map[string]int{"*.mdx": 1, "README.md": 1, "/CLAUDE.md": 1, "*/**/CLAUDE.md": 1, "guides/**": 1}
	cfg.Rules.OrphanDoc.Entry = []string{"site/**"}
	want := []string{
		`rules.stale-doc.history "docs/plans/" matches no document`,
		`rules.doc-size.limits "*.mdx" matches no document`,
		`rules.doc-size.limits "/CLAUDE.md" matches no document`,
		`rules.orphan-doc.entry "site/**" matches no document`,
	}
	if got := GlobWarnings(&model.Model{Docs: []model.Doc{{File: "README.md"}, {File: "docs/a.md"}}}, cfg, nil); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
