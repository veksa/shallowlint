package clones

import (
	"regexp"
	"strings"
	"unicode"
)

// stringUse is a string literal of a file that may name something: the value of a constant or a literal written inline,
// whose constant has no name. typed: a member of a TypeScript union type.
type stringUse struct {
	constant
	value        string
	line, column int
	typed        bool
}

// stringValue is the text of a string literal as written between its quotes; false for a literal that is not one plain
// string: an interpolated one, bytes, a character, or one over several lines.
func stringValue(t token, language string) (string, bool) {
	v := t.value
	if t.kind != text || strings.ContainsAny(v, "\n\r") {
		return "", false
	}
	switch language {
	case "ts":
		if strings.HasPrefix(v, "/") || strings.HasPrefix(v, "`") && strings.Contains(v, "${") {
			return "", false
		}
	case "go":
		if strings.HasPrefix(v, "'") {
			return "", false
		}
	case "rust":
		if strings.HasPrefix(v, "b") || strings.HasPrefix(v, "'") {
			return "", false
		}
		if strings.HasPrefix(v, "r") {
			v = strings.Trim(v[1:], "#")
		}
	case "python":
		prefix := strings.IndexAny(v, `"'`)
		if prefix < 0 || strings.ContainsAny(v[:prefix], "fFbB") {
			return "", false
		}
		v = v[prefix:]
		if strings.HasPrefix(v, `"""`) || strings.HasPrefix(v, "'''") {
			return "", false
		}
	case "kotlin":
		if strings.HasPrefix(v, "'") || strings.Contains(v, "$") {
			return "", false
		}
	case "swift":
		if strings.Contains(v, `\(`) || strings.HasPrefix(v, "#") {
			return "", false
		}
	case "csharp":
		if strings.HasPrefix(v, "'") || strings.HasPrefix(v, "$") {
			return "", false
		}
		v = strings.TrimPrefix(v, "@")
	}
	quote := v[:1]
	if strings.HasPrefix(v, `"""`) {
		quote = `"""`
	}
	if len(v) < 2*len(quote) || !strings.HasPrefix(v, quote) || !strings.HasSuffix(v, quote) {
		return "", false
	}
	return v[len(quote) : len(v)-len(quote)], true
}

// identifierLike: a value that reads as a name a program gives something — an event, a key, a file, a variable — and
// not as prose, markup or a word: at least 4 characters and 3 letters, a separator (`_ - . : /`) between its parts,
// and no spaces, brackets, quotes or commas. A value with no separator is a word or a property's name (`password`,
// `stopLoss`, `TakeProfit`), which code writes freely and the type checker already follows; one with a letter of another
// alphabet is a text.
func identifierLike(value string) bool {
	if len(value) > 200 || len(value) < 4 || strings.ContainsAny(value, " \t()[]{}<>,;'\"`\\|*!^~") ||
		!strings.ContainsAny(value, "_-.:/") {
		return false
	}
	letters := 0
	for _, r := range value {
		switch {
		case unicode.IsSpace(r), unicode.IsLetter(r) && r > unicode.MaxASCII:
			return false
		case unicode.IsLetter(r):
			letters++
		}
	}
	return letters >= 3 && !standardValue.MatchString(value) && !compoundWord.MatchString(value) && !givenNames[value]
}

// compoundWord matches a word of a text that has a hyphen of its own: `Sign-in`, `E-mail`. A name with a capital has one
// in each part (`Content-Type`, `Inter-Bold`).
var compoundWord = regexp.MustCompile(`^[A-Z][a-z]*(?:-[a-z]+)+$`)

// standardValue matches values a standard names, which every program writes as they are: media types, whole or up to the
// slash (`image/png`, `image/`), time zones (`Europe/Paris`), locales (`en-US`, `ru_RU`), CSS lengths and angles (`-2deg`,
// `12px`).
var standardValue = regexp.MustCompile(`^(?:(?:application|audio|font|image|message|model|multipart|text|video)/[\w.+-]*|` +
	`(?:Africa|America|Antarctica|Arctic|Asia|Atlantic|Australia|Europe|Indian|Pacific|Etc)/[\w/+-]+|` +
	`[a-z]{2,3}[-_][A-Z]{2}|-?[\d.]+[a-z%]+)$`)

