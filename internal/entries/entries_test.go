package entries

import (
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
