package rules

import (
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

// Nested classes of one live class are classes of their own: a call on one's member keeps no other's member of that
// name, and two nested classes of one name in different outer ones get keys of their own.
func TestDeadMemberTellsNestedClassesApart(t *testing.T) {
	parent := func(key string) *string { return &key }
	item := func(key, name, kind string, line int, up *string) model.Item {
		return model.Item{Key: key, Name: name, Kind: kind, Module: "app/box", File: "app/Box.kt", Line: line,
			Exported: true, Parent: up}
	}
	m := &model.Model{
		Projects: []model.ProjectSummary{{Config: "app/build.gradle.kts", Language: "kotlin"}},
		Modules: []model.Module{
			{ID: "app/box", Project: "app/build.gradle.kts", Files: []string{"app/Box.kt"}},
			{ID: "app/main", Project: "app/build.gradle.kts", Files: []string{"app/Main.kt"}},
		},
		Items: []model.Item{
			item("box", "Box", "class", 1, nil),
			item("box.a", "A", "class", 2, parent("box")),
			item("box.a.peek", "peek", "method", 3, parent("box.a")),
			item("box.b", "B", "class", 4, parent("box")),
			item("box.b.peek", "peek", "method", 5, parent("box.b")),
			item("box.b.inner", "Inner", "class", 6, parent("box.b")),
			item("box.b.inner.drop", "drop", "method", 7, parent("box.b.inner")),
			item("box.a.inner", "Inner", "class", 8, parent("box.a")),
			item("box.a.inner.drop", "drop", "method", 9, parent("box.a.inner")),
		},
		References: []model.Reference{
			{Target: "box", Module: "app/main", File: "app/Main.kt", Line: 1},
			{Target: "box.a.peek", Module: "app/main", File: "app/Main.kt", Line: 2},
		},
		Entries: &model.Entries{Files: []string{"app/Main.kt"}},
	}
	got := map[string]string{}
	for _, finding := range Run(m, config.Default()) {
		if finding.Rule == DeadMember {
			if _, twice := got[finding.Key]; twice {
				t.Errorf("key %s is given twice", finding.Key)
			}
			got[finding.Key] = finding.Message
		}
	}
	want := map[string]string{
		"dead-member:app/Box.kt#Box.B":       "Box.B.peek is never called",
		"dead-member:app/Box.kt#Box.B.Inner": "Box.B.Inner.drop is never called",
		"dead-member:app/Box.kt#Box.A.Inner": "Box.A.Inner.drop is never called",
	}
	if len(got) != len(want) {
		t.Errorf("findings %v, want %v", got, want)
	}
	for key, message := range want {
		if got[key] != message {
			t.Errorf("%s: %q, want %q (all: %v)", key, got[key], message, got)
		}
	}
}

// A C# library's public class keeps its public and protected members: its users call and override them. Its
// internal and private ones are its own.
func TestDeadMemberKeepsTheAPIOfACSharpLibrary(t *testing.T) {
	parent := func(key string) *string { return &key }
	item := func(key, name, kind, visibility string, line int, up *string) model.Item {
		return model.Item{Key: key, Name: name, Kind: kind, Module: "lib/Writer", File: "lib/Writer.cs", Line: line,
			Exported: visibility == "public", Visibility: visibility, Parent: up}
	}
	m := &model.Model{
		Projects: []model.ProjectSummary{{Config: "lib/Lib.csproj", Language: "csharp"}},
		Modules:  []model.Module{{ID: "lib/Writer", Project: "lib/Lib.csproj", Files: []string{"lib/Writer.cs"}}},
		Items: []model.Item{
			item("w", "Writer", "class", "public", 1, nil),
			item("w.write", "Write", "method", "public", 2, parent("w")),
			item("w.flush", "Flush", "method", "protected", 3, parent("w")),
			item("w.tally", "Tally", "method", "internal", 4, parent("w")),
			item("w.reset", "Reset", "method", "private", 5, parent("w")),
		},
		Entries: &model.Entries{Libraries: []string{"lib/Lib.csproj"}},
	}
	var got []string
	for _, finding := range Run(m, config.Default()) {
		if finding.Rule == DeadMember {
			got = append(got, finding.Message)
		}
	}
	if want := "2 members of Writer are never called: Tally, Reset"; len(got) != 1 || got[0] != want {
		t.Errorf("findings %q, want [%q]", got, want)
	}
}