// givenNames are names a style or a tool gives and a program writes as they are, constants or not: CSS and layout keywords,
// the files a tool looks for by name, the folders a system or a container has.
var givenNames = map[string]bool{}

func init() {
	for _, word := range strings.Fields(`flex-start flex-end space-between space-around space-evenly row-reverse
		column-reverse nowrap pre-wrap pre-line break-word line-through border-box content-box sans-serif
		ew-resize ns-resize nwse-resize nesw-resize col-resize row-resize not-allowed zoom-in zoom-out
		ease-in ease-out ease-in-out inline-block inline-flex table-cell top-start top-end bottom-start bottom-end
		left-start left-end right-start right-end x-small xx-small x-large xx-large
		package.json package-lock.json tsconfig.json manifest.json index.html index.js index.ts robots.txt sitemap.xml
		favicon.ico Info.plist AndroidManifest.xml build.gradle Podfile.lock go.mod go.sum Cargo.toml Cargo.lock
		pyproject.toml requirements.txt docker-compose.yml README.md .gitignore .DS_Store
		/bin /data /dev /etc /lib /mnt /opt /proc /root /run /sbin /srv /sys /tmp /usr /var`) {
		givenNames[word] = true
	}
}

// frameworkExports are names a framework reads from each file that declares them, so each file must write its own
// value: Next.js route segment options.
var frameworkExports = map[string]bool{"dynamic": true, "revalidate": true, "runtime": true, "fetchCache": true,
	"preferredRegion": true, "dynamicParams": true, "maxDuration": true}

// stringUses lists the identifier-like string literals of a file: the values of its constants with their names, and
// every other literal written inline. Specifiers of imports are not literals a program reads, and the key of an environment
// variable where it is read is no place for a constant: `process.env.KEY` has none either, and scattered-env tells of those.
func stringUses(tokens []token, language string) []stringUse {
	declared, listed, left := constants(tokens, language), map[int]bool{}, map[int]bool{}
	if language == "ts" {
		listed, left = unionLists(tokens), testIDs(tokens)
	}
	for _, read := range envReads(tokens, language) {
		if read.at > 0 {
			left[read.at] = true
		}
	}
	// What stands left out is no constant either in an object of the settings of an element: `const row = {testID: 'orders-row'}`.
	isConstant := func(i int) bool {
		return declared[i].name != "" && !strings.HasSuffix(strings.ToLower(declared[i].name), ".testid")
	}
	var uses []stringUse
	for i, t := range tokens {
		value, ok := stringValue(t, language)
		if !ok || !identifierLike(value) || isSpecifier(tokens, i, language) || left[i] && !isConstant(i) ||
			language == "ts" && frameworkExports[declared[i].name] {
			continue
		}
		uses = append(uses, stringUse{value: value, constant: declared[i], line: t.line, column: t.col + 1,
			typed: listed[i] || language == "ts" && inUnion(tokens, i)})
	}
	return uses
}

// inUnion: the literal at i is a member of a union type, `'draft' | 'sent-off'`. Two strings have no use for a `|` anywhere
// else.
func inUnion(tokens []token, i int) bool {
	return i > 0 && tokens[i-1].value == "|" || i+1 < len(tokens) && tokens[i+1].value == "|"
}

// unionLists are the members of the lists a union type is made of, by the index of the literal: `const stages =
// ['draft:open', 'sent-off'] as const` where the same file has `(typeof stages)[number]`.
func unionLists(tokens []token) map[int]bool {
	at := func(i int, words ...string) bool {
		for k, word := range words {
			if i+k >= len(tokens) || tokens[i+k].value != word {
				return false
			}
		}
		return true
	}
	lists := map[string]bool{}
	for i := 0; i+1 < len(tokens); i++ {
		if at(i, "typeof") && (at(i+2, "[", "number", "]") || at(i+2, ")", "[", "number", "]")) {
			lists[tokens[i+1].value] = true
		}
	}
	members := map[int]bool{}
	for i := 0; i+1 < len(tokens); i++ {
		if !at(i, "const") || !lists[tokens[i+1].value] || !at(i+2, "=", "[") {
			continue
		}
		for i += 4; i < len(tokens) && tokens[i].value != "]"; i++ {
			members[i] = tokens[i].kind == text
		}
	}
	return members
}

