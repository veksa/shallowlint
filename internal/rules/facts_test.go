package rules

import (
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

func TestTestsComeFromTheirPathAndFromTheModel(t *testing.T) {
	m := &model.Model{
		Modules: []model.Module{
			{ID: "pkg/store", Files: []string{"pkg/store.go"}},
			{ID: "pkg/fake", Files: []string{"pkg/fake.go"}},
		},
		Tests: []string{"pkg/store_test.go", "app/checks.py"},
		References: []model.Reference{
			{Target: "pkg/store.go:1", File: "pkg/store_test.go"},
			{Target: "pkg/store.go:1", File: "app/checks.py"},
			{Target: "pkg/store.go:1", File: "src/a.test.ts"},
			{Target: "pkg/store.go:1", File: "src/lib.rs", Test: true},
			{Target: "pkg/store.go:1", File: "cmd/main.go"},
		},
	}
	f := buildFacts(m)
	if len(f.references) != 1 || f.references[0].File != "cmd/main.go" {
		t.Errorf("references that count: %+v", f.references)
	}
	for file, want := range map[string]bool{"pkg/store_test.go": true, "app/checks.py": true, "src/a.test.ts": true, "pkg/store.go": false} {
		if got := f.isTest(file); got != want {
			t.Errorf("isTest(%s) = %v, want %v", file, got, want)
		}
	}
}

func TestATestHelperIsAModuleOnlyTestsImport(t *testing.T) {
	m := &model.Model{
		Modules: []model.Module{
			{ID: "pkg/store", Files: []string{"pkg/store.go", "pkg/store_test.go"}},
			{ID: "pkg/fake", Files: []string{"pkg/fake.go"}},
			{ID: "pkg/used", Files: []string{"pkg/used.go"}},
			{ID: "pkg/alone", Files: []string{"pkg/alone.go"}},
			{ID: "e2e/flow", Files: []string{"e2e/flow.go"}},
			{ID: "e2e/kit", Files: []string{"e2e/kit.go"}},
		},
		Tests: []string{"pkg/store_test.go"},
		Imports: []model.ImportEdge{
			{From: "pkg/store", To: "pkg/fake", File: "pkg/store_test.go"},
			{From: "pkg/store", To: "pkg/used", File: "pkg/store_test.go"},
			{From: "pkg/store", To: "pkg/used", File: "pkg/store.go"},
			{From: "e2e/kit", To: "e2e/flow", File: "e2e/kit.go"},
		},
	}
	f := buildFacts(m)
	for module, want := range map[string]bool{"pkg/fake": true, "pkg/used": false, "pkg/alone": false, "e2e/flow": false, "pkg/store": false} {
		if got := f.isTestHelper(module); got != want {
			t.Errorf("isTestHelper(%s) = %v, want %v", module, got, want)
		}
	}
}
