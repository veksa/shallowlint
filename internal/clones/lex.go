package clones

import "strings"

type kind uint8

const (
	name kind = iota
	number
	text
	punct
)

// token is one token of a source file. first: it is the first on its line, at column col (Python's blocks).
type token struct {
	kind  kind
	value string
	line  int
	col   int
	first bool
}

// operators are the punctuation runs read as one token; any other punctuation is a token per character.
var operators = []string{"...", "===", "!==", "=>", "->", "?.", "::", "..", "==", "!=", "<=", ">=", "&&", "||", "??",
	"+=", "-=", "*=", "/=", "++", "--", ":=", "<-", "**"}

// lex cuts a source text into tokens, leaving out comments. It is not a parser: it knows each language's comments,
// strings and, for JavaScript, regular expressions well enough that braces in them do not count.
func lex(src, language string) []token {
	l := &lexer{src: src, language: language, line: 1, lineStart: 0}
	l.run()
	return l.tokens
}

type lexer struct {
	src       string
	language  string
	i         int
	line      int
	lineStart int
	lastLine  int
	tokens    []token
}

func (l *lexer) emit(k kind, start int, line, col int) {
	first := line != l.lastLine
	l.lastLine = line
	l.tokens = append(l.tokens, token{kind: k, value: l.src[start:l.i], line: line, col: col, first: first})
}

func isNameStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
func isNamePart(c byte) bool { return isNameStart(c) || c >= '0' && c <= '9' }
func isDigit(c byte) bool    { return c >= '0' && c <= '9' }

func (l *lexer) run() {
	src := l.src
	for l.i < len(src) {
		c := src[l.i]
		if c == '\n' {
			l.line++
			l.i++
			l.lineStart = l.i
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' {
			l.i++
			continue
		}
		start, line, col := l.i, l.line, l.i-l.lineStart
		rest := src[l.i:]
		switch {
		case l.language == "python" && c == '#', l.language != "python" && strings.HasPrefix(rest, "//"),
			// A C# preprocessor line (`#if DEBUG`, `#region`) is no code.
			l.language == "csharp" && c == '#' && strings.TrimSpace(src[l.lineStart:l.i]) == "":
			// To the end of the line, leaving the line break to count.
			for l.i < len(src) && src[l.i] != '\n' {
				l.i++
			}
			continue
		case l.language != "python" && strings.HasPrefix(rest, "/*"):
			l.blockComment()
			continue
		case l.stringStart():
			l.emit(text, start, line, col)
		case isDigit(c):
			for l.i < len(src) && (isNamePart(src[l.i]) || src[l.i] == '.' && l.i+1 < len(src) && isDigit(src[l.i+1])) {
				l.i++
			}
			l.emit(number, start, line, col)
		case isNameStart(c):
			for l.i < len(src) && isNamePart(src[l.i]) {
				l.i++
			}
			l.emit(name, start, line, col)
		case c == '`' && (l.language == "kotlin" || l.language == "swift"):
			// An escaped name: `default`.
			l.i++
			l.skipTo("`", false)
			l.emit(name, start, line, col)
		case c == '/' && l.language == "ts" && l.regexAllowed():
			l.regex()
			l.emit(text, start, line, col)
		default:
			size := 1
			for _, op := range operators {
				if strings.HasPrefix(rest, op) {
					size = len(op)
					break
				}
			}
			l.i += size
			l.emit(punct, start, line, col)
		}
	}
}

// skipTo moves past the next end, or to the end of the text; escaped: a backslash escapes the next character.
func (l *lexer) skipTo(end string, escaped bool) {
	src := l.src
	for l.i < len(src) {
		if escaped && src[l.i] == '\\' {
			l.i += 2
			continue
		}
		if strings.HasPrefix(src[l.i:], end) {
			l.i += len(end)
			return
		}
		if src[l.i] == '\n' {
			l.line++
			l.lineStart = l.i + 1
		}
		l.i++
	}
}

func (l *lexer) blockComment() {
	nested := l.language == "kotlin" || l.language == "swift" || l.language == "rust"
	depth := 0
	src := l.src
	for l.i < len(src) {
		switch {
		case strings.HasPrefix(src[l.i:], "/*"):
			depth++
			l.i += 2
		case strings.HasPrefix(src[l.i:], "*/"):
			depth--
			l.i += 2
			if depth == 0 || !nested {
				return
			}
		default:
			if src[l.i] == '\n' {
				l.line++
				l.lineStart = l.i + 1
			}
			l.i++
		}
	}
}

