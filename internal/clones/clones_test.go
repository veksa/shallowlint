package clones

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
)

// spansOf lists the bodies a source has as `name:line-endLine`, an unnamed one as `@within:line-endLine`.
func spansOf(src, language string) string {
	var list []string
	for _, body := range bodiesOf(lex(src, language), language) {
		label := body.name
		if label == "" {
			label = "@" + body.within
		}
		list = append(list, fmt.Sprintf("%s:%02d-%02d", label, body.line, body.endLine))
	}
	return strings.Join(list, " ")
}

func TestFindsFunctionBodiesNotBlocksOrLiterals(t *testing.T) {
	cases := []struct{ language, src, want string }{
		{"ts", `// a comment { with a brace
export function load(id: string): Item {
  if (id) { return a } else { return b }
  const shape = { a: 1 }
  const text = "{"; const re = /[{]/g
}
export const save: Saver<Item> = async (item) => {
  items.forEach((x) => { put(x) })
}
class Store {
  private find<T>(key: K): T | undefined { return map.get(key) }
  get size() { return 1 }
}
const ruleFn: Rules = props => {
  return props.theme
}
`, "load:02-06 save:07-09 @save:08-08 find:11-11 size:12-12 ruleFn:14-16"},
		{"ts", `export type Load = (id: string) => {
  item: Item;
}
const type = () => {
  return function () { return 1 }
}
`, "type:04-06 @type:05-05"},
		{"kotlin", `class A(val x: Int) {
    init { start() }
    fun load(id: String): Item {
        if (id.isEmpty()) { return none }
        return items.map { it.name }.first()
    }
    val text = """ { """
}
`, "@A:02-02 load:03-06"},
		{"swift", `struct A {
    init(x: Int) { self.x = x }
    func load(_ id: String) -> Item {
        guard let item = items[id] else { return none }
        return items.map { $0.name }.first!
    }
    var size: Int { 1 }
}
`, "@A:02-02 load:03-06"},
		{"go", "func (s *Store) Load(id string) (Item, error) {\n\tfor _, x := range s.items {\n\t\tif x.ID == id {\n\t\t\treturn x, nil\n\t\t}\n\t}\n\treturn Item{}, nil\n}\n", "Load:01-08"},
		{"go", "var texts = map[string]func(string) string{\n\t\"plain\": func(name string) string {\n\t\treturn name\n\t},\n}\nvar steps = [...]func() error{\n\tfunc() error { return nil },\n}\nfunc all() []func() error {\n\treturn steps[:]\n}\n", "@texts:02-04 @steps:07-07 all:09-11"},
		{"rust", "impl Store {\n    pub fn load(&self, id: &str) -> Option<&Item> {\n        let s = r#\"{\"#;\n        match parse(s) { Ok(v) => { keep(v) } Err(e) => { drop(e) } }\n        self.items.iter().find(|x| x.id == id)\n    }\n}\n", "load:02-06"},
		{"rust", "fn keep() {\n    a();\n}\n#[cfg(test)]\nmod tests {\n    fn helper() {\n        b();\n    }\n    #[test]\n    fn keeps() {\n        keep();\n    }\n}\n#[cfg(not(test))]\nfn real() {\n    c();\n}\n#[tokio::test]\nasync fn waits() {\n    d();\n}\n", "keep:01-03 real:15-17"},
		{"csharp", `#region Store
public record Point(int X, int Y) {
    public int Sum() => X + Y;
}
public class Store<T> where T : class, new() {
    public T Make<TKey>(TKey key) where TKey : class {
        if (key == null) { return new T(); }
        var text = @"{" + $"{key}{{";
        return new T();
    }
    public int Size { get { return 1; } }
    void Each() {
        foreach (var x in items) { Use(x); }
        Action a = () => { Use(1); };
    }
}
#endregion
`, "Make:06-10 Each:12-15 a:14-14"},
		{"python", "class Store:\n    def load(self, id):\n        if id:\n            return self.items[id]\n        return None\n\n    async def save(self, item):\n        self.items[item.id] = item\nx = 1\n", "load:02-05 save:07-08"},
	}
	for _, c := range cases {
		if got := spansOf(c.src, c.language); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.language, got, c.want)
		}
	}
}

