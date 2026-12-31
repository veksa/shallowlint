package golang

import (
	"slices"
	"strings"
	"testing"
)

func TestTemplateNames(t *testing.T) {
	for text, want := range map[string]string{
		`{{ .Title }}`:                         "Title",
		`{{.Unit.What}}`:                       "Unit What",
		`{{- range $i, $row := .Rows -}}`:      "Rows",
		`{{ $row.Total }}{{ $.Page }}`:         "Total Page",
		`{{ (index .Rows 0).Name }}`:           "Rows Name",
		`{{ if and .A .B (not .C.D) }}`:        "A B C D",
		`{{ .Year.Format "2006 .X" | upper }}`: "Year Format",
		"{{ printf `%s .X` .Y }}":              "Y",
		`{{/* .X */}}`:                         "",
		`{{ .name }}{{ .дата }}{{ .Дата }}`:    "Дата",
		`.X {{ user.Name }} { .Y } {{ 1.5 }}`:  "",
		"{{ .A\n.B }}":                         "A B",
		`{{ .Unclosed`:                         "",
	} {
		if got := strings.Join(templateNames([]byte(text)), " "); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

// A package's templates are the files it embeds, the ones its strings name, wherever they lie, and its strings.
func TestTemplatesAreFoundWhereTheCodeKeepsThem(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.22\n",
		"server/app.go": `package server

import (
	"embed"
	"html/template"
	"os"
	"path/filepath"
)

//go:embed views "with space.txt"
//go:embed all:whole
var files embed.FS

var (
	//go:embed one.txt
	one string
)

func Load(dir string) {
	template.ParseGlob(filepath.Join(dir, "pages", "*.gohtml"))
	template.ParseFiles("../web/list.html", "./web/item.html")
	os.ReadFile("texts/prompt.md")
	os.ReadFile("logo.png")
	_ = "{{ .Text }}"
}
`,
		"server/app_test.go":            "package server\n\nvar _ = \"{{ .Tested }}\"\n",
		"server/views/a.html":           "{{ .Embedded }}",
		"server/views/deep/b.html":      "{{ .Deep }}",
		"server/views/_c.html":          "{{ .Hidden }}",
		"server/views/app.js":           "{{ .Script }}",
		"server/whole/_d.html":          "{{ .Whole }}",
		"server/with space.txt":         "{{ .Quoted }}",
		"server/one.txt":                "{{ .One }}",
		"server/two.txt":                "{{ .Two }}",
		"theme/pages/x.gohtml":          "{{ .Glob }}",
		"theme/pages/x.html":            "{{ .Other }}",
		"web/list.html":                 "{{ .Listed }}",
		"web/item.html":                 "{{ .Item }}",
		"other/item.html":               "{{ .Elsewhere }}",
		"cmd/texts/prompt.md":           "{{ .Read }}",
		"cmd/texts/deep/list/prompt.md": "{{ .Deeper }}",
	}
	write(t, root, files)
	var names []string
	for file := range files {
		names = append(names, file)
	}
	result, err := Read(Input{Root: root, Files: names, Toolchain: FindToolchain(), Projects: []Project{
		{Dir: "", Files: []string{"server/app.go"}, Tests: []string{"server/app_test.go"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, name := range strings.Fields("Deep Embedded Glob Item Listed One Quoted Read Text Whole") {
		want = append(want, "server/app.go: "+name)
	}
	if !slices.Equal(result.UnresolvedNames, want) {
		t.Errorf("names %v, want %v", result.UnresolvedNames, want)
	}
}
