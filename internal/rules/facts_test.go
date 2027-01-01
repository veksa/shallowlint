package rules

import (
	"slices"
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
	f := buildFacts(m, func(string) bool { return false })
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
	f := buildFacts(m, func(string) bool { return false })
	for module, want := range map[string]bool{"pkg/fake": true, "pkg/used": false, "pkg/alone": false, "e2e/flow": false, "pkg/store": false} {
		if got := f.isTestHelper(module); got != want {
			t.Errorf("isTestHelper(%s) = %v, want %v", module, got, want)
		}
	}
}

func TestAProgramTestsImportIsNoTestHelper(t *testing.T) {
	m := &model.Model{
		Modules: []model.Module{
			{ID: "src/server", Files: []string{"src/server.ts"}},
			{ID: "src/fake", Files: []string{"src/fake.ts"}},
			{ID: "src/worker", Files: []string{"src/worker.ts"}},
			{ID: "src/server.test", Files: []string{"src/server.test.ts"}},
		},
		Items: []model.Item{
			{Key: "src/server.ts:1", Name: "main", Kind: "function", Module: "src/server", File: "src/server.ts"},
			{Key: "src/fake.ts:1", Name: "main", Kind: "function", Module: "src/fake", File: "src/fake.ts"},
			{Key: "src/worker.ts:1", Name: "start", Kind: "function", Module: "src/worker", File: "src/worker.ts"},
		},
		// The server and the worker call their own main and start at their top level; the fake only declares one.
		References: []model.Reference{
			{Target: "src/server.ts:1", Module: "src/server", File: "src/server.ts", Access: "call"},
			{Target: "src/worker.ts:1", Module: "src/worker", File: "src/worker.ts", Access: "call"},
		},
		Imports: []model.ImportEdge{
			{From: "src/server.test", To: "src/server", File: "src/server.test.ts"},
			{From: "src/server.test", To: "src/fake", File: "src/server.test.ts"},
			{From: "src/server.test", To: "src/worker", File: "src/server.test.ts"},
		},
	}
	f := buildFacts(m, func(string) bool { return false })
	for module, want := range map[string]bool{"src/server": false, "src/fake": true, "src/worker": false} {
		if got := f.isTestHelper(module); got != want {
			t.Errorf("isTestHelper(%s) = %v, want %v", module, got, want)
		}
	}
}