// A function handed to a call has no name, whatever the call has before it; a function of its own keeps its name with
// any generics, constraints and return type.
func TestAFunctionIsNotNamedAfterTheArgumentBeforeIt(t *testing.T) {
	cases := []struct{ language, src, want string }{
		{"go", "x := list(o.field(\"items\"), func(f Field) item {\n\ta()\n})\n", "@x:01-03"},
		{"ts", "each(all.of(kind), (item) => {\n  a()\n})\neach(all.of(kind), function (item) {\n  b()\n})\n", "@each:01-03 @each:04-06"},
		{"ts", "const load = <K, V>(key: K, value: V): Map<K, Set<V>> => {\n  a()\n}\n", "load:01-03"},
		{"ts", "const size = 1, load = function (key: string) {\n  a()\n}\n", "load:01-03"},
		{"swift", "func load<A, B>(a: A, b: B) -> A where A: P, B: Q {\n  a()\n}\n", "load:01-03"},
		{"rust", "fn load<A, B>(a: A, b: B) -> A where A: P, B: Q {\n    a();\n}\n", "load:01-03"},
		{"kotlin", "run(all.of(kind), fun(item: Item) {\n  a()\n})\n", "@run:01-03"},
	}
	for _, c := range cases {
		if got := spansOf(c.src, c.language); got != c.want {
			t.Errorf("%s: %s\n got %s\nwant %s", c.language, c.src, got, c.want)
		}
	}
}

func TestACopyWithOtherNamesAndLiteralsHasTheSameFingerprintAnotherShapeDoesNot(t *testing.T) {
	fingerprintOf := func(src string) string { return fingerprint(lex(src, "ts")) }
	original := fingerprintOf(`const total = items.reduce((sum, item) => sum + item.price, 0); return total > 10 ? "big" : "small"`)
	renamed := fingerprintOf(`const sum = rows.reduce((acc, row) => acc + row.price, 1); return sum > 99 ? "large" : "tiny"`)
	otherMember := fingerprintOf(`const sum = rows.reduce((acc, row) => acc + row.cost, 1); return sum > 99 ? "large" : "tiny"`)
	if original != renamed {
		t.Error("a renamed copy has another fingerprint")
	}
	if original == otherMember {
		t.Error("a body reading another member has the same fingerprint")
	}
}

func TestScanKeepsOnlyBodiesAnotherFileShares(t *testing.T) {
	root := t.TempDir()
	body := strings.Repeat("  total = total + item.price * item.count - discount(item, total)\n", 4)
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.ts", "export function sumA(items) {\n  let total = 0\n"+body+"}\n")
	write("b.ts", "export function sumB(rows) {\n  let total = 0\n"+strings.ReplaceAll(body, "item", "row")+"}\n")
	write("d.ts", "export function sumD(items) {\n  let total = 0\n"+body+"}\n")
	write("c.ts", "export function short(items) {\n  return items.length\n}\n")
	m := &model.Model{Modules: []model.Module{{Files: []string{"a.ts", "b.ts", "c.ts", "notes.md", "d.ts"}}}, Tests: []string{"d.ts"}}
	bodies := Scan(root, m).Bodies
	if len(bodies) != 2 || bodies[0].Name != "sumA" || bodies[1].Name != "sumB" || bodies[0].Hash != bodies[1].Hash {
		t.Fatalf("got %+v", bodies)
	}
	if bodies[0].Line != 1 || bodies[0].EndLine != 7 || bodies[0].Tokens < Floor {
		t.Errorf("got %+v", bodies[0])
	}
}