// testIDs are the literals that name an element for the tests of a screen, by index: what stands in `testID="…"`, in
// `data-testid={…}` or after `testID:` in an object.
func testIDs(tokens []token) map[int]bool {
	ids := map[int]bool{}
	for i := 0; i+2 < len(tokens); i++ {
		if !strings.HasSuffix(strings.ToLower(tokens[i].value), "testid") || tokens[i].kind != name ||
			tokens[i+1].value != "=" && tokens[i+1].value != ":" {
			continue
		}
		if tokens[i+1].value == ":" || tokens[i+2].value != "{" {
			ids[i+2] = true
			continue
		}
		depth := 0
		for i += 2; i < len(tokens); i++ {
			switch tokens[i].value {
			case "{":
				depth++
			case "}":
				depth--
			}
			if depth == 0 {
				break
			}
			ids[i] = true
		}
	}
	return ids
}

// styleClasses are the words of the class lists a TypeScript file writes: what stands in `className="…"` or in
// `className={…}`.
func styleClasses(tokens []token, language string) []string {
	var classes []string
	if language != "ts" {
		return nil
	}
	for i := 0; i+2 < len(tokens); i++ {
		if tokens[i].value != "className" && tokens[i].value != "class" || tokens[i+1].value != "=" {
			continue
		}
		depth := 0
		for i += 2; i < len(tokens); i++ {
			switch t := tokens[i]; {
			case t.kind == text:
				classes = append(classes, strings.FieldsFunc(t.value, func(r rune) bool { return strings.ContainsRune(" \n\t\"'`${}", r) })...)
			case t.value == "{":
				depth++
			case t.value == "}":
				depth--
			}
			if depth <= 0 {
				break
			}
		}
	}
	return classes
}

// isSpecifier: the literal at i names a module to import, not a value.
func isSpecifier(tokens []token, i int, language string) bool {
	before := func(k int) string {
		if i-k < 0 {
			return ""
		}
		return tokens[i-k].value
	}
	switch language {
	case "ts":
		return before(1) == "from" || before(1) == "import" || before(1) == "(" && (before(2) == "require" ||
			before(2) == "import" || before(3) == "jest" || before(3) == "vi") || before(1) == "module" ||
			before(1) == "declare"
	case "go":
		// `import "x"`, an import block's lines, `alias "x"` in one.
		return before(1) == "import" || tokens[i].first && importBlock(tokens, i) ||
			i > 0 && tokens[i-1].first && importBlock(tokens, i-1)
	case "kotlin", "swift", "rust", "python":
		return before(1) == "import" || language == "rust" && (before(1) == "=" && before(2) == "path" || before(1) == "!")
	}
	return false
}

// importBlock: the token at i is inside Go's `import ( … )`.
func importBlock(tokens []token, i int) bool {
	for j := i - 1; j >= 0; j-- {
		switch tokens[j].value {
		case ")":
			return false
		case "(":
			return j > 0 && tokens[j-1].value == "import"
		}
	}
	return false
}

// constant is a name for a string, with the type that lists it among others: the enum of a member, the named type of a Go
// constant.
type constant struct{ name, of string }

