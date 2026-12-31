package syntax

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func lines(rows ...string) string { return strings.Join(rows, "\n") }

func equal(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", label, got, want)
	}
}

// refs lists the access of every reference to name.
func refs(source, name string) []string {
	result := []string{}
	for _, reference := range ReadFacts("a.ts", source).References {
		if reference.Name == name {
			result = append(result, reference.Access)
		}
	}
	return result
}

func named(facts FileFacts, name string) []ReferenceFact {
	var result []ReferenceFact
	for _, reference := range facts.References {
		if reference.Name == name {
			result = append(result, reference)
		}
	}
	return result
}

func item(facts FileFacts, name string) *ItemFact {
	for i := range facts.Items {
		if facts.Items[i].Name == name {
			return &facts.Items[i]
		}
	}
	return nil
}

func TestImportKinds(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"import type { A } from './a';",
		"import { b, type C } from './b';",
		"import './polyfill';",
		"export * from './c';",
		"export type { D } from './d';",
		"export { e, f } from './e';",
		"const g = import('./g');",
		"const h = require('./h');",
		"const i = import(name);",
	))
	var got []string
	for _, fact := range facts.Imports {
		got = append(got, fmt.Sprintf("%s %s %v", fact.Specifier, fact.Kind, fact.Reexport))
	}
	equal(t, "imports", got, []string{
		"./a type false",
		"./b value false",
		"./polyfill side-effect false",
		"./c value true",
		"./d type true",
		"./e value true",
		"./g dynamic false",
		"./h require false",
	})
	equal(t, "names", facts.Imports[1].Names, []string{"b"})
}

// A re-export says which of its module's exports it hands on, by the names that module exports them as.
func TestReexportedNames(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"export * from './all';",
		"export { a, b as c } from './named';",
		"export * as space from './space';",
		"import { d as e } from './imported';",
		"import f from './default';",
		"export { e, f };",
	))
	var got []string
	for _, fact := range facts.Imports {
		if fact.Reexport {
			got = append(got, fmt.Sprintf("%s %v %v", fact.Specifier, fact.ReexportsAll, fact.Reexports))
		}
	}
	equal(t, "re-exports", got, []string{
		"./all true []",
		"./named false [a b]",
		"./space true []",
		"./imported false [d]",
		"./default false [default]",
	})
}

func TestItemsMembersAndParameterProperties(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"@Injectable()",
		"export class Queue {",
		"  #items: number[] = [];",
		"  private static count = 0;",
		"  constructor(private readonly store: Store, plain: number) {}",
		"  get size() { return 1; }",
		"  set size(value: number) {}",
		"  push(item: number): void;",
		"  push(item: number) {}",
		"}",
		"interface Store { read(): number; readonly head: number }",
		"type Shape = { width: number };",
		"enum Color { Red, Green }",
		"export const api = { get() {}, base: 1 };",
		"function helper() {}",
		"export { helper };",
	))
	var got []string
	for _, fact := range facts.Items {
		got = append(got, fmt.Sprintf("%s %s %v %s", fact.Name, fact.Kind, fact.Exported, fact.Visibility))
	}
	equal(t, "items", got, []string{
		"Queue class true public",
		"#items field true #private",
		"count field true private",
		"store field true private",
		"size accessor true public",
		"push method true public",
		"Store interface false public",
		"read method false public",
		"head field false public",
		"Shape type false public",
		"width field false public",
		"Color enum false public",
		"Red enum-member false public",
		"Green enum-member false public",
		"api variable true public",
		"get method true public",
		"base property true public",
		"helper function true public",
	})
	queue := facts.Items[0]
	equal(t, "decorators", queue.Decorators, []string{"Injectable"})
	equal(t, "store readonly", item(facts, "store").Readonly, true)
	equal(t, "count static", item(facts, "count").Static, true)
	equal(t, "#items parent", item(facts, "#items").Parent, queue.Position)
}

func TestAnonymousDefaultExportIsKeyedAtExport(t *testing.T) {
	source := "// header\nexport default function () {}\n"
	items := ReadFacts("a.ts", source).Items
	if len(items) == 0 {
		t.Fatal("no items")
	}
	equal(t, "item", [3]any{items[0].Name, items[0].Kind, items[0].Position},
		[3]any{"default", "default", strings.Index(source, "export")})
}