// Where the frontend of a language is missing, a check finds what it would find with it, less all that language takes part
// in: a baseline written in one place holds in the other.
func TestScanSaysNothingOfWhatUnreadFilesTakePartIn(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	function := func(name, row string) string {
		return "function " + name + "(items) {\n  let total = 0\n" + strings.Repeat("  total = total + "+row+"\n", 4) + "  return total\n}\n"
	}
	sum := func(name string) string {
		return function(name, "item.price * item.count - discount(item, total)")
	}
	weigh := func(name string) string {
		return function(name, "box.weight / box.count + margin(box, total)")
	}
	shared := func(suffix string) string {
		var b strings.Builder
		for _, name := range []string{"fitRow", "splitRows", "packRows", "trimRows"} {
			b.WriteString(function(name, "row."+name+" * row."+suffix+" - discount(row, total)"))
		}
		return b.String()
	}
	write("a.ts", "export const READY = 'queue:ready'\nexport const DONE = 'queue:done'\n"+sum("sumA")+weigh("weighA")+shared("left"))
	write("b.ts", "on('queue:ready', start)\non('queue:done', stop)\n"+sum("sumB")+weigh("weighB")+shared("right"))
	m := &model.Model{Modules: []model.Module{{ID: "a", Files: []string{"a.ts"}}, {ID: "b", Files: []string{"b.ts"}}}}
	names := func(scanned model.Scanned) (bodies, values []string) {
		for _, body := range scanned.Bodies {
			bodies = append(bodies, body.Name)
		}
		for _, use := range scanned.Strings {
			values = append(values, use.File+" "+use.Value)
		}
		return bodies, values
	}

	all := Scan(root, m)
	bodies, values := names(all)
	if !slices.Equal(bodies, []string{"sumA", "weighA", "sumB", "weighB"}) || len(values) != 4 || len(all.Twins) != 4 {
		t.Fatalf("every language read: %q, %q, %+v", bodies, values, all.Twins)
	}

	// One declares a value and one uses the other; one has a body the read files share, and each has the names they share.
	write("Names.swift", "enum Names {\n  static let ready = \"queue:ready\"\n}\nfunc stop() { emit(\"queue:done\") }\n")
	write("load.rs", "fn load() -> String { std::env::var(\"QUEUE_URL\").unwrap_or(\"queue:local\".into()) }\n")
	unread := []string{"Names.swift", "load.rs"}
	for i := range 8 {
		name := "copy" + strconv.Itoa(i) + ".js"
		write(name, weigh("weigh")+shared("left"))
		unread = append(unread, name)
	}
	less := Scan(root, m, unread...)
	bodies, values = names(less)
	if !slices.Equal(bodies, []string{"sumA", "sumB"}) || !slices.Equal(values, []string{"a.ts queue:done", "b.ts queue:done"}) ||
		len(less.Twins)+len(less.Envs)+len(less.Long) != 0 {
		t.Errorf("with files that were not read: %q, %q, %+v, %+v, %+v", bodies, values, less.Twins, less.Envs, less.Long)
	}
}

