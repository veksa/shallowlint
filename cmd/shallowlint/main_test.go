package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/discover"
)

type outcome struct {
	code     int
	out, err string
}

// runWith runs the command line with input on stdin and collects what it writes.
func runWith(input string, argv ...string) outcome {
	var out, err strings.Builder
	code := run(argv, Io{
		Out:   func(text string) { out.WriteString(text) },
		Err:   func(text string) { err.WriteString(text) },
		Input: func() string { return input },
	})
	return outcome{code, out.String(), err.String()}
}

func runCLI(argv ...string) outcome { return runWith("", argv...) }

// runStdout runs the command line and also collects what it writes to os.Stdout directly (`model --json` does).
func runStdout(t *testing.T, argv ...string) (outcome, string) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = writer
	done := make(chan string)
	go func() {
		data, _ := io.ReadAll(reader)
		done <- string(data)
	}()
	result := runCLI(argv...)
	os.Stdout = saved
	writer.Close()
	return result, <-done
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "test", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// copyFixture copies a fixture into a temporary folder.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "repo")
	if err := os.CopyFS(folder, os.DirFS(fixture(t, name))); err != nil {
		t.Fatal(err)
	}
	return folder
}

func writeFile(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func removeFile(t *testing.T, file string) {
	t.Helper()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, folder string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = folder
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// decode parses JSON into plain Go values.
func decode(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, text)
	}
	return value
}

func field(value any, path ...any) any {
	for _, step := range path {
		switch key := step.(type) {
		case string:
			object, _ := value.(map[string]any)
			value = object[key]
		case int:
			list, _ := value.([]any)
			if key >= len(list) {
				return nil
			}
			value = list[key]
		}
	}
	return value
}

func equal(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", label, got, want)
	}
}

func TestModelPrintsTheModuleTreeAndTotals(t *testing.T) {
	result := runCLI("model", fixture(t, "native"), "--no-cache")
	equal(t, "code", result.code, 0)
	lines := strings.Split(result.out, "\n")
	body := strings.Join(lines[1:], "\n")
	want := `
tsconfig.json  native  (react-native, ios, android)
  .
    src
      app  1 items · 2 refs · 1 imports
      ring  2 items · 0 refs · 0 imports

1 projects · 4 modules · 3 items · 2 references · 1 imports
`
	if body != want {
		t.Errorf("got:\n%s\nwant:\n%s", body, want)
	}
}

func TestModelHeaderOfARepositoryWithoutTypeScriptIsNeverFromCacheUnderNoCache(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "test", "fixtures", "go", "model"))
	if err != nil {
		t.Fatal(err)
	}
	result := runCLI("model", root, "--no-cache")
	equal(t, "code", result.code, 0)
	header := strings.SplitN(result.out, "\n", 2)[0]
	if !strings.Contains(header, " · read afresh · ") {
		t.Errorf("header %q", header)
	}
}

func TestModelPrintsTheModelAsJSON(t *testing.T) {
	result, stdout := runStdout(t, "model", fixture(t, "native"), "--json", "--no-cache")
	equal(t, "code", result.code, 0)
	equal(t, "platforms", field(decode(t, stdout+result.out), "projects", 0, "platforms"), []any{"ios", "android"})
}

func TestUnknownFolderOrCommandAndFolderWithoutProjects(t *testing.T) {
	equal(t, "lint", runCLI("lint").code, 2)
	equal(t, "no projects", runCLI("model", filepath.Join(fixture(t, "native"), "src")).code, 2)
	if out := runCLI("--version").out; !regexp.MustCompile(`^\d+\.\d+\.\d+\n$`).MatchString(out) {
		t.Errorf("version %q", out)
	}
}

// A file of a language a frontend reads is generated when a generator's comment opens it, as a TypeScript, Go or
// Python file is.
func TestAGeneratorsCommentMarksAFileGenerated(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"Sources/App/Frames.swift": "// Generated by protocol-generator-swift. Do not edit.\nimport Foundation\n",
		"Sources/App/Main.swift":   "// The frames generated by the tool are read here.\nimport Foundation\n",
		"src/Api.kt":               "/*\n * AUTO-GENERATED FILE\n */\npackage api\n",
	}
	var listed []string
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		listed = append(listed, name)
	}
	reason := generatedReason(&discover.Workspace{Root: root, Files: discover.RepositoryFiles{Root: root, Files: listed}},
		config.Config{})
	for name, want := range map[string]string{
		"Sources/App/Frames.swift": "generated header",
		"Sources/App/Main.swift":   "",
		"src/Api.kt":               "generated header",
	} {
		if got := reason(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}
