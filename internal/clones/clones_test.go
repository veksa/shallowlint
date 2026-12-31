package clones

import (
	"fmt"
	"os"
	"path/filepath"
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
`, "Make:06-10 Each:12-15 Action:14-14"},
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

// A file of a language whose frontend did not run is in no module: the scan reads it when it is handed in.
func TestScanReadsTheUnreadFilesItIsGiven(t *testing.T) {
	root := t.TempDir()
	body := strings.Repeat("    total = total + item.price * item.count - discount(item, total)\n", 4)
	src := "fn sum(items: &[Item]) -> i64 {\n    let mut total = 0;\n" + body + "    total\n}\n"
	for _, name := range []string{"a.rs", "b.rs"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if bodies := Scan(root, &model.Model{}).Bodies; len(bodies) != 0 {
		t.Fatalf("no module, nothing handed in: got %+v", bodies)
	}
	if bodies := Scan(root, &model.Model{}, "a.rs", "b.rs").Bodies; len(bodies) != 2 {
		t.Fatalf("got %+v", bodies)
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