// The members of an object or an enum are constants however many stand on a line; what follows the `:` of a condition is none.
func TestMembersOfAListAreConstantsOnOneLineToo(t *testing.T) {
	for src, want := range map[string]string{
		"const Stage = {OPEN: 'draft:open', SENT: 'draft:sent'} as const;":                     "Stage.OPEN Stage.SENT",
		"const Stage = {\n  OPEN: 'draft:open', SENT: 'draft:sent',\n  LOST: 'draft:lost'\n};": "Stage.OPEN Stage.SENT Stage.LOST",
		"enum Stage { Open = 'draft:open', Sent = 'draft:sent' }":                              "Stage.Open Stage.Sent",
		"const stage = {open: isOpen ? OPEN : 'draft:open', of: [OPEN, 'draft:sent']};":        "- -",
		"const row = {testID: 'orders-row', homeTestID: 'orders-home'};":                       "row.homeTestID",
		"const row = {\n  testID: 'orders-row',\n  kind: 'orders:row',\n};":                    "row.kind",
	} {
		var names []string
		for _, use := range stringUses(lex(src, "ts"), "ts") {
			names = append(names, cmp.Or(use.name, "-"))
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
}

// The key of an environment variable where it is read needs no constant, in any language: `process.env.QUEUE_URL` has none either.
func TestAnEnvironmentVariableIsNoPlaceOfItsName(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"names.ts":   "export const QUEUE_URL = 'QUEUE_URL';\n",
		"read.ts":    "export const url = process.env['QUEUE_URL'];\n",
		"read.go":    "package read\n\nvar url = os.Getenv(\"QUEUE_URL\")\n",
		"read.py":    "url = os.environ[\"QUEUE_URL\"]\nother = os.getenv(\"QUEUE_URL\", \"\")\n",
		"read.rs":    "fn url() -> String { env::var(\"QUEUE_URL\").unwrap_or_default() }\n",
		"read.cs":    "class Read { string url = Environment.GetEnvironmentVariable(\"QUEUE_URL\"); }\n",
		"read.kt":    "fun url() = System.getenv(\"QUEUE_URL\")\n",
		"Read.swift": "func url() -> String? { ProcessInfo.processInfo.environment[\"QUEUE_URL\"] }\n",
	}
	m := &model.Model{}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(root, file), []byte(files[file]), 0o644); err != nil {
			t.Fatal(err)
		}
		m.Modules = append(m.Modules, model.Module{ID: file, Files: []string{file}})
	}
	if scanned := Scan(root, m); len(scanned.Strings) != 0 || len(scanned.Envs) != len(files) {
		t.Errorf("read as names: %+v; read as variables: %d", scanned.Strings, len(scanned.Envs))
	}

	// Handed to a function of the program's own it is one.
	if err := os.WriteFile(filepath.Join(root, "read.go"), []byte("package read\n\nvar url = setting(\"QUEUE_URL\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var places []string
	for _, use := range Scan(root, m).Strings {
		places = append(places, use.File)
	}
	if want := []string{"names.ts", "read.go"}; !slices.Equal(places, want) {
		t.Errorf("places %v, want %v", places, want)
	}
}

// Two modules are compared only when they share at least minShared distinctive names: common names are never
// compared, and generic ones are compared without making the pair.
func TestTwinsPairModulesByTheDistinctiveNamesTheyShare(t *testing.T) {
	root := t.TempDir()
	body := func(n int) string {
		return strings.Repeat("  total = total + item.price * item.count - discount(item, total)\n", n)
	}
	src := func(names ...string) string {
		var b strings.Builder
		for _, name := range names {
			b.WriteString("export function " + name + "(items) {\n  let total = 0\n" + body(2) + "  return total\n}\n")
		}
		return b.String()
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.ts", src("render", "start", "fitRow", "splitRows", "packRows"))
	write("b.ts", src("render", "start", "fitRow", "splitRows", "packRows"))
	write("c.ts", src("render", "fitRow", "splitRows", "packRows", "trimRows"))
	write("d.ts", src("fitRow", "splitRows", "packRows", "trimRows"))
	m := &model.Model{Modules: []model.Module{{ID: "a", Files: []string{"a.ts"}}, {ID: "b", Files: []string{"b.ts"}},
		{ID: "c", Files: []string{"c.ts"}}, {ID: "d", Files: []string{"d.ts"}}}}
	var got []string
	for _, twin := range Scan(root, m).Twins {
		got = append(got, fmt.Sprintf("%s+%s:%s:%d", twin.A.Module, twin.B.Module, twin.Name, twin.Similarity))
	}
	// a and b share three distinctive names and the generic start: not a pair. c and d share four.
	want := "c+d:fitRow:100 c+d:splitRows:100 c+d:packRows:100 c+d:trimRows:100"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v", got)
	}
}

// Up to four other literals are what a caller could pass in, and so are more of them in a long body; from a third on,
// two bodies of one form are two tables.
func TestCopiesShareMostOfTheirLiterals(t *testing.T) {
	values := func(same, others int, mark string) string {
		var b strings.Builder
		for i := range same + others {
			value := fmt.Sprintf("same %d", i)
			if i >= same {
				value = fmt.Sprintf("%s %d", mark, i)
			}
			b.WriteString("  use('" + value + "')\n")
		}
		return literalsOf(lex(b.String(), "ts"))
	}
	for _, c := range []struct {
		same, others int
		copies       bool
	}{{0, 0, true}, {0, 4, true}, {0, 5, false}, {10, 5, false}, {11, 5, true}, {40, 20, false}, {41, 20, true}} {
		if got := Copies(values(c.same, c.others, "one"), values(c.same, c.others, "other")); got != c.copies {
			t.Errorf("%d literals the same and %d not: copies = %v", c.same, c.others, got)
		}
	}
}

// Two bodies of one form with other numbers are neither exact copies nor wholly alike.
func TestTwinsReadLiteralsAsWritten(t *testing.T) {
	root := t.TempDir()
	src := func(numbers ...int) string {
		var b strings.Builder
		for _, name := range []string{"drawTrunk", "drawCrown", "drawRoots", "drawFruit"} {
			b.WriteString("export function " + name + "(brush) {\n")
			for _, n := range numbers {
				fmt.Fprintf(&b, "  brush.ball(%d, %d, %d)\n", n, n+1, n+2)
			}
			b.WriteString("}\n")
		}
		return b.String()
	}
	for name, text := range map[string]string{"oak.ts": src(10, 20, 30), "pine.ts": src(40, 50, 60), "fir.ts": src(10, 20, 30)} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := &model.Model{Modules: []model.Module{{ID: "fir", Files: []string{"fir.ts"}}, {ID: "oak", Files: []string{"oak.ts"}},
		{ID: "pine", Files: []string{"pine.ts"}}}}
	got := map[string]string{}
	for _, twin := range Scan(root, m).Twins {
		got[twin.A.Module+"+"+twin.B.Module] = fmt.Sprintf("%d%% exact %v", twin.Similarity, twin.Exact)
	}
	want := map[string]string{"fir+oak": "100% exact true", "fir+pine": "70% exact false", "oak+pine": "70% exact false"}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReadsTheHeaderOfAFunctionAsItsLanguageDoes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ language, src, want string }{
		"ts, words that are names": {"ts", "class A {\n  public get(key: string) { return 1 }\n  delete(type: Type): void { a() }\n  private do({code}: Task) { b() }\n  get size() { return 2 }\n  if(a) { c() }\n}\n",
			"get:02-02 delete:03-03 @A:04-04 size:05-05"},
		"ts, names that are values": {"ts", "class A {\n  async *[Symbol.iterator]() { yield 1 }\n  'a-b'(c: C) { d() }\n}\nconst e = {f: 1, stop() { g() }};\n", "@A:02-02 @A:03-03 stop:05-05"},
		"ts, types with braces": {"ts", `function load<T extends {id: string}>(a: T): {item: T} {
  return a
}
class A {
  async send(a: {type: string}): Promise<{
    id: string;
  }> {
    return b
  }
}
export function pick<
  T extends Item,
  R = {a: T},
>(a: T): R {
  return c
}
interface B { find: (id: string) => {item: Item}; }
`, "load:01-03 send:05-09 pick:11-16"},
		"go, types with braces": {"go", "func load() map[string]interface{} {\n\treturn nil\n}\nfunc done() <-chan struct{} {\n\treturn a\n}\nfunc pair() struct{ a, b int } {\n\treturn b\n}\n", "load:01-03 done:04-06 pair:07-09"},
		"go, words of others":   {"go", "func move(fn func()) {\n\tif fn != nil {\n\t\tfn()\n\t}\n\tgo func() {\n\t\ta()\n\t}()\n}\n", "move:01-08 @move:05-07"},
		"rust": {"rust", "pub unsafe fn load<T>(a: T) -> T\nwhere\n    T: Item,\n    T: Fn(i32) -> i32,\n{\n    a\n}\nimpl<T> Store for A<T> {\n    fn get(&self) { b() }\n}\n",
			"load:01-07 get:09-09"},
		"swift":  {"swift", "class A {\n    class func make<T>(_ a: T)\n        async throws -> T\n        where T: Item {\n        b()\n    }\n    func c() {}\n}\n", "make:02-06 c:07-07"},
		"kotlin": {"kotlin", "fun interface A {\n    fun a() { b() }\n}\nfun <T> load(a: T): T\n    where T : Item,\n          T : Other {\n    return a\n}\nval init = mapOf(1 to 2).apply { c() }\n", "a:02-02 load:04-08"},
		"csharp": {"csharp", `class A {
    static object Load(int a) { return b; }
    new void Hide() { c(); }
    T Make<T>(int a)
        where T : class
    {
        return new T(a) { D = 1 };
    }
    [Case(1)] public void Told(int a) { d(); }
    static Item Of(int a) => new Item(a) { D = 1 };
    public static A operator +(A a, A b) { return a; }
    event Action F = delegate (int a) { e(); };
    int Size { get { return 1; } }
}
record Point(int X) { }
`, "Load:02-02 Hide:03-03 Make:04-08 Told:09-09 @A:11-11 F:12-12"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := spansOf(c.src, c.language); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestAStringEndsWhereItsLanguageEndsIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ language, src, want string }{
		"csharp, code":     {"csharp", `a = $"{{ {string.Join("}", b.Select(c => $"'{c}'"))} }}" + d;`, `a|=|$"{{ {string.Join("}", b.Select(c => $"'{c}'"))} }}"|+|d|;`},
		"csharp, verbatim": {"csharp", `a = @"""b"" {" + $"""{c} "d" """ + '"';`, `a|=|@"""b"" {"|+|$"""{c} "d" """|+|'"'|;`},
		"kotlin":           {"kotlin", `a = "${if (b) "}" else "$c \" {"} d" + e`, `a|=|"${if (b) "}" else "$c \" {"} d"|+|e`},
		"swift":            {"swift", `a = "\(b ?? "(") \" {" + c`, `a|=|"\(b ?? "(") \" {"|+|c`},
		"rust":             {"rust", `a(r"\", br"b\", r#"c"d"#, '#', b"\"");`, `a|(|r"\"|,|br"b\"|,|r#"c"d"#|,|'#'|,|b"\""|)|;`},
		"ts, code":         {"ts", "a = `${b.filter(c => /['`{]/.test(c)).join('}')} ${d / 2}` + e;", "a|=|`${b.filter(c => /['`{]/.test(c)).join('}')} ${d / 2}`|+|e|;"},
		"ts, text":         {"ts", `<b a="c">The page's 6" {d}</b> + 'e'`, `<|b|a|=|"c"|>|The|page|'|s|6|"|{|d|}|<|/|b|>|+|'e'`},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, token := range lex(c.src, c.language) {
				got = append(got, token.value)
			}
			if shown := strings.Join(got, "|"); shown != c.want {
				t.Errorf("got  %s\nwant %s", shown, c.want)
			}
		})
	}
}