// constants finds the constants of a file whose value is one string literal, by the index of that literal: TypeScript
// top-level `const`s, `static readonly` fields, enum members and the members of a top-level object literal; Go
// `const`s; Python module- and class-level UPPER_CASE names; Rust `const`s and `static`s; Kotlin `const val`s and
// top-level `val`s; Swift `static let`s, top-level `let`s and enum raw values.
func constants(tokens []token, language string) map[int]constant {
	found := map[int]constant{}
	// valueAt: the literal at j is the whole initializer, the statement ending after it. A comma starts another
	// declaration, but in Python it makes the value a tuple.
	valueAt := func(j int) bool {
		if j >= len(tokens) || tokens[j].kind != text {
			return false
		}
		if j+1 == len(tokens) || tokens[j+1].first {
			return true
		}
		next := tokens[j+1].value
		if next == ";" || next == "}" || next == ")" || next == "," && language != "python" {
			return true
		}
		// `as const`, a TypeScript literal typed as itself.
		return language == "ts" && next == "as" && j+2 < len(tokens) && tokens[j+2].value == "const"
	}
	// typedValue skips a type annotation `: T` (up to `=`) after a name at i and returns the index after `=`.
	typedValue := func(i int) int {
		j := i + 1
		if j < len(tokens) && tokens[j].value == ":" {
			for j < len(tokens) && tokens[j].value != "=" && !tokens[j].first {
				j++
			}
		}
		if j < len(tokens) && tokens[j].value == "=" {
			return j + 1
		}
		return -1
	}
	depth := 0
	var stack []string
	for i, t := range tokens {
		if t.kind == punct {
			switch t.value {
			case "{", "(", "[":
				// What the bracket opens: the words before it on its line.
				stack = append(stack, opener(tokens, i))
				depth++
			case "}", ")", "]":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				depth--
			}
			continue
		}
		if t.kind != name {
			continue
		}
		inside := ""
		if len(stack) > 0 {
			inside = stack[len(stack)-1]
		}
		// A member of a list opens its line or follows the one before it.
		member := t.first || i > 0 && (tokens[i-1].value == "{" || tokens[i-1].value == ",")
		switch language {
		case "ts":
			switch {
			case t.value == "const" && depth == 0 && i+2 < len(tokens) && tokens[i+1].kind == name:
				if j := typedValue(i + 1); j > 0 && valueAt(j) {
					found[j] = constant{name: tokens[i+1].value}
				}
			case t.value == "readonly" && i > 0 && tokens[i-1].value == "static" && i+2 < len(tokens):
				if j := typedValue(i + 1); j > 0 && valueAt(j) {
					found[j] = constant{name: qualified(inside, tokens[i+1].value)}
				}
			case strings.HasPrefix(inside, "enum") && member && i+2 < len(tokens) && tokens[i+1].value == "=" && valueAt(i+2):
				found[i+2] = constant{qualified(inside, t.value), enumName(inside)}
			case strings.HasPrefix(inside, "const ") && depth == 1 && member && i+2 < len(tokens) &&
				tokens[i+1].value == ":" && valueAt(i+2):
				found[i+2] = constant{name: strings.TrimPrefix(inside, "const ") + "." + t.value}
			}
		case "go":
			switch {
			case t.value == "const" && depth == 0 && i+1 < len(tokens) && tokens[i+1].kind == name:
				if j := goValue(tokens, i+1); j > 0 && valueAt(j) {
					found[j] = constant{tokens[i+1].value, goType(tokens, i+1, j)}
				}
			case inside == "const" && depth == 1 && t.first:
				if j := goValue(tokens, i); j > 0 && valueAt(j) {
					found[j] = constant{t.value, goType(tokens, i, j)}
				}
			}
		case "python":
			if t.first && upperName(t.value) && (t.col == 0 || inside == "") {
				if j := typedValue(i); j > 0 && valueAt(j) {
					if top, class := pythonTop(tokens, i); top {
						found[j] = constant{name: qualified("class "+class, t.value)}
					}
				}
			}
		case "rust":
			if (t.value == "const" || t.value == "static") && i+1 < len(tokens) && tokens[i+1].kind == name &&
				tokens[i+1].value != "fn" && tokens[i+1].value != "mut" {
				if j := typedValue(i + 1); j > 0 && valueAt(j) {
					found[j] = constant{name: qualified(inside, tokens[i+1].value)}
				}
			}
		case "kotlin":
			if t.value == "val" && i+1 < len(tokens) && tokens[i+1].kind == name &&
				(i > 0 && tokens[i-1].value == "const" || depth == 0 && lineStartCol(tokens, i) == 0) {
				if j := typedValue(i + 1); j > 0 && valueAt(j) {
					found[j] = constant{name: qualified(inside, tokens[i+1].value)}
				}
			}
		case "csharp":
			// `const string Key = "…";` and `static readonly string Key = "…";`, a type between the word and the name.
			if t.value == "const" || t.value == "readonly" && i > 0 && tokens[i-1].value == "static" {
				for j := i + 1; j+2 < len(tokens) && j < i+8 && !tokens[j].first; j++ {
					if tokens[j].kind == name && tokens[j+1].value == "=" && valueAt(j+2) {
						found[j+2] = constant{name: qualified(inside, tokens[j].value)}
						break
					}
				}
			}
		case "swift":
			switch {
			case t.value == "let" && i+1 < len(tokens) && tokens[i+1].kind == name &&
				(i > 0 && tokens[i-1].value == "static" || depth == 0 && lineStartCol(tokens, i) == 0):
				if j := typedValue(i + 1); j > 0 && valueAt(j) {
					found[j] = constant{name: qualified(inside, tokens[i+1].value)}
				}
			case t.value == "case" && strings.HasPrefix(inside, "enum") && i+3 < len(tokens) &&
				tokens[i+1].kind == name && tokens[i+2].value == "=" && valueAt(i+3):
				found[i+3] = constant{qualified(inside, tokens[i+1].value), enumName(inside)}
			}
		}
	}
	return found
}

