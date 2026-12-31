package docs

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

// repository is a git repository made for a test.
type repository struct {
	t    *testing.T
	root string
}

func newRepository(t *testing.T, files map[string]string) repository {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := repository{t, root}
	r.git("init", "--quiet", "-b", "main")
	for name, text := range files {
		r.write(name, text)
	}
	r.commit()
	return r
}

func (r repository) git(args ...string) {
	r.t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = r.root
	if out, err := command.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r repository) commit() {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "--quiet", "-m", "change")
}

func (r repository) write(name, text string) {
	r.t.Helper()
	file := filepath.Join(r.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r repository) remove(names ...string) {
	r.t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(r.root, filepath.FromSlash(name))); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r repository) scan() map[string]model.Doc {
	r.t.Helper()
	files, err := discover.ListFiles(r.root)
	if err != nil {
		r.t.Fatal(err)
	}
	found := map[string]model.Doc{}
	for _, doc := range Scan(Repository{Root: files.Root, Files: files.Files}) {
		found[doc.File] = doc
	}
	return found
}

func TestGoneAreTheFilesGitOnceHad(t *testing.T) {
	t.Parallel()
	r := newRepository(t, map[string]string{
		"app/src/queue/ring.ts": "1", "app/src/queue/policy.ts": "1", "app/src/store.ts": "1", "app/src/old.ts": "1",
		"app/src/kept.ts": "1", ".gitignore": "config/local.json\n", "config/local.json": "{}", "docs/start.md": "",
	})
	r.git("mv", "app/src/store.ts", "app/src/data.ts")
	r.remove("app/src/queue/ring.ts")
	r.write("core/ring.ts", "1")
	r.commit()
	r.remove("app/src/old.ts")
	r.commit()
	r.remove("app/src/queue/policy.ts")
	r.write("docs/map.md", strings.Join([]string{
		"The queue is `app/src/queue/ring.ts:12`, its order `src/queue/policy.ts`.",
		"The store: `../app/src/store.ts`; once more `../app/src/store.ts#L3-L9`.",
		"`app/src/old.ts` and `app/src/kept.ts`, `src/kept.ts`, `../app/src/kept.ts`.",
		"Never there: `app/src/planned.ts`, `ring.ts`, `app/src/*.ts`, `<app>/src/old.ts`, `config/local.json`.",
		"```", "`app/src/old2.ts` app/src/store.ts", "```",
	}, "\n"))
	// The last deleted first: one not committed yet, then the last commit's.
	want := []model.Gone{
		{Kind: "file", Name: "src/queue/policy.ts", Line: 1},
		{Kind: "file", Name: "app/src/old.ts", Line: 3},
		{Kind: "file", Name: "app/src/queue/ring.ts", Line: 1, Now: "core/ring.ts"},
		{Kind: "file", Name: "../app/src/store.ts", Line: 2},
	}
	if got := r.scan()["docs/map.md"].Gone; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}

	// The same in a folder of the repository, whose paths are its own.
	files, err := discover.ListFiles(filepath.Join(r.root, "app"))
	if err != nil {
		t.Fatal(err)
	}
	r.write("app/README.md", "`src/old.ts` and `docs/start.md`")
	docs := Scan(Repository{Root: files.Root, Files: append(files.Files, "README.md")})
	if len(docs) != 1 || !reflect.DeepEqual(docs[0].Gone, []model.Gone{{Kind: "file", Name: "src/old.ts", Line: 1}}) {
		t.Errorf("in a folder: %+v", docs)
	}
}

