package frontend

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// pythonFixtures is where the Python cases lie: `model` and every `<rule>/<side>`, each beside its golden model,
// which the rule tests read (internal/rules/frontends_test.go).
var pythonFixtures = filepath.Join("..", "..", "test", "fixtures", "python")

func pythonCases(t *testing.T) []string {
	t.Helper()
	cases := []string{"model"}
	for _, rule := range []string{"field-leak", "module-cycle", "shallow-module", "shared-mutable-state", "layers", "dead-export"} {
		cases = append(cases, rule+"/clean", rule+"/fires")
	}
	return cases
}

// pythonGolden is a case's model as the golden file holds it: one record a line.
func pythonGolden(t *testing.T, root string) string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(root, file)
		files = append(files, filepath.ToSlash(relative))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	output, _ := readPython(Options{Root: root}, Projects(Python, files, func(string) bool { return false }))
	var out bytes.Buffer
	line := func(value any) string {
		var buffer bytes.Buffer
		encoder := json.NewEncoder(&buffer)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(buffer.String(), "\n")
	}
	list := func(name string, value any) {
		items := reflect.ValueOf(value)
		out.WriteString(",\"" + name + "\":[")
		for i := range items.Len() {
			if i > 0 {
				out.WriteString(",")
			}
			out.WriteString("\n" + line(items.Index(i).Interface()))
		}
		if items.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString("]")
	}
	out.WriteString("{\"protocol\":" + line(output.Protocol) + ",\"frontend\":" + line(output.Frontend) +
		",\"backend\":" + line(output.Backend))
	list("projects", output.Projects)
	list("modules", output.Modules)
	list("items", output.Items)
	list("references", output.References)
	list("imports", output.Imports)
	list("diagnostics", output.Diagnostics)
	if len(output.Generated) > 0 {
		out.WriteString(",\"generated\":" + line(output.Generated))
	}
	if len(output.LeftOutUses) > 0 {
		out.WriteString(",\"leftOutUses\":" + line(output.LeftOutUses))
	}
	if len(output.Scripts) > 0 {
		out.WriteString(",\"scripts\":" + line(output.Scripts))
	}
	out.WriteString("}\n")
	return out.String()
}

// To record them again: `SHALLOWLINT_UPDATE=1 go test ./internal/frontend`; review the diff.
func TestPythonModelsMatchTheGoldenFiles(t *testing.T) {
	for _, name := range pythonCases(t) {
		root := filepath.Join(pythonFixtures, filepath.FromSlash(name))
		got := pythonGolden(t, root)
		golden := root + ".golden.json"
		if os.Getenv("SHALLOWLINT_UPDATE") != "" {
			if err := os.WriteFile(golden, []byte(got), 0o666); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s: the model differs from %s; record with SHALLOWLINT_UPDATE=1 and review the diff", name, golden)
		}
	}
}

func TestThePythonModelIsTheSameOnEveryRun(t *testing.T) {
	root := filepath.Join(pythonFixtures, "model")
	if pythonGolden(t, root) != pythonGolden(t, root) {
		t.Error("two runs differ")
	}
}

func TestPythonProjectsAreMarkerFoldersAndLooseScripts(t *testing.T) {
	files := []string{
		"services/api/pyproject.toml", "services/api/api/__init__.py", "services/api/api/app.py",
		"services/api/tests/test_app.py", "services/api/api/conftest.py", "services/api/api/app_test.py",
		"services/api/api/wire_pb2.py", "services/api/migrations/0001_initial.py",
		"lib/setup.py", "lib/lib/core.py", "lib/.venv/lib/site.py",
		"tools/run.py", "notebook.ipynb",
	}
	got := Projects(Python, files, func(string) bool { return false })
	want := []Project{
		{Dir: "", Config: "*.py", Files: []string{"tools/run.py"}},
		{Dir: "lib", Config: "lib/setup.py", Files: []string{"lib/lib/core.py"}},
		{Dir: "services/api", Config: "services/api/pyproject.toml",
			Files: []string{"services/api/api/__init__.py", "services/api/api/app.py", "services/api/api/wire_pb2.py"},
			Tests: []string{"services/api/tests/test_app.py", "services/api/api/conftest.py", "services/api/api/app_test.py"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
