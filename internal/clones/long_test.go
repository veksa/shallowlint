package clones

import (
	"fmt"
	"strings"
	"testing"
)

// lines is a line written many times.
func lines(line string, count int) string { return strings.Repeat(line+"\n", count) }

func TestAFunctionIsAsLongAsItsOwnLines(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, text, want string }{
		"nested functions are their own":         {"a.ts", "function outer() {\n" + lines("  step();", 58) + "  const inner = () => {\n" + lines("    if (a) b();", 40) + "  };\n  run(() => { if (a) b(); });\n}\n", "outer:1 63/0"},
		"an empty function in a long one":        {"a.go", "func run() {\n\tdefer func() {}()\n\tstop := func() {\n\t\t// nothing to stop\n\t}\n" + lines("\tif a { b() }", 60) + "}\n", "run:1 65/60"},
		"a function in a long one is listed too": {"a.ts", "function outer() {\n  function inner() {\n" + lines("    if (a && b) c();", 60) + "  }\n" + lines("  while (a) b();", 70) + "}\n", "outer:1 74/70 inner:2 62/120"},
		"only the longest arm of a switch": {"a.ts", "function run(kind: Kind) {\n" + lines("  if (a) b();", 60) + "  switch (kind.of(() => 1)) {\n    case 'a':\n" +
			lines("      if (c && d) e();", 10) + "      break;\n    case 'b': {\n" + lines("      if (c) e();", 30) + "    }\n    default:\n" + lines("      f();", 20) + "  }\n}\n", "run:1 96/90"},
		"a switch in an arm": {"a.go", "func run(kind int) {\n" + lines("\tstep()", 50) + "\tswitch next := kind; next {\n\tcase 1:\n" + lines("\t\tstep()", 5) + "\tcase 2:\n\t\tswitch other {\n\t\tcase 3:\n" +
			lines("\t\t\tif a { b() }", 9) + "\t\tcase 4:\n" + lines("\t\t\tif a { b() }", 6) + "\t\t}\n\t}\n}\n", "run:1 67/9"},
		"arms with arrows": {"a.rs", "fn run(kind: Kind) {\n" + lines("    step();", 58) + "    match kind {\n        Kind::A => step(),\n        Kind::B(x) if x > 1 => {\n" + lines("            if a { b() }", 12) +
			"        }\n        _ => {}\n    }\n}\n", "run:1 76/13"},
		"arms of kotlin":  {"a.kt", "fun run(kind: Kind) {\n" + lines("    step()", 58) + "    when (kind) {\n        is A -> step()\n        is B -> {\n" + lines("            if (a) b()", 12) + "        }\n        else -> step()\n    }\n}\n", "run:1 76/12"},
		"a table":         {"a.ts", "const label = (kind: Kind) => {\n  switch (kind) {\n" + lines("    case 'a': return 'b';", 60) + "  }\n};\n", ""},
		"words of a page": {"a.tsx", "export const Page = () => {\n  return <p>\n" + lines("    Ask us if you wait for it, while others do?", 60) + "  </p>;\n};\n", "Page:1 64/0"},
		"closing tags on one line": {"a.tsx", "export const Tree = () => {\n  const row = (node: Node) => <li>{node.children && <ul>{node.children.map(row)}</ul>}</li>;\n" + lines("  if (a) b();", 60) +
			"  return <p>{open && <b>/</b>}{rows.map(row)}</p>;\n};\n", "Tree:1 64/62"},
		"elements to choose from":        {"a.tsx", "export const Page = () => {\n  return <ul>\n" + lines("    {open ? <li key={id} title=\"a\">b</li> : <li class={c}/>}", 60) + "  </ul>;\n};\n", "Page:1 64/60"},
		"quotes in the text of a page":   {"a.tsx", "export const Page = () => {\n" + lines("  if (a) b('{');", 60) + "  return <p title=\"a\n {\">{open ? <b>The page's</b> : (<i>6\" {size} don't \"do\"</i>)}</p>;\n};\n", "Page:1 64/61"},
		"a function handed on":           {"a.go", "func outer() func() {\n\tdefer func() {\n" + lines("\t\tif a { b() }", 20) + "\t}()\n\treturn func() {\n" + lines("\t\tif a { b() }", 70) + "\t}\n}\n", "(outer):24 72/70"},
		"a lambda handed on":             {"a.ts", "const outer = () => {\n  if (a) return () => {\n" + lines("    b();", 20) + "  };\n  return async () => {\n" + lines("    if (a) b();", 70) + "  };\n};\n", "(outer):24 72/70"},
		"a method of the class alone":    {"a.ts", "class A {\n  async #load(a: string): Promise<void> {\n" + lines("    if (a) b();", 60) + "  }\n}\n", "load:2 62/60"},
		"what may be missing":            {"a.ts", "function read(name?: string, at?: number): void {\n" + lines("  const x: {a?: string} = name ? {a: name} : {};", 60) + "}\n", "read:1 62/60"},
		"a promise's catch":              {"a.ts", "function send() {\n" + lines("  post().catch(log); try { a(); } catch { b(); }", 60) + "}\n", "send:1 62/60"},
		"short":                          {"a.ts", "function short() {\n" + lines("  step();", 57) + "}\n", ""},
		"a method of no name":            {"a.ts", "export const task = run(async () => {\n" + lines("  if (a) b();", 60) + "});\n", "(task):1 62/60"},
		"go":                             {"a.go", "func (s *Store) Load() error {\n" + lines("\tif a || b { return nil }", 60) + "\tgo func() {\n\t\tif a { b() }\n\t}()\n}\n", "Load:1 64/120"},
		"python":                         {"a.py", "def load(a, b):\n" + lines("    if a and b: pass", 60) + "    def inner():\n        if a: pass\n        return 1\n", "load:1 63/120"},
		"python after an inner function": {"a.py", "def load(a, b):\n    def inner():\n        return 1\n    if a: pass\n" + lines("    if a and b: pass", 60) + "\n", "load:1 64/121"},
		"rust":                           {"a.rs", "fn load() -> Result<()> {\n" + lines("    let a = if b { read()? } else { 1 };", 60) + "    loop { break; }\n}\n", "load:1 63/61"},
		"swift":                          {"a.swift", "func load(a: Int?) {\n" + lines("    guard let b = a ?? c else { return b ? 1 : 2 }", 60) + "}\n", "load:1 62/120"},
		"kotlin":                         {"a.kt", "fun load(a: Int?): Int {\n" + lines("    val b: Int? = if (a == null) 1 else a ?: 2", 60) + "}\n", "load:1 62/60"},
		"csharp":                         {"a.cs", "class A {\n  void Load(string? a) {\n" + lines("    foreach (var b in a) { string? c = b ? d : e; }", 60) + "  }\n}\n", "Load:2 62/120"},
		"a loop's name is free":          {"a.py", "def load(loop, guard):\n" + lines("    loop = guard", 60) + "\n", "load:1 61/0"},
	} {
		t.Run(name, func(t *testing.T) {
			language := languageOf(c.file)
			var got []string
			tokens := lex(c.text, language)
			for _, f := range longFunctions(c.file, tokens, bodiesOf(tokens, language), language) {
				shown := f.Name
				if shown == "" {
					shown = "(" + f.Within + ")"
				}
				got = append(got, fmt.Sprintf("%s:%d %d/%d", shown, f.Line, f.Lines, f.Decisions))
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