func TestGoneAreTheScriptsAPackageOnceHad(t *testing.T) {
	t.Parallel()
	r := newRepository(t, map[string]string{
		"package.json":        `{"scripts": {"check": "a", "gen:all": "b"}, "devDependencies": {"tool": "1"}}`,
		"server/package.json": "{\n  \"scripts\": {\n    \"check-db\": \"c\",\n    \"test\": \"d\",\n    \"lint-old\": \"e\"\n  },\n  \"dependencies\": {\"helper\": \"1\"}\n}",
	})
	r.write("server/package.json", "{\n  \"scripts\": {\n    \"test\": \"d\"\n  },\n  \"dependencies\": {\"helper\": \"1\"}\n}")
	r.commit()
	r.write("README.md", strings.Join([]string{
		"Run `yarn check-db`, then `npm run gen:all`, `yarn test`, `yarn tool --all`, `yarn helper`, `yarn install`.",
		"`check-db` alone is a word; `yarn never-there` is of another repository.",
		"```sh", "cd server && NODE_ENV=test yarn lint-old --fix", "npm run test", "```",
	}, "\n"))
	want := []model.Gone{{Kind: "script", Name: "check-db", Line: 1}, {Kind: "script", Name: "lint-old", Line: 4}}
	if got := r.scan()["README.md"].Gone; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestGoneAreTheLinksThatLeadNowhere(t *testing.T) {
	t.Parallel()
	r := newRepository(t, map[string]string{
		"docs/setup.md": "", "docs/images/flow (1).png": "", "docs/guide/index.md": "", ".gitignore": "built/", "docs/built/api.md": "",
		"docs/README.md": strings.Join([]string{
			"[setup](setup.md#run) [folder](images/) [flow](<images/flow%20(1).png>) [guide](guide) [page](setup) [api](built/api.md)",
			"[site](https://example.com/x.md) [mail](mailto:a@example.com) [top](#top) [root](/pricing) [issue](../../issues/1) [slot]({url})",
			"[gone](missing.md) ![shot](images/none.png \"title\") `[code](example.md)` [again](missing.md)",
			"", "[ref]: other/none.md",
		}, "\n"),
	})
	want := []model.Gone{{Kind: "link", Name: "missing.md", Line: 3}, {Kind: "link", Name: "images/none.png", Line: 3}, {Kind: "link", Name: "other/none.md", Line: 5}}
	if got := r.scan()["docs/README.md"].Gone; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestGoneAreTheGlobsOfAnAgentsRuleThatMatchNoFile(t *testing.T) {
	t.Parallel()
	r := newRepository(t, map[string]string{
		"src/queue/ring.ts": "1", "app/[locale]/page.tsx": "1", "web/src/store.ts": "1", ".gitignore": "build/\nenv.d.ts\n",
	})
	rule := func(paths string) string { return "---\n" + paths + "\n---\n\nKeep it short: `src/gone.ts`.\n" }
	r.write(".claude/rules/list.md", rule(strings.Join([]string{
		"description: The queue", "paths:", "  - src/queue/**", `  - "src/jobs/**" # the old ones`, "  - src/{queue,jobs}/*.ts", "  - '*.sql'",
		"  - ring.ts", `  - "app/\\[locale\\]/**"`, "  - build/*.js", "  - env.d.ts", "  - '!src/store/**'", "- pages/", "name: queue"}, "\n")))
	r.write(".claude/rules/web/line.md", rule("paths: src/**/*.{ts,tsx}, src/**/*.{vue,svelte}"))
	r.write(".claude/skills/queue/SKILL.md", rule(`paths: ["src/queue/*.ts", "src/queue/*.go"]`))
	r.write(".claude/rules/flow.md", rule("paths: [\n  'lib/**',\n  'src/**'\n  ]"))
	r.write("web/.claude/rules/store.md", rule("paths:\n- src/store.ts\n- src/queue/ring.ts"))
	r.write("web/.claude/rules/all.md", "Nothing in the front.\n\npaths: lib/**\n")
	r.write("docs/rules/about.md", rule("paths: lib/**"))
	found := r.scan()
	for file, want := range map[string][]model.Gone{
		".claude/rules/list.md": {
			{Kind: "glob", Name: "src/jobs/**", Line: 5}, {Kind: "glob", Name: "*.sql", Line: 7}, {Kind: "glob", Name: "pages/", Line: 13}},
		".claude/rules/web/line.md":     {{Kind: "glob", Name: "src/**/*.{vue,svelte}", Line: 2}},
		".claude/skills/queue/SKILL.md": {{Kind: "glob", Name: "src/queue/*.go", Line: 2}},
		".claude/rules/flow.md":         {{Kind: "glob", Name: "lib/**", Line: 3}},
		"web/.claude/rules/store.md":    {{Kind: "glob", Name: "src/queue/ring.ts", Line: 4}},
		"web/.claude/rules/all.md":      nil,
		"docs/rules/about.md":           nil,
	} {
		if !reflect.DeepEqual(found[file].Gone, want) {
			t.Errorf("%s: got %+v, want %+v", file, found[file].Gone, want)
		}
	}
}

func TestLooseAreTheDocumentsNothingNames(t *testing.T) {
	t.Parallel()
	r := newRepository(t, map[string]string{
		"README.md":     "[setup](docs/setup.md), the plans are in `docs/plans/`. See docs/notes/kept.md.",
		"docs/setup.md": "", "docs/plans/first.md": "", "docs/notes/kept.md": "", "docs/notes/stray.md": "See stray.md.",
		"SUMMARY.md": "", "letters/hello.md": "", "letters/bye.md": "", "pages/start.md": "", "pages/lost.md": "",
		"src/letters.ts": "export const folder = join(root, 'letters');", "menu.json": `{"items": ["pages/start", "pages/other"]}`,
		"src/README.md": "", "CHANGELOG.md": "", ".github/PULL_REQUEST_TEMPLATE.md": "", "skills/run/notes.md": "",
		"test/fixtures/page.md": "",
	})
	var got []string
	for file, doc := range r.scan() {
		if doc.Loose {
			got = append(got, file)
		}
	}
	slices.Sort(got)
	if want := []string{"SUMMARY.md", "docs/notes/stray.md", "pages/lost.md"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestADocumentIsMeasuredInCharacters(t *testing.T) {
	t.Parallel()
	r := newRepository(t, map[string]string{
		"CLAUDE.md":         "привет\r\nмир",
		"skills/a/SKILL.md": "---\nname: a\ndescription: >-\n  One line\n  and another.\nallowed: x\n---\nText",
		"skills/b/SKILL.md": "---\ndescription: \"In quotes\"\n---\n",
		"skills/c/SKILL.md": "description: no front matter",
	})
	docs := r.scan()
	if got := docs["CLAUDE.md"]; got.Characters != 10 || got.Bytes != 19 {
		t.Errorf("%d characters, %d bytes", got.Characters, got.Bytes)
	}
	for file, want := range map[string]int{"skills/a/SKILL.md": len("One line and another."), "skills/b/SKILL.md": len("In quotes"), "skills/c/SKILL.md": 0} {
		if got := docs[file].Description; got != want {
			t.Errorf("%s: a description of %d characters, want %d", file, got, want)
		}
	}
}

func TestDocumentsAreReadOutsideGitToo(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("`src/old.ts` [x](none.md)"), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := Scan(Repository{Root: root, Files: []string{"README.md"}})
	if len(docs) != 1 || !reflect.DeepEqual(docs[0].Gone, []model.Gone{{Kind: "link", Name: "none.md", Line: 1}}) {
		t.Errorf("got %+v", docs)
	}
}