func TestReadsWritesMutationsCallsAndTypes(t *testing.T) {
	source := lines(
		"function run(q: Queue) {",
		"  q.items.push(1);",
		"  q.items[0] = 2;",
		"  q.items = [];",
		"  q.count++;",
		"  q.items!.length;",
		"  q.flush();",
		"  new Queue();",
		"  return q.items;",
		"}",
	)
	equal(t, "items", refs(source, "items"), []string{"mutate", "mutate", "write", "read", "read"})
	equal(t, "count", refs(source, "count"), []string{"write"})
	equal(t, "flush", refs(source, "flush"), []string{"call"})
	equal(t, "Queue", refs(source, "Queue"), []string{"type", "call"})
}

func TestAnOverloadsBodyBelongsToItsFirstSignature(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"export function pick(a: number): number;",
		"export function pick(a: string): number;",
		"export function pick(a: unknown): number {",
		"  return count(a);",
		"}",
	))
	equal(t, "items", len(facts.Items), 1)
	equal(t, "from", named(facts, "count")[0].From, item(facts, "pick").Position)
}

func TestDestructuredKeysAndShorthandValuesAreReads(t *testing.T) {
	source := "function run(q: Queue) { const { items, head: first } = q; return { items }; }"
	equal(t, "items", refs(source, "items"), []string{"read", "read"})
	equal(t, "head", refs(source, "head"), []string{"read"})
	equal(t, "first", refs(source, "first"), []string{})
}

func TestReferencesInsideDecoratorsAndFunctions(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"import { Inject, Type } from 'di';",
		"export class Service {",
		"  constructor(@Inject(Token) private readonly token: string) {}",
		"  @Type(() => Item) item?: Item;",
		"}",
		"const atLoad = Token;",
	))
	var tokens []string
	for _, reference := range named(facts, "Token") {
		tokens = append(tokens, fmt.Sprintf("%v %v", reference.InDecorator, reference.InFunction))
	}
	equal(t, "Token", tokens, []string{"true false", "false false"})
	var items []string
	for _, reference := range named(facts, "Item") {
		items = append(items, fmt.Sprintf("%s %v %v", reference.Access, reference.InDecorator, reference.InFunction))
	}
	equal(t, "Item", items, []string{"read true true", "type false false"})
}

func TestJSXComponentsButNotIntrinsicTagsOrAttributes(t *testing.T) {
	facts := ReadFacts("a.tsx", "const view = <View style={s}><Text.Bold value={1} /><div /></View>;")
	var got []string
	for _, reference := range facts.References {
		got = append(got, reference.Name+" "+reference.Access)
	}
	equal(t, "references", got, []string{"View call", "s read", "Text call", "Bold read"})
}

func onLocal(source string) []bool {
	result := []bool{}
	for _, reference := range named(ReadFacts("a.ts", source), "a") {
		result = append(result, reference.OnLocal)
	}
	return result
}

func TestWritesThroughVariablesTheEnclosingFunctionDeclares(t *testing.T) {
	source := lines(
		"export function f(given: S): void {",
		"  const made = {} as S;",
		"  made.a = 1;",
		"  for (const { item } of list) item.a = 2;",
		"  given.a = 3;",
		"  const run = () => { made.a++; };",
		"}",
		"const top = {} as S;",
		"top.a = 4;",
	)
	equal(t, "onLocal", onLocal(source), []bool{true, true, false, true, false})
}

func TestImmerRecipeDraftIsALocal(t *testing.T) {
	source := lines(
		"export const reducer = createReducer(initial).case(set, (state, { value }) => { state.a = value; });",
		"export const next = produce(base, (draft) => { draft.inner.deep.a = 1; });",
		`export const slice = createSlice({ name: "s", reducers: { put(state) { state.a = 2; }, drop: (state) => { state.a = 3; } } });`,
		"export const handler = on(event, (message) => { message.a = 4; });",
		"export const hooks = { reducers: 1, run(state: S) { state.a = 5; } };",
	)
	equal(t, "onLocal", onLocal(source), []bool{true, true, true, true, false, false})
}

func TestLiteralBuiltLocalByNamedMembersButNotThroughAnIndex(t *testing.T) {
	source := lines(
		"export function next(prev: C, id: string) {",
		"  const built: C = { ...prev, attributes: { ...prev.attributes } };",
		"  built.attributes.a = 1;",
		"  const copy = { ...prev.items };",
		"  copy[id].a = 2;",
		"  const found = prev.items[id];",
		"  found.inner.a = 3;",
		"}",
	)
	equal(t, "onLocal", onLocal(source), []bool{true, false, false})
}

