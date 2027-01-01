package clones

import (
	"slices"
	"strings"
)

// span is one function body: its tokens between the braces (or under a Python def), the line its header starts on
// and the line it ends on.
type span struct {
	name string
	// within is the declaration an unnamed function is in.
	within  string
	tokens  []token
	line    int
	endLine int
	// open is the index of the token its body starts at.
	open int
}

// functionWords start a function, by language: of those a name follows, `init`, `deinit` and `constructor` have none.
var functionWords = map[string]map[string]bool{
	"ts":     wordsOf("function constructor"),
	"go":     wordsOf("func"),
	"kotlin": wordsOf("fun init constructor"),
	"swift":  wordsOf("func init deinit"),
	"rust":   wordsOf("fn"),
}

// reserved are the words that cannot be the name of a function, by language.
var reserved = map[string]map[string]bool{
	"ts": wordsOf(`await break case catch class const continue debugger default do else enum export extends false finally for
		if import in instanceof let new null return super switch this throw true try typeof var void while with yield`),
	"go": wordsOf(`break case chan const continue default defer else fallthrough for go goto if import interface map package
		range return select struct switch type var`),
	"kotlin": wordsOf(`as break by class continue do else false for get if in interface is null object package return set super
		this throw true try typealias typeof val var when while`),
	"swift": wordsOf(`as await break case catch class continue default defer didSet do else enum extension fallthrough false for
		get guard if import in is let nil protocol repeat return self Self set struct subscript super switch throw throws true
		try var where while willSet`),
	"rust": wordsOf(`as async await break const continue crate dyn else enum extern false for if impl in let loop match mod move
		mut pub ref return self Self static struct super trait true type unsafe use where while`),
	"csharp": wordsOf(`abstract as async base break case catch checked class const continue default delegate do else enum event
		explicit extern false finally fixed for foreach goto if implicit in interface internal is lock namespace new null operator
		out override params partial private protected public readonly ref return sealed sizeof stackalloc static struct switch this
		throw true try typeof unchecked unsafe using virtual void volatile where while`),
}

func wordsOf(list string) map[string]bool {
	words := map[string]bool{}
	for word := range strings.FieldsSeq(list) {
		words[word] = true
	}
	return words
}

// modifiers may stand before a TypeScript method's name.
var modifiers = map[string]bool{"public": true, "private": true, "protected": true, "static": true, "async": true,
	"override": true, "readonly": true, "abstract": true, "get": true, "set": true, "export": true, "default": true,
	"declare": true}

func bodiesOf(tokens []token, language string) []span {
	if language == "python" {
		return pythonBodies(tokens)
	}
	closing := match(tokens)
	tests := testBlocks(tokens, closing, language)
	var spans []span
	for i, t := range tokens {
		if t.kind != punct || t.value != "{" || closing[i] < 0 || inBlocks(tests, i) {
			continue
		}
		start, ok := header(tokens, i, language)
		if !ok {
			continue
		}
		end := closing[i]
		body := span{name: nameOf(ownHeader(tokens[start:i], language), language), tokens: tokens[i+1 : end], line: tokens[start].line,
			endLine: tokens[end].line, open: i + 1}
		if body.name == "" {
			body.within = declaredAt(tokens, start, language)
		}
		spans = append(spans, body)
	}
	return spans
}