func TestAProductFileOnlyItsTestImportsIsNoTestHelper(t *testing.T) {
	m := &model.Model{
		Modules: []model.Module{
			{ID: "demo/legacy", Files: []string{"demo/legacy.py"}},
			{ID: "tests/test_legacy", Files: []string{"tests/test_legacy.py"}},
			{ID: "src/catcher", Files: []string{"src/catcher.ts"}},
			{ID: "src/catcher.test", Files: []string{"src/catcher.test.ts"}},
			{ID: "src/test-utils", Files: []string{"src/test-utils.ts"}},
			{ID: "src/fakeClock", Files: []string{"src/fakeClock.ts"}},
			{ID: "src/server", Files: []string{"src/server.ts"}},
			{ID: "src/fixtures/user", Files: []string{"src/fixtures/user.ts"}},
			{ID: "pkg/storetest", Files: []string{"pkg/storetest/store.go"}},
			{ID: "src/worker.fixture", Files: []string{"src/worker.fixture.ts"}},
			{ID: "src/orderFixtures", Files: []string{"src/orderFixtures.ts"}},
			{ID: "src/fixtures", Files: []string{"src/fixtures.ts"}},
			{ID: "src/fixtureTable", Files: []string{"src/fixtureTable.ts"}},
			{ID: "src/testPosts", Files: []string{"src/testPosts.ts"}},
			{ID: "src/testimony", Files: []string{"src/testimony.ts"}},
			{ID: "src/gifts.contract", Files: []string{"src/gifts.contract.ts"}},
			{ID: "src/__evals/lib/checks", Files: []string{"src/__evals/lib/checks.ts"}},
			{ID: "pkg/store", Files: []string{"pkg/store/store_test.go"}},
		},
		Tests: []string{"tests/test_legacy.py", "pkg/store/store_test.go"},
		Imports: []model.ImportEdge{
			{From: "tests/test_legacy", To: "demo/legacy", File: "tests/test_legacy.py"},
			{From: "src/catcher.test", To: "src/catcher", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/test-utils", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/fakeClock", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/server", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/fixtures/user", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/worker.fixture", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/orderFixtures", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/fixtures", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/fixtureTable", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/testPosts", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/testimony", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/gifts.contract", File: "src/catcher.test.ts"},
			{From: "src/catcher.test", To: "src/__evals/lib/checks", File: "src/catcher.test.ts"},
			// The test server is named like product code but brings a test framework in itself.
			{From: "src/server", To: "package:@nestjs/testing", File: "src/server.ts", Specifier: "@nestjs/testing"},
			{From: "pkg/store", To: "pkg/storetest", File: "pkg/store/store_test.go"},
			{From: "pkg/storetest", To: "package:testing", File: "pkg/storetest/store.go", Specifier: "testing"},
		},
	}
	f := buildFacts(m, func(string) bool { return false })
	for module, want := range map[string]bool{
		"demo/legacy": false, "src/catcher": false, "src/test-utils": true, "src/fakeClock": true, "src/server": true,
		"src/fixtures/user": true, "pkg/storetest": true, "src/worker.fixture": true, "src/__evals/lib/checks": true,
		"src/testPosts": true, "src/testimony": false, "src/gifts.contract": true, "src/orderFixtures": true, "src/fixtures": true,
		"src/fixtureTable": false,
	} {
		if got := f.isTestHelper(module); got != want {
			t.Errorf("isTestHelper(%s) = %v, want %v", module, got, want)
		}
	}
}

func TestAHelperOnlyTestsImportIsNoCallerInTypeScriptOnly(t *testing.T) {
	from := func(module string) *string { return &module }
	m := &model.Model{
		Projects: []model.ProjectSummary{{Config: "app/build.gradle.kts", Language: "kotlin"}},
		Modules: []model.Module{
			{ID: "src/runtime", Files: []string{"src/runtime.ts"}},
			{ID: "src/harness", Files: []string{"src/harness.ts"}},
			{ID: "src/sink", Files: []string{"src/sink.test.ts"}},
			{ID: "app/keys", Project: "app/build.gradle.kts", Files: []string{"app/keys.kt"}},
			{ID: "app/keys.test", Project: "app/build.gradle.kts", Files: []string{"app/keys.test.kt"}},
		},
		Tests: []string{"app/keys.test.kt"},
		Imports: []model.ImportEdge{
			{From: "src/sink", To: "src/harness", File: "src/sink.test.ts"},
			{From: "src/harness", To: "src/runtime", File: "src/harness.ts"},
			{From: "src/harness", To: "package:vitest", File: "src/harness.ts", Specifier: "vitest"},
			{From: "app/keys.test", To: "app/keys", File: "app/keys.test.kt"},
		},
		References: []model.Reference{
			{Target: "src/runtime.ts:1", File: "src/harness.ts", Module: "src/harness", From: from("src/harness.ts:1")},
			{Target: "app/keys.kt:1", File: "app/keys.kt", Module: "app/keys", From: from("app/keys.kt:9")},
		},
	}
	f := buildFacts(m, func(string) bool { return false })
	var kept []string
	for _, reference := range f.references {
		kept = append(kept, reference.File)
	}
	if !slices.Equal(kept, []string{"app/keys.kt"}) {
		t.Errorf("references from %v, want only app/keys.kt", kept)
	}
}

func TestTestFilesByFolderAndSuffix(t *testing.T) {
	tests := []string{
		"src/__tests__/a.ts",
		"src/__e2e__/app.ts",
		"_e2e/pages/login/src/login.page.ts",
		"src/billing/__testing__/world.ts",
		"src/__evals__/intent.ts",
		"test/a.ts",
		"server/jest/uuid.ts",
		"src/a.test.ts",
		"src/a.db-test.ts",
		"src/a.e2e-spec.ts",
		"src/a.e2e.ts",
		"src/intent.eval.ts",
		"src/_helpers/fakeTables.testing.ts",
		"src/Button.stories.tsx",
	}
	code := []string{"src/release.latest.ts", "src/contest.ts", "src/testing.ts", "src/evaluate.ts", "src/inspect.ts", "src/my_e2e/a.ts"}
	for _, file := range tests {
		if !isTestFile(file) {
			t.Errorf("%s is a test file", file)
		}
	}
	for _, file := range code {
		if isTestFile(file) {
			t.Errorf("%s is not a test file", file)
		}
	}
}
