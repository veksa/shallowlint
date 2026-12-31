package frontend

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

// goFixtures are the Go fixtures and their golden models: the model one, and the fires and clean sides of each rule
// the rules' tests read.
var goFixtures = []string{
	"model",
	"field-leak/fires", "field-leak/clean",
	"shallow-module/fires", "shallow-module/clean",
	"module-cycle/fires", "module-cycle/clean",
	"shared-mutable-state/fires", "shared-mutable-state/clean",
	"layers/fires", "layers/clean",
	"dead-export/fires", "dead-export/clean",
	"dead-member/fires", "dead-member/clean",
}

// TestGoFixturesMatchTheirGoldenModels reads each fixture as shallowlint would and compares the output with its
// golden file; SHALLOWLINT_UPDATE=1 writes the files instead.
func TestGoFixturesMatchTheirGoldenModels(t *testing.T) {
	for _, fixture := range goFixtures {
		t.Run(fixture, func(t *testing.T) {
			root := filepath.Join("..", "..", "test", "fixtures", "go", filepath.FromSlash(fixture))
			got := golden(t, readFixture(t, root))
			file := root + ".golden.json"
			if os.Getenv("SHALLOWLINT_UPDATE") != "" {
				if err := os.WriteFile(file, got, 0o666); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("%v (record it with SHALLOWLINT_UPDATE=1)", err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("the model differs from %s (record it with SHALLOWLINT_UPDATE=1):\n%s", file, got)
			}
		})
	}
}

func readFixture(t *testing.T, root string) *Output {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, file)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	output, err := readGo(Options{Root: root, Files: files}, Projects(Go, files, func(string) bool { return false }))
	if err != nil {
		t.Fatal(err)
	}
	return output
}

// golden writes an output as the golden files hold it: one record a line.
func golden(t *testing.T, output *Output) []byte {
	t.Helper()
	var b bytes.Buffer
	line := func(value any) {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
	}
	list := func(name string, value any, last bool) {
		b.WriteString(`"` + name + `":[`)
		items := reflect.ValueOf(value)
		for i := 0; i < items.Len(); i++ {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n")
			line(items.Index(i).Interface())
		}
		if items.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("]")
		if !last {
			b.WriteString(",")
		}
	}
	b.WriteString(`{"protocol":`)
	line(output.Protocol)
	b.WriteString(`,"frontend":`)
	line(output.Frontend)
	b.WriteString(`,"backend":`)
	line(output.Backend)
	b.WriteString(",")
	list("projects", output.Projects, false)
	list("modules", output.Modules, false)
	list("items", output.Items, false)
	list("references", output.References, false)
	list("imports", output.Imports, false)
	b.WriteString(`"generated":`)
	line(output.Generated)
	b.WriteString(",")
	if len(output.GeneratedUses) > 0 {
		list("generatedUses", output.GeneratedUses, false)
	}
	list("unresolvedImports", nonNil(output.UnresolvedImports), false)
	if len(output.UnresolvedNames) > 0 {
		list("unresolvedNames", output.UnresolvedNames, false)
	}
	list("diagnostics", nonNil(output.Diagnostics), true)
	b.WriteString("}\n")
	return b.Bytes()
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func TestGoModelMapsTheLanguage(t *testing.T) {
	output := readFixture(t, filepath.Join("..", "..", "test", "fixtures", "go", "model"))
	byKey := map[string]model.Item{}
	for _, item := range output.Items {
		byKey[item.Key] = item
	}
	var nameOf func(item model.Item) string
	nameOf = func(item model.Item) string {
		if item.Parent == nil {
			return item.Name
		}
		return nameOf(byKey[*item.Parent]) + "." + item.Name
	}
	items := map[string]model.Item{}
	for _, item := range output.Items {
		items[nameOf(item)] = item
	}
	expect := func(name, kind string) model.Item {
		t.Helper()
		item, ok := items[name]
		if !ok {
			t.Fatalf("no item %s among %v", name, keysOf(items))
		}
		if item.Kind != kind {
			t.Errorf("%s is a %s, want %s", name, item.Kind, kind)
		}
		return item
	}
	expect("Store", "class")
	expect("Store.Mutex", "field")
	expect("Store.stats.hits", "field")
	if put := expect("Store.Put", "method"); put.File != "store/methods.go" || !put.Exported {
		t.Errorf("Store.Put: %+v", put)
	}
	if backend := expect("Backend", "interface"); !backend.Abstract {
		t.Error("an interface is abstract")
	}
	expect("Backend.Load", "method")
	expect("ID", "type")
	expect("Kind", "type")
	if large := expect("Large", "variable"); !large.Constant {
		t.Error("a constant is constant")
	}
	expect("Default", "variable")
	if row := expect("Row", "class"); !row.DataShape {
		t.Error("a tagged struct is a data shape")
	}
	expect("Cache.Set", "method")
	if values := expect("Store.values", "field"); values.Exported || values.Visibility != "private" {
		t.Errorf("an unexported field: %+v", values)
	}
	expect("platform", "function")
	// A test is read as test code: its file is among the tests.
	if test := expect("TestPut", "function"); !slices.Contains(output.Tests, test.File) {
		t.Errorf("%s is not among the tests %v", test.File, output.Tests)
	}
	for _, absent := range []string{"init", "Generated", "Sample", "Other", "K", "V"} {
		if _, ok := items[absent]; ok {
			t.Errorf("%s should not be an item", absent)
		}
	}
	for _, item := range output.Items {
		if strings.HasSuffix(item.File, "_windows.go") {
			t.Errorf("a file of another platform is read: %s", item.File)
		}
	}
	if want := (model.Ordered{{Key: "store/zz_generated.go", Value: "generated header"}}); !reflect.DeepEqual(output.Generated, want) {
		t.Errorf("generated: %v", output.Generated)
	}
	if want := []string{"main.go: example.com/missing"}; !reflect.DeepEqual(output.UnresolvedImports, want) {
		t.Errorf("unresolved: %v", output.UnresolvedImports)
	}
}

func keysOf(items map[string]model.Item) []string {
	var keys []string
	for key := range items {
		keys = append(keys, key)
	}
	return keys
}