func TestNamesThatAreOnlyPassedOn(t *testing.T) {
	source := "combine(a, b);\nconst list = [a, ...b];\nconst map = { a, key: b };\na();\nb.c;\nconst d = a;"
	var got []string
	for _, reference := range ReadFacts("a.ts", source).References {
		if reference.Name == "a" || reference.Name == "b" {
			got = append(got, fmt.Sprintf("%s:%v", reference.Name, reference.HandedOver))
		}
	}
	equal(t, "handedOver", got, []string{"a:true", "b:true", "a:true", "b:true", "a:true", "b:true", "a:false", "b:false", "a:false"})
}

func TestReferencesBelongToTheInnermostItem(t *testing.T) {
	facts := ReadFacts("a.ts", "class A { m() { return b(); } }\nconst top = b();")
	var from []int
	for _, reference := range named(facts, "b") {
		from = append(from, reference.From)
	}
	equal(t, "from", from, []int{item(facts, "m").Position, item(facts, "top").Position})
}

func TestGeneratedHeaders(t *testing.T) {
	equal(t, "@generated", ReadFacts("a.ts", "// @generated by a tool\nexport const a = 1;").GeneratedHeader, true)
	equal(t, "DO NOT EDIT", ReadFacts("a.ts", "/* DO NOT EDIT */\nexport const a = 1;").GeneratedHeader, true)
	equal(t, "trailing comment", ReadFacts("a.ts", "export const a = 1; // auto-generated later").GeneratedHeader, false)
	equal(t, "Generated by", ReadFacts("a.ts", "// Generated by protocol-generator. Do not change.\nexport const a = 1;").GeneratedHeader, true)
	equal(t, "block Generated by", ReadFacts("a.ts", "/**\n * Generated by the schema tool\n */\nexport const a = 1;").GeneratedHeader, true)
	equal(t, "in passing", ReadFacts("a.ts", "// Ids generated by the server.\nexport const a = 1;").GeneratedHeader, false)
}

func TestPositionsToLinesAndColumns(t *testing.T) {
	starts := ReadFacts("a.ts", "const a = 1;\nconst b = 2;\n").LineStarts
	line, column := Locate(starts, 0)
	equal(t, "0", [2]int{line, column}, [2]int{1, 1})
	line, column = Locate(starts, 19)
	equal(t, "19", [2]int{line, column}, [2]int{2, 7})
}

var word = regexp.MustCompile(`^\w+`)

// forwards maps each item's name to the name it forwards to, or "" when it forwards nothing.
func forwards(source string) map[string]string {
	result := map[string]string{}
	for _, fact := range ReadFacts("a.ts", source).Items {
		result[fact.Name] = ""
		if fact.Forward >= 0 {
			result[fact.Name] = word.FindString(source[fact.Forward:])
		}
	}
	return result
}

func TestFunctionsThatOnlyPassTheirParametersOn(t *testing.T) {
	source := lines(
		"export function find(id: string) { return repository.find(id); }",
		"export const load = async (...args: string[]) => await this.store.load(...args);",
		"export class Service {",
		"  get(id: string, all?: boolean) { return this.repository.get(all, id); }",
		"  list() { this.repository.list(); }",
		"  twice(id: string) { return this.repository.get(id, id); }",
		"  literal() { return this.repository.get(1); }",
		"  logic(id: string) { const a = id; return this.repository.get(a); }",
		"  computed(id: string) { return this.handlers[id](id); }",
		"}",
	)
	equal(t, "forwards", forwards(source), map[string]string{
		"find": "find", "load": "load", "Service": "", "get": "get", "list": "list",
		"twice": "", "literal": "", "logic": "", "computed": "",
	})
}

