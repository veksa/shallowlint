// Package page renders pages: templates call the methods of what they are given by name.
package page

import (
	_ "embed"
	"html/template"
	"io"
	"reflect"
)

//go:embed page.tmpl
var text string

var page = template.Must(template.New("page").Parse(text))

var line = template.Must(template.New("line").Parse(`{{ range $i, $row := .Rows }}{{ $row.Cell $i }}{{ end }}`))

// Page is what a page shows.
type Page struct{ rows []Row }

func New(rows ...Row) *Page { return &Page{rows: rows} }

func (p *Page) Title() string { return "page" }

func (p *Page) First() Row { return p.rows[0] }

func (p *Page) Rows() []Row { return p.rows }

// Footer is called by a file the program reads from its folder.
func (p *Page) Footer() string { return "end" }

func (p *Page) Sorted() bool { return true }

type Row struct{ name string }

func (r Row) Name() string { return r.name }

func (r Row) Cell(at int) string { return r.name[at:] }

func (p *Page) Write(to io.Writer) error {
	footer, err := template.ParseFiles("web/footer.html")
	if err != nil {
		return err
	}
	reflect.ValueOf(p).MethodByName("Sorted").Call(nil)
	for _, t := range []*template.Template{page, line, footer} {
		if err := t.Execute(to, p); err != nil {
			return err
		}
	}
	return nil
}