// testBlocks are the braces of Rust's test code inside a file that is not a test: an item under an attribute that
// names `test` (`#[cfg(test)] mod tests`, `#[test] fn`, `#[tokio::test]`), not `#[cfg(not(test))]`. Each is the pair
// of indexes of its opening and closing brace.
func testBlocks(tokens []token, closing []int, language string) [][2]int {
	if language != "rust" {
		return nil
	}
	var blocks [][2]int
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i].value != "#" || tokens[i+1].value != "[" {
			continue
		}
		test, negated, end := false, false, i+2
		for depth := 1; end < len(tokens) && depth > 0; end++ {
			switch tokens[end].value {
			case "[":
				depth++
			case "]":
				depth--
			case "test":
				test = true
			case "not":
				negated = true
			}
		}
		if !test || negated {
			continue
		}
		// The item's body: the first brace after the attribute, unless the item ends with `;` first.
		for j := end; j < len(tokens); j++ {
			if tokens[j].value == ";" {
				break
			}
			if tokens[j].value == "{" {
				if closing[j] > 0 {
					blocks = append(blocks, [2]int{j, closing[j]})
				}
				break
			}
		}
	}
	return blocks
}

func inBlocks(blocks [][2]int, index int) bool {
	for _, block := range blocks {
		if block[0] <= index && index <= block[1] {
			return true
		}
	}
	return false
}

// declaredAt is the name of the top-level declaration the token at index is in: the first name past its keywords on
// the last line that starts at column 0 (`export const load = …`, `fun load(`); "" when there is none.
func declaredAt(tokens []token, index int, language string) string {
	for j := index; j >= 0; j-- {
		if !tokens[j].first || tokens[j].col != 0 {
			continue
		}
		for k := j; k < len(tokens) && k <= index; k++ {
			t := tokens[k]
			// `type Load = …` names Load, `const type = …` names type.
			before := keywords[t.value] && k+1 < len(tokens) && tokens[k+1].kind == name
			if t.kind == name && !before && !reserved[language][t.value] && !modifiers[t.value] && !functionWords[language][t.value] {
				return t.value
			}
			if t.kind != name && t.value != "@" {
				return ""
			}
		}
		return ""
	}
	return ""
}

// match pairs each opening brace with its closing one, -1 when it has none.
func match(tokens []token) []int {
	closing := make([]int, len(tokens))
	var stack []int
	for i, t := range tokens {
		closing[i] = -1
		if t.kind != punct {
			continue
		}
		switch t.value {
		case "{":
			stack = append(stack, i)
		case "}":
			if len(stack) > 0 {
				closing[stack[len(stack)-1]] = i
				stack = stack[:len(stack)-1]
			}
		}
	}
	return closing
}

// header tells whether the brace at open starts a function body, and where the function's header starts.
func header(tokens []token, open int, language string) (int, bool) {
	start := headerStart(tokens, open, language)
	if start == open {
		return 0, false
	}
	head := tokens[start:open]
	if last := head[len(head)-1]; last.kind == punct && last.value == "=>" {
		// A JavaScript or C# lambda, in a type the shape of what it returns; in Rust `=>` ends a match arm, a block of the
		// function it is in.
		return start, language == "csharp" || language == "ts" && !isTypeAlias(head) && !isShape(tokens[open+1:])
	}
	if opensType(head[len(head)-1], language) {
		return 0, false
	}
	if language == "csharp" {
		return start, csharpMethod(head)
	}
	if functionWord(head, language) {
		return start, true
	}
	return start, language == "ts" && isMethod(ownHeader(head, language))
}

// headerStart reads back from the brace to a `;`, `{` or `}`, over the braces of a type it returns, to an opening
// bracket it is inside of, or to the start of the line it begins on; the brace itself when nothing is before it.
func headerStart(tokens []token, open int, language string) int {
	start := open
	depth := 0
	for j := open - 1; j >= 0; j-- {
		switch t := tokens[j]; {
		case t.kind != punct:
		case t.value == ")" || t.value == "]":
			depth++
		case t.value == "(" || t.value == "[":
			if depth--; depth < 0 {
				return start
			}
		case depth == 0 && t.value == "}":
			shape := shapeBefore(tokens, j, open, language)
			if shape < 0 {
				return start
			}
			j = shape
		case depth == 0 && (t.value == ";" || t.value == "{"):
			return start
		}
		if depth == 0 && language == "ts" && tokens[j].first && tokens[j].value == ">" {
			j = typesBefore(tokens, j)
		}
		start = j
		if depth == 0 && tokens[j].first && !goesOn(tokens, j, language) {
			break
		}
	}
	return start
}

