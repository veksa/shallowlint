package parser

import (
	"fmt"
	"strings"
	"testing"
)

func names(t *testing.T, src string) string {
	t.Helper()
	m, err := Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out []string
	for _, s := range m.Body {
		Inspect(s, func(n Node) bool {
			switch n := n.(type) {
			case *Name:
				out = append(out, n.ID)
			case *Attribute:
				out = append(out, "."+n.Attr)
			}
			return true
		})
	}
	return strings.Join(out, " ")
}

func TestParseNames(t *testing.T) {
	cases := []struct{ src, want string }{
		{"a.b.c = d(e, *f, g=h, **i)\n", ".c .b a d e f h i"},
		{"x = f'{a!r:>{w}} {b=} {{c}}' 'tail'\n", "x a w b"},
		{"y = rf'\\{{z\\}} {q}'\n", "y q"},
		{"def f[T: B](p: A = d, /, *args: C, k: D, **kw: E) -> R:\n    return p\n", "B A d C D E R p"},
		{"@dec.on(1)\nclass K(Base, metaclass=M):\n    x: int = 0\n", ".on dec Base M x int"},
		{"match cmd:\n    case Point(x=0, y=yy) | [1, *rest] if yy:\n        pass\n    case {'k': v, **kw}:\n        pass\n", "cmd Point yy"},
		{"match = 1\ntype = 2\ntype Alias[T] = list[T]\n", "match type Alias list T"},
		{"lazy import a.b\nlazy from c import d\nlazy = 3\n", "lazy"},
		{"with (open(p) as f, g() as h):\n    pass\n", "open p f g h"},
		{"[v for k, v in items if v if (w := v)]\n", "v k v items v w v"},
		{"async def f():\n    async with a as b:\n        await c\n    async for d in e:\n        pass\n", "a b c d e"},
		{"try:\n    pass\nexcept* (A, B) as err:\n    pass\n", "A B"},
		{"if a:\n  b\nelif c:\n  d\nelse:\n  e\n", "a b c d e"},
		{"s = x[1:2, ::3, *idx]\n", "s x idx"},
		{"ｗｉｄｔｈ = 1\n", "width"},
		{"\ufeffa = (yield)\nb = lambda x, *y, z=w: x\n", "a b w x"},
	}
	for _, c := range cases {
		if got := names(t, c.src); got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.src, got, c.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{"def f(:\n", "x = 'open\n", "if a:\nb\n", "f'{}'\n", "a = $\n"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("%q: expected an error", src)
		}
	}
}

// A statement that does not parse is lost alone: the others stay, at their places in the file.
func TestASyntaxErrorLosesOnlyItsStatement(t *testing.T) {
	src := "\"\"\"How to use it:\nimport a\n\"\"\"\nimport a\n\ndef half(:\n    b()\n\n@mark(\n    1,\n)\ndef whole():\n    pass\n\nif c:\n    d()\nelse:\n    e()\nx = = 1\nimport f\n"
	m, err := Parse(src)
	if first, ok := err.(*Error); !ok || first.Offset != strings.Index(src, ":\n    b()") {
		t.Errorf("error %v", err)
	}
	var kinds []string
	for _, stmt := range m.Body {
		kinds = append(kinds, fmt.Sprintf("%T", stmt))
	}
	if got, want := strings.Join(kinds, " "), "*parser.ExprStmt *parser.Import *parser.FunctionDef *parser.If *parser.Import"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if last := m.Body[4].(*Import); last.Names[0].Name != "f" || last.Offset != strings.LastIndex(src, "import f") {
		t.Errorf("last import: %+v", last)
	}
}

func TestParseImports(t *testing.T) {
	m, err := Parse("from ..pkg.mod import (a as b, c,)\nimport x.y as z\nlazy from . import w\n")
	if err != nil {
		t.Fatal(err)
	}
	from := m.Body[0].(*ImportFrom)
	if from.Level != 2 || from.Module != "pkg.mod" || len(from.Names) != 2 || from.Names[0].AsName != "b" {
		t.Errorf("from import: %+v", from)
	}
	imp := m.Body[1].(*Import)
	if imp.Names[0].Name != "x.y" || imp.Names[0].AsName != "z" || imp.Lazy {
		t.Errorf("import: %+v", imp)
	}
	lazy := m.Body[2].(*ImportFrom)
	if !lazy.Lazy || lazy.Level != 1 || lazy.Names[0].Name != "w" {
		t.Errorf("lazy from import: %+v", lazy)
	}
}