func TestConstsThatHoldValuesFixedWhenWritten(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"export const limit = 32_000;",
		"export const ttl = 30 * 24 * 60 * 60;",
		"export const pattern = /^[a-z]+$/;",
		"export const kinds = ['js', 'native'] as const;",
		"export const types = new Set(['md', 'txt']);",
		"export const prefix = `client`;",
		"export const now = Date.now();",
		"export let counter = 0;",
		"export const join = (a: string) => a;",
		"export const made = `${limit}`;",
		"export const size = length(160);",
		"export const gap = spacing * 3;",
		"export const pick = Platform.select({ ios: 1, android: 2 });",
		"export const alias = limit;",
		"export const box = createBox(load());",
		"export const keyOf = (id: string) => `key-${id}`;",
		"export const claimOf = (id: string) => `${keyOf(id)}-claim`;",
		"export const built = (id: string) => { return `key-${id}`; };",
		"export const wrap = (id: string) => format(id);",
		"export const waits = { [Kind.Header]: { timeout: 200, id: [Kind.Body] }, ['body']: { timeout: 0 } };",
		"export const member = Kind.Body;",
		"export const byKey = { [key()]: 1 };",
	))
	var got []string
	for _, fact := range facts.Items {
		got = append(got, fmt.Sprintf("%s %v", fact.Name, fact.Constant))
	}
	equal(t, "constant", got, []string{
		"limit true", "ttl true", "pattern true", "kinds true", "types true", "prefix true", "now false",
		"counter false", "join false", "made false", "size true", "gap true", "pick true", "alias false",
		"box false", "keyOf true", "claimOf true", "built false", "wrap false", "waits true", "member false",
		"byKey false",
	})
}

func TestConstructorsWithLogicAndThoseThatOnlySetFieldsUp(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"class A { constructor(private readonly b: B) {} }",
		"class C extends Error { constructor(readonly d: number) { super('d'); this.name = 'C'; } }",
		"class E { constructor() { this.f = load(); validate(this.f); } }",
		"class G {}",
	))
	var got []bool
	for _, fact := range facts.Items {
		if fact.Kind == "class" {
			got = append(got, fact.ConstructorLogic)
		}
	}
	equal(t, "constructorLogic", got, []bool{false, false, true, false})
}

func TestInterfaceMembersAndParameterDecoratorsAreReferences(t *testing.T) {
	source := lines(
		"interface Holder { admin: Admin; roles(mode: Mode): Role[] }",
		"class Ctl { handle(@CurrentAdmin() admin: Admin, @Body(Shape) body: unknown) {} }",
	)
	equal(t, "Admin", refs(source, "Admin"), []string{AccessType, AccessType})
	equal(t, "Mode", refs(source, "Mode"), []string{AccessType})
	equal(t, "Role", refs(source, "Role"), []string{AccessType})
	equal(t, "CurrentAdmin", refs(source, "CurrentAdmin"), []string{AccessCall})
	equal(t, "Shape", refs(source, "Shape"), []string{AccessRead})
	for _, reference := range named(ReadFacts("a.ts", source), "CurrentAdmin") {
		if !reference.InDecorator {
			t.Error("a parameter decorator's reference is not marked as in a decorator")
		}
	}
}

func TestSupertypesAreTheHeritageNamesAsWritten(t *testing.T) {
	facts := ReadFacts("a.ts", lines(
		"class Sub extends Base<T> implements Port, ns.Store<T> {}",
		"class Mixed extends Mixin(Base) implements Port {}",
		"interface Wide extends Port, ns.Store<T> {}",
		"class Plain {}",
	))
	equal(t, "Sub", item(facts, "Sub").Supertypes, []string{"Base", "Port", "ns.Store"})
	equal(t, "Mixed", item(facts, "Mixed").Supertypes, []string{"Port"})
	equal(t, "Wide", item(facts, "Wide").Supertypes, []string{"Port", "ns.Store"})
	equal(t, "Plain", item(facts, "Plain").Supertypes, []string(nil))
}

// A namespace's exported variables and functions are its members; what it keeps to itself is what it uses.
func TestANamespaceExportsItsMembers(t *testing.T) {
	facts := ReadFacts("a.ts", "export namespace Cart {\n  const make = factory('Cart');\n  export const add = make('ADD');\n  export function clear() {}\n}")
	var got []string
	for _, item := range facts.Items {
		got = append(got, fmt.Sprintf("%s:%s:%v", item.Name, item.Kind, item.Parent >= 0))
	}
	equal(t, "items", got, []string{"Cart:namespace:false", "add:variable:true", "clear:function:true"})
}

// A reference knows the function its expression is passed to and the member read off it, for a name and for a
// member access alike.
func TestAReferenceKnowsItsCallAndItsMember(t *testing.T) {
	source := "ofType(Cart.add);\nbuilder.case(add, h);\nCart.add.match(action);\nconst m = { x: Cart.add };\nadd();"
	var got []string
	for _, reference := range ReadFacts("a.ts", source).References {
		if reference.Name == "add" {
			got = append(got, fmt.Sprintf("%s|%s|%v", reference.Argument, reference.Member, reference.Passed))
		}
	}
	equal(t, "uses", got, []string{"ofType||true", "case||true", "|match|false", "||true", "||false"})
}