// stringStart reads a string or character literal at the cursor, if one starts there.
func (l *lexer) stringStart() bool {
	src, i := l.src, l.i
	c := src[i]
	switch l.language {
	case "python":
		j := i
		for j < len(src) && j-i < 2 && strings.ContainsRune("rRbBfFuU", rune(src[j])) {
			j++
		}
		if j >= len(src) || src[j] != '"' && src[j] != '\'' || j > i && i > 0 && isNamePart(src[i-1]) {
			return false
		}
		quote := src[j : j+1]
		if strings.HasPrefix(src[j:], quote+quote+quote) {
			l.i = j + 3
			l.skipTo(quote+quote+quote, true)
			return true
		}
		l.i = j + 1
		l.skipTo(quote, true)
		return true
	case "ts":
		switch c {
		case '"', '\'':
			l.i++
			l.skipTo(string(c), true)
			return true
		case '`':
			l.i++
			l.template()
			return true
		}
	case "go":
		switch c {
		case '"', '\'':
			l.i++
			l.skipTo(string(c), true)
			return true
		case '`':
			l.i++
			l.skipTo("`", false)
			return true
		}
	case "rust":
		if c == 'r' || c == 'b' {
			j := i + 1
			if c == 'b' && j < len(src) && src[j] == 'r' {
				j++
			}
			hashes := 0
			for j < len(src) && src[j] == '#' {
				hashes++
				j++
			}
			if j < len(src) && src[j] == '"' && (src[i+1] != '"' || c == 'b') && (i == 0 || !isNamePart(src[i-1])) {
				raw := c == 'r' || src[i+1] == 'r'
				l.i = j + 1
				l.skipTo("\""+strings.Repeat("#", hashes), !raw)
				return true
			}
			return false
		}
		if c == '"' {
			l.i++
			l.skipTo("\"", true)
			return true
		}
		if c == '\'' {
			// A character, or a lifetime ('a) that is a name.
			if i+2 < len(src) && (src[i+1] == '\\' || src[i+2] == '\'') {
				l.i++
				l.skipTo("'", true)
				return true
			}
			return false
		}
	case "csharp":
		return l.csharpString()
	case "kotlin", "swift":
		if c == '#' && l.language == "swift" {
			j := i
			for j < len(src) && src[j] == '#' {
				j++
			}
			if j < len(src) && src[j] == '"' {
				hashes := strings.Repeat("#", j-i)
				l.i = j
				if strings.HasPrefix(src[j:], `"""`) {
					l.i += 3
					l.skipTo(`"""`+hashes, false)
				} else {
					l.i++
					l.skipTo(`"`+hashes, false)
				}
				return true
			}
			return false
		}
		if strings.HasPrefix(src[i:], `"""`) {
			l.i += 3
			l.skipTo(`"""`, l.language == "swift")
			return true
		}
		if c == '"' || c == '\'' && l.language == "kotlin" {
			l.i++
			l.skipTo(string(c), true)
			return true
		}
	}
	return false
}

// template reads a JavaScript template literal after its opening backtick, with the code of its ${} parts.
func (l *lexer) template() {
	src := l.src
	for l.i < len(src) {
		switch {
		case src[l.i] == '\\':
			l.i += 2
		case src[l.i] == '`':
			l.i++
			return
		case strings.HasPrefix(src[l.i:], "${"):
			l.i += 2
			for depth := 1; l.i < len(src) && depth > 0; {
				switch src[l.i] {
				case '{':
					depth++
				case '}':
					depth--
				case '`':
					l.i++
					l.template()
					continue
				case '\n':
					l.line++
					l.lineStart = l.i + 1
				}
				l.i++
			}
		default:
			if src[l.i] == '\n' {
				l.line++
				l.lineStart = l.i + 1
			}
			l.i++
		}
	}
}

// regexAllowed: a slash here starts a regular expression, not a division — after an operator, an opening bracket or
// a keyword, not after a value.
func (l *lexer) regexAllowed() bool {
	if strings.HasPrefix(l.src[l.i:], "/=") && len(l.tokens) > 0 && l.tokens[len(l.tokens)-1].kind != punct {
		return false
	}
	if len(l.tokens) == 0 {
		return true
	}
	last := l.tokens[len(l.tokens)-1]
	switch last.kind {
	case number, text:
		return false
	case name:
		return last.value == "return" || last.value == "typeof" || last.value == "case" || last.value == "in" ||
			last.value == "of" || last.value == "yield" || last.value == "await" || last.value == "void"
	}
	return last.value != ")" && last.value != "]" && last.value != "}" && last.value != "++" && last.value != "--"
}

func (l *lexer) regex() {
	src := l.src
	l.i++
	class := false
	for l.i < len(src) && src[l.i] != '\n' {
		c := src[l.i]
		if c == '\\' {
			l.i += 2
			continue
		}
		l.i++
		switch {
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			for l.i < len(src) && isNamePart(src[l.i]) {
				l.i++
			}
			return
		}
	}
}

// csharpString reads a C# string or character at the cursor: "…", a verbatim @"…" (a quote doubled inside), an
// interpolated $"…" with its holes left in the text, a raw """…""" with any prefix of `$`.
func (l *lexer) csharpString() bool {
	src, i := l.src, l.i
	j := i
	verbatim := false
	for j < len(src) && (src[j] == '$' || src[j] == '@') && j-i < 4 {
		verbatim = verbatim || src[j] == '@'
		j++
	}
	if j >= len(src) || src[j] != '"' && !(j == i && src[j] == '\'') {
		return false
	}
	if src[j] == '\'' {
		l.i++
		l.skipTo("'", true)
		return true
	}
	if strings.HasPrefix(src[j:], `"""`) {
		quotes := j
		for quotes < len(src) && src[quotes] == '"' {
			quotes++
		}
		l.i = quotes
		l.skipTo(strings.Repeat(`"`, quotes-j), false)
		return true
	}
	l.i = j + 1
	for l.i < len(src) {
		switch {
		case !verbatim && src[l.i] == '\\':
			l.i += 2
			continue
		case src[l.i] == '"' && verbatim && l.i+1 < len(src) && src[l.i+1] == '"':
			l.i += 2
			continue
		case src[l.i] == '"':
			l.i++
			return true
		case src[l.i] == '\n':
			l.line++
			l.lineStart = l.i + 1
		}
		l.i++
	}
	return true
}
