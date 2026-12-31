package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/build"
	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/rules"
)

// testdata/formats.json holds what each report prints for the same comparison.
func golden(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "formats.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func findings() []rules.Finding {
	f := func(key string, metric int, severity, file string) rules.Finding {
		return rules.Finding{Rule: rules.FieldLeak, Key: key, Severity: severity, Message: key + " leaks, 100%", File: file,
			Line: 2, Column: 3, Notes: []rules.Note{{Kind: "note", Text: "a, b: c\nd"}}, Metric: metric}
	}
	return []rules.Finding{f("known", 2, "error", "src/a.ts"), f("worse", 3, "warning", "src/b,c.ts"), f("fresh", 1, "error", "src/d.ts")}
}

func baselined() ratchet.Result {
	baseline := ratchet.NewBaseline()
	baseline.Set("known", 2)
	baseline.Set("worse", 2)
	baseline.Set("gone", 1)
	against := ".shallowlint-baseline.json"
	return ratchet.Result{Comparison: ratchet.Compare(findings(), baseline), Baselined: true, Against: &against, Failed: true}
}

func atRevision() ratchet.Result {
	result := baselined()
	against := "rev:origin/main"
	result.Against = &against
	return result
}

func TestFormatsMatchTheGoldenOutput(t *testing.T) {
	want := golden(t)
	got := map[string]string{
		"comparison": FormatText(baselined(), false),
		"all":        FormatText(baselined(), true),
		"plain":      FormatText(ratchet.Result{Comparison: ratchet.Compare(findings(), nil)}, false),
		"revision":   FormatText(atRevision(), false),
		"github":     FormatGithub(baselined()),
		"sarif":      FormatSarif(baselined(), "1.2.3"),
	}
	for name, text := range got {
		if text != want[name] {
			t.Errorf("%s:\n%s\nwant:\n%s", name, text, want[name])
		}
	}
}

func TestFormatJSON(t *testing.T) {
	text := FormatJSON(baselined(), "1.2.3")
	if !strings.HasPrefix(text, "{\n  \"version\": \"1.2.3\",\n  \"baseline\": \".shallowlint-baseline.json\",\n  \"findings\": [\n    {\n      \"rule\": \"field-leak\",") ||
		!strings.Contains(text, "\"metric\": 2,\n      \"status\": \"known\",\n      \"was\": 2\n    }") ||
		!strings.HasSuffix(text, "\"stale\": [\n    {\n      \"key\": \"gone\",\n      \"metric\": 1\n    }\n  ]\n}\n") {
		t.Errorf("got:\n%s", text)
	}
	if empty := FormatJSON(ratchet.Result{}, "1"); empty != "{\n  \"version\": \"1\",\n  \"baseline\": null,\n  \"findings\": [],\n  \"stale\": []\n}\n" {
		t.Errorf("empty:\n%s", empty)
	}
}

func TestWriteJSONIsStringifyWithTwoSpaces(t *testing.T) {
	var out bytes.Buffer
	if err := WriteJSON(&out, &model.Model{Root: "/r", Version: "1"}); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.HasPrefix(text, "{\n  \"") || !strings.HasSuffix(text, "\n}") || !strings.Contains(text, "\"root\": \"/r\"") ||
		strings.Contains(text, "null,\n  \"items\"") {
		t.Errorf("got:\n%s", text)
	}
	var round model.Model
	if err := json.Unmarshal(out.Bytes(), &round); err != nil || round.Root != "/r" {
		t.Errorf("round trip: %v", err)
	}
}

// Writing the model in pieces gives what one indented marshal of the whole model gives.
func TestWriteJSONOfABuiltModelIsTheWholeMarshal(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "test", "fixtures", "basic"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := discover.Discover(root, discover.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := build.Build(workspace, "0.0.0-test", nil).Model
	var out bytes.Buffer
	if err := WriteJSON(&out, m); err != nil {
		t.Fatal(err)
	}
	whole, err := jsjson.MarshalIndent(m, "")
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(whole) {
		t.Errorf("pieces:\n%s\nwhole:\n%s", out.String(), whole)
	}
}