// goesOn: the line that starts at index is a later one of a header: what it returns, or what its types have to be.
func goesOn(tokens []token, index int, language string) bool {
	if index == 0 {
		return false
	}
	t, before := tokens[index], tokens[index-1]
	switch language {
	case "ts":
		return t.kind == punct && slices.Contains([]string{":", ">", "|", "&"}, t.value)
	case "csharp":
		return t.value == "where" || t.value == ":"
	case "rust", "swift", "kotlin":
		return slices.Contains([]string{"where", "->", ":", "async", "throws"}, t.value) || before.value == "where" || before.value == ","
	}
	return false
}

// typesBefore is the index of the angle bracket that the one at end closes, on the lines before it; end when there is
// none.
func typesBefore(tokens []token, end int) int {
	depth := 0
	for j := end; j >= 0 && tokens[j].value != ";"; j-- {
		switch tokens[j].value {
		case ">":
			depth++
		case "<":
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return end
}

// shapeBefore is the index of the brace that opens the type a function returns (`): Promise<{id: string}> {`,
// `) map[string]interface{} {`), given the one that closes it; -1 when the brace ends something else.
func shapeBefore(tokens []token, end, open int, language string) int {
	if language != "ts" && language != "go" {
		return -1
	}
	start := end
	for depth := 0; start >= 0; start-- {
		if tokens[start].kind == punct && tokens[start].value == "}" {
			depth++
		} else if tokens[start].kind == punct && tokens[start].value == "{" {
			if depth--; depth == 0 {
				break
			}
		}
	}
	if start < 1 {
		return -1
	}
	before, after := tokens[start-1].value, tokens[end+1].value
	if language == "go" {
		if before == "interface" || before == "struct" {
			return start
		}
		return -1
	}
	if (end+1 == open || slices.Contains([]string{">", "|", "&", "[", ","}, after)) &&
		(slices.Contains([]string{":", "<", "|", "&", ",", "extends"}, before) || before == "=" && after == ">") {
		return start
	}
	return -1
}

// opensType: after this token a brace opens a type of the header, not the function (`function load(): {id: string} {`).
func opensType(last token, language string) bool {
	switch language {
	case "ts":
		return last.value == "extends" || last.kind == punct && slices.Contains([]string{":", "<", "|", "&", ",", "=", "?"}, last.value)
	case "go":
		return last.value == "struct" || last.value == "interface"
	}
	return false
}

// functionWord: the header has the word a function starts with, whatever stands before it (`return func() {`,
// `class func load() {`, `unsafe fn load() {`), outside of its brackets.
func functionWord(head []token, language string) bool {
	depth := 0
	for i, t := range head {
		if t.kind == punct {
			switch t.value {
			case "(", "[":
				depth++
			case ")", "]":
				depth--
			}
			continue
		}
		if depth > 0 || t.kind != name {
			continue
		}
		next := ""
		if i+1 < len(head) {
			next = head[i+1].value
		}
		switch t.value {
		case "init", "deinit", "constructor":
			// Kotlin's and Swift's have no name: `init {`, `convenience init?(…) {`.
			if functionWords[language][t.value] && language != "ts" && (next == "" || strings.Contains("(?!<", next)) {
				return true
			}
		case "impl", "struct", "interface", "object", "enum", "extension", "trait", "protocol":
			if language != "go" {
				return false
			}
		case "class":
			// Swift's `class func` is a method of the class itself.
			if next != "func" && next != "override" {
				return false
			}
		default:
			if functionWords[language][t.value] && next != "interface" && (language != "go" || i == 0 || head[i-1].value != "]") {
				// In Go's `map[string]func() string{` the braces hold the table.
				return true
			}
		}
	}
	return false
}

// isMethod: a method of TypeScript — modifiers, a name (`#` before one of the class alone, a text, or a value in
// brackets), maybe type parameters, then its parameters.
func isMethod(head []token) bool {
	k := 0
	for k+1 < len(head) && head[k+1].value != "(" && head[k+1].value != "<" &&
		(head[k].kind == name && modifiers[head[k].value] || head[k].value == "*" || head[k].value == "#") {
		k++
	}
	// After a modifier any word is a name: `private do(task) {`.
	if k+1 >= len(head) || head[k].kind == number || k == 0 && reserved["ts"][head[k].value] {
		return false
	}
	if head[k].kind == punct {
		// `[Symbol.iterator]() {`
		end := slices.IndexFunc(head[k:], func(t token) bool { return t.value == "]" })
		if head[k].value != "[" || end < 0 {
			return false
		}
		k += end
	}
	if k+1 >= len(head) || head[k+1].value != "(" && head[k+1].value != "<" {
		return false
	}
	return head[len(head)-1].value == ")" || hasReturnType(head[k+1:])
}

// isShape: what follows a brace is a member of a type (`load: (id: string) => {item: Item}`), not a statement.
func isShape(body []token) bool {
	return len(body) > 1 && body[0].kind == name && (body[1].value == ":" || body[1].value == "?" && len(body) > 2 && body[2].value == ":")
}

// isTypeAlias: the line names a type of TypeScript (`export type Load = () => {`).
func isTypeAlias(head []token) bool {
	for i := 0; i+1 < len(head) && head[i].kind == name; i++ {
		if head[i].value == "type" && head[i+1].kind == name {
			return true
		}
	}
	return false
}

// hasReturnType: the header ends with `) : Type` at the bracket level of its parameters.
func hasReturnType(rest []token) bool {
	depth := 0
	for i, t := range rest {
		switch t.value {
		case "(", "<", "[":
			depth++
		case ")", ">", "]":
			depth--
			if depth == 0 && t.value == ")" && i+1 < len(rest) && rest[i+1].value == ":" {
				return true
			}
		}
	}
	return false
}

// pythonBodies cuts the bodies of Python's defs: the lines after the header's colon indented deeper than the def.
func pythonBodies(tokens []token) []span {
	var spans []span
	for i, t := range tokens {
		if t.kind != name || t.value != "def" || !(t.first || i > 0 && tokens[i-1].value == "async" && tokens[i-1].first) {
			continue
		}
		col := t.col
		if !t.first {
			col = tokens[i-1].col
		}
		depth := 0
		colon := -1
		for j := i + 1; j < len(tokens) && colon < 0; j++ {
			switch tokens[j].value {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			case ":":
				if depth == 0 {
					colon = j
				}
			}
		}
		if colon < 0 || colon+1 >= len(tokens) || !tokens[colon+1].first {
			continue
		}
		end := colon + 1
		for end < len(tokens) && !(tokens[end].first && tokens[end].col <= col) {
			end++
		}
		spans = append(spans, span{name: tokens[i+1].value, tokens: tokens[colon+1 : end], line: t.line,
			endLine: tokens[end-1].line, open: colon + 1})
	}
	return spans
}

// ownHeader leaves out of a function's header what the call it is an argument of has before it on the line
// (`list(o.field("items"), func(f Field) Item {`): all up to the last comma, one between brackets aside, before the
// word or the parameters that start the function.
func ownHeader(head []token, language string) []token {
	last := head[len(head)-1].value == "=>" || language == "ts"
	own, comma, depth, angles := 0, 0, 0, 0
	for i, t := range head {
		switch {
		case t.kind == name && functionWords[language][t.value] && depth == 0 && angles == 0:
			own, last = comma, false
		case t.kind != punct:
		case t.value == "(" || t.value == "[":
			depth++
		case t.value == ")" || t.value == "]":
			depth--
		case t.value == "<":
			angles++
		case strings.Trim(t.value, ">") == "":
			angles = max(0, angles-len(t.value))
		case t.value == "," && depth == 0 && angles == 0:
			comma = i + 1
		}
	}
	if last {
		own = comma
	}
	return head[own:]
}

// nameOf reads a function's name from its header: the name before its parameters (`function load(`, `fun load(`,
// `load<T>(`, Go's `func (r R) load(`), or the one its value is given to (`const load = (…) =>`, `load: () =>`); ""
// when it has none.
func nameOf(head []token, language string) string {
	depth := 0
	for i, t := range head {
		if t.kind != punct {
			continue
		}
		switch t.value {
		case "(":
			if depth == 0 {
				if found := nameBefore(head, i, language); found != "" {
					return found
				}
			}
			depth++
		case "[":
			// `[Case(1)] void Load() {`: what stands in brackets before the name is no name.
			depth++
		case ")", "]":
			depth--
		}
	}
	// `const load = item => {`: the name the declaration gives.
	if equals := slices.IndexFunc(head, func(t token) bool { return t.kind == punct && t.value == "=" }); equals > 0 {
		return nameBefore(head, equals+1, language)
	}
	return ""
}

func nameBefore(head []token, open int, language string) string {
	j := open - 1
	if j >= 0 && head[j].value == ">" {
		for level := 0; j >= 0; j-- {
			if head[j].value == ">" {
				level++
			} else if head[j].value == "<" {
				if level--; level == 0 {
					j--
					break
				}
			}
		}
	}
	if j >= 0 && head[j].value == "async" {
		j--
	}
	if j >= 0 && head[j].value == "=" {
		// `const load: Loader<T> = (…) =>`, `Loader<T> load = (…) =>`: the name the declaration gives.
		if language == "csharp" && j > 0 && head[j-1].kind == name {
			return head[j-1].value
		}
		for _, t := range head[:j] {
			if t.kind == name && !reserved[language][t.value] && !modifiers[t.value] {
				return t.value
			}
		}
		return ""
	}
	if j >= 0 && head[j].value == ":" {
		j--
	}
	if j >= 0 && head[j].kind == name && !reserved[language][head[j].value] && !functionWords[language][head[j].value] {
		return head[j].value
	}
	return ""
}

// csharpStatements are the words before the first parameters that tell a statement or a type (`class Point(int X) {`)
// from a method.
var csharpStatements = wordsOf(`case catch checked class do else enum finally fixed for foreach if interface lock namespace
	return struct switch throw try unchecked using when while`)

// csharpMethod: a C# method, constructor, operator or local function — a name, maybe type arguments, then its
// parameters, maybe a constructor's `: base(…)` or a generic method's `where` clauses after them — or a `delegate`.
func csharpMethod(head []token) bool {
	if slices.ContainsFunc(head, func(t token) bool { return t.value == "=>" }) {
		// The braces are in what a method of one expression gives: `Item Make(int a) => new Item(a) {`.
		return false
	}
	for i, t := range head {
		if t.value == "(" {
			break
		}
		if t.kind != name {
			continue
		}
		if t.value == "delegate" || t.value == "operator" {
			return true
		}
		// `new void Load() {` hides a method of the base, `new Item(a) {` makes an object.
		isNew := t.value == "new" && !(i+2 < len(head) && head[i+1].kind == name && head[i+2].kind == name)
		if csharpStatements[t.value] || isNew || t.value == "record" && i+1 < len(head) && head[i+1].kind == name {
			return false
		}
	}
	for k := 1; k < len(head); k++ {
		if head[k].value == "(" && (head[k-1].kind == name && !reserved["csharp"][head[k-1].value] || head[k-1].value == ">") {
			return head[len(head)-1].value == ")" || slices.ContainsFunc(head[k:], func(t token) bool { return t.value == "where" })
		}
	}
	return false
}