// enumName is the name of the enum, from what opener says its bracket opens.
func enumName(enum string) string {
	_, name, _ := strings.Cut(enum, " ")
	return name
}

// qualified is a member's name under the enum or type that declares it (`Channel.Updates`), from what opener says
// its bracket opens.
func qualified(enum, member string) string {
	if _, name, ok := strings.Cut(enum, " "); ok && name != "" && !strings.HasPrefix(enum, "const") {
		return name + "." + member
	}
	return member
}

// opener names what a bracket opens, from the words on its line before it: "enum NAME" for a TypeScript or Swift enum,
// "const NAME" for a top-level object literal `const NAME = {`, "const" for Go's `const (`; "" otherwise.
func opener(tokens []token, open int) string {
	start := open
	for start > 0 && !tokens[start].first {
		start--
	}
	// A brace on a line of its own (C#'s and Allman's style) opens what the line above declares.
	if start == open && start > 0 && tokens[open].value == "{" {
		start--
		for start > 0 && !tokens[start].first {
			start--
		}
	}
	head := tokens[start:open]
	for k, t := range head {
		switch t.value {
		case "enum":
			if k+1 < len(head) && head[k+1].kind == name {
				return "enum " + head[k+1].value
			}
			return "enum"
		case "class", "struct", "interface", "object", "extension", "impl", "protocol", "trait":
			// A type: its static members are named under it. Rust's `impl Trait for Type` names the type.
			rest := head[k+1:]
			if t.value == "impl" {
				for f, word := range rest {
					if word.value == "for" {
						rest = rest[f+1:]
						break
					}
				}
			}
			for _, word := range rest {
				if word.kind == name && !keywords[word.value] {
					return "type " + word.value
				}
				if word.value == "<" || word.value == "(" || word.value == ":" {
					break
				}
			}
			return "type"
		case "def", "fun", "func", "function", "fn":
			return ""
		case "const":
			if k+1 == len(head) {
				return "const"
			}
			if k+2 < len(head) && head[k+1].kind == name && open > 0 && tokens[open-1].value == "=" && t.col == 0 ||
				k+2 < len(head) && head[k+1].kind == name && open > 0 && tokens[open-1].value == "=" && k > 0 && head[k-1].value == "export" {
				return "const " + head[k+1].value
			}
		}
	}
	return ""
}

// goValue: after a Go constant's name at i, an optional type, `=`, and the index of the value.
func goValue(tokens []token, i int) int {
	j := i + 1
	for j < len(tokens) && !tokens[j].first && tokens[j].value != "=" {
		j++
	}
	if j < len(tokens) && tokens[j].value == "=" && !tokens[j].first {
		return j + 1
	}
	return -1
}

// goType is the named type of the Go constant at i whose value is at j, without its package; "" when it has none of its own.
func goType(tokens []token, i, j int) string {
	if at := j - 2; at > i && tokens[at].value != "string" {
		return tokens[at].value
	}
	return ""
}

// upperName: an UPPER_CASE name, as Python spells a constant.
func upperName(name string) bool {
	letters := 0
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z':
			letters++
		case r == '_' || r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return letters >= 2
}

// pythonTop: the line at i is at module level or directly in a class body, not in a function: the first line above it
// at a smaller indent is a class's (or its decorator's). class is that class's name.
func pythonTop(tokens []token, i int) (bool, string) {
	col := tokens[i].col
	if col == 0 {
		return true, ""
	}
	for j := i - 1; j >= 0; j-- {
		t := tokens[j]
		if !t.first || t.col >= col {
			continue
		}
		if t.value == "class" && j+1 < len(tokens) && tokens[j+1].kind == name {
			return true, tokens[j+1].value
		}
		return t.value == "@", ""
	}
	return false, ""
}

// lineStartCol is the column of the first token on the line of the token at i.
func lineStartCol(tokens []token, i int) int {
	for i > 0 && !tokens[i].first {
		i--
	}
	return tokens[i].col
}
