package page

import (
	"html/template"
	"io"
)

// Its methods are named in the text, but by nothing the template runs: a comment, a string, words between actions.
var page = template.Must(template.New("page").Parse(`{{/* .Draft */}}{{ .Title | printf "%s .Subtitle" }} .Author`))

// Card is a template of another kind, filled in by a browser.
const Card = "<b>{{ page.Date }}</b>"

type Page struct{}

func (Page) Title() string { return "page" }

func (Page) Draft() bool { return true }

func (Page) Subtitle() string { return "" }

func (Page) Author() string { return "" }

func (Page) Date() string { return "" }

func Write(to io.Writer) error {
	_, _ = io.WriteString(to, Card)
	return page.Execute(to, Page{})
}
