package entries

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

func TestEntryFilesByNameAndFolder(t *testing.T) {
	files := []string{
		"web/src/proxy.ts", "web/src/lib/proxy.ts", "web/.storybook/preview.ts", ".tools/release.ts",
		"web/src/lib/format.ts", "web/scripts/seed.ts",
	}
	got := Scan(t.TempDir(), files, []model.ProjectSummary{{Dir: "web"}}).Files
	want := []string{".tools/release.ts", "web/.storybook/preview.ts", "web/scripts/seed.ts", "web/src/proxy.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}

func TestFilesAScriptRunsAreEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("server/stand-init.sh", "#!/bin/sh\nyarn tsx src/db/seed.ts --env=local\n")
	write("Dockerfile", "CMD [\"node\", \"server/dist/main.js\"]\nRUN node server/tools/warm.js\n")
	files := []string{"server/stand-init.sh", "Dockerfile", "server/src/db/seed.ts", "server/tools/warm.js", "server/src/db/rows.ts"}
	got := Scan(root, files, nil).Files
	want := []string{"server/src/db/seed.ts", "server/tools/warm.js"}
	if !slices.Equal(got, want) {
		t.Errorf("entry files = %v, want %v", got, want)
	}
}