// A write whose value is used reads the field too; a call knows how many arguments it passes.
func TestAWriteKnowsWhetherItsValueIsRead(t *testing.T) {
	source := "s.a = 1;\ns.a++;\ns.a += 2;\ndelete s.a;\nf(s.a++);\ns.a ??= 1;\nx = s.a = 1;\nfor (; ; s.a++) {}\nproduce(s, d => { d.a = 1; });"
	var got []string
	for _, reference := range ReadFacts("a.ts", source).References {
		if reference.Name == "a" {
			got = append(got, fmt.Sprintf("%s|%v|%v", reference.Access, reference.Valued, reference.Draft))
		}
	}
	equal(t, "writes", got, []string{"write|false|false", "write|false|false", "write|false|false", "write|false|false",
		"write|true|false", "write|true|false", "write|true|false", "write|false|false", "write|false|true"})
}

func TestACallCountsItsArguments(t *testing.T) {
	var got []int
	for _, reference := range ReadFacts("a.ts", "f();\nf(1, 2);\nf(...list);\nf`x`;\nmap(f);").References {
		if reference.Name == "f" {
			got = append(got, reference.Arguments)
		}
	}
	equal(t, "arguments", got, []int{0, 2, -1, -1, 0})
}

func TestAFunctionListsTheParametersACallerMayLeaveOut(t *testing.T) {
	source := "export function f(this: X, a: string, b?: string, c = 1, ...rest: string[]) {}\n" +
		"export const g = (a = 1) => a;\nexport const h: Handler = (a = 1) => a;\nclass K { m(a?: string) {} }"
	facts := ReadFacts("a.ts", source)
	equal(t, "f", item(facts, "f").Options, []OptionFact{{"b", 1}, {"c", 2}})
	equal(t, "g", item(facts, "g").Options, []OptionFact{{"a", 0}})
	equal(t, "h", item(facts, "h").Options, []OptionFact(nil))
	equal(t, "m", item(facts, "m").Options, []OptionFact{{"a", 0}})
}

func TestQuotedNamesStandWhereAPropertysNameMay(t *testing.T) {
	source := "s['index'];\npick(s, 'argument');\nconst l = ['entry'];\n'left' in s;\nconst c = { dataIndex: 'column', status: 'value' };\nif (x === 'compared') {}"
	equal(t, "quoted", ReadFacts("a.ts", source).Quoted, []string{"argument", "column", "entry", "index", "left"})
}

func TestAnImportCallIsAReferenceOfTheItemItIsIn(t *testing.T) {
	facts := ReadFacts("a.ts", "export const load = () => import('./page');\nvoid import(name);\n")
	loads := named(facts, ModuleObject)
	if len(loads) != 1 {
		t.Fatalf("references %+v", loads)
	}
	equal(t, "position", loads[0].Position, facts.Imports[0].Position)
	equal(t, "from", loads[0].From, item(facts, "load").Position)
}

// A file with a syntax error is read as far as the parser recovers, and says where the first error is.
func TestAFileWithASyntaxErrorIsReadAroundIt(t *testing.T) {
	facts := ReadFacts("a.ts", "import {a} from './a';\n/* é */ const x = f(a;\nexport {b} from './b';\nexport const load = () => import('./c');\n")
	if facts.SyntaxError == nil || facts.SyntaxError.Message != "')' expected." {
		t.Fatalf("syntax error: %+v", facts.SyntaxError)
	}
	if line, column := Locate(facts.LineStarts, facts.SyntaxError.Position); line != 2 || column != 22 {
		t.Errorf("at %d:%d", line, column)
	}
	var specifiers []string
	for _, imported := range facts.Imports {
		specifiers = append(specifiers, imported.Specifier)
	}
	equal(t, "imports", specifiers, []string{"./a", "./b", "./c"})
	if facts := ReadFacts("a.ts", "import {a} from './a';\n"); facts.SyntaxError != nil {
		t.Errorf("an error in a good file: %+v", facts.SyntaxError)
	}
}

// Half of an import: whatever the parser puts in the place of the specifier is no module.
func TestAnImportTheParserHadToGuessIsLeftOut(t *testing.T) {
	for _, text := range []string{"import {a( from './a';\n", "export {b} from ./b';\n", "import {{c}, d} from './c';\n", "export * from\n", "import"} {
		if facts := ReadFacts("a.ts", text); facts.SyntaxError == nil {
			t.Errorf("%q: no syntax error", text)
		}
	}
}
