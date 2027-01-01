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

// functionWords start a function's header in some language.
var functionWords = map[string]bool{"function": true, "func": true, "fun": true, "fn": true, "init": true,
	"deinit": true, "constructor": true}

// controlWords start a block that is not a function.
var controlWords = map[string]bool{"if": true, "else": true, "for": true, "while": true, "switch": true,
	"catch": true, "when": true, "do": true, "try": true, "guard": true, "match": true, "loop": true, "finally": true,
	"repeat": true, "defer": true, "select": true, "unsafe": true, "class": true, "struct": true, "enum": true,
	"interface": true, "object": true, "extension": true, "protocol": true, "impl": true, "trait": true,
	"namespace": true, "module": true, "mod": true, "type": true, "return": true, "new": true}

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
		body := span{name: nameOf(ownHeader(tokens[start:i])), tokens: tokens[i+1 : end], line: tokens[start].line,
			endLine: tokens[end].line, open: i + 1}
		if body.name == "" {
			body.within = declaredAt(tokens, start)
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
func declaredAt(tokens []token, index int) string {
	for j := index; j >= 0; j-- {
		if !tokens[j].first || tokens[j].col != 0 {
			continue
		}
		for k := j; k < len(tokens) && k <= index; k++ {
			t := tokens[k]
			if t.kind == name && !keywords[t.value] && !modifiers[t.value] && !functionWords[t.value] {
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

// header tells whether the brace at open starts a function body, and where the function's header starts. The header
// is read back from the brace to a `;`, `{` or `}`, to an opening bracket it is inside of, or to the start of the
// line it begins on.
func header(tokens []token, open int, language string) (int, bool) {
	start := open
	depth := 0
walk:
	for j := open - 1; j >= 0; j-- {
		t := tokens[j]
		if t.kind == punct {
			switch t.value {
			case ")", "]":
				depth++
			case "(", "[":
				depth--
				if depth < 0 {
					break walk
				}
			case ";", "{", "}":
				if depth == 0 {
					break walk
				}
			}
		}
		start = j
		if depth == 0 && t.first {
			break
		}
	}
	if start == open {
		return 0, false
	}
	head := tokens[start:open]
	if head[0].kind == name && controlWords[head[0].value] {
		return 0, false
	}
	last := head[len(head)-1]
	if last.kind == punct && last.value == "=>" {
		// A JavaScript or C# lambda; in Rust `=>` ends a match arm, a block of the function it is in.
		return start, language == "ts" || language == "csharp"
	}
	if language == "csharp" {
		// Before the loop: a generic method's constraint (`where T : class`, `: new()`) names control words.
		return start, csharpMethod(head)
	}
	for i, t := range head {
		if language == "go" && i > 0 && t.value == "func" && head[i-1].value == "]" {
			// The element type of a table: in `map[string]func() string{` the braces hold the table.
			continue
		}
		if t.kind == name && functionWords[t.value] {
			// Kotlin's and Swift's `init {` and `init(…) {`, a function, a closure-typed parameter aside.
			return start, true
		}
		if t.kind == name && controlWords[t.value] {
			return 0, false
		}
	}
	if language != "ts" {
		return 0, false
	}
	// A method: modifiers, a name (`#` before one of the class alone), maybe type parameters, then its parameters.
	k := 0
	for k < len(head) && (head[k].kind == name && modifiers[head[k].value] || head[k].value == "*" || head[k].value == "#") {
		k++
	}
	if k+1 >= len(head) || head[k].kind != name || keywords[head[k].value] {
		return 0, false
	}
	next := head[k+1].value
	if next != "(" && next != "<" {
		return 0, false
	}
	return start, last.value == ")" || hasReturnType(head[k+1:])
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
func ownHeader(head []token) []token {
	lambda := head[len(head)-1].value == "=>"
	own, comma, depth, angles := 0, 0, 0, 0
	for i, t := range head {
		switch {
		case t.kind == name && functionWords[t.value] && depth == 0:
			own = comma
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
	if lambda {
		own = comma
	}
	return head[own:]
}

// nameOf reads a function's name from its header: the name before its parameters (`function load(`, `fun load(`,
// `load<T>(`, Go's `func (r R) load(`), or the one its value is given to (`const load = (…) =>`, `load: () =>`); ""
// when it has none.
func nameOf(head []token) string {
	depth := 0
	for i, t := range head {
		if t.kind != punct {
			continue
		}
		switch t.value {
		case "(":
			if depth == 0 {
				if found := nameBefore(head, i); found != "" {
					return found
				}
			}
			depth++
		case ")":
			depth--
		}
	}
	// `const load = item => {`: the name the declaration gives.
	if equals := slices.IndexFunc(head, func(t token) bool { return t.kind == punct && t.value == "=" }); equals > 0 {
		return nameBefore(head, equals+1)
	}
	return ""
}

func nameBefore(head []token, open int) string {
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
		// `const load: Loader<T> = (…) =>`: the name the declaration gives.
		for _, t := range head[:j] {
			if t.kind == name && !keywords[t.value] && !modifiers[t.value] {
				return t.value
			}
		}
		return ""
	}
	if j >= 0 && head[j].value == ":" {
		j--
	}
	if j >= 0 && head[j].kind == name && !keywords[head[j].value] && !functionWords[head[j].value] {
		return head[j].value
	}
	return ""
}

// csharpControl start a C# block that is no method: a statement's, or an accessor's.
var csharpControl = map[string]bool{"foreach": true, "lock": true, "using": true, "fixed": true, "checked": true,
	"unchecked": true, "get": true, "set": true, "init": true, "add": true, "remove": true, "record": true}

// csharpMethod: a C# method, constructor or local function header — a name, maybe type arguments, then its
// parameters, maybe a constructor's `: base(…)` or a generic method's `where` clauses after them.
func csharpMethod(head []token) bool {
	// What comes before the parameters tells a statement or a type (`class Point(int X) {`) from a method.
	for _, t := range head {
		if t.value == "(" {
			break
		}
		if t.kind == name && (csharpControl[t.value] || controlWords[t.value]) {
			return false
		}
	}
	for k := 1; k < len(head); k++ {
		if head[k].value == "(" && head[k-1].kind == name && !keywords[head[k-1].value] || head[k].value == "(" && head[k-1].value == ">" {
			return head[len(head)-1].value == ")" || slices.ContainsFunc(head[k:], func(t token) bool { return t.value == "where" })
		}
	}
	return false
}
