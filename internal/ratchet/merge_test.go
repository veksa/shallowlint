package ratchet

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTheBaselinesOfTwoBranchesMerge(t *testing.T) {
	t.Parallel()
	recorded := func(pairs ...any) string { return string(FormatBaseline(baselineOf(pairs...), "  ")) }
	tests := map[string]struct {
		before, ours, theirs string
		want                 map[string]float64
	}{
		"both add at the end": {recorded("a", 1), recorded("a", 1, "b", 2), recorded("a", 1, "c", 3, "d", 4),
			map[string]float64{"a": 1, "b": 2, "c": 3, "d": 4}},
		"both add at the same place": {recorded("a", 1, "z", 9), recorded("a", 1, "b", 2, "z", 9), recorded("a", 1, "c", 3, "z", 9),
			map[string]float64{"a": 1, "b": 2, "c": 3, "z": 9}},
		"both change one": {recorded("a", 5, "b", 5), recorded("a", 3, "b", 5), recorded("a", 4, "b", 5),
			map[string]float64{"a": 4, "b": 5}},
		"one drops the last, the other adds after it": {recorded("a", 1, "b", 2), recorded("a", 1), recorded("a", 1, "b", 2, "c", 3),
			map[string]float64{"a": 1, "b": 2, "c": 3}},
		"the first of both": {recorded(), recorded("a", 1), recorded("b", 2), map[string]float64{"a": 1, "b": 2}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, write := repository(t)
			commit := func(text string) {
				t.Helper()
				write(BaselineFile, text)
				gitIn(t, repo, "add", ".")
				gitIn(t, repo, "commit", "--quiet", "-m", "change")
			}
			if wrote, err := SetMerge(repo); err != nil || !wrote {
				t.Fatalf("wrote %v, %v", wrote, err)
			}
			commit(test.before)
			gitIn(t, repo, "checkout", "--quiet", "-b", "theirs")
			commit(test.theirs)
			gitIn(t, repo, "checkout", "--quiet", "main")
			commit(test.ours)
			gitIn(t, repo, "merge", "--quiet", "-m", "merge", "theirs")

			file := filepath.Join(repo, BaselineFile)
			merged, err := ReadBaseline(file)
			if err != nil {
				text, _ := os.ReadFile(file)
				t.Fatalf("%v in\n%s", err, text)
			}
			if !reflect.DeepEqual(merged.metrics, test.want) {
				t.Errorf("merged %v", merged.metrics)
			}
		})
	}
}

func TestMendedLeavesWhatWasNotMergedAlone(t *testing.T) {
	for _, text := range []string{string(FormatBaseline(baselineOf("a", 1, "b\"c", 2), "\t")), string(FormatBaseline(NewBaseline(), "  ")),
		`{"shallowlint": 1, "findings": {"a": 1}}`, "[]", ""} {
		if got := string(mended([]byte(text))); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

// Git on Windows may end every line of the file it merges with a carriage return.
func TestAMergedBaselineIsReadWithCarriageReturnsToo(t *testing.T) {
	file := filepath.Join(t.TempDir(), BaselineFile)
	text := "{\n  \"shallowlint\": 1,\n  \"findings\": {\n    \"a\": 1\n    \"b\": 2,\n  }\n}\n"
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(text, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	merged, err := ReadBaseline(file)
	if err != nil || !reflect.DeepEqual(merged.metrics, map[string]float64{"a": 1, "b": 2}) {
		t.Errorf("%v, %v", merged, err)
	}
}

func TestABaselineWithConflictsSaysHowToMergeIt(t *testing.T) {
	file := filepath.Join(t.TempDir(), BaselineFile)
	text := "{\n  \"shallowlint\": 1,\n  \"findings\": {\n<<<<<<< HEAD\n    \"a\": 1\n=======\n    \"b\": 1\n>>>>>>> side\n  }\n}\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	want := file + " has merge conflicts: keep the lines of both sides, then run shallowlint --shrink. \".shallowlint-baseline.json merge=union\" in .gitattributes has git do the first"
	if _, err := ReadBaseline(file); err == nil || err.Error() != want {
		t.Errorf("got %v", err)
	}
}

func TestSetMergeKeepsWhatIsThere(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, ".gitattributes")
	if err := os.WriteFile(file, []byte("*.png binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if wrote, err := SetMerge(folder); err != nil || wrote != want {
			t.Errorf("wrote %v, %v", wrote, err)
		}
	}
	if data, _ := os.ReadFile(file); strings.TrimSpace(string(data)) != "*.png binary\n.shallowlint-baseline.json merge=union" {
		t.Errorf("wrote %q", data)
	}
}
